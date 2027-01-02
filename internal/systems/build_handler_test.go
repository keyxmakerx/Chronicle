package systems

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// actorSpy records who each call says is asking.
type actorSpy struct {
	SystemEntryService
	actors []EntryActor
	roles  []int
}

func (s *actorSpy) List(_ context.Context, _, _ string, a EntryActor) ([]SystemEntry, error) {
	s.actors = append(s.actors, a)
	return nil, nil
}
func (s *actorSpy) Grants(_ context.Context, _ string, a EntryActor) ([]EntryGrant, error) {
	s.actors = append(s.actors, a)
	return nil, nil
}
func (s *actorSpy) Create(_ context.Context, _ string, a EntryActor, _ CreateSystemEntryInput) (*SystemEntry, error) {
	s.actors = append(s.actors, a)
	return &SystemEntry{ID: 1}, nil
}
func (s *actorSpy) UpdateTelling(_ context.Context, _ string, a EntryActor, role int, _ int64, _ UpdateSystemEntryInput) (*SystemEntry, *TellQuestion, error) {
	s.actors, s.roles = append(s.actors, a), append(s.roles, role)
	return &SystemEntry{ID: 1}, nil, nil
}

// In an outside app's frame the owner writes entries as a player would: by a
// permission given on the site, never as a Director.
func TestSystemEntryBuildRoutes_NeverADirector(t *testing.T) {
	spy := &actorSpy{}
	e := echo.New()
	asOwner := func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			c.Set("campaign_context", &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "c1"}, MemberRole: campaigns.RoleOwner})
			return next(c)
		}
	}
	h := NewSystemEntryHandler(spy)
	pass := func(next echo.HandlerFunc) echo.HandlerFunc { return next }
	RegisterSystemEntryBuildRoutes(e.Group("/app", asOwner), h, pass)
	calls := []struct{ method, path, body string }{
		{http.MethodGet, "/app/system-entries", ""},
		{http.MethodGet, "/app/system-entries/grants", ""},
		{http.MethodPost, "/app/system-entries", `{"name":"x"}`},
		{http.MethodPut, "/app/system-entries/1", `{"name":"x"}`},
	}
	for _, r := range calls {
		req := httptest.NewRequest(r.method, r.path, strings.NewReader(r.body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code >= 300 {
			t.Errorf("%s %s = %d %s", r.method, r.path, rec.Code, rec.Body)
		}
	}
	if len(spy.actors) != len(calls) {
		t.Fatalf("%d of %d calls arrived", len(spy.actors), len(calls))
	}
	for i, a := range spy.actors {
		if a.IsDirector {
			t.Errorf("%s %s acted as a Director", calls[i].method, calls[i].path)
		}
	}
	if spy.roles[0] > int(campaigns.RolePlayer) {
		t.Errorf("an update read back at role %d", spy.roles[0])
	}
	// The site's own handler is unchanged by its frame copy.
	c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/", nil), httptest.NewRecorder())
	if !h.actor(c, &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "c1"}, MemberRole: campaigns.RoleOwner}).IsDirector {
		t.Error("the owner is no longer a Director on the site")
	}
}

func TestMakerWidget(t *testing.T) {
	m := &SystemManifest{Widgets: []WidgetDef{{Slug: "sheet"}, {Slug: "maker", Makes: WidgetMakesCreature}}}
	if got := m.makerWidget(WidgetMakesCreature); got != "maker" {
		t.Errorf("got %q", got)
	}
	if got := (&SystemManifest{Widgets: m.Widgets[:1]}).makerWidget(WidgetMakesCreature); got != "" {
		t.Errorf("a package without one gave %q", got)
	}
	if got := (*SystemManifest)(nil).makerWidget(WidgetMakesCreature); got != "" {
		t.Errorf("no package gave %q", got)
	}
}
