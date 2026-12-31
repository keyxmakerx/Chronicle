package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/extensions"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

type scopeEntityByID map[string]string // entity id -> campaign id

func (m scopeEntityByID) GetByID(_ context.Context, id string) (*entities.Entity, error) {
	camp, ok := m[id]
	if !ok {
		return nil, apperror.NewNotFound("entity not found")
	}
	return &entities.Entity{ID: id, CampaignID: camp}, nil
}

// TestEntityInCampaign pins the binding every extension host function that
// takes an entity id goes through.
func TestEntityInCampaign(t *testing.T) {
	svc := scopeEntityByID{"own-ent": "camp-1", "foreign-ent": "camp-2"}
	tests := []struct {
		name     string
		campaign string
		eid      string
		wantOK   bool
	}{
		{"entity in the call's campaign", "camp-1", "own-ent", true},
		{"another campaign's entity", "camp-1", "foreign-ent", false},
		{"unknown entity", "camp-1", "missing-ent", false},
		{"no campaign context", "", "own-ent", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ent, err := entityInCampaign(context.Background(), svc, tc.campaign, tc.eid)
			if tc.wantOK {
				if err != nil || ent == nil || ent.ID != tc.eid {
					t.Fatalf("ent=%v err=%v, want %s", ent, err, tc.eid)
				}
				return
			}
			var ae *apperror.AppError
			if !errors.As(err, &ae) || ae.Code != http.StatusNotFound {
				t.Fatalf("err = %v, want 404", err)
			}
		})
	}
}

// scopeAccess is an entity service whose per-viewer answer depends on the role
// it is asked with, so the test can tell which role a host call used.
type scopeAccess struct {
	scopeEntityByID
	sawRole int
}

func (s *scopeAccess) CheckEntityAccess(_ context.Context, _ string, role int, _ string) (*entities.EffectivePermission, error) {
	s.sawRole = role
	if role >= int(campaigns.RoleOwner) {
		return &entities.EffectivePermission{CanView: true, CanEdit: true}, nil
	}
	if role == int(campaigns.RoleScribe) {
		return &entities.EffectivePermission{CanView: true}, nil // read-only page
	}
	return &entities.EffectivePermission{}, nil
}

// An extension a Scribe calls reaches pages as that Scribe, not as the owner;
// a hook the server fires (no caller) keeps full authority.
func TestEntityForCallerUsesCallersRole(t *testing.T) {
	tests := []struct {
		name     string
		caller   *extensions.Caller
		write    bool
		wantCode int // 0 = allowed
		wantSeen bool
	}{
		{"scribe reads a page they can see", &extensions.Caller{UserID: "u", VisibilityRole: int(campaigns.RoleScribe)}, false, 0, false},
		{"scribe may not write a page they only read", &extensions.Caller{UserID: "u", VisibilityRole: int(campaigns.RoleScribe)}, true, http.StatusForbidden, false},
		{"player cannot see the page", &extensions.Caller{UserID: "u", VisibilityRole: int(campaigns.RolePlayer)}, false, http.StatusNotFound, false},
		{"director reads and writes", &extensions.Caller{UserID: "u", VisibilityRole: int(campaigns.RoleOwner)}, true, 0, true},
		{"server hook has full authority", nil, true, 0, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc := &scopeAccess{scopeEntityByID: scopeEntityByID{"e1": "camp-1"}}
			ctx := context.Background()
			if tc.caller != nil {
				ctx = extensions.WithCaller(ctx, *tc.caller)
			}
			_, err := entityForCaller(ctx, svc, "camp-1", "e1", tc.write)
			if tc.wantCode == 0 {
				if err != nil {
					t.Fatalf("unexpected error %v", err)
				}
			} else {
				var ae *apperror.AppError
				if !errors.As(err, &ae) || ae.Code != tc.wantCode {
					t.Fatalf("err = %v, want %d", err, tc.wantCode)
				}
			}
			if tc.caller == nil && !wasmSeesDirectorContent(ctx) {
				t.Error("a call with no caller should keep director authority")
			}
			if tc.caller != nil && wasmSeesDirectorContent(ctx) != tc.wantSeen {
				t.Errorf("sees director content = %v, want %v", wasmSeesDirectorContent(ctx), tc.wantSeen)
			}
		})
	}
}

// scopePages is one page and its category, read as an extension's host calls
// read them.
type scopePages struct {
	kept map[string]bool // pages whose layout keeps their text for the Director
	scopeAccess
	typesErr error
}

func (s *scopePages) GetEntityTypes(context.Context, string) ([]entities.EntityType, error) {
	return []entities.EntityType{{ID: 1, Fields: []entities.FieldDefinition{{Key: "race"}, {Key: "motive", GMOnly: true}, {Key: "past", OwnerOnly: true}}}}, s.typesErr
}

func (s *scopePages) GetEntityTypeByID(ctx context.Context, _ int) (*entities.EntityType, error) {
	types, err := s.GetEntityTypes(ctx, "")
	return &types[0], err
}

func (s *scopePages) HideUnviewableMentions(_ context.Context, _ string, _ int, _ string, texts ...*string) (int, error) {
	n := 0
	for _, t := range texts {
		if t != nil && strings.Contains(*t, "Lord Vane") {
			*t, n = strings.ReplaceAll(*t, "Lord Vane", "a hidden page"), n+1
		}
	}
	return n, nil
}

func scopePage() *entities.Entity {
	html := `<p>Open <span data-secret="true">SECRETTEXT</span> <a data-mention-id="11111111-1111-1111-1111-111111111111" href="#">Lord Vane</a></p>`
	owner := "u-owner"
	return &entities.Entity{ID: "p", CampaignID: "c", EntityTypeID: 1, EntryHTML: &html, OwnerUserID: &owner,
		FieldsData: map[string]any{"race": "Elf", "motive": "SECRETMOTIVE", "past": "SECRETPAST"}}
}

func asCaller(role campaigns.Role, user string) context.Context {
	return extensions.WithCaller(context.Background(), extensions.Caller{UserID: user, VisibilityRole: int(role)})
}

// A page an extension reads for a member is the page that member reads.
func TestServePagesToCaller(t *testing.T) {
	for _, tt := range []struct {
		name string
		ctx  context.Context
		want []string // which of the hidden things the answer still says
	}{
		{"a scribe", asCaller(campaigns.RoleScribe, "u"), nil},
		{"the page's own player", asCaller(campaigns.RolePlayer, "u-owner"), []string{"SECRETPAST"}},
		{"the owner", asCaller(campaigns.RoleOwner, "o"), []string{"SECRETTEXT", "Lord Vane", "SECRETMOTIVE", "SECRETPAST"}},
		{"a hook the server fires", context.Background(), []string{"SECRETTEXT", "Lord Vane", "SECRETMOTIVE", "SECRETPAST"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := scopePage()
			if err := servePagesToCaller(tt.ctx, &scopePages{}, "c", p); err != nil {
				t.Fatal(err)
			}
			raw, _ := json.Marshal(p)
			var got []string
			for _, s := range []string{"SECRETTEXT", "Lord Vane", "SECRETMOTIVE", "SECRETPAST"} {
				if strings.Contains(string(raw), s) {
					got = append(got, s)
				}
			}
			if !slices.Equal(got, tt.want) || !strings.Contains(string(raw), "Elf") {
				t.Errorf("says %v, want %v: %s", got, tt.want, raw)
			}
		})
	}
	if err := servePagesToCaller(asCaller(campaigns.RoleScribe, "u"), &scopePages{typesErr: errors.New("down")}, "c", scopePage()); err == nil {
		t.Error("the page was served without knowing which fields are hidden")
	}
}

// Text the page's layout keeps for the Director stays with their team.
func TestServePagesToCaller_KeptText(t *testing.T) {
	for role, want := range map[campaigns.Role]bool{campaigns.RoleOwner: true, campaigns.RoleScribe: false, campaigns.RolePlayer: false, campaigns.RoleNone: false} {
		p := scopePage()
		html := "<p>KEPTWORDS</p>"
		p.Entry, p.EntryHTML = &html, &html
		if err := servePagesToCaller(asCaller(role, "u"), &scopePages{kept: map[string]bool{p.ID: true}}, "c", p); err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(p)
		if got := strings.Contains(string(raw), "KEPTWORDS"); got != want {
			t.Errorf("role %d is told the text = %v, want %v", role, got, want)
		}
	}
}

// A Scribe's extension can neither change nor clear a field it isn't served.
func TestKeepFieldsHiddenFromCaller(t *testing.T) {
	sent := map[string]any{"race": "Orc", "motive": "changed"}
	got, err := keepFieldsHiddenFromCaller(asCaller(campaigns.RoleScribe, "u"), &scopePages{}, scopePage(), sent)
	if err != nil || got["race"] != "Orc" || got["motive"] != "SECRETMOTIVE" || got["past"] != "SECRETPAST" {
		t.Errorf("%v, %v", got, err)
	}
	if got, _ := keepFieldsHiddenFromCaller(asCaller(campaigns.RoleOwner, "o"), &scopePages{}, scopePage(), sent); got["motive"] != "changed" {
		t.Errorf("the owner's save: %v", got)
	}
}

// relAccess lets a player see both pages and a Scribe edit only "mine".
type relAccess struct{ scopeEntityByID }

func (relAccess) CheckEntityAccess(_ context.Context, id string, role int, _ string) (*entities.EffectivePermission, error) {
	return &entities.EffectivePermission{CanView: true, CanEdit: role >= int(campaigns.RoleOwner) || id == "mine"}, nil
}

func TestRelationForCaller(t *testing.T) {
	svc := relAccess{scopeEntityByID{"mine": "c", "theirs": "c", "far": "other"}}
	const link = `{"source_entity_id":%q,"target_entity_id":%q,"created_by":"someone-else","dm_only":%v}`
	for _, tt := range []struct {
		name     string
		ctx      context.Context
		from, to string
		dmOnly   bool
		code     int
		by       string
	}{
		{"a scribe, from a page they edit", asCaller(campaigns.RoleScribe, "u"), "mine", "theirs", false, 0, "u"},
		{"a scribe, from one they only read", asCaller(campaigns.RoleScribe, "u"), "theirs", "mine", false, 403, ""},
		{"a scribe, hidden", asCaller(campaigns.RoleScribe, "u"), "mine", "theirs", true, 403, ""},
		{"the owner, hidden", asCaller(campaigns.RoleOwner, "o"), "theirs", "mine", true, 0, "o"},
		{"another campaign's page", asCaller(campaigns.RoleOwner, "o"), "mine", "far", false, 404, ""},
		{"a hook the server fires", context.Background(), "mine", "theirs", true, 0, "someone-else"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := relationForCaller(tt.ctx, svc, "c", json.RawMessage(fmt.Sprintf(link, tt.from, tt.to, tt.dmOnly)))
			if tt.code != 0 {
				var ae *apperror.AppError
				if !errors.As(err, &ae) || ae.Code != tt.code {
					t.Fatalf("err = %v, want %d", err, tt.code)
				}
				return
			}
			if err != nil || got.CreatedBy != tt.by {
				t.Errorf("made by %+v, %v; want %q", got, err, tt.by)
			}
		})
	}
}

func (s *scopePages) KeptFromPlayers(context.Context, string, ...*entities.Entity) map[string]bool {
	return s.kept
}
