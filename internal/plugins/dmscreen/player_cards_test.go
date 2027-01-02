package dmscreen

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
)

type fakePlayerFight struct {
	f     *FightView
	err   error
	asked []Viewer
}

func (s *fakePlayerFight) PlayerFight(_ context.Context, _ string, v Viewer) (*FightView, error) {
	s.asked = append(s.asked, v)
	return s.f, s.err
}

type fakePlayerTrackers struct {
	list []TrackerLine
	err  error
}

func (s *fakePlayerTrackers) PlayerTrackers(context.Context, string, Viewer) ([]TrackerLine, error) {
	return s.list, s.err
}

func cardSectionIDs(v *PlayerView) string {
	var ids []string
	for _, s := range v.PlayerSections() {
		ids = append(ids, s.ID)
	}
	return strings.Join(ids, " ")
}

func TestPlayerCards_Sections(t *testing.T) {
	down := errors.New("down")
	tests := []struct {
		name string
		src  Sources
		want string // the sections before Tonight
		sums []string
	}{
		{"no sources, no cards", Sources{PlayerParty: &fakePlayerParty{}}, "hero party", nil},
		{"both cards when empty", Sources{PlayerParty: &fakePlayerParty{}, PlayerFight: &fakePlayerFight{}, PlayerTrackers: &fakePlayerTrackers{}},
			"hero fight party trackers", []string{"No fight right now", "None shown to you yet"}},
		{"a failed read keeps its card and says so", Sources{PlayerFight: &fakePlayerFight{err: down}, PlayerTrackers: &fakePlayerTrackers{err: down}},
			"fight trackers", []string{"Can't be read right now"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v, err := NewService(tt.src).BuildPlayer(context.Background(), "c1", Viewer{UserID: "u1", Role: 1})
			if err != nil {
				t.Fatal(err)
			}
			got, _, _ := strings.Cut(cardSectionIDs(v), " tonight")
			if got != tt.want {
				t.Errorf("sections = %q, want %q", got, tt.want)
			}
			var sums []string
			for _, s := range v.PlayerSections() {
				sums = append(sums, s.Summary)
			}
			for _, want := range tt.sums {
				if !strings.Contains(strings.Join(sums, "|"), want) {
					t.Errorf("summaries %v lack %q", sums, want)
				}
			}
		})
	}
}

func TestPlayerCardRoutes(t *testing.T) {
	pool := 4
	fight := &fakePlayerFight{f: &FightView{Round: 3, Sides: true, Side: "heroes", PoolLabel: "Hero tokens", Pool: &pool, Lines: []FightLine{
		{Name: "Ash", Hero: true, EntityID: "hero1", Done: true},
		{Name: "Foe 1", Now: true},
	}}}
	e := echo.New()
	e.HTTPErrorHandler = playerRoutes(&fakePlayerNotes{}).HTTPErrorHandler
	RegisterRoutes(e, NewHandler(NewService(Sources{PlayerFight: fight, PlayerTrackers: &fakePlayerTrackers{}})), routeCampaigns{}, routeAuth{})

	for _, card := range []string{"fight", "trackers"} {
		path := "/campaigns/c1/player-screen/card/" + card
		tests := []struct {
			user string
			asPC bool
			want int
		}{
			{"p1", false, http.StatusOK},
			{"scr", false, http.StatusOK},
			{"own", true, http.StatusOK},
			{"own", false, http.StatusForbidden},
			{"codm", false, http.StatusForbidden},
			{"stranger", false, http.StatusForbidden},
			{"", false, http.StatusSeeOther},
		}
		for _, tt := range tests {
			if got := callAs(e, http.MethodGet, path, tt.user, tt.asPC, ""); got != tt.want {
				t.Errorf("%s as %q (viewing as player %v) = %d, want %d", path, tt.user, tt.asPC, got, tt.want)
			}
		}
	}
	if got := callAs(e, http.MethodGet, "/campaigns/c1/player-screen/card/notes", "p1", false, ""); got != http.StatusNotFound {
		t.Errorf("another card = %d", got)
	}
	// Even the owner viewing as a player is read as a player.
	for _, v := range fight.asked {
		if v.Role >= 3 {
			t.Errorf("the fight was read as role %d", v.Role)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/campaigns/c1/player-screen/card/fight", nil)
	req.AddCookie(&http.Cookie{Name: "chronicle_session", Value: "tok-p1"})
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	for _, want := range []string{
		`data-pls-fight data-on="true" data-round="3" data-pool-label="Hero tokens" data-pool="4"`,
		"Round 3 · the heroes pick",
		`data-pf-line="0" data-name="Ash" data-entity="hero1" data-foe="false" data-now="false" data-done="true"`,
		`data-pf-line="1" data-name="Foe 1" data-entity="" data-foe="true" data-now="true" data-done="false" aria-current="true"`,
		`<span class="sr-only">done</span>`,
	} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("the card lacks %q: %s", want, rec.Body.String())
		}
	}
	if strings.Contains(rec.Body.String(), "data-dms-note") {
		t.Error("the card redraw carries more than its own body")
	}
}
