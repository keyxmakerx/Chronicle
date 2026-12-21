package entities

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// TestSetPrivateInCampaign: the flag is set, never flipped, so a repeated
// request leaves it where the first one put it; another campaign's entity is
// refused before any write.
func TestSetPrivateInCampaign(t *testing.T) {
	tests := []struct {
		name       string
		campaign   string
		isPrivate  bool
		setTo      bool
		wantStatus int
		wantWrite  bool
	}{
		{"reveals a hidden entity", "camp-owner", true, false, 0, true},
		{"already visible is a no-op", "camp-owner", false, false, 0, false},
		{"hides a visible entity", "camp-owner", false, true, 0, true},
		{"another campaign is refused", "camp-attacker", true, false, http.StatusNotFound, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wrote := false
			var written bool
			repo := &mockEntityRepo{
				findByIDFn: func(_ context.Context, id string) (*Entity, error) {
					return &Entity{ID: id, CampaignID: "camp-owner", IsPrivate: tt.isPrivate}, nil
				},
				updatePrivateFn: func(_ context.Context, _ string, p bool) error {
					wrote, written = true, p
					return nil
				},
			}
			svc := newTestService(repo, &mockEntityTypeRepo{})
			err := svc.SetPrivateInCampaign(context.Background(), "ent-1", tt.campaign, tt.setTo)
			if tt.wantStatus != 0 {
				assertAppError(t, err, tt.wantStatus)
			} else if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if wrote != tt.wantWrite {
				t.Fatalf("wrote = %v, want %v", wrote, tt.wantWrite)
			}
			if wrote && written != tt.setTo {
				t.Fatalf("wrote is_private=%v, want %v", written, tt.setTo)
			}
		})
	}
}

// Hiding a page shared with chosen people takes it from them, even when the
// page still carries is_private from before it was shared; showing it again
// never falls back to opening it to every player.
func TestSwitchPrivate_SharedPage(t *testing.T) {
	tests := []struct {
		name       string
		vis        VisibilityMode
		isPrivate  bool
		held       bool
		setTo      bool
		wantCalls  string
		wantFinals VisibilityMode
	}{
		{"hide a shared page", VisibilityCustom, false, false, true, "hide", VisibilityDefault},
		{"hide a shared page with a stale flag", VisibilityCustom, true, false, true, "hide", VisibilityDefault},
		{"show a hidden page that was shared", VisibilityDefault, true, true, false, "show", VisibilityCustom},
		{"show an ordinary hidden page", VisibilityDefault, true, false, false, "show,flag", VisibilityDefault},
		{"show a page that is shared already", VisibilityCustom, false, false, false, "", VisibilityCustom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var calls []string
			ent := &Entity{ID: "e", CampaignID: "c", Visibility: tt.vis, IsPrivate: tt.isPrivate}
			svc := NewEntityService(&mockEntityRepo{
				findByIDFn:      func(context.Context, string) (*Entity, error) { return ent, nil },
				updatePrivateFn: func(context.Context, string, bool) error { calls = append(calls, "flag"); return nil },
			}, &mockEntityTypeRepo{}, &mockPermissionRepo{
				hideSharedFn: func(context.Context, string) error { calls = append(calls, "hide"); return nil },
				showSharedFn: func(context.Context, string) (bool, error) { calls = append(calls, "show"); return tt.held, nil },
			})
			if err := svc.SetPrivateInCampaign(context.Background(), "e", "c", tt.setTo); err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(calls, ","); got != tt.wantCalls {
				t.Errorf("writes = %q, want %q", got, tt.wantCalls)
			}
			if ent.Visibility != tt.wantFinals || ent.HiddenFromPlayers() != tt.setTo {
				t.Errorf("page is %q hidden=%v, want %q hidden=%v", ent.Visibility, ent.HiddenFromPlayers(), tt.wantFinals, tt.setTo)
			}
		})
	}
}
