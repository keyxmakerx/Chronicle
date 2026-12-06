package entities

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/labstack/echo/v5"
)

var companionKeys = []string{TokenLoopFieldKey, TokenMotionFieldKey, TokenFramingFieldKey, FramedImageFieldKey, TokenSourceFieldKey}

func tokenData() map[string]any {
	return map[string]any{
		TokenFieldKey: tfPic, TokenLoopFieldKey: tfLoop, TokenMotionFieldKey: "moving",
		TokenFramingFieldKey: map[string]any{"v": 1.0}, FramedImageFieldKey: tfOther, TokenSourceFieldKey: tfOther, "level": 1.0,
	}
}

// A GM-only or owner-only token_image takes its companion keys with it,
// whether the restriction is on the category or on this page alone.
func TestTokenCompanionsFollowTokenImageRestriction(t *testing.T) {
	gm := FieldDefinition{Key: TokenFieldKey, GMOnly: true}
	own := FieldDefinition{Key: TokenFieldKey, OwnerOnly: true}
	tests := []struct {
		name      string
		typeField []FieldDefinition
		overrides *FieldOverrides
		isOwner   bool
		hidden    bool
	}{
		{"category GM-only, player", []FieldDefinition{gm}, nil, false, true},
		{"category GM-only, claimed owner", []FieldDefinition{gm}, nil, true, true},
		{"category owner-only, stranger", []FieldDefinition{own}, nil, false, true},
		{"category owner-only, claimed owner", []FieldDefinition{own}, nil, true, false},
		{"page-added GM-only", nil, &FieldOverrides{Added: []FieldDefinition{gm}}, false, true},
		{"page-added owner-only, stranger", nil, &FieldOverrides{Added: []FieldDefinition{own}}, false, true},
		{"unrestricted", []FieldDefinition{{Key: TokenFieldKey}}, nil, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defs := RestrictionDefs(tt.typeField, tt.overrides)
			got := FilterRestrictedFields(tokenData(), defs, false, tt.isOwner)
			for _, k := range append([]string{TokenFieldKey}, companionKeys...) {
				if _, kept := got[k]; kept == tt.hidden {
					t.Errorf("%s present=%v, want hidden=%v", k, kept, tt.hidden)
				}
			}
			if _, ok := got["level"]; !ok {
				t.Error("an unrelated field was dropped")
			}
			// The write side drops the same keys from a partial save.
			e := &Entity{FieldOverrides: tt.overrides}
			et := &EntityType{Fields: tt.typeField}
			keys := restrictedFieldKeys(e, et, false, tt.isOwner)
			for _, k := range companionKeys {
				if _, in := keys[k]; in != tt.hidden {
					t.Errorf("restrictedFieldKeys has %s = %v, want %v", k, in, tt.hidden)
				}
			}
			if tt.hidden {
				kept := dropRestrictedFields(tokenData(), keys)
				for _, k := range companionKeys {
					if _, ok := kept[k]; ok {
						t.Errorf("write kept %s", k)
					}
				}
			}
		})
	}
	t.Run("the category's own slice is not changed", func(t *testing.T) {
		fields := []FieldDefinition{gm}
		_ = RestrictionDefs(fields, nil)
		if len(fields) != 1 {
			t.Error("input slice was changed")
		}
	})
}

// A claimed owner may not write the companions of a GM-only token_image, and
// may write them when it is only owner-only.
func TestOwnerFieldVerdicts_CompanionsOfRestrictedToken(t *testing.T) {
	owner := "u1"
	ent := &Entity{CampaignID: "c1", OwnerUserID: &owner}
	patch := func() map[string]any { return map[string]any{TokenLoopFieldKey: tfLoop, TokenMotionFieldKey: "moving"} }
	gm := []FieldDefinition{{Key: TokenFieldKey, GMOnly: true}}
	own := []FieldDefinition{{Key: TokenFieldKey, OwnerOnly: true}}
	if held := ownerFieldVerdicts(ent, patch(), gm, nil, true); len(held) != 2 {
		t.Errorf("GM-only token: held = %v, want both companions refused", held)
	}
	if held := ownerFieldVerdicts(ent, patch(), own, nil, true); len(held) != 0 {
		t.Errorf("owner-only token: held = %v, want none", held)
	}
	paged := &Entity{CampaignID: "c1", OwnerUserID: &owner, FieldOverrides: &FieldOverrides{Added: []FieldDefinition{{Key: TokenFieldKey, GMOnly: true}}}}
	if held := ownerFieldVerdicts(paged, patch(), []FieldDefinition{{Key: TokenFieldKey}}, nil, true); len(held) != 2 {
		t.Errorf("page-level GM-only token: held = %v", held)
	}
}

// The hover card shows neither the token nor the framed picture when
// token_image is GM-only, though framed_image is not itself declared.
func TestPreviewAPI_RestrictedTokenHidesFramedPicture(t *testing.T) {
	const raw = "0f8b6c1e-2d3a-4b5c-8d9e-0a1b2c3d4e5f"
	img := "2026/03/" + raw + ".png"
	et := &EntityType{ID: 3, CampaignID: "c1", Slug: "hero", Name: "Hero", Enabled: true, Fields: []FieldDefinition{
		{Key: TokenFieldKey, Label: "Token", Type: "text", GMOnly: true},
	}}
	e := &Entity{ID: "h", CampaignID: "c1", EntityTypeID: 3, Name: "Hero", Visibility: VisibilityDefault,
		ImagePath: &img, FieldsData: tokenData()}
	typeRepo := &mockEntityTypeRepo{findByIDFn: func(context.Context, int) (*EntityType, error) { cp := *et; return &cp, nil }}
	entityRepo := &mockEntityRepo{findByIDFn: func(_ context.Context, eid string) (*Entity, error) {
		if eid != e.ID {
			return nil, apperror.NewNotFound("entity not found")
		}
		cp := *e
		return &cp, nil
	}}
	h := &Handler{service: NewEntityService(entityRepo, typeRepo, &mockPermissionRepo{})}
	c, rec := advCtx(campaigns.RolePlayer, false, http.MethodGet, "/x")
	c.SetPathValues(echo.PathValues{{Name: "id", Value: "c1"}, {Name: "eid", Value: "h"}})
	if err := h.PreviewAPI(c); err != nil {
		t.Fatal(err)
	}
	var got struct {
		ImagePath string `json:"image_path"`
		TokenPath string `json:"token_path"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.TokenPath != "" || got.ImagePath != "/media/"+raw {
		t.Errorf("token_path=%q image_path=%q: the restricted token leaked", got.TokenPath, got.ImagePath)
	}
}
