// entity_permissions_ux_test.go pins the mark a page's row carries when not
// everyone sees the page. Players never see it.
package entities

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

func renderEntityCard(t *testing.T, entity *Entity, role campaigns.Role) string {
	t.Helper()
	return renderEntityCardOnCampaign(t, entity, role, false)
}

// renderEntityCardOnCampaign renders a card on a campaign whose IsPublic is
// set explicitly. The glance's "everyone" wording depends on it — a logged-out
// reader can open pages of a public campaign and nothing at all of a private
// one — so a helper that hard-coded one of the two would let the other rot.
func renderEntityCardOnCampaign(t *testing.T, entity *Entity, role campaigns.Role, isPublic bool) string {
	t.Helper()
	cc := &campaigns.CampaignContext{
		Campaign:   &campaigns.Campaign{ID: "camp-1", Name: "Test", IsPublic: isPublic},
		MemberRole: role,
	}
	var buf bytes.Buffer
	if err := EntityRow(entity, cc, nil).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render row: %v", err)
	}
	return buf.String()
}

// A page players can't see carries the Director's amber on its row:
// the lock after the name and the leading edge (data-dm-only). A page everyone
// sees carries nothing, and a page shared with chosen players keeps the
// shield. The owner and Co-DMs see these; players never do (below).
func TestEntityRow_DirectorMark_States(t *testing.T) {
	cases := []struct {
		name       string
		entity     *Entity
		wantLock   bool
		wantShield bool
	}{
		{"everyone", &Entity{ID: "e1", Name: "Town", Visibility: VisibilityDefault, IsPrivate: false}, false, false},
		{"dm_only", &Entity{ID: "e2", Name: "Secret", Visibility: VisibilityDefault, IsPrivate: true}, true, false},
		{"hidden by its category", &Entity{ID: "e4", Name: "Plot", Visibility: VisibilityDefault, TypeDMOnly: true}, true, false},
		{"custom", &Entity{ID: "e3", Name: "Shared", Visibility: VisibilityCustom}, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			html := renderEntityCard(t, tc.entity, campaigns.RoleOwner)
			if got := strings.Contains(html, "data-dm-only"); got != tc.wantLock {
				t.Errorf("data-dm-only present = %v, want %v", got, tc.wantLock)
			}
			if got := strings.Contains(html, "cb-dm"); got != tc.wantLock {
				t.Errorf("amber lock present = %v, want %v", got, tc.wantLock)
			}
			if got := strings.Contains(html, `data-visibility-badge="custom"`); got != tc.wantShield {
				t.Errorf("custom shield present = %v, want %v", got, tc.wantShield)
			}
			if strings.Contains(html, "fa-globe") {
				t.Errorf("a row no longer says Everyone with a globe")
			}
		})
	}
}

// Players (below Scribe) get no mark on any row: no lock, no amber
// edge, no badge.
func TestEntityRow_DirectorMark_PlayerSeesNone(t *testing.T) {
	for _, e := range []*Entity{
		{ID: "e1", Name: "Town", Visibility: VisibilityDefault, IsPrivate: false},
		{ID: "e2", Name: "Secret", Visibility: VisibilityDefault, IsPrivate: true},
		{ID: "e3", Name: "Shared", Visibility: VisibilityCustom},
	} {
		html := renderEntityCard(t, e, campaigns.RolePlayer)
		for _, bad := range []string{"data-visibility-badge", "data-dm-only", "cb-dm"} {
			if strings.Contains(html, bad) {
				t.Errorf("player must not see %s on the row for %q", bad, e.Name)
			}
		}
	}
}
