package middleware

import "testing"

func TestRedactPath(t *testing.T) {
	for in, want := range map[string]string{
		"/api/ai/drop/abcDEF123_-xyz": "/api/ai/drop/REDACTED",
		"/api/ai/drop/":               "/api/ai/drop/",
		"/campaigns/c1/entities":      "/campaigns/c1/entities",
	} {
		if got := redactPath(in); got != want {
			t.Errorf("redactPath(%q) = %q, want %q", in, got, want)
		}
	}
}
