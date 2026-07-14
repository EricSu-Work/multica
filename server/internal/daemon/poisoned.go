package daemon

import "strings"

// FailureReason values for tasks that "completed" with output but the
// output is actually a known agent fallback marker — i.e. the agent gave
// up and emitted a meta message instead of a real result. Listed here so
// the server-side query GetLastTaskSession can filter them out and a
// rerun starts from a fresh agent session instead of resuming the same
// poisoned conversation.
const (
	FailureReasonIterationLimit   = "iteration_limit"
	FailureReasonAgentFallbackMsg = "agent_fallback_message"
	// FailureReasonIncompleteDeliverable marks a turn that ended without
	// producing its required deliverable (e.g. a planner that wrote the
	// spec but ran out of turn budget before the impl-plan). The agent
	// emits an explicit marker instead of silently self-reporting
	// "completed" — otherwise the issue is falsely closed, gets rerun, and
	// (before the workdir-reuse fix) re-does step 1 forever. Excluded from
	// GetLastTaskSession like the other poisoned states so the rerun starts
	// a clean session; combined with workdir reuse the rerun resumes from
	// the artifacts already written and finishes the remaining steps.
	FailureReasonIncompleteDeliverable = "incomplete_deliverable"
)

// poisonedOutputMaxLen caps how long an output can be and still be
// classified as a poisoned fallback. Real fallback messages are short,
// one-sentence affairs; a long output that happens to mention a marker
// is almost certainly a real conclusion (e.g. a code-review reply
// quoting these strings, like the one currently quoting them in
// MUL-1630). The cap intentionally errs on the side of NOT classifying
// — a missed poisoned task gets retried by user action, but a
// false-positive turns a successful task into a failure and a system
// comment.
const poisonedOutputMaxLen = 320

// poisonedMarkers maps a substring fingerprint of a known agent fallback
// terminal message to its failure_reason classifier. Match is case-
// insensitive and substring-based; the cap above prevents long outputs
// that quote a marker from being misclassified.
var poisonedMarkers = []struct {
	Substring string
	Reason    string
}{
	{"i reached the iteration limit", FailureReasonIterationLimit},
	{"put your final update inside the content string", FailureReasonAgentFallbackMsg},
}

// incompleteDeliverableMarker is an explicit, machine-checkable sentinel an
// agent prints on its own last line when it ran out of turn budget before
// finishing all required deliverables (e.g. planner wrote the spec but not
// the impl-plan). Unlike the fallback markers above it is NOT subject to the
// poisonedOutputMaxLen cap: an agent reporting an incomplete deliverable
// legitimately summarises what it *did* finish, so the surrounding text can
// be long. We anchor on a fixed, unambiguous token the agent is instructed
// to emit verbatim, so a long body cannot cause a false positive the way a
// bare substring could.
const incompleteDeliverableMarker = "multica_task_incomplete:"

// classifyPoisonedOutput reports whether output matches a known agent
// fallback terminal message and, if so, returns the failure_reason that
// should be persisted on the task row. Long outputs are never
// classified: a real fallback is the agent's only utterance for the
// turn, so anything beyond ~one paragraph is treated as a real result
// even if it contains a marker substring.
func classifyPoisonedOutput(output string) (string, bool) {
	trimmed := strings.TrimSpace(output)
	if trimmed == "" {
		return "", false
	}
	lowered := strings.ToLower(trimmed)
	// Incomplete-deliverable marker is checked first and is exempt from the
	// length cap: it is a verbatim sentinel the agent emits, so a long
	// summary of finished work around it must not suppress the signal.
	if strings.Contains(lowered, incompleteDeliverableMarker) {
		return FailureReasonIncompleteDeliverable, true
	}
	if len(trimmed) > poisonedOutputMaxLen {
		return "", false
	}
	for _, m := range poisonedMarkers {
		if strings.Contains(lowered, m.Substring) {
			return m.Reason, true
		}
	}
	return "", false
}
