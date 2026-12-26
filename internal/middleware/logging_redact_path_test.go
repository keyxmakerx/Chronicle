package middleware

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
)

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

// A member's limits and an ask to pause stay out of the log, and
// nothing else does.
func TestHidesVisitor(t *testing.T) {
	for in, want := range map[string]bool{
		"/campaigns/c1/table-limits":                     true,
		"/campaigns/c1/table-limits/":                    true,
		"/campaigns/c1/table-pause":                      true,
		"/static/css/table_limits.css":                   true,
		"/static/plugins/tablelimits/js/table_limits.js": true,
		"/campaigns/c1":                                  false,
		"/campaigns/c1/rolls":                            false,
		"/login":                                         false,
	} {
		if got := hidesVisitor(in); got != want {
			t.Errorf("hidesVisitor(%q) = %v, want %v", in, got, want)
		}
	}
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	defer slog.SetDefault(prev)
	line := func(path string, status int) string {
		buf.Reset()
		c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, path, nil), httptest.NewRecorder())
		if err := RequestLogger()(func(c *echo.Context) error { return c.NoContent(status) })(c); err != nil {
			t.Fatal(err)
		}
		return buf.String()
	}
	if out := line("/campaigns/c1/table-pause", http.StatusOK); out != "" {
		t.Errorf("an ask was logged: %s", out)
	}
	if out := line("/campaigns/c1/table-limits", http.StatusInternalServerError); !strings.Contains(out, "table-limits") || strings.Contains(out, "192.0.2.1") {
		t.Errorf("a server error's line = %s", out)
	}
	if out := line("/login?redirect=%2Fcampaigns%2Fc1%2Ftable-limits", http.StatusOK); out == "" || strings.Contains(out, "table-limits") {
		t.Errorf("the way back after signing in = %s", out)
	}
}
