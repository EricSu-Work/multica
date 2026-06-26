package service

import (
	"encoding/json"
	"strings"
)

// issueStateMarkerPrefix and issueStateMarkerSuffix delimit the machine-readable
// state block that autopilot embeds in an issue description. The block mirrors
// the `<!-- hermes: ... -->` marker convention (see internal/util/hermes_marker.go):
// it is an HTML comment so it stays invisible in rendered Markdown, yet downstream
// consumers (e.g. the emoji-close flow that resolves the linked ADO task) can parse
// it back out.
//
//	<!-- multica:state {"ado_task_id":123} -->
const (
	issueStateMarkerPrefix = "<!-- multica:state "
	issueStateMarkerSuffix = " -->"
)

// IssueState is the JSON payload carried inside an issue's `<!-- multica:state -->`
// block. Fields are pointers / omitempty so that a state with no known values
// renders nothing and old issues without a block parse as a zero IssueState.
type IssueState struct {
	// ADOTaskID is the Azure DevOps work item id that this issue was created
	// from (propagated by line-intake via the webhook eventPayload). It is a
	// pointer so that "absent" (legacy payload) is distinguishable from 0.
	ADOTaskID *int64 `json:"ado_task_id,omitempty"`
}

// IsEmpty reports whether the state carries no values worth persisting.
func (s IssueState) IsEmpty() bool {
	return s.ADOTaskID == nil
}

// parseEventPayloadState extracts the issue-state fields that line-intake places
// as top-level eventPayload fields (snake_case, see the line-intake SPS contract).
//
// It is deliberately lenient: a nil/empty payload, malformed JSON, or a payload
// missing `ado_task_id` all yield a zero IssueState with no error, so that legacy
// webhook payloads never break issue creation.
func parseEventPayloadState(payload []byte) IssueState {
	var state IssueState
	if len(payload) == 0 {
		return state
	}

	// Decode into a loosely-typed map first so an unexpected payload shape
	// (or a non-numeric ado_task_id) degrades gracefully instead of erroring.
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(payload, &raw); err != nil {
		return state
	}

	rawID, ok := raw["ado_task_id"]
	if !ok {
		return state
	}
	// Explicit JSON null → leave ADOTaskID unset (graceful, back-compat).
	if string(rawID) == "null" {
		return state
	}
	var id int64
	if err := json.Unmarshal(rawID, &id); err != nil {
		// Not a clean integer (e.g. float/string); skip rather than crash.
		return state
	}
	state.ADOTaskID = &id
	return state
}

// renderStateBlock serializes an IssueState into its `<!-- multica:state ... -->`
// HTML-comment form. An empty state renders the empty string so callers can append
// the result unconditionally.
func renderStateBlock(state IssueState) string {
	if state.IsEmpty() {
		return ""
	}
	encoded, err := json.Marshal(state)
	if err != nil {
		return ""
	}
	return issueStateMarkerPrefix + string(encoded) + issueStateMarkerSuffix
}

// appendStateBlock appends a rendered state block to an issue description,
// separated by a blank line. If the state is empty the description is returned
// unchanged so legacy payloads produce byte-identical output to before.
func appendStateBlock(description string, state IssueState) string {
	block := renderStateBlock(state)
	if block == "" {
		return description
	}
	if description == "" {
		return block
	}
	return description + "\n\n" + block
}

// parseStateBlock extracts an IssueState from an issue description that contains
// a `<!-- multica:state ... -->` block. It returns a zero IssueState and ok=false
// when no parseable block is present. This is the inverse of renderStateBlock and
// is used by tests (and downstream consumers) to read the embedded ado_task_id.
func parseStateBlock(description string) (IssueState, bool) {
	start := strings.Index(description, issueStateMarkerPrefix)
	if start < 0 {
		return IssueState{}, false
	}
	rest := description[start+len(issueStateMarkerPrefix):]
	end := strings.Index(rest, issueStateMarkerSuffix)
	if end < 0 {
		return IssueState{}, false
	}
	jsonPart := strings.TrimSpace(rest[:end])
	var state IssueState
	if err := json.Unmarshal([]byte(jsonPart), &state); err != nil {
		return IssueState{}, false
	}
	return state, true
}
