package entities

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

func presetPtr(s string) *string { return &s }

// createdPrivacy makes one page in a category through the service, the single
// place every caller's page is made, and reports whether it started hidden.
func createdPrivacy(t *testing.T, et EntityType, in CreateEntityInput) bool {
	t.Helper()
	et.ID, et.CampaignID = 1, "camp-1"
	typeRepo := &mockEntityTypeRepo{
		findByIDFn: func(context.Context, int) (*EntityType, error) { cp := et; return &cp, nil },
	}
	entityRepo := &mockEntityRepo{
		slugExistsFn: func(context.Context, string, string) (bool, error) { return false, nil },
	}
	in.Name, in.EntityTypeID = "Page", 1
	e, err := newTestService(entityRepo, typeRepo).Create(context.Background(), "camp-1", "u1", in)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	return e.IsPrivate
}

// The one rule for how a new page starts: a decision stands, otherwise the
// category decides, and a page asked hidden is never shown by a default.
func TestCreate_NewPageStartsAsCategoryDecides(t *testing.T) {
	creature := EntityType{PresetCategory: presetPtr(PresetCreature)}
	location := EntityType{PresetCategory: presetPtr("location")}
	hiddenLoc := EntityType{PresetCategory: presetPtr("location"), NewPagesHiddenSetting: boolPtr(true)}
	shownCreature := EntityType{PresetCategory: presetPtr(PresetCreature), NewPagesHiddenSetting: boolPtr(false)}

	tests := []struct {
		name string
		et   EntityType
		in   CreateEntityInput
		want bool
	}{
		{"creature, nothing chosen, built-in default hides", creature, CreateEntityInput{}, true},
		{"location, nothing chosen, built-in default hides", location, CreateEntityInput{}, true},
		{"location set to visible, nothing chosen", EntityType{PresetCategory: presetPtr("location"), NewPagesHiddenSetting: boolPtr(false)}, CreateEntityInput{}, false},
		{"location set to hidden, nothing chosen", hiddenLoc, CreateEntityInput{}, true},
		{"creature set to visible, nothing chosen", shownCreature, CreateEntityInput{}, false},
		{"creature set to visible beats a campaign default of hidden", shownCreature, CreateEntityInput{IsPrivate: true}, false},
		{"person chose visible in a creature category", creature, CreateEntityInput{PrivacyChosen: true}, false},
		{"person chose hidden in a location category", location, CreateEntityInput{PrivacyChosen: true, IsPrivate: true}, true},
		{"person chose visible in a category set to hidden", hiddenLoc, CreateEntityInput{PrivacyChosen: true}, false},
		{"person chose hidden in a category set to visible", shownCreature, CreateEntityInput{PrivacyChosen: true, IsPrivate: true}, true},
		{"nil preset, nothing chosen", EntityType{}, CreateEntityInput{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := createdPrivacy(t, tt.et, tt.in); got != tt.want {
				t.Errorf("IsPrivate = %v, want %v", got, tt.want)
			}
		})
	}
}

// A page made the way Foundry's sync API makes one (the client states nothing,
// so nothing is chosen) and one made from an accepted AI change both follow
// the category; a stated visibility is kept.
func TestCreate_SyncAndAIPagesFollowTheCategory(t *testing.T) {
	creature := EntityType{PresetCategory: presetPtr(PresetCreature)}
	tests := []struct {
		name string
		in   CreateEntityInput
		want bool
	}{
		{"sync create with no is_private", CreateEntityInput{}, true},
		{"sync create stating is_private false", CreateEntityInput{PrivacyChosen: true}, false},
		{"AI page with no visibility line", CreateEntityInput{}, true},
		{"AI page stating public", CreateEntityInput{PrivacyChosen: true, IsPrivate: false}, false},
		{"AI page stating private", CreateEntityInput{PrivacyChosen: true, IsPrivate: true}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := createdPrivacy(t, creature, tt.in); got != tt.want {
				t.Errorf("IsPrivate = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestEntityType_NewPagesHidden(t *testing.T) {
	tests := []struct {
		name string
		et   EntityType
		want bool
	}{
		{"creature, unset", EntityType{PresetCategory: presetPtr(PresetCreature)}, true},
		{"other preset, unset", EntityType{PresetCategory: presetPtr("item")}, true},
		{"no preset, unset", EntityType{}, true},
		{"creature, chosen visible", EntityType{PresetCategory: presetPtr(PresetCreature), NewPagesHiddenSetting: boolPtr(false)}, false},
		{"item, chosen hidden", EntityType{PresetCategory: presetPtr("item"), NewPagesHiddenSetting: boolPtr(true)}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.et.NewPagesHidden(); got != tt.want {
				t.Errorf("NewPagesHidden() = %v, want %v", got, tt.want)
			}
		})
	}
}

// The setting is a partial update: absent keeps it, a value sets it, null
// puts the category back on the built-in default.
func TestUpdateEntityType_NewPagesHiddenPartial(t *testing.T) {
	tests := []struct {
		name   string
		stored *bool
		body   string
		want   *bool
	}{
		{"absent keeps a stored choice", boolPtr(true), `{"name":"Site"}`, boolPtr(true)},
		{"absent keeps unset", nil, `{"name":"Site"}`, nil},
		{"true sets", nil, `{"new_pages_hidden":true}`, boolPtr(true)},
		{"false sets", boolPtr(true), `{"new_pages_hidden":false}`, boolPtr(false)},
		{"null clears to the built-in default", boolPtr(false), `{"new_pages_hidden":null}`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var captured *EntityType
			typeRepo := &mockEntityTypeRepo{
				findByIDFn: func(context.Context, int) (*EntityType, error) {
					return &EntityType{ID: 1, CampaignID: "camp-1", Name: "Location", NamePlural: "Places", Icon: "fa-map", Color: "#112233", Slug: "location", NewPagesHiddenSetting: tt.stored}, nil
				},
				updateFn: func(_ context.Context, et *EntityType) error { captured = et; return nil },
			}
			var req UpdateEntityTypeRequest
			if err := json.Unmarshal([]byte(tt.body), &req); err != nil {
				t.Fatal(err)
			}
			if _, err := newTestService(&mockEntityRepo{}, typeRepo).UpdateEntityType(context.Background(), 1, UpdateEntityTypeInput(req)); err != nil {
				t.Fatal(err)
			}
			switch got := captured.NewPagesHiddenSetting; {
			case got == nil && tt.want == nil:
			case got == nil || tt.want == nil || *got != *tt.want:
				t.Errorf("stored setting = %v, want %v", got, tt.want)
			}
		})
	}
}

// Only the owner reaches the save: a Scribe or Player is refused before the
// handler runs. It is the gate the route uses.
func TestUpdateEntityType_NewPagesHiddenOwnerOnly(t *testing.T) {
	tests := []struct {
		name string
		role campaigns.Role
		want bool
	}{
		{"owner", campaigns.RoleOwner, true},
		{"scribe", campaigns.RoleScribe, false},
		{"player", campaigns.RolePlayer, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var saved *EntityType
			typeRepo := &mockEntityTypeRepo{
				findByIDFn: func(context.Context, int) (*EntityType, error) {
					return &EntityType{ID: 1, CampaignID: "camp-1", Name: "Creature", NamePlural: "Creatures", Icon: "fa-dragon", Color: "#112233", Slug: "creature"}, nil
				},
				updateFn: func(_ context.Context, et *EntityType) error { saved = et; return nil },
			}
			h := NewHandler(newTestService(&mockEntityRepo{}, typeRepo))
			gate := campaigns.RequireRole(campaigns.RoleOwner)
			e := echo.New()
			req := httptest.NewRequest(http.MethodPut, "/x", strings.NewReader(`{"new_pages_hidden":false}`))
			rec := httptest.NewRecorder()
			c := e.NewContext(req, rec)
			c.Set("campaign_context", &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "camp-1"}, MemberRole: tt.role})
			c.SetPathValues(echo.PathValues{{Name: "id", Value: "camp-1"}, {Name: "etid", Value: "1"}})
			_ = gate(h.UpdateEntityTypeAPI)(c)
			if got := saved != nil && saved.NewPagesHiddenSetting != nil && !*saved.NewPagesHiddenSetting; got != tt.want {
				t.Errorf("setting saved = %v, want %v", got, tt.want)
			}
		})
	}
}

// The form says what the page will get: the category's setting for the one
// picked, and never hidden for a member who cannot hide pages.
func TestNewPageStartsHidden(t *testing.T) {
	owner := &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "camp-1"}, MemberRole: campaigns.RoleOwner}
	player := &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "camp-1"}, MemberRole: campaigns.RolePlayer}
	creature := &EntityType{PresetCategory: presetPtr(PresetCreature)}
	shown := &EntityType{PresetCategory: presetPtr(PresetCreature), NewPagesHiddenSetting: boolPtr(false)}
	plain := &EntityType{PresetCategory: presetPtr("location")}
	tests := []struct {
		name string
		cc   *campaigns.CampaignContext
		et   *EntityType
		want bool
	}{
		{"owner, creature", owner, creature, true},
		{"owner, creature set visible", owner, shown, false},
		{"owner, plain category, unset", owner, plain, true},
		{"owner, no category picked", owner, nil, false},
		{"player, creature", player, creature, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := newPageStartsHidden(tt.cc, tt.et); got != tt.want {
				t.Errorf("newPageStartsHidden = %v, want %v", got, tt.want)
			}
		})
	}
}
