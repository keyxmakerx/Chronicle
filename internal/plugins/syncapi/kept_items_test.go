package syncapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/widgets/relations"
)

type itemRelationSvc struct {
	relations.RelationService
	deleted int
}

var ropeLink = relations.Relation{ID: 5, CampaignID: "camp-1", SourceEntityID: "e1", TargetEntityID: "rope", TargetEntityName: "Rope", RelationType: relations.HasItem}

func (*itemRelationSvc) ListByEntity(context.Context, string, string) ([]relations.Relation, error) {
	return []relations.Relation{ropeLink}, nil
}
func (*itemRelationSvc) GetByID(context.Context, int) (*relations.Relation, error) {
	r := ropeLink
	return &r, nil
}
func (s *itemRelationSvc) Delete(context.Context, int) error { s.deleted++; return nil }

type itemEntitySvc struct{ stubEntitySvcForDmGrantEgress }

func (*itemEntitySvc) FilterViewableEntityIDs(_ context.Context, _ string, ids []string, _ int, _ string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

// A hero's item list, by both of the sync API's relation addresses. Its own
// player reads it whatever the layout says.
func TestKeptItems_Relations(t *testing.T) {
	for _, tt := range []struct {
		name    string
		role    campaigns.Role
		granted bool
		kept    bool
		owner   string
		want    bool
	}{
		{"player, shown", campaigns.RolePlayer, false, false, "", true},
		{"player, kept", campaigns.RolePlayer, false, true, "someone", false},
		{"the hero's own player", campaigns.RolePlayer, false, true, "u1", true},
		{"scribe, kept", campaigns.RoleScribe, false, true, "", false},
		{"co-DM", campaigns.RolePlayer, true, true, "", true},
		{"owner", campaigns.RoleOwner, false, true, "", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			hero := &entities.Entity{ID: "e1", CampaignID: "camp-1", EntityTypeID: 7, Name: "Vale"}
			if tt.owner != "" {
				hero.OwnerUserID = &tt.owner
			}
			svc := &itemEntitySvc{stubEntitySvcForDmGrantEgress{kept: map[string]bool{"e1": tt.kept}, entity: hero, etype: &entities.EntityType{ID: 7, CampaignID: "camp-1"}}}
			rels := &itemRelationSvc{}
			h := NewAPIHandler(nil, svc, &stubCampaignSvcForDmGrant{role: tt.role, granted: tt.granted}, rels)
			ctxFor := func(rec *httptest.ResponseRecorder) *echo.Context {
				c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/", nil), rec)
				c.SetPathValues(pathValuesOf([]string{"id", "entityID", "relationId"}, []string{"camp-1", "e1", "5"}))
				c.Set(apiKeyContextKey, &APIKey{ID: synthKeySessionID, CampaignID: "camp-1", UserID: "u1", IsActive: true})
				return c
			}
			rec := httptest.NewRecorder()
			if err := h.ListEntityRelations(ctxFor(rec)); err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(rec.Body.String(), "Rope"); got != tt.want {
				t.Errorf("listed = %v, want %v: %s", got, tt.want, rec.Body)
			}
			r := ropeLink
			if err := h.requireRelationAccess(ctxFor(httptest.NewRecorder()), &r); (err == nil) != tt.want {
				t.Errorf("by its number: %v, want reachable = %v", err, tt.want)
			}
		})
	}
}

func (*itemEntitySvc) KeptPages(context.Context, string) ([]entities.KeptPage, error) {
	return []entities.KeptPage{{ID: "e1", Parts: []string{"words"}}}, nil
}

// The Director's team is told which parts a page keeps, on the page, in a list
// and as one list; nobody else learns that anything is kept.
func TestKeptNames_DirectorOnly(t *testing.T) {
	for _, tt := range []struct {
		name    string
		role    campaigns.Role
		granted bool
		want    bool
	}{
		{"owner", campaigns.RoleOwner, false, true},
		{"co-DM", campaigns.RolePlayer, true, true},
		{"scribe", campaigns.RoleScribe, false, false},
		{"player", campaigns.RolePlayer, false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			svc := &itemEntitySvc{stubEntitySvcForDmGrantEgress{kept: map[string]bool{"e1": true},
				entity: &entities.Entity{ID: "e1", CampaignID: "camp-1", EntityTypeID: 7, Name: "Vale"}, etype: &entities.EntityType{ID: 7, CampaignID: "camp-1"}}}
			h := NewAPIHandler(nil, svc, &stubCampaignSvcForDmGrant{role: tt.role, granted: tt.granted}, nil)
			for route, call := range map[string]func(*echo.Context) error{"page": h.GetEntity, "list": h.ListEntities, "kept pages": h.ListKeptPages} {
				rec := httptest.NewRecorder()
				c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/", nil), rec)
				c.SetPathValues(pathValuesOf([]string{"id", "entityID"}, []string{"camp-1", "e1"}))
				c.Set(apiKeyContextKey, &APIKey{ID: synthKeySessionID, CampaignID: "camp-1", UserID: "u1", IsActive: true})
				err := call(c)
				if (route == "kept pages" && !tt.want) != (err != nil) {
					t.Errorf("%s: %v", route, err)
				}
				if got := strings.Contains(rec.Body.String(), `"words"`); got != tt.want {
					t.Errorf("%s names parts = %v, want %v: %s", route, got, tt.want, rec.Body)
				}
			}
		})
	}
}
