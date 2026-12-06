package syncapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/widgets/relations"
)

// dmOnlyRelationSvc lists one ordinary and one DM-only relation on a page
// everyone may view.
type dmOnlyRelationSvc struct{ relations.RelationService }

func (dmOnlyRelationSvc) ListByEntity(_ context.Context, _, entityID string) ([]relations.Relation, error) {
	return []relations.Relation{
		{ID: 1, SourceEntityID: entityID, TargetEntityID: "npc-page", RelationType: "knows"},
		{ID: 3, SourceEntityID: entityID, TargetEntityID: "npc-page", RelationType: "secretly serves", DmOnly: true},
	}, nil
}

// TestListEntityRelations_DmOnlyStaysWithTheDMTeam pins that the sync API's
// relation list leaves a DM-only relation out below the DM team, as the web
// list and the single-relation route already do.
func TestListEntityRelations_DmOnlyStaysWithTheDMTeam(t *testing.T) {
	cases := []struct {
		name     string
		role     campaigns.Role
		granted  bool
		wantSeen bool
	}{
		{"player", campaigns.RolePlayer, false, false},
		{"scribe", campaigns.RoleScribe, false, false},
		{"co-DM", campaigns.RoleScribe, true, true},
		{"owner", campaigns.RoleOwner, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := NewAPIHandler(nil, advEntitySvc{}, &stubCampaignSvcForDmGrant{role: tc.role, granted: tc.granted}, dmOnlyRelationSvc{})
			e := echo.New()
			rec := httptest.NewRecorder()
			c := e.NewContext(httptest.NewRequest(http.MethodGet, "/api/v1/x", nil), rec)
			c.SetPathValues(pathValuesOf([]string{"id", "entityID"}, []string{"camp-1", "npc-page"}))
			c.Set(apiKeyContextKey, &APIKey{ID: synthKeySessionID, CampaignID: "camp-1", UserID: "u1", IsActive: true})
			if err := h.ListEntityRelations(c); err != nil {
				t.Fatal(err)
			}
			body := rec.Body.String()
			if !strings.Contains(body, "knows") {
				t.Errorf("ordinary relation missing: %s", body)
			}
			if got := strings.Contains(body, "secretly serves"); got != tc.wantSeen {
				t.Errorf("DM-only relation listed = %v, want %v: %s", got, tc.wantSeen, body)
			}
		})
	}
}

// TestGetEntityPermissions_DMTeamOnly pins that the sync API's sharing list,
// like the web route, is for the owner and Co-DMs: it names who else may see
// a page and the tags that widen it, Director-only tags included.
func TestGetEntityPermissions_DMTeamOnly(t *testing.T) {
	cases := []struct {
		name    string
		role    campaigns.Role
		granted bool
		wantOK  bool
	}{
		{"player", campaigns.RolePlayer, false, false},
		{"scribe", campaigns.RoleScribe, false, false},
		{"co-DM", campaigns.RoleScribe, true, true},
		{"owner", campaigns.RoleOwner, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := advAPICall(t, tc.role, tc.granted, (*APIHandler).GetEntityPermissions, map[string]string{"entityID": "npc-page"})
			if (err == nil) != tc.wantOK {
				t.Errorf("err = %v, want ok=%v", err, tc.wantOK)
			}
		})
	}
}
