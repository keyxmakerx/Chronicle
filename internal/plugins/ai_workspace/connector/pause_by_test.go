package connector

import (
	"context"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/aiexport"
)

// A pause can be lifted only from the standing it was made from or a higher
// one: admin over owner over the key's holder, and a pause with no recorded
// maker counts as the owner's.
func TestPauseLevel_CanLift(t *testing.T) {
	tests := []struct {
		pausedAt PauseLevel
		by       PauseLevel
		want     bool
	}{
		{PauseAdmin, PauseAdmin, true},
		{PauseAdmin, PauseOwner, false},
		{PauseAdmin, PauseSelf, false},
		{PauseOwner, PauseAdmin, true},
		{PauseOwner, PauseOwner, true},
		{PauseOwner, PauseSelf, false},
		{PauseSelf, PauseAdmin, true},
		{PauseSelf, PauseOwner, true},
		{PauseSelf, PauseSelf, true},
		// A pause made before the level was kept.
		{"", PauseAdmin, true},
		{"", PauseOwner, true},
		{"", PauseSelf, false},
	}
	for _, tt := range tests {
		t.Run(string(tt.pausedAt)+"_by_"+string(tt.by), func(t *testing.T) {
			if got := tt.pausedAt.CanLift(tt.by); got != tt.want {
				t.Errorf("CanLift = %v, want %v", got, tt.want)
			}
		})
	}
}

// Every pauser and resumer that can reach a key through the service.
func TestPausedBy_WhoMayResume(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name        string
		playersKey  bool
		pausedBy    string // admin, owner
		resumedBy   string // admin, owner
		wantAllowed bool
		wantLevel   PauseLevel
	}{
		{"admin pauses a player's key, owner resumes", true, "admin", "owner", false, PauseAdmin},
		{"admin pauses a player's key, admin resumes", true, "admin", "admin", true, PauseAdmin},
		{"owner pauses a player's key, owner resumes", true, "owner", "owner", true, PauseOwner},
		{"owner pauses a player's key, admin resumes", true, "owner", "admin", true, PauseOwner},
		{"admin pauses the owner's key, owner resumes", false, "admin", "owner", false, PauseAdmin},
		{"admin pauses the owner's key, admin resumes", false, "admin", "admin", true, PauseAdmin},
		{"owner pauses their own key, owner resumes", false, "owner", "owner", true, PauseSelf},
		{"owner pauses their own key, admin resumes", false, "owner", "admin", true, PauseSelf},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, repo, _ := playerService(t)
			holder := "owner-1"
			if tt.playersKey {
				holder = "player-1"
			}
			_, key, err := svc.Connect(ctx, "camp-1", holder, aiexport.PrivacyModeSafe, false)
			if err != nil {
				t.Fatal(err)
			}
			switch {
			case tt.pausedBy == "admin":
				_, err = svc.AdminKey(ctx, "admin-1", key.ID, "pause")
			case tt.playersKey:
				_, err = svc.StopPlayerKey(ctx, "camp-1", "owner-1", key.ID, true)
			default:
				err = svc.Pause(ctx, "camp-1", "owner-1", key.ID)
			}
			if err != nil {
				t.Fatal(err)
			}
			got, _ := repo.Current(ctx, "camp-1", holder)
			wantBy := map[string]string{"admin": "admin-1", "owner": "owner-1"}[tt.pausedBy]
			if got.PausedAt == nil || got.PausedBy != wantBy || got.PausedLevel != tt.wantLevel {
				t.Fatalf("recorded pause = %v by %q at %q, want by %q at %q", got.PausedAt, got.PausedBy, got.PausedLevel, wantBy, tt.wantLevel)
			}

			switch {
			case tt.resumedBy == "admin":
				_, err = svc.AdminKey(ctx, "admin-1", key.ID, "resume")
			case tt.playersKey:
				_, err = svc.StopPlayerKey(ctx, "camp-1", "owner-1", key.ID, false)
			default:
				err = svc.Resume(ctx, "camp-1", "owner-1", key.ID)
			}
			got, _ = repo.Current(ctx, "camp-1", holder)
			if tt.wantAllowed {
				if err != nil || got.PausedAt != nil || got.PausedBy != "" || got.PausedLevel != "" {
					t.Errorf("resume: err %v, key %+v; want resumed and cleared", err, got)
				}
				return
			}
			if err == nil || got.PausedAt == nil {
				t.Errorf("resume: err %v, paused %v; want refused and still paused", err, got.PausedAt)
			}
		})
	}
}

// Pausing again never lowers who may lift the pause; an admin's pause raises it.
func TestPausedBy_RepauseKeepsTheHigherLevel(t *testing.T) {
	ctx := context.Background()
	svc, repo, _ := playerService(t)
	_, key, err := svc.Connect(ctx, "camp-1", "player-1", aiexport.PrivacyModeSafe, false)
	if err != nil {
		t.Fatal(err)
	}
	level := func() PauseLevel { c, _ := repo.Current(ctx, "camp-1", "player-1"); return c.PausedLevel }
	if _, err := svc.StopPlayerKey(ctx, "camp-1", "owner-1", key.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AdminKey(ctx, "admin-1", key.ID, "pause"); err != nil {
		t.Fatal(err)
	}
	if level() != PauseAdmin {
		t.Fatalf("level after the admin's pause = %q", level())
	}
	if _, err := svc.StopPlayerKey(ctx, "camp-1", "owner-1", key.ID, true); err != nil {
		t.Fatal(err)
	}
	if level() != PauseAdmin {
		t.Errorf("the owner's second pause lowered the level to %q", level())
	}
}

// Who paused a key travels to the key that replaces it.
func TestPausedBy_CarriesOverToANewKey(t *testing.T) {
	ctx := context.Background()
	svc, repo, _ := playerService(t)
	_, key, err := svc.Connect(ctx, "camp-1", "player-1", aiexport.PrivacyModeSafe, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AdminKey(ctx, "admin-1", key.ID, "pause"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Disconnect(ctx, "camp-1", "player-1"); err != nil {
		t.Fatal(err)
	}
	_, second, err := svc.Connect(ctx, "camp-1", "player-1", aiexport.PrivacyModeSafe, false)
	if err != nil {
		t.Fatal(err)
	}
	if second.PausedBy != "admin-1" || second.PausedLevel != PauseAdmin {
		t.Errorf("returned key paused by %q at %q, want admin-1 at admin", second.PausedBy, second.PausedLevel)
	}
	got, _ := repo.Current(ctx, "camp-1", "player-1")
	if got.PausedBy != "admin-1" || got.PausedLevel != PauseAdmin {
		t.Errorf("stored key paused by %q at %q, want admin-1 at admin", got.PausedBy, got.PausedLevel)
	}
	if _, err := svc.StopPlayerKey(ctx, "camp-1", "owner-1", second.ID, false); err == nil {
		t.Error("the owner resumed an admin's pause through a new key")
	}
}

// A pause made before who paused was kept: the owner may lift it, the key's
// own holder may not, and an admin may.
func TestPausedBy_LegacyPause(t *testing.T) {
	ctx := context.Background()
	svc, repo, _ := playerService(t)
	_, key, err := svc.Connect(ctx, "camp-1", "player-1", aiexport.PrivacyModeSafe, false)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(-time.Hour)
	repo.conns[0].PausedAt = &at
	legacy, _ := repo.Current(ctx, "camp-1", "player-1")
	if legacy.ResumableBy(PauseSelf) || !legacy.ResumableBy(PauseOwner) || !legacy.ResumableBy(PauseAdmin) {
		t.Errorf("legacy pause resumable by self/owner/admin = %v/%v/%v, want false/true/true",
			legacy.ResumableBy(PauseSelf), legacy.ResumableBy(PauseOwner), legacy.ResumableBy(PauseAdmin))
	}
	if _, err := svc.StopPlayerKey(ctx, "camp-1", "owner-1", key.ID, false); err != nil {
		t.Errorf("the owner could not resume an unattributed pause: %v", err)
	}
}
