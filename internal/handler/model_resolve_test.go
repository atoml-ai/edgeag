package handler

import "testing"

func TestResolveModelForMode(t *testing.T) {
	cases := []struct {
		model, mode, want string
	}{
		{"pipeline.direct-backend", "transparent", "default"},
		{"pipeline.direct-backend", "transparent-proxy", "default"},
		{"default", "transparent", "default"},
		{"gpt-4", "transparent", "gpt-4"},
		{"pipeline.direct-backend", "direct-backend", "pipeline.direct-backend"},
		{"", "transparent", "default"},
	}
	for _, tc := range cases {
		got := resolveModelForMode(tc.model, tc.mode)
		if got != tc.want {
			t.Fatalf("model=%q mode=%q: got %q want %q", tc.model, tc.mode, got, tc.want)
		}
	}
}
