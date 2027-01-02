package dmscreen

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

type fakeTeller struct {
	told []string
	err  error
}

func (f *fakeTeller) TellPlayers(_ context.Context, _, id string, _ Viewer) error {
	f.told = append(f.told, id)
	return f.err
}
func (f *fakeTeller) PlayersHere(context.Context, string, Viewer) (int, error) { return 2, nil }

// Telling the players happens only when it was ticked, and failing to tell
// them never undoes or hides the reveal.
func TestRevealTellsOnlyWhenAsked(t *testing.T) {
	for _, tt := range []struct {
		name, form string
		err        error
		told       int
		want       string
	}{
		{"not ticked", "", nil, 0, "Shown to players"},
		{"ticked", "tell=1", nil, 1, "Players told"},
		{"ticked, but it failed", "tell=1", errors.New("hidden from some"), 1, "the players weren’t told"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			teller := &fakeTeller{err: tt.err}
			h := NewHandler(NewService(Sources{Hidden: &fakeHidden{}}))
			h.SetPageTeller(teller)
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tt.form))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			rec := httptest.NewRecorder()
			c := echo.New().NewContext(req, rec)
			c.SetPathValues(echo.PathValues{{Name: "eid", Value: "e1"}})
			c.Set("campaign_context", &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "c1"}, MemberRole: campaigns.RoleOwner})
			if err := h.Reveal(c); err != nil {
				t.Fatal(err)
			}
			if len(teller.told) != tt.told || !strings.Contains(rec.Body.String(), tt.want) {
				t.Errorf("told %v, row %s", teller.told, rec.Body.String())
			}
		})
	}
}
