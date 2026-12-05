package dmscreen

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

func levelUpRoutes(repo *fakeLevelUps) *echo.Echo {
	e := echo.New()
	e.HTTPErrorHandler = func(c *echo.Context, err error) {
		code := http.StatusInternalServerError
		if ae, ok := err.(*apperror.AppError); ok {
			code = ae.Code
		}
		_ = c.NoContent(code)
	}
	svc := NewService(Sources{
		Party:           fakeParty{heroes: []Hero{{ID: "h1", Name: "Mira", Fields: map[string]any{"level": "3"}}}},
		LevelUps:        repo,
		LevelUpSettings: &fakeLevelUpSettings{},
	})
	RegisterRoutes(e, NewHandler(svc), routeCampaigns{}, routeAuth{})
	return e
}

func TestLevelUpRoutes(t *testing.T) {
	const body = `{"target":4,"heroIds":["h1"],"extras":[{"name":"Charm","description":"d","audience":{"kind":"everyone"}}]}`
	tests := []struct {
		name   string
		user   string
		method string
		path   string
		body   string
		want   int
	}{
		{"owner starts", "own", http.MethodPost, "/campaigns/c1/dm-screen/level-ups", body, http.StatusNoContent},
		{"co-DM starts", "codm", http.MethodPost, "/campaigns/c1/dm-screen/level-ups", body, http.StatusNoContent},
		{"player refused", "p1", http.MethodPost, "/campaigns/c1/dm-screen/level-ups", body, http.StatusForbidden},
		{"scribe refused", "scr", http.MethodPost, "/campaigns/c1/dm-screen/level-ups", body, http.StatusForbidden},
		{"signed out", "", http.MethodPost, "/campaigns/c1/dm-screen/level-ups", body, http.StatusSeeOther},
		{"bad json", "own", http.MethodPost, "/campaigns/c1/dm-screen/level-ups", `{`, http.StatusBadRequest},
		{"no heroes", "own", http.MethodPost, "/campaigns/c1/dm-screen/level-ups", `{"target":4,"heroIds":[]}`, http.StatusBadRequest},
		{"withdraw", "own", http.MethodPost, "/campaigns/c1/dm-screen/level-ups/lu1/withdraw", "", http.StatusNoContent},
		{"withdraw unknown", "own", http.MethodPost, "/campaigns/c1/dm-screen/level-ups/gone/withdraw", "", http.StatusNotFound},
		{"player cannot withdraw", "p1", http.MethodPost, "/campaigns/c1/dm-screen/level-ups/lu1/withdraw", "", http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := levelUpRoutes(&fakeLevelUps{})
			if got := callAs(e, tt.method, tt.path, tt.user, false, tt.body); got != tt.want {
				t.Errorf("status = %d, want %d", got, tt.want)
			}
		})
	}
}

// The panel redraws on dms-refresh, so a start must say so and must not ask
// HTMX to swap anything into the page.
func TestLevelUpStart_AsksThePanelToRefresh(t *testing.T) {
	e := levelUpRoutes(&fakeLevelUps{})
	req := httptest.NewRequest(http.MethodPost, "/campaigns/c1/dm-screen/level-ups", strings.NewReader(`{"target":4,"heroIds":["h1"]}`))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "chronicle_session", Value: "tok-own"})
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d", rec.Code)
	}
	if rec.Header().Get("HX-Trigger") != "dms-refresh" || rec.Header().Get("HX-Reswap") != "none" {
		t.Errorf("headers = %v", rec.Header())
	}
}
