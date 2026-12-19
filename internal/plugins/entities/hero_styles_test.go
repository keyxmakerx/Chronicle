package entities

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// heroStyleStubSvc is a hero whose category declares a token, so its owner
// may write token_effects.
type heroStyleStubSvc struct{ identityStubSvc }

func (s *heroStyleStubSvc) GetEntityTypeByID(_ context.Context, _ int) (*EntityType, error) {
	return &EntityType{Fields: []FieldDefinition{{Key: TokenFieldKey}, {Key: "class"}}}, nil
}

func runHeroStyleCall(t *testing.T, svc *heroStyleStubSvc, role campaigns.Role, userID, settings, body string) error {
	t.Helper()
	e := echo.New()
	req := httptest.NewRequest(http.MethodPut, "/x", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	c := e.NewContext(req, httptest.NewRecorder())
	c.SetPathValues(echo.PathValues{{Name: "id", Value: "c1"}, {Name: "eid", Value: "e1"}})
	c.Set("auth_user_id", userID)
	c.Set("campaign_context", &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "c1", Settings: settings}, MemberRole: role})
	return (&Handler{service: svc}).UpdateFieldsAPI(c)
}

// A player sets only their own hero's styles and shapes, and only to ones
// the campaign offers; a pick kept from before the Director stopped
// offering it never blocks another change; a Director is not held to the
// offer, since a hero's pick only counts while it is offered.
func TestUpdateFieldsAPI_HeroStyles(t *testing.T) {
	owner := "user-owner"
	offer := `{"effect_looks":{"offered":{"style":["ember","hallowed"],"shape":["thread","hands"]}}}`
	patch := func(v string) string { return `{"fields_patch":{"token_effects":` + v + `}}` }
	cases := []struct {
		name       string
		role       campaigns.Role
		userID     string
		stored     map[string]any
		body       string
		wantStatus int
	}{
		{"owner picks an offered style", campaigns.RolePlayer, owner, nil, patch(`{"*":{"style":"hallowed"}}`), 200},
		{"owner picks a style not offered", campaigns.RolePlayer, owner, nil, patch(`{"*":{"style":"void"}}`), 403},
		{"owner gives an ability an offered shape and style", campaigns.RolePlayer, owner, nil, patch(`{"Healing Grace":{"shape":"hands","style":"ember"}}`), 200},
		{"owner gives an ability a shape not offered", campaigns.RolePlayer, owner, nil, patch(`{"healing grace":{"shape":"pillar"}}`), 403},
		{"owner keeps a pick no longer offered while changing another", campaigns.RolePlayer, owner,
			map[string]any{"token_effects": map[string]any{"*": map[string]any{"style": "void"}}},
			patch(`{"*":{"style":"void"},"healing grace":{"shape":"thread"}}`), 200},
		{"owner names a style that doesn't exist", campaigns.RolePlayer, owner, nil, patch(`{"*":{"style":"neon"}}`), 400},
		{"owner puts a condition under every ability", campaigns.RolePlayer, owner, nil, patch(`{"*":{"dazed":"halo"}}`), 400},
		{"another player may not set this hero's style", campaigns.RolePlayer, "user-other", nil, patch(`{"*":{"style":"ember"}}`), 403},
		{"the Director may set a style not offered", campaigns.RoleOwner, "user-gm", nil, patch(`{"*":{"style":"void"}}`), 200},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &heroStyleStubSvc{identityStubSvc{entity: &Entity{ID: "e1", CampaignID: "c1", Name: "Sister Vell", OwnerUserID: &owner, FieldsData: tc.stored}}}
			err := runHeroStyleCall(t, svc, tc.role, tc.userID, offer, tc.body)
			wantStatus(t, err, tc.wantStatus)
			if (svc.writeCount > 0) != (tc.wantStatus == 200) {
				t.Fatalf("write reached = %v", svc.writeCount > 0)
			}
		})
	}
}

func TestCheckOwnerHeroStyles(t *testing.T) {
	looks := &campaigns.EffectLooks{Offered: map[string][]string{"style": {"ember"}}}
	if err := CheckOwnerHeroStyles(looks, nil, map[string]any{"ancestry": "Elf"}); err != nil {
		t.Errorf("a patch without token_effects was judged: %v", err)
	}
	if err := CheckOwnerHeroStyles(looks, nil, map[string]any{TokenEffectsFieldKey: nil}); err != nil {
		t.Errorf("clearing every pick was refused: %v", err)
	}
	if err := CheckOwnerHeroStyles(looks, nil, map[string]any{TokenEffectsFieldKey: map[string]any{"*": map[string]any{"style": "grave"}}}); err == nil {
		t.Error("a style not offered was let through")
	}
}

func TestHeroStylesJSON(t *testing.T) {
	heroes := func(context.Context, string) ([]Entity, error) {
		return []Entity{
			{Name: "Kesh", FieldsData: map[string]any{"class": "Fury"}},
			{Name: "Brother Ansel", FieldsData: map[string]any{"class": "Censor", "token_effects": map[string]any{"*": map[string]any{"style": "void"}}}},
		}, nil
	}
	got := heroStylesJSON(context.Background(), heroes, "c1")
	want := `[{"name":"Brother Ansel","class":"Censor","style":"void"},{"name":"Kesh","class":"Fury"}]`
	if got != want {
		t.Errorf("got %s\nwant %s", got, want)
	}
	if heroStylesJSON(context.Background(), nil, "c1") != "[]" {
		t.Error("no lister lists no heroes")
	}
}
