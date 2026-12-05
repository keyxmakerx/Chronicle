package syncapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
)

// A cookie-authenticated upload on the real route table is refused without
// the CSRF token, and the refusal comes before the handler runs.
func TestMultipartUpload_SessionWithoutCSRFTokenRefused(t *testing.T) {
	f := newAddonGateFixture(t, 3, "camp-csrf")
	f.gate.enabled["camp-csrf"] = true

	cases := []struct {
		name   string
		header string
		cookie string
	}{
		{"no token at all", "", ""},
		{"header without cookie", "tok", ""},
		{"mismatched token", "other", "tok"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/v1/campaigns/camp-csrf/media", strings.NewReader("x"))
			req.Header.Set("Content-Type", "multipart/form-data; boundary=b")
			req.AddCookie(&http.Cookie{Name: "chronicle_session", Value: "valid-session-token"})
			if tc.cookie != "" {
				req.AddCookie(&http.Cookie{Name: "chronicle_csrf", Value: tc.cookie})
			}
			if tc.header != "" {
				req.Header.Set("X-CSRF-Token", tc.header)
			}
			rec := httptest.NewRecorder()
			f.echo.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("code = %d (%s), want 403", rec.Code, rec.Body.String())
			}
		})
	}
}

// The check applies to session callers only: a Bearer key, a session with a
// matching token, and any safe method pass through.
func TestRequireSessionCSRF_Scope(t *testing.T) {
	sessionKey := &APIKey{ID: synthKeySessionID}
	bearer := &APIKey{ID: 7}
	cases := []struct {
		name   string
		method string
		key    *APIKey
		cookie string
		header string
		want   int
	}{
		{"session, matching token", http.MethodPost, sessionKey, "tok", "tok", http.StatusOK},
		{"session, no token", http.MethodPost, sessionKey, "", "", http.StatusForbidden},
		{"session, wrong token", http.MethodPost, sessionKey, "tok", "bad", http.StatusForbidden},
		{"session, secure-prefixed cookie", http.MethodPost, sessionKey, "tok", "tok", http.StatusOK},
		{"session, safe method", http.MethodGet, sessionKey, "", "", http.StatusOK},
		{"bearer key, no token", http.MethodPost, bearer, "", "", http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := echo.New()
			req := httptest.NewRequest(tc.method, "/", nil)
			if tc.cookie != "" {
				name := "chronicle_csrf"
				if strings.Contains(tc.name, "secure") {
					name = "__Host-chronicle_csrf"
				}
				req.AddCookie(&http.Cookie{Name: name, Value: tc.cookie})
			}
			if tc.header != "" {
				req.Header.Set("X-CSRF-Token", tc.header)
			}
			rec := httptest.NewRecorder()
			c := e.NewContext(req, rec)
			c.Set(apiKeyContextKey, tc.key)
			err := RequireSessionCSRF()(func(c *echo.Context) error { return c.NoContent(http.StatusOK) })(c)
			got := http.StatusOK
			if err != nil {
				got = statusOf(err)
			}
			if got != tc.want {
				t.Fatalf("status = %d (err %v), want %d", got, err, tc.want)
			}
		})
	}
}
