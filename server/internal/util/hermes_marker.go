package util

import "strings"

// IsHermesMarkerComment reports whether the given comment body is a Hermes
// dispatch idempotency marker — an HTML comment of the form:
//
//	<!-- hermes:dispatched=<ISO> intent=<intent> request_hash=<hash> -->
//
// These markers exist purely so the Hermes subscriber loop can detect
// already-dispatched outbound_requests on restart. They carry no
// human-visible content, and treating them like a member comment causes
// an infinite wake loop on the assigned agent:
//
//	agent runs → outbound_request → Hermes dispatch → marker comment
//	→ on_comment trigger → agent runs again ...
//
// The check is intentionally strict (must start with `<!-- hermes:` AND
// end with `-->`) so we never accidentally suppress real comments that
// happen to contain HTML-looking text.
func IsHermesMarkerComment(content string) bool {
	trimmed := strings.TrimSpace(content)
	if !strings.HasPrefix(trimmed, "<!-- hermes:") {
		return false
	}
	if !strings.HasSuffix(trimmed, "-->") {
		return false
	}
	return true
}
