package dmscreen

import (
	"context"
	"github.com/keyxmakerx/chronicle/internal/templates/layouts"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/widgets/notes"
)

// fakeGrants knows tokens of the form "<user>@<campaign>".
type fakeGrants struct{ notes.AppGrantService }

func (fakeGrants) Authenticate(_ context.Context, token string) (*notes.AppGrant, error) {
	user, camp, ok := strings.Cut(token, "@")
	if !ok {
		return nil, apperror.NewUnauthorized("no such grant")
	}
	return &notes.AppGrant{UserID: user, CampaignID: camp}, nil
}

// appRoutes mounts the framed dock the way app/routes.go does: the grant
// check, then live campaign membership, then RegisterAppRoutes.
func appRoutes(gateOpen bool) *echo.Echo {
	e := echo.New()
	e.HTTPErrorHandler = func(c *echo.Context, err error) {
		code := http.StatusInternalServerError
		if ae, ok := err.(*apperror.AppError); ok {
			code = ae.Code
		}
		_ = c.NoContent(code)
	}
	g := e.Group("/api/notes-app/campaigns/:id",
		notes.RequireAppGrant(fakeGrants{}, func(context.Context, string) (bool, error) { return gateOpen, nil }),
		campaigns.RequireCampaignAccess(routeCampaigns{}),
	)
	RegisterAppRoutes(g, NewHandler(NewService(Sources{})))
	return e
}

func appCall(e *echo.Echo, method, path, token, body string) int {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Accept", "application/json")
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec.Code
}

const appBase = "/api/notes-app/campaigns/c1"

// dmPaths are every DM Screen route the grant group carries.
var dmPaths = []struct{ method, path string }{
	{http.MethodGet, "/dm-screen"},
	{http.MethodPost, "/dm-screen/time"},
	{http.MethodGet, "/dm-screen/notes"},
	{http.MethodPut, "/dm-screen/notes"},
	{http.MethodPost, "/dm-screen/reveal/e1"},
	{http.MethodPost, "/dm-screen/hide/e1"},
	{http.MethodGet, "/dm-screen/adventures/pages"},
	{http.MethodPost, "/dm-screen/adventures/pins"},
	{http.MethodPost, "/dm-screen/adventures/notes"},
	{http.MethodDelete, "/dm-screen/adventures/items/i1"},
	{http.MethodPost, "/dm-screen/level-ups"},
	{http.MethodPost, "/dm-screen/level-ups/l1/withdraw"},
	{http.MethodPost, "/dm-screen/level-ups/l1/allow"},
	{http.MethodPost, "/dm-screen/level-ups/l1/change"},
}

var playerPaths = []struct{ method, path string }{
	{http.MethodGet, "/player-screen"},
	{http.MethodGet, "/player-screen/notes"},
	{http.MethodPut, "/player-screen/notes"},
}

// Whatever the route, a grant that is missing, for another campaign, held by a
// non-member, or on a campaign with outside apps off never reaches a handler.
func TestAppRoutes_RefuseWithoutAValidGrantHolder(t *testing.T) {
	all := append(append([]struct{ method, path string }{}, dmPaths...), playerPaths...)
	all = append(all, struct{ method, path string }{http.MethodGet, "/screen/embed"})
	tests := []struct {
		name     string
		token    string
		gateOpen bool
		want     int
	}{
		{"no grant", "", true, http.StatusUnauthorized},
		{"garbage grant", "nonsense", true, http.StatusUnauthorized},
		{"the owner's grant for another campaign", "own@c2", true, http.StatusForbidden},
		{"a non-member's grant", "stranger@c1", true, http.StatusForbidden},
		{"outside apps switched off", "own@c1", false, http.StatusForbidden},
	}
	for _, tt := range tests {
		e := appRoutes(tt.gateOpen)
		for _, r := range all {
			t.Run(tt.name+" "+r.method+" "+r.path, func(t *testing.T) {
				if got := appCall(e, r.method, appBase+r.path, tt.token, `{}`); got != tt.want {
					t.Errorf("= %d, want %d", got, tt.want)
				}
			})
		}
	}
}

// A player's or scribe's grant cannot reach the DM Screen, and the DM team's
// grant cannot reach the players' screen (outside "view as player", which a
// grant has no cookie for).
func TestAppRoutes_RoleGates(t *testing.T) {
	e := appRoutes(true)
	for _, user := range []string{"p1", "scr"} {
		for _, r := range dmPaths {
			t.Run(user+" refused "+r.method+" "+r.path, func(t *testing.T) {
				if got := appCall(e, r.method, appBase+r.path, user+"@c1", `{}`); got != http.StatusForbidden {
					t.Errorf("= %d, want 403", got)
				}
			})
		}
	}
	for _, user := range []string{"own", "codm"} {
		for _, r := range playerPaths {
			t.Run(user+" refused "+r.method+" "+r.path, func(t *testing.T) {
				if got := appCall(e, r.method, appBase+r.path, user+"@c1", `{}`); got != http.StatusForbidden {
					t.Errorf("= %d, want 403", got)
				}
			})
		}
	}
}

// The holders each screen is for get it, and a screen that fits no role is not offered.
func TestAppRoutes_AllowedHolders(t *testing.T) {
	e := appRoutes(true)
	tests := []struct {
		name, user, path string
		want             int
	}{
		{"owner gets the DM Screen", "own", "/dm-screen", http.StatusOK},
		{"co-DM gets the DM Screen", "codm", "/dm-screen", http.StatusOK},
		{"player gets the players' screen", "p1", "/player-screen", http.StatusOK},
		{"scribe gets the players' screen", "scr", "/player-screen", http.StatusOK},
		{"owner is told the DM Screen", "own", "/screen/embed", http.StatusOK},
		{"player is told the players' screen", "p1", "/screen/embed", http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := appCall(e, http.MethodGet, appBase+tt.path, tt.user+"@c1", ""); got != tt.want {
				t.Errorf("= %d, want %d", got, tt.want)
			}
		})
	}
}

// The fragment names the screen from the holder's live role, so a player's
// frame is never handed the DM Screen's address and a DM's never the players'.
func TestAppRoutes_EmbedFragmentNamesTheRightScreen(t *testing.T) {
	e := appRoutes(true)
	tests := []struct {
		user, wantURL, wantScreen string
	}{
		{"own", "/campaigns/c1/dm-screen", `data-screen="dm"`},
		{"codm", "/campaigns/c1/dm-screen", `data-screen="dm"`},
		{"p1", "/campaigns/c1/player-screen", `data-screen="player"`},
		{"scr", "/campaigns/c1/player-screen", `data-screen="player"`},
	}
	for _, tt := range tests {
		t.Run(tt.user, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, appBase+"/screen/embed", nil)
			req.Header.Set("Authorization", "Bearer "+tt.user+"@c1")
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			body := rec.Body.String()
			if rec.Code != http.StatusOK || !strings.Contains(body, tt.wantScreen) || !strings.Contains(body, `data-url="`+tt.wantURL+`"`) {
				t.Fatalf("code %d, body %s", rec.Code, body)
			}
			if !strings.Contains(body, "data-dms-embed") {
				t.Errorf("the frame's dock must know it fills a frame: %s", body)
			}
		})
	}
}

// The framed screens offer every card the site's screens offer: the frame
// shows the same features, and only a card's own leaf stays on the site.
func TestFramedViewsKeepEveryCard(t *testing.T) {
	site := &View{CampaignID: "c1", Fight: noopComponent{}, Homebrew: noopComponent{}, Decks: noopComponent{}, DecksSummary: "x", WorldTurn: noopComponent{}, Mysteries: noopComponent{},
		Downtime: &DowntimeView{Pending: 3}, Requests: &RequestsView{More: 2}}
	framed := *site
	framed.ForFrame()
	if framed.Waiting() != site.Waiting() {
		t.Errorf("waiting count differs in a frame: %d, site %d", framed.Waiting(), site.Waiting())
	}
	if got, want := sectionIDs(framed.Sections()), sectionIDs(site.Sections()); got != want {
		t.Errorf("DM Screen cards in a frame = %s, site %s", got, want)
	}
	for _, id := range []string{"fight", "homebrew", "decks", worldTurnID, "mysteries", trayID} {
		if !strings.Contains(sectionIDs(framed.Sections()), id) {
			t.Errorf("DM Screen in a frame is missing %q", id)
		}
	}

	ctx := layouts.SetEnabledAddons(context.Background(), map[string]bool{"decks": true})
	pSite := &PlayerView{HasParty: true, PowerRoll: "2d10"}
	pFramed := *pSite
	pFramed.ForFrame()
	if pFramed.PowerRoll != pSite.PowerRoll {
		t.Error("the Power roll button must stay in a frame")
	}
	if got, want := sectionIDs(pFramed.SectionsIn(ctx)), sectionIDs(pSite.SectionsIn(ctx)); got != want {
		t.Errorf("players' screen cards in a frame = %s, site %s", got, want)
	}
	for _, id := range []string{"tonight", "rolls", "hand", "dice", trayID} {
		if !strings.Contains(sectionIDs(pFramed.SectionsIn(ctx)), id) {
			t.Errorf("players' screen in a frame is missing %q", id)
		}
	}
}

type noopComponent struct{}

func (noopComponent) Render(context.Context, io.Writer) error { return nil }
