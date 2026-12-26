// codm_visibility_test.go pins that a co-DM (MemberRole=Player,
// IsDmGranted=true) reaches the NPC service as cc.VisibilityRole() (promoted
// to Owner), not the raw int(cc.MemberRole), from NPCSection (the
// Characters-page NPC/Monsters block).
//
// TEST HONESTY: a handler unit test with a fake NPCService proves which role
// integer the handler forwards, not that the real SQL/entity-visibility
// predicate honours it — that is visibleNPCIDs and the entities plugin's own
// predicate.
package npcs

import (
	"context"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// fakeRoleCapturingNPCService is a minimal NPCService that records every role
// it was called with.
type fakeRoleCapturingNPCService struct {
	listRoles []int
}

func (f *fakeRoleCapturingNPCService) ListNPCs(ctx context.Context, campaignID string, role int, userID string, opts NPCListOptions) ([]NPCCard, int, error) {
	f.listRoles = append(f.listRoles, role)
	return nil, 0, nil
}

func (f *fakeRoleCapturingNPCService) ListTags(ctx context.Context, campaignID string, role int, userID string, includeDmOnly bool) ([]NPCTagInfo, error) {
	return nil, nil
}

func (f *fakeRoleCapturingNPCService) SetTagLister(TagLister)   {}
func (f *fakeRoleCapturingNPCService) SetPartyCheck(PartyCheck) {}

func (f *fakeRoleCapturingNPCService) SetStandInPicker(StandInPicker) {}
func (f *fakeRoleCapturingNPCService) SetFieldHider(FieldHider)       {}

func coDMContext() *campaigns.CampaignContext {
	return &campaigns.CampaignContext{
		Campaign:    &campaigns.Campaign{ID: "camp-1"},
		MemberRole:  campaigns.RolePlayer,
		IsDmGranted: true,
	}
}

func plainPlayerContext() *campaigns.CampaignContext {
	return &campaigns.CampaignContext{
		Campaign:   &campaigns.Campaign{ID: "camp-1"},
		MemberRole: campaigns.RolePlayer,
	}
}

// TestNPCSection_CoDMIsPromotedToOwnerForVisibility covers handler.go's
// NPCSection (the entities.NPCSectionProvider implementation): a co-DM must
// see dm_only / custom-restricted NPCs in the Characters page section, same
// as an Owner would.
func TestNPCSection_CoDMIsPromotedToOwnerForVisibility(t *testing.T) {
	svc := &fakeRoleCapturingNPCService{}
	h := NewHandler(svc)

	// featureTag "" skips the "featured" ListNPCs call, leaving exactly one
	// call (the "all" list) to inspect.
	_ = h.NPCSection(context.Background(), coDMContext(), "user-1", "csrf-token", "")

	if len(svc.listRoles) != 1 {
		t.Fatalf("ListNPCs called %d times, want 1", len(svc.listRoles))
	}
	if got := svc.listRoles[0]; got != int(permissions.RoleOwner) {
		t.Errorf("co-DM's role reaching NPCService.ListNPCs (NPCSection) = %d, want %d (permissions.RoleOwner via cc.VisibilityRole())",
			got, int(permissions.RoleOwner))
	}
}

// TestNPCSection_PlainPlayerIsNotPromoted is the negative control: a Player
// with no DM grant must still reach the service at RolePlayer.
func TestNPCSection_PlainPlayerIsNotPromoted(t *testing.T) {
	svc := &fakeRoleCapturingNPCService{}
	h := NewHandler(svc)

	_ = h.NPCSection(context.Background(), plainPlayerContext(), "user-1", "csrf-token", "")

	if len(svc.listRoles) != 1 {
		t.Fatalf("ListNPCs called %d times, want 1", len(svc.listRoles))
	}
	if got := svc.listRoles[0]; got != int(campaigns.RolePlayer) {
		t.Errorf("plain Player's role reaching NPCService.ListNPCs (NPCSection) = %d, want %d (campaigns.RolePlayer, unpromoted)",
			got, int(campaigns.RolePlayer))
	}
}
