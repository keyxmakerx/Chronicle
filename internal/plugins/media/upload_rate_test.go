package media

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
)

type signedInAuth struct{ auth.AuthService }

func (signedInAuth) ValidateSession(context.Context, string) (*auth.Session, error) {
	return &auth.Session{UserID: "user-1"}, nil
}

// The upload route follows the limit it is given, as it changes; 0 is no limit.
func TestUploadRouteUsesTheGivenRate(t *testing.T) {
	e := echo.New()
	limit := 2
	RegisterRoutes(e, &Handler{}, signedInAuth{}, func(*echo.Context) int64 { return 1 << 20 }, 0, func() int { return limit })

	post := func() int {
		req := httptest.NewRequest(http.MethodPost, "/media/upload", nil)
		req.AddCookie(&http.Cookie{Name: "chronicle_session", Value: "t"})
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		return rec.Code
	}
	for i := range 3 {
		if limited := post() == http.StatusTooManyRequests; limited != (i == 2) {
			t.Fatalf("request %d limited = %v", i+1, limited)
		}
	}
	limit = 10
	if post() == http.StatusTooManyRequests {
		t.Fatal("a raised limit did not apply")
	}
	limit = 0
	for range 40 {
		if post() == http.StatusTooManyRequests {
			t.Fatal("0 should mean no limit")
		}
	}
}
