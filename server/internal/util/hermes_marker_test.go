package util

import "testing"

func TestIsHermesMarkerComment(t *testing.T) {
	cases := []struct {
		name string
		body string
		want bool
	}{
		{
			name: "canonical dispatch marker",
			body: "<!-- hermes:dispatched=2026-05-19T10:50:00Z intent=line_review_handoff request_hash=abc123def456 -->",
			want: true,
		},
		{
			name: "marker with surrounding whitespace",
			body: "  \n<!-- hermes:dispatched=2026-05-19T10:50:00Z intent=generic_notification request_hash=000000000001 -->\n  ",
			want: true,
		},
		{
			name: "future hermes-namespaced marker variant",
			body: "<!-- hermes:retry-after=2026-05-19T10:50:00Z intent=x request_hash=y -->",
			want: true,
		},
		{
			name: "plain text comment",
			body: "好的，我等你回覆",
			want: false,
		},
		{
			name: "html comment but not hermes-namespaced",
			body: "<!-- this is a normal markdown html comment -->",
			want: false,
		},
		{
			name: "starts with hermes but no html prefix",
			body: "hermes:dispatched=... (no html comment wrapper)",
			want: false,
		},
		{
			name: "html comment open but no close",
			body: "<!-- hermes:dispatched=... incomplete",
			want: false,
		},
		{
			name: "empty content",
			body: "",
			want: false,
		},
		{
			name: "mentions @hermes in normal text",
			body: "@hermes please notify the customer",
			want: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsHermesMarkerComment(tc.body); got != tc.want {
				t.Errorf("IsHermesMarkerComment(%q) = %v, want %v", tc.body, got, tc.want)
			}
		})
	}
}
