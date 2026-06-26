package service

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

func TestParseEventPayloadState_ADOTaskID(t *testing.T) {
	tests := []struct {
		name      string
		payload   string
		wantSet   bool
		wantValue int64
	}{
		{"missing field", `{"foo":"bar"}`, false, 0},
		{"empty object", `{}`, false, 0},
		{"empty payload", ``, false, 0},
		{"explicit null", `{"ado_task_id":null}`, false, 0},
		{"valid id", `{"ado_task_id":12345}`, true, 12345},
		{"valid id with siblings", `{"channel":"line","ado_task_id":42,"text":"hi"}`, true, 42},
		{"zero id", `{"ado_task_id":0}`, true, 0},
		{"large id", `{"ado_task_id":9007199254740993}`, true, 9007199254740993},
		{"string id is ignored", `{"ado_task_id":"99"}`, false, 0},
		{"float id is ignored", `{"ado_task_id":1.5}`, false, 0},
		{"malformed json", `{not json`, false, 0},
		{"json array (wrong shape)", `[1,2,3]`, false, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var payload []byte
			if tt.payload != "" {
				payload = []byte(tt.payload)
			}
			state := parseEventPayloadState(payload)
			if tt.wantSet {
				if state.ADOTaskID == nil {
					t.Fatalf("parseEventPayloadState(%q) ADOTaskID = nil, want %d", tt.payload, tt.wantValue)
				}
				if *state.ADOTaskID != tt.wantValue {
					t.Errorf("parseEventPayloadState(%q) ADOTaskID = %d, want %d", tt.payload, *state.ADOTaskID, tt.wantValue)
				}
			} else if state.ADOTaskID != nil {
				t.Errorf("parseEventPayloadState(%q) ADOTaskID = %d, want unset", tt.payload, *state.ADOTaskID)
			}
		})
	}
}

func TestRenderAndParseStateBlock_Roundtrip(t *testing.T) {
	id := int64(778899)
	state := IssueState{ADOTaskID: &id}

	block := renderStateBlock(state)
	if !strings.HasPrefix(block, "<!-- multica:state ") || !strings.HasSuffix(block, " -->") {
		t.Fatalf("renderStateBlock produced unexpected marker: %q", block)
	}
	if !strings.Contains(block, `"ado_task_id":778899`) {
		t.Errorf("renderStateBlock missing ado_task_id: %q", block)
	}

	parsed, ok := parseStateBlock("some description\n\n" + block)
	if !ok {
		t.Fatalf("parseStateBlock failed to find block in description")
	}
	if parsed.ADOTaskID == nil || *parsed.ADOTaskID != id {
		t.Errorf("parseStateBlock roundtrip = %+v, want ado_task_id=%d", parsed, id)
	}
}

func TestRenderStateBlock_EmptyStateIsEmptyString(t *testing.T) {
	if got := renderStateBlock(IssueState{}); got != "" {
		t.Errorf("renderStateBlock(empty) = %q, want empty string", got)
	}
	// appendStateBlock with an empty state must not mutate the description.
	const desc = "hello world"
	if got := appendStateBlock(desc, IssueState{}); got != desc {
		t.Errorf("appendStateBlock(empty) = %q, want unchanged %q", got, desc)
	}
}

// TestBuildIssueDescription_EmbedsADOTaskID exercises the real method used by
// dispatchCreateIssue and verifies the rebuilt issue description carries the
// ado_task_id from the trigger eventPayload inside its multica:state block.
func TestBuildIssueDescription_EmbedsADOTaskID(t *testing.T) {
	svc := &AutopilotService{}
	ap := db.Autopilot{
		Description: pgtype.Text{String: "Handle the LINE inbound message.", Valid: true},
	}

	desc := svc.buildIssueDescription(ap, []byte(`{"ado_task_id":24680,"channel":"line"}`))
	if !desc.Valid {
		t.Fatal("buildIssueDescription returned invalid pgtype.Text")
	}
	if !strings.Contains(desc.String, "Handle the LINE inbound message.") {
		t.Errorf("description lost the autopilot base text: %q", desc.String)
	}

	state, ok := parseStateBlock(desc.String)
	if !ok {
		t.Fatalf("description missing multica:state block: %q", desc.String)
	}
	if state.ADOTaskID == nil || *state.ADOTaskID != 24680 {
		t.Errorf("state block ado_task_id = %+v, want 24680", state.ADOTaskID)
	}
}

// TestBuildIssueDescription_ADOTaskID4242 is the exact end-to-end check the
// fix targets: a webhook eventPayload carrying ado_task_id=4242 must surface
// inside the rebuilt issue description's multica:state block (snake_case key),
// so the emoji-close flow can resolve the linked ADO work item.
func TestBuildIssueDescription_ADOTaskID4242(t *testing.T) {
	svc := &AutopilotService{}
	ap := db.Autopilot{
		Description: pgtype.Text{String: "LINE inbound.", Valid: true},
	}

	desc := svc.buildIssueDescription(ap, []byte(`{"event":"line.burst","thread_key":"t-1","senderKey":"s-1","ado_task_id":4242}`))
	if !strings.Contains(desc.String, `"ado_task_id":4242`) {
		t.Errorf("description missing ado_task_id:4242 in state block: %q", desc.String)
	}

	state, ok := parseStateBlock(desc.String)
	if !ok {
		t.Fatalf("description missing multica:state block: %q", desc.String)
	}
	if state.ADOTaskID == nil || *state.ADOTaskID != 4242 {
		t.Errorf("state block ado_task_id = %+v, want 4242", state.ADOTaskID)
	}
}

// TestBuildIssueDescription_LegacyPayloadNoStateBlock guarantees backward
// compatibility: a webhook payload without ado_task_id (or no payload at all)
// produces a description with NO state block, so existing behavior is preserved.
func TestBuildIssueDescription_LegacyPayloadNoStateBlock(t *testing.T) {
	svc := &AutopilotService{}
	ap := db.Autopilot{
		Description: pgtype.Text{String: "Daily summary.", Valid: true},
	}

	for _, payload := range [][]byte{
		nil,
		[]byte(``),
		[]byte(`{}`),
		[]byte(`{"channel":"line"}`),
		[]byte(`{"ado_task_id":null}`),
	} {
		desc := svc.buildIssueDescription(ap, payload)
		if strings.Contains(desc.String, "<!-- multica:state") {
			t.Errorf("legacy payload %q unexpectedly produced a state block: %q", string(payload), desc.String)
		}
		if !strings.Contains(desc.String, "Daily summary.") {
			t.Errorf("legacy payload %q lost base description: %q", string(payload), desc.String)
		}
	}
}
