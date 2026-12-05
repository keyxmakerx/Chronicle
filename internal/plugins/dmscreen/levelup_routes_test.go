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
	const body = `{"heroes":[{"id":"h1","target":4}],"extras":[{"name":"Charm","description":"d","audience":{"kind":"everyone"}}]}`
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
		{"no heroes", "own", http.MethodPost, "/campaigns/c1/dm-screen/level-ups", `{"heroes":[]}`, http.StatusBadRequest},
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

// A withdraw reaches only the row it names, inside the campaign in the URL.
func TestLevelUpWithdraw_PerRowAndCampaignScoped(t *testing.T) {
	repo := &fakeLevelUps{rows: map[string][]LevelUpItem{
		"c1": {{ID: "r1", EntityID: "h1"}, {ID: "r2", EntityID: "h2"}},
		"c2": {{ID: "r3", EntityID: "h9"}},
	}}
	e := levelUpRoutes(repo)
	if got := callAs(e, http.MethodPost, "/campaigns/c1/dm-screen/level-ups/r3/withdraw", "own", false, ""); got != http.StatusNotFound {
		t.Errorf("another campaign's level-up = %d, want 404", got)
	}
	if len(repo.rows["c2"]) != 1 {
		t.Fatal("another campaign's row was touched")
	}
	if got := callAs(e, http.MethodPost, "/campaigns/c1/dm-screen/level-ups/r1/withdraw", "own", false, ""); got != http.StatusNoContent {
		t.Fatalf("withdraw = %d", got)
	}
	if len(repo.rows["c1"]) != 1 || repo.rows["c1"][0].ID != "r2" {
		t.Errorf("only r1 should be gone: %+v", repo.rows["c1"])
	}
}

// The panel redraws on dms-refresh, so a start must say so and must not ask
// HTMX to swap anything into the page.
func TestLevelUpStart_AsksThePanelToRefresh(t *testing.T) {
	e := levelUpRoutes(&fakeLevelUps{})
	req := httptest.NewRequest(http.MethodPost, "/campaigns/c1/dm-screen/level-ups", strings.NewReader(`{"heroes":[{"id":"h1","target":4}]}`))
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

// Twelve extras at the longest allowed size, in four-byte characters, must
// fit the body cap, or a legitimate start would be refused as invalid JSON.
func TestLevelUpStart_LargestAllowedBodyFits(t *testing.T) {
	var extras []string
	desc := strings.Repeat("\U0001F600", maxExtraDescLen)
	for i := 0; i < maxExtras; i++ {
		extras = append(extras, `{"name":"Charm","description":"`+desc+`","audience":{"kind":"everyone"}}`)
	}
	body := `{"heroes":[{"id":"h1","target":4}],"extras":[` + strings.Join(extras, ",") + `]}`
	if len(body) < maxExtras*maxExtraDescLen*4 || len(body) >= maxLevelUpBody {
		t.Fatalf("body is %d bytes, want the text plus overhead and under the cap %d", len(body), maxLevelUpBody)
	}
	e := levelUpRoutes(&fakeLevelUps{})
	if got := callAs(e, http.MethodPost, "/campaigns/c1/dm-screen/level-ups", "own", false, body); got != http.StatusNoContent {
		t.Errorf("status = %d, want 204", got)
	}
}
