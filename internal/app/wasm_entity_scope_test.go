package app

import (
	"context"
	"errors"
	"net/http"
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
