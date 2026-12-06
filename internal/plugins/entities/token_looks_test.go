package entities

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

func look(state, name, img string) map[string]any {
	return map[string]any{"state": state, "name": name, "token_image": img}
}

func TestCheckTokenFields_Looks(t *testing.T) {
	kinds := &kindsVerifier{kinds: map[string]TokenMediaKind{tfPic: TokenMediaPicture, tfLoop: TokenMediaLoop, tfOther: TokenMediaPicture}}
	ent := &Entity{ID: "e1", CampaignID: "c1"}
	many := make([]any, maxTokenLooks+1)
	for i := range many {
		many[i] = look("s"+string(rune('a'+i)), "L", tfPic)
	}
	tests := []struct {
		name    string
		in      any
		wantErr bool
	}{
		{"one look", []any{look("drawsteel:revenant", "Risen", tfPic)}, false},
		{"with its own picture and framing", []any{map[string]any{"state": "name:wolf", "name": "Wolf", "token_image": tfPic, "token_source": tfOther, "token_framing": validFraming()}}, false},
		{"cleared", nil, false},
		{"a look's picture is a loop", []any{look("s", "L", tfLoop)}, true},
		{"a look's source is a loop", []any{map[string]any{"state": "s", "name": "L", "token_image": tfPic, "token_source": tfLoop}}, true},
		{"a picture that does not exist", []any{look("s", "L", "3e9c5cc1-7d85-4f6b-8a3d-5c4c9f5eada3")}, true},
		{"no picture", []any{map[string]any{"state": "s", "name": "L"}}, true},
		{"no state", []any{look("", "L", tfPic)}, true},
		{"no name", []any{look("s", " ", tfPic)}, true},
		{"a long name", []any{look("s", strings.Repeat("a", maxTokenLookName+1), tfPic)}, true},
		{"two looks for one state", []any{look("s", "A", tfPic), look("s", "B", tfOther)}, true},
		{"too many", many, true},
		{"not a list", "wolf", true},
		{"bad framing", []any{map[string]any{"state": "s", "name": "L", "token_image": tfPic, "token_framing": map[string]any{"v": 2.0}}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := map[string]any{TokenLooksFieldKey: tt.in}
			err := tokenTestService(kinds).checkTokenFields(context.Background(), ent, nil, in)
			if (err != nil) != tt.wantErr {
				t.Errorf("err = %v, want error=%v", err, tt.wantErr)
			}
		})
	}
	t.Run("stored in its normal form", func(t *testing.T) {
		in := map[string]any{TokenLooksFieldKey: []any{map[string]any{"state": " s ", "name": "Wolf", "token_image": tfPic, "junk": 1}}}
		if err := tokenTestService(kinds).checkTokenFields(context.Background(), ent, nil, in); err != nil {
			t.Fatal(err)
		}
		got := in[TokenLooksFieldKey].([]any)[0].(map[string]any)
		if _, kept := got["junk"]; kept || got["state"] != "s" {
			t.Errorf("not normalised: %v", got)
		}
	})
	t.Run("a claimed owner's write gets the same format check", func(t *testing.T) {
		if err := checkOwnerTokenField(TokenLooksFieldKey, "x"); err == nil {
			t.Error("a bad value passed the owner door")
		}
		if err := checkOwnerTokenField(TokenLooksFieldKey, []any{look("s", "L", tfPic)}); err != nil {
			t.Error(err)
		}
	})
}

func TestActiveTokenLook(t *testing.T) {
	fields := map[string]any{TokenLooksFieldKey: []any{look("drawsteel:revenant", "Risen", tfPic), look("name:wolf", "Wolf", tfOther), "junk"}}
	tests := []struct {
		name   string
		states []string
		want   string
	}{
		{"no state on", nil, ""},
		{"a state with no look", []string{"name:curse"}, ""},
		{"the state's look", []string{"name:wolf"}, tfOther},
		{"the newest state with a look wins", []string{"name:curse", "drawsteel:revenant", "name:wolf"}, tfPic},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, ok := ActiveTokenLook(fields, tt.states)
			if (tt.want == "") == ok || l.TokenImage != tt.want {
				t.Errorf("got %+v, %v; want %q", l, ok, tt.want)
			}
		})
	}
	if got := TokenStateKey("", "  Wolf Form "); got != "name:wolf form" {
		t.Errorf("TokenStateKey by name = %q", got)
	}
	if got := TokenStateKey("drawsteel:revenant", "Risen"); got != "drawsteel:revenant" {
		t.Errorf("TokenStateKey by preset = %q", got)
	}
}

// fakeTokenStates answers as the transformations adapter would for the owner:
// only the states the owner sees as a player.
type fakeTokenStates struct {
	states []string
	err    error
	asked  string
}

func (f *fakeTokenStates) VisibleTokenStates(_ context.Context, _, _, owner string) ([]string, error) {
	f.asked = owner
	return f.states, f.err
}

func TestActiveTokenLookFor(t *testing.T) {
	owner := "player-1"
	fields := map[string]any{TokenLooksFieldKey: []any{look("name:wolf", "Wolf", tfOther)}}
	tests := []struct {
		name   string
		ts     *fakeTokenStates
		owner  *string
		fields map[string]any
		want   bool
	}{
		{"the owner sees the state", &fakeTokenStates{states: []string{"name:wolf"}}, &owner, fields, true},
		// A state the owner is not shown (hidden, or the Director's alone) is
		// simply not in their list, so the token never changes for it.
		{"the owner is not shown the state", &fakeTokenStates{states: []string{"name:curse"}}, &owner, fields, false},
		{"no player claimed the page", &fakeTokenStates{states: []string{"name:wolf"}}, nil, fields, false},
		{"the lookup failed", &fakeTokenStates{states: []string{"name:wolf"}, err: errors.New("down")}, &owner, fields, false},
		{"a viewer kept from the token keys", &fakeTokenStates{states: []string{"name:wolf"}}, &owner, map[string]any{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &entityService{tokenStates: tt.ts}
			_, ok := svc.ActiveTokenLookFor(context.Background(), &Entity{ID: "e1", CampaignID: "c1", OwnerUserID: tt.owner}, tt.fields)
			if ok != tt.want {
				t.Errorf("ok = %v, want %v", ok, tt.want)
			}
			if tt.owner != nil && len(tt.fields) > 0 && tt.ts.asked != owner {
				t.Errorf("states were read for %q, not the page's owner", tt.ts.asked)
			}
		})
	}
	if _, ok := (&entityService{}).ActiveTokenLookFor(context.Background(), &Entity{OwnerUserID: &owner}, fields); ok {
		t.Error("a look followed a state with no states wired")
	}
}

// The hover card shows the look while its state is on, and never for a
// viewer the token is GM-only to.
func TestPreviewAPI_TokenLook(t *testing.T) {
	owner := "player-1"
	for _, tt := range []struct {
		name   string
		gmOnly bool
		states []string
		want   string
	}{
		{"state on", false, []string{"name:wolf"}, "/media/" + tfOther},
		{"state off", false, nil, "/media/" + tfPic},
		{"token GM-only to this viewer", true, []string{"name:wolf"}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			et := &EntityType{ID: 3, CampaignID: "c1", Slug: "hero", Name: "Hero", Enabled: true, Fields: []FieldDefinition{
				{Key: TokenFieldKey, Label: "Token", Type: "text", GMOnly: tt.gmOnly},
			}}
			e := &Entity{ID: "h", CampaignID: "c1", EntityTypeID: 3, Name: "Hero", Visibility: VisibilityDefault, OwnerUserID: &owner,
				FieldsData: map[string]any{TokenFieldKey: tfPic, TokenLooksFieldKey: []any{look("name:wolf", "Wolf", tfOther)}}}
			typeRepo := &mockEntityTypeRepo{findByIDFn: func(context.Context, int) (*EntityType, error) { cp := *et; return &cp, nil }}
			entityRepo := &mockEntityRepo{findByIDFn: func(_ context.Context, eid string) (*Entity, error) {
				if eid != e.ID {
					return nil, apperror.NewNotFound("entity not found")
				}
				cp := *e
				return &cp, nil
			}}
			svc := NewEntityService(entityRepo, typeRepo, &mockPermissionRepo{})
			svc.(*entityService).SetTokenStates(&fakeTokenStates{states: tt.states})
			h := &Handler{service: svc}
			c, rec := advCtx(campaigns.RolePlayer, false, http.MethodGet, "/x")
			c.SetPathValues(echo.PathValues{{Name: "id", Value: "c1"}, {Name: "eid", Value: "h"}})
			if err := h.PreviewAPI(c); err != nil {
				t.Fatal(err)
			}
			var got struct {
				TokenPath string `json:"token_path"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got.TokenPath != tt.want {
				t.Errorf("token_path = %q, want %q", got.TokenPath, tt.want)
			}
		})
	}
}
