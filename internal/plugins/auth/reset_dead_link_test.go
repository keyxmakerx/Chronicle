package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// deadLinkService answers every reset link as expired.
type deadLinkService struct{ redirectStubService }

func (deadLinkService) ValidateResetToken(context.Context, string) (string, error) {
	return "", apperror.NewBadRequest("this reset link has expired")
}

func (deadLinkService) ResetPassword(context.Context, string, string) error {
	return apperror.NewBadRequest("this reset link has expired")
}

// A link that no longer works offers a new one, opened from the email or found
// out when the form is sent; a form that can only fail is never shown.
func TestDeadResetLinkOffersANewOne(t *testing.T) {
	h := NewHandler(deadLinkService{}, time.Hour)
	form := url.Values{"token": {"old"}, "password": {"long-enough-1"}, "confirm": {"long-enough-1"}}.Encode()
	post := httptest.NewRequest(http.MethodPost, "/reset-password", strings.NewReader(form))
	post.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for name, tc := range map[string]struct {
		req  *http.Request
		call func(*echo.Context) error
	}{
		"opened":   {httptest.NewRequest(http.MethodGet, "/reset-password?token=old", nil), h.ResetPasswordForm},
		"sent off": {post, h.ResetPassword},
	} {
		t.Run(name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			if err := tc.call(echo.New().NewContext(tc.req, rec)); err != nil {
				t.Fatal(err)
			}
			out := rec.Body.String()
			for _, want := range []string{"Request a new link", "This reset link has expired", `id="reset-form"`} {
				if !strings.Contains(out, want) {
					t.Errorf("missing %q", want)
				}
			}
			if strings.Contains(out, `action="/reset-password"`) {
				t.Error("a dead link still shows the password form")
			}
		})
	}
}
