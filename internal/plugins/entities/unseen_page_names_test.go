package entities

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// blankPlanner lets OwnEntries past its planner-wired check; the page under
// test never calls it.
type blankPlanner struct{ HeroPlanner }

// A page the viewer cannot see is never named by the create form's
// ?parent_id= or the own-entries page's ?for=.
func TestPrefillLookupsDoNotNameUnseenPages(t *testing.T) {
	tests := []struct {
		name   string
		target string
		hidden bool
		serve  func(*Handler, *echo.Context) error
		want   bool // the name may appear
	}{
		{"parent visible", "/campaigns/camp-1/entities/new?parent_id=e1", false, func(h *Handler, c *echo.Context) error { return h.NewForm(c) }, true},
		{"parent hidden", "/campaigns/camp-1/entities/new?parent_id=e1", true, func(h *Handler, c *echo.Context) error { return h.NewForm(c) }, false},
		{"for visible", "/campaigns/camp-1/characters/entries?for=e1", false, func(h *Handler, c *echo.Context) error { return h.OwnEntries(c) }, true},
		{"for hidden", "/campaigns/camp-1/characters/entries?for=e1", true, func(h *Handler, c *echo.Context) error { return h.OwnEntries(c) }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &rosterSvc{ent: Entity{ID: "e1", CampaignID: "camp-1", Name: "Secret Villain"}, hidden: tt.hidden}
			h := NewHandler(svc)
			h.SetHeroPlanner(blankPlanner{})
			req := httptest.NewRequest(http.MethodGet, tt.target, nil)
			rec := httptest.NewRecorder()
			c := echo.New().NewContext(req, rec)
			c.SetPathValues(echo.PathValues{{Name: "id", Value: "camp-1"}})
			c.Set("campaign_context", &campaigns.CampaignContext{
				Campaign:   &campaigns.Campaign{ID: "camp-1", Name: "Test"},
				MemberRole: campaigns.RoleOwner,
				IsMember:   true,
			})
			c.Set("auth_user_id", "gm")
			if err := tt.serve(h, c); err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(rec.Body.String(), "Secret Villain"); got != tt.want {
				t.Errorf("name in page = %v, want %v", got, tt.want)
			}
		})
	}
}
