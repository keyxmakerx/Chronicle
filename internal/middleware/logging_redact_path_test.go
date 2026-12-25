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

// A member's limits and an ask to pause are logged without the visitor's
// address, and nothing else is.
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
	req := httptest.NewRequest(http.MethodPost, "/campaigns/c1/table-pause", nil)
	c := echo.New().NewContext(req, httptest.NewRecorder())
	if err := RequestLogger()(func(c *echo.Context) error { return c.NoContent(http.StatusNoContent) })(c); err != nil {
		t.Fatal(err)
	}
	if out := buf.String(); !strings.Contains(out, "table-pause") || strings.Contains(out, "remote_ip") || strings.Contains(out, "192.0.2.1") {
		t.Errorf("log line = %s", out)
	}
}
