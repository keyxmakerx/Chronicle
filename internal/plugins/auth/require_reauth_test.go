package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
)

type reauthStub struct {
	AuthService
	valid bool
}

func (s reauthStub) IsReauthValid(context.Context, string, string) (bool, error) {
	return s.valid, nil
}

// A sensitive admin action runs only after a recent password re-confirmation.
func TestRequireReauth_BlocksUntilConfirmed(t *testing.T) {
	for _, tc := range []struct {
		name  string
		valid bool
		want  int
	}{
		{"not confirmed", false, http.StatusForbidden},
		{"confirmed", true, http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ran := false
			h := RequireReauth(reauthStub{valid: tc.valid})(func(c *echo.Context) error {
				ran = true
				return c.NoContent(http.StatusOK)
			})
			rec := httptest.NewRecorder()
			c := echo.New().NewContext(httptest.NewRequest(http.MethodPost, "/admin/x", nil), rec)
			c.Set(contextKeySession, &Session{UserID: "admin"})
			if err := h(c); err != nil {
				t.Fatal(err)
			}
			if rec.Code != tc.want || ran != tc.valid {
				t.Errorf("status %d, action ran %v", rec.Code, ran)
			}
		})
	}
}
