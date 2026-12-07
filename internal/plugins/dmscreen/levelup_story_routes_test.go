package dmscreen

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

func storyRoutes(r *storyRig) *echo.Echo {
	e := echo.New()
	e.HTTPErrorHandler = func(c *echo.Context, err error) {
		code := http.StatusInternalServerError
		if ae, ok := err.(*apperror.AppError); ok {
			code = ae.Code
		}
		_ = c.NoContent(code)
	}
	RegisterRoutes(e, NewHandler(r.svc), routeCampaigns{}, routeAuth{})
	return e
}

func callBody(e *echo.Echo, method, path, user, body string) (int, string) {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Accept", "application/json")
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if user != "" {
		req.AddCookie(&http.Cookie{Name: "chronicle_session", Value: "tok-" + user})
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func TestLevelUpStoryRoutes(t *testing.T) {
	const picks = `{"asks":{"a1":["Lore"],"a2":["Eye of the Gale"],"a3":["Ear","Hand"]},"extras":[]}`
	tests := []struct {
		name         string
		user         string
		method, path string
		body         string
		want         int
		contains     string
		absent       string
	}{
		{"owner reads the story", "p1", http.MethodGet, "/campaigns/c1/level-ups/lu1", "", http.StatusOK, "Level 4", "Sam's boon"},
		{"story carries its own post urls", "p1", http.MethodGet, "/campaigns/c1/level-ups/lu1", "", http.StatusOK, `data-picks-url="/campaigns/c1/level-ups/lu1/picks"`, ""},
		{"another player gets 404", "p2", http.MethodGet, "/campaigns/c1/level-ups/lu1", "", http.StatusNotFound, "", ""},
		{"the owner of the campaign gets 404", "own", http.MethodGet, "/campaigns/c1/level-ups/lu1", "", http.StatusNotFound, "", ""},
		{"a non-member is refused", "stranger", http.MethodGet, "/campaigns/c1/level-ups/lu1", "", http.StatusForbidden, "", ""},
		{"signed out is sent to sign in", "", http.MethodGet, "/campaigns/c1/level-ups/lu1", "", http.StatusSeeOther, "", ""},
		{"unknown level-up", "p1", http.MethodGet, "/campaigns/c1/level-ups/nope", "", http.StatusNotFound, "", ""},
		{"open", "p1", http.MethodPost, "/campaigns/c1/level-ups/lu1/open", "", http.StatusOK, `"held":false`, ""},
		{"open by another player", "p2", http.MethodPost, "/campaigns/c1/level-ups/lu1/open", "", http.StatusNotFound, "", ""},
		{"picks", "p1", http.MethodPost, "/campaigns/c1/level-ups/lu1/picks", picks, http.StatusOK, `"status":"waiting"`, ""},
		{"picks by another player", "p2", http.MethodPost, "/campaigns/c1/level-ups/lu1/picks", picks, http.StatusNotFound, "", ""},
		{"bad picks", "p1", http.MethodPost, "/campaigns/c1/level-ups/lu1/picks", `{"asks":{}}`, http.StatusBadRequest, "", ""},
		{"bad json", "p1", http.MethodPost, "/campaigns/c1/level-ups/lu1/picks", `{`, http.StatusBadRequest, "", ""},
		{"later", "p1", http.MethodPost, "/campaigns/c1/level-ups/lu1/later", "", http.StatusNoContent, "", ""},
		{"later by another player", "p2", http.MethodPost, "/campaigns/c1/level-ups/lu1/later", "", http.StatusNotFound, "", ""},
		{"card for the owner", "p1", http.MethodGet, "/campaigns/c1/level-ups/card?hero=h1", "", http.StatusOK, "Level 4 is ready", ""},
		{"card for someone else is empty", "p2", http.MethodGet, "/campaigns/c1/level-ups/card?hero=h1", "", http.StatusOK, "", "Level 4"},
		{"card for a Director who is not the owner is empty", "own", http.MethodGet, "/campaigns/c1/level-ups/card?hero=h1", "", http.StatusOK, "", "Level 4"},
		{"card with no hero is empty", "p1", http.MethodGet, "/campaigns/c1/level-ups/card", "", http.StatusOK, "", "Level 4"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newStoryRig(true, classRow())
			code, body := callBody(storyRoutes(r), tt.method, tt.path, tt.user, tt.body)
			if code != tt.want {
				t.Fatalf("status = %d, want %d (%s)", code, tt.want, body)
			}
			if tt.contains != "" && !strings.Contains(body, tt.contains) {
				t.Errorf("body missing %q", tt.contains)
			}
			if tt.absent != "" && strings.Contains(body, tt.absent) {
				t.Errorf("body contains %q", tt.absent)
			}
		})
	}
}

// A done or withdrawn level-up is gone for the player as well: 404 for its
// story and an empty card.
func TestLevelUpStoryRoutesAfterItEnds(t *testing.T) {
	for _, status := range []string{LevelUpDone, LevelUpWithdrawn} {
		t.Run(status, func(t *testing.T) {
			r := newStoryRig(true, classRow())
			r.repo.rec.Status = status
			e := storyRoutes(r)
			if code, _ := callBody(e, http.MethodGet, "/campaigns/c1/level-ups/lu1", "p1", ""); code != http.StatusNotFound {
				t.Errorf("story status = %d", code)
			}
			if code, body := callBody(e, http.MethodGet, "/campaigns/c1/level-ups/card?hero=h1", "p1", ""); code != http.StatusOK || body != "" {
				t.Errorf("card = %d %q", code, body)
			}
		})
	}
}
