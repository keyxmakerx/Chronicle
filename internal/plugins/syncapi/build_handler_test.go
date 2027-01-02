package syncapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/widgets/notes"
)

// buildGrants knows tokens of the form "<user>@<campaign>" and, marked for
// building, "<user>@<campaign>+".
type buildGrants struct{ notes.AppGrantService }

func (buildGrants) Authenticate(_ context.Context, token string) (*notes.AppGrant, error) {
	token, build := strings.CutSuffix(token, "+")
	user, camp, ok := strings.Cut(token, "@")
	if !ok {
		return nil, apperror.NewUnauthorized("no such grant")
	}
	return &notes.AppGrant{UserID: user, CampaignID: camp, MayBuild: build}, nil
}

type buildCampaigns struct{ campaigns.CampaignService }

func (buildCampaigns) GetByID(_ context.Context, id string) (*campaigns.Campaign, error) {
	if id != "c1" {
		return nil, apperror.NewNotFound("campaign not found")
	}
	return &campaigns.Campaign{ID: "c1", Settings: `{"dm_grant_ids":["codm"]}`}, nil
}

func (buildCampaigns) GetMember(_ context.Context, _, userID string) (*campaigns.CampaignMember, error) {
	roles := map[string]campaigns.Role{"own": campaigns.RoleOwner, "codm": campaigns.RolePlayer, "p1": campaigns.RolePlayer, "scr": campaigns.RoleScribe}
	if r, ok := roles[userID]; ok {
		return &campaigns.CampaignMember{UserID: userID, Role: r}, nil
	}
	return nil, apperror.NewNotFound("not a member")
}

// Categories: 1 creatures, 2 NPCs (may carry a stat block), 3 places.
type buildPagesStub struct{}

func (buildPagesStub) BuildTypes(context.Context, string) (BuildTypes, error) {
	return BuildTypes{Creatures: []int{1}, StatBlocks: []int{1, 2}}, nil
}
func (buildPagesStub) StatBlockFields(context.Context, string) map[string]bool {
	return map[string]bool{"level": true, "abilities_json": true}
}

type buildEntities struct {
	entities.EntityService
	pages   map[string]*entities.Entity
	hidden  map[string]bool
	created []entities.CreateEntityInput
	updated []entities.UpdateEntityInput
	merged  []map[string]any
	listed  []int
}

var buildStamp = time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)

func newBuildEntities() *buildEntities {
	page := func(id, camp string, typ int) *entities.Entity {
		return &entities.Entity{ID: id, CampaignID: camp, EntityTypeID: typ, Name: id, UpdatedAt: buildStamp,
			FieldsData: map[string]any{"level": "3", "gm_notes": "weak to fire"}}
	}
	return &buildEntities{
		pages: map[string]*entities.Entity{
			"goblin": page("goblin", "c1", 1), "npc": page("npc", "c1", 2), "place": page("place", "c1", 3),
			"elsewhere": page("elsewhere", "c2", 1), "hidden": page("hidden", "c1", 1),
		},
		hidden: map[string]bool{"hidden": true},
	}
}

func (s *buildEntities) GetByID(_ context.Context, id string) (*entities.Entity, error) {
	if e := s.pages[id]; e != nil {
		cp := *e
		return &cp, nil
	}
	return nil, apperror.NewNotFound("entity not found")
}
func (s *buildEntities) CheckEntityAccess(_ context.Context, id string, _ int, _ string) (*entities.EffectivePermission, error) {
	return &entities.EffectivePermission{CanView: !s.hidden[id], CanEdit: !s.hidden[id]}, nil
}
func (s *buildEntities) KeptFromPlayers(context.Context, string, ...*entities.Entity) map[string]bool {
	return nil
}
func (s *buildEntities) GetEntityTypes(context.Context, string) ([]entities.EntityType, error) {
	return []entities.EntityType{{ID: 1, CampaignID: "c1", Name: "Creature", Enabled: true}, {ID: 2, CampaignID: "c1", Name: "NPC", Enabled: true}, {ID: 3, CampaignID: "c1", Name: "Place", Enabled: true}}, nil
}
func (s *buildEntities) GetEntityTypeByID(_ context.Context, id int) (*entities.EntityType, error) {
	return &entities.EntityType{ID: id, CampaignID: "c1", Fields: []entities.FieldDefinition{{Key: "level", Type: "text"}, {Key: "gm_notes", Type: "text"}}}, nil
}
func (s *buildEntities) List(_ context.Context, _ string, typeID, _ int, _ string, _ entities.ListOptions) ([]entities.Entity, int, error) {
	s.listed = append(s.listed, typeID)
	return nil, 0, nil
}
func (s *buildEntities) Create(_ context.Context, camp, _ string, in entities.CreateEntityInput) (*entities.Entity, error) {
	s.created = append(s.created, in)
	return &entities.Entity{ID: "new", CampaignID: camp, EntityTypeID: in.EntityTypeID, Name: in.Name, FieldsData: in.FieldsData}, nil
}
func (s *buildEntities) Update(ctx context.Context, id string, in entities.UpdateEntityInput) (*entities.Entity, error) {
	if in.ExpectedUpdatedAt != nil && !in.ExpectedUpdatedAt.Equal(s.pages[id].UpdatedAt) {
		return nil, apperror.NewConflict("changed since")
	}
	s.updated = append(s.updated, in)
	return s.GetByID(ctx, id)
}
func (s *buildEntities) MergeFields(_ context.Context, _ string, patch map[string]any) error {
	s.merged = append(s.merged, patch)
	return nil
}

// buildApp mounts the routes the way app/routes.go does.
func buildApp(svc *buildEntities, gateOpen bool) *echo.Echo {
	e := echo.New()
	e.HTTPErrorHandler = func(c *echo.Context, err error) {
		code := http.StatusInternalServerError
		msg := err.Error()
		if ae, ok := err.(*apperror.AppError); ok {
			code, msg = ae.Code, ae.Message
		}
		_ = c.String(code, msg)
	}
	g := e.Group("/api/notes-app/campaigns/:id",
		notes.RequireAppGrant(buildGrants{}, func(context.Context, string) (bool, error) { return gateOpen, nil }),
		campaigns.RequireCampaignAccess(buildCampaigns{}),
	)
	h := &APIHandler{entitySvc: svc, campaignSvc: buildCampaigns{}}
	h.SetBuildPages(buildPagesStub{})
	RegisterBuildAppRoutes(g, h, notes.RequireBuildGrant())
	g.PUT("/entities/:eid/state", func(c *echo.Context) error { return c.NoContent(http.StatusOK) }, h.RequireBuildPage())
	g.GET("/entities/:eid/state", func(c *echo.Context) error { return c.NoContent(http.StatusOK) }, h.RequireBuildPage())
	return e
}

func buildCall(e *echo.Echo, token, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/api/notes-app/campaigns/c1"+path, strings.NewReader(body))
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

const buildSave = `{"fields_data":{"level":"4"},"expected_updated_at":"2026-11-01T10:00:00Z"}`

var buildRoutes = []struct{ method, path, body string }{
	{http.MethodGet, "/build/types", ""},
	{http.MethodGet, "/build/pages?type_id=1", ""},
	{http.MethodPost, "/build/pages", `{"name":"Ogre","entity_type_id":1,"fields_data":{"level":"2"}}`},
	{http.MethodGet, "/build/pages/goblin", ""},
	{http.MethodPut, "/build/pages/goblin", buildSave},
}

func TestBuildRoutes_WhoMayUseThem(t *testing.T) {
	tests := []struct {
		name, token string
		gateOpen    bool
		ok          bool
		want        int
	}{
		{"the owner", "own@c1+", true, true, 0},
		{"a Co-DM", "codm@c1+", true, true, 0},
		{"a player", "p1@c1+", true, false, http.StatusForbidden},
		{"a scribe", "scr@c1+", true, false, http.StatusForbidden},
		{"the owner's grant without building", "own@c1", true, false, http.StatusForbidden},
		{"the owner's grant for another campaign", "own@c2+", true, false, http.StatusForbidden},
		{"someone who left the campaign", "gone@c1+", true, false, http.StatusForbidden},
		{"no grant", "", true, false, http.StatusUnauthorized},
		{"outside apps switched off", "own@c1+", false, false, http.StatusForbidden},
	}
	for _, tt := range tests {
		for _, r := range buildRoutes {
			t.Run(tt.name+" "+r.method+" "+r.path, func(t *testing.T) {
				svc := newBuildEntities()
				rec := buildCall(buildApp(svc, tt.gateOpen), tt.token, r.method, r.path, r.body)
				if tt.ok {
					if rec.Code >= 300 {
						t.Errorf("= %d %s, want it allowed", rec.Code, rec.Body)
					}
					return
				}
				if rec.Code != tt.want {
					t.Errorf("= %d, want %d", rec.Code, tt.want)
				}
				if len(svc.created)+len(svc.updated)+len(svc.merged)+len(svc.listed) > 0 {
					t.Error("a refused call reached the pages")
				}
			})
		}
	}
}

// Only creature pages are written, and only pages that can carry a stat block
// are read; any other page answers as if it weren't there.
func TestBuildRoutes_WhichPages(t *testing.T) {
	tests := []struct {
		page        string
		read, write int
	}{
		{"goblin", http.StatusOK, http.StatusOK},
		{"npc", http.StatusOK, http.StatusNotFound},
		{"place", http.StatusNotFound, http.StatusNotFound},
		{"elsewhere", http.StatusNotFound, http.StatusNotFound},
		{"hidden", http.StatusNotFound, http.StatusNotFound},
		{"missing", http.StatusNotFound, http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.page, func(t *testing.T) {
			svc := newBuildEntities()
			e := buildApp(svc, true)
			for _, r := range []struct {
				method, path, body string
				want               int
			}{
				{http.MethodGet, "/build/pages/" + tt.page, "", tt.read},
				{http.MethodPut, "/build/pages/" + tt.page, buildSave, tt.write},
				{http.MethodGet, "/entities/" + tt.page + "/state", "", tt.read},
				{http.MethodPut, "/entities/" + tt.page + "/state", "{}", tt.write},
			} {
				if rec := buildCall(e, "own@c1+", r.method, r.path, r.body); rec.Code != r.want {
					t.Errorf("%s %s = %d %s, want %d", r.method, r.path, rec.Code, rec.Body, r.want)
				}
			}
			if tt.write != http.StatusOK && len(svc.updated)+len(svc.merged) > 0 {
				t.Error("a refused save wrote")
			}
		})
	}
	svc := newBuildEntities()
	e := buildApp(svc, true)
	for _, q := range []string{"3", "0", "", "x"} {
		if rec := buildCall(e, "own@c1+", http.MethodGet, "/build/pages?type_id="+q, ""); rec.Code != http.StatusNotFound {
			t.Errorf("listing category %q = %d, want 404", q, rec.Code)
		}
	}
	if len(svc.listed) > 0 {
		t.Errorf("listed %v", svc.listed)
	}
	rec := buildCall(e, "own@c1+", http.MethodGet, "/build/types", "")
	var got struct {
		Data []struct {
			ID int `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || len(got.Data) != 2 || got.Data[0].ID != 1 || got.Data[1].ID != 2 {
		t.Errorf("types: %s", rec.Body)
	}
}

func TestBuildRoutes_WhatIsSaved(t *testing.T) {
	const at = `"expected_updated_at":"2026-11-01T10:00:00Z"`
	tests := []struct {
		name, method, path, body string
		want                     int
	}{
		{"a stat block field", http.MethodPut, "/build/pages/goblin", `{"fields_data":{"level":"4"},` + at + `}`, http.StatusOK},
		{"a new name", http.MethodPut, "/build/pages/goblin", `{"name":"Hobgoblin",` + at + `}`, http.StatusOK},
		{"a field outside the stat block", http.MethodPut, "/build/pages/goblin", `{"fields_data":{"level":"4","gm_notes":"x"},` + at + `}`, http.StatusBadRequest},
		{"who sees it", http.MethodPut, "/build/pages/goblin", `{"is_private":false,` + at + `}`, http.StatusBadRequest},
		{"its category", http.MethodPut, "/build/pages/goblin", `{"entity_type_id":3,` + at + `}`, http.StatusBadRequest},
		{"no time", http.MethodPut, "/build/pages/goblin", `{"fields_data":{"level":"4"}}`, http.StatusBadRequest},
		{"an old time", http.MethodPut, "/build/pages/goblin", `{"fields_data":{"level":"4"},"expected_updated_at":"2026-10-01T10:00:00Z"}`, http.StatusConflict},
		{"an empty name", http.MethodPut, "/build/pages/goblin", `{"name":"",` + at + `}`, http.StatusBadRequest},
		{"no name", http.MethodPut, "/build/pages/goblin", `{"name":null,` + at + `}`, http.StatusBadRequest},
		{"two bodies", http.MethodPut, "/build/pages/goblin", `{"name":"A",` + at + `}{}`, http.StatusBadRequest},
		{"too long", http.MethodPut, "/build/pages/goblin", `{"name":"` + strings.Repeat("a", maxBuildBody) + `",` + at + `}`, http.StatusRequestEntityTooLarge},
		{"a new place", http.MethodPost, "/build/pages", `{"name":"Inn","entity_type_id":3}`, http.StatusBadRequest},
		{"a new NPC", http.MethodPost, "/build/pages", `{"name":"Mira","entity_type_id":2}`, http.StatusBadRequest},
		{"a new monster with other fields", http.MethodPost, "/build/pages", `{"name":"Ogre","entity_type_id":1,"fields_data":{"gm_notes":"x"}}`, http.StatusBadRequest},
		{"a new monster with an owner", http.MethodPost, "/build/pages", `{"name":"Ogre","entity_type_id":1,"owner_user_id":"p1"}`, http.StatusBadRequest},
		{"a new monster without a name", http.MethodPost, "/build/pages", `{"entity_type_id":1}`, http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := newBuildEntities()
			rec := buildCall(buildApp(svc, true), "own@c1+", tt.method, tt.path, tt.body)
			if rec.Code != tt.want {
				t.Fatalf("= %d %.200s, want %d", rec.Code, rec.Body, tt.want)
			}
			wrote := len(svc.created)+len(svc.updated)+len(svc.merged) > 0
			if wrote != (tt.want == http.StatusOK) {
				t.Errorf("wrote = %v", wrote)
			}
		})
	}
}
