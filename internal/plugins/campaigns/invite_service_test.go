package campaigns

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/patch"
)

// --- Mock Invite Repository ---

type mockInviteRepo struct {
	invites map[string]*Invite // keyed by ID
}

func newMockInviteRepo() *mockInviteRepo {
	return &mockInviteRepo{invites: make(map[string]*Invite)}
}

func (m *mockInviteRepo) Create(_ context.Context, inv *Invite) error {
	m.invites[inv.ID] = inv
	return nil
}

func (m *mockInviteRepo) GetByToken(_ context.Context, token string) (*Invite, error) {
	for _, inv := range m.invites {
		if inv.Token == token {
			return inv, nil
		}
	}
	return nil, fmt.Errorf("fetching invite by token: %w", sql.ErrNoRows)
}

func (m *mockInviteRepo) ListByCampaign(_ context.Context, campaignID string) ([]Invite, error) {
	var result []Invite
	for _, inv := range m.invites {
		if inv.CampaignID == campaignID {
			result = append(result, *inv)
		}
	}
	return result, nil
}

func (m *mockInviteRepo) MarkAccepted(_ context.Context, id string) (bool, error) {
	inv, ok := m.invites[id]
	if !ok || inv.AcceptedAt != nil {
		return false, nil
	}
	now := time.Now().UTC()
	inv.AcceptedAt = &now
	return true, nil
}

func (m *mockInviteRepo) Delete(_ context.Context, campaignID, id string) (bool, error) {
	inv, ok := m.invites[id]
	if !ok || inv.CampaignID != campaignID {
		return false, nil
	}
	delete(m.invites, id)
	return true, nil
}

func (m *mockInviteRepo) DeleteExpired(_ context.Context, _ string) (int64, error) {
	return 0, nil
}

func (m *mockInviteRepo) SentTo(context.Context, string, string) (bool, error) { return true, nil }

func (m *mockInviteRepo) GetByEmailAndCampaign(_ context.Context, email, campaignID string) (*Invite, error) {
	for _, inv := range m.invites {
		if inv.Email == email && inv.CampaignID == campaignID && inv.AcceptedAt == nil && !inv.IsExpired() {
			return inv, nil
		}
	}
	return nil, fmt.Errorf("fetching invite by email: %w", sql.ErrNoRows)
}

// --- Mock Campaign Repository (minimal for invite tests) ---

type mockCampaignRepoForInvites struct {
	campaigns map[string]*Campaign
	members   map[string]map[string]*CampaignMember // campaignID -> userID -> member
}

func newMockCampaignRepoForInvites() *mockCampaignRepoForInvites {
	return &mockCampaignRepoForInvites{
		campaigns: map[string]*Campaign{
			"camp-1": {ID: "camp-1", Name: "Test Campaign"},
		},
		members: make(map[string]map[string]*CampaignMember),
	}
}

func (m *mockCampaignRepoForInvites) FindByID(_ context.Context, id string) (*Campaign, error) {
	if c, ok := m.campaigns[id]; ok {
		return c, nil
	}
	return nil, fmt.Errorf("campaign not found")
}

func (m *mockCampaignRepoForInvites) FindMember(_ context.Context, campaignID, userID string) (*CampaignMember, error) {
	if members, ok := m.members[campaignID]; ok {
		if member, ok := members[userID]; ok {
			return member, nil
		}
	}
	return nil, fmt.Errorf("member not found")
}

func (m *mockCampaignRepoForInvites) AddMember(_ context.Context, member *CampaignMember) error {
	if _, ok := m.members[member.CampaignID]; !ok {
		m.members[member.CampaignID] = make(map[string]*CampaignMember)
	}
	m.members[member.CampaignID][member.UserID] = member
	return nil
}

// Unused interface methods — required by CampaignRepository.
func (m *mockCampaignRepoForInvites) Create(context.Context, *Campaign) error { return nil }
func (m *mockCampaignRepoForInvites) FindBySlug(context.Context, string) (*Campaign, error) {
	return nil, nil
}
func (m *mockCampaignRepoForInvites) ListByUser(context.Context, string, ListOptions) ([]Campaign, int, error) {
	return nil, 0, nil
}
func (m *mockCampaignRepoForInvites) ListAll(context.Context, ListOptions) ([]Campaign, int, error) {
	return nil, 0, nil
}
func (m *mockCampaignRepoForInvites) SearchAll(context.Context, AdminSearchOptions) ([]Campaign, error) {
	return nil, nil
}
func (m *mockCampaignRepoForInvites) CountBySystem(context.Context, string) ([]SystemCount, error) {
	return nil, nil
}
func (m *mockCampaignRepoForInvites) ListPublic(context.Context, int) ([]Campaign, error) {
	return nil, nil
}
func (m *mockCampaignRepoForInvites) Update(context.Context, *Campaign) error { return nil }
func (m *mockCampaignRepoForInvites) UpdateDetails(context.Context, string, *string, *string, *bool, patch.Field[string]) error {
	return nil
}
func (m *mockCampaignRepoForInvites) MoveToTrash(context.Context, string, string, string, time.Time) error {
	return nil
}
func (m *mockCampaignRepoForInvites) RestoreFromTrash(context.Context, string) error { return nil }
func (m *mockCampaignRepoForInvites) ListTrashed(context.Context) ([]TrashedCampaign, error) {
	return nil, nil
}
func (m *mockCampaignRepoForInvites) ListPurgeDue(context.Context, time.Time, bool) ([]string, error) {
	return nil, nil
}
func (m *mockCampaignRepoForInvites) ClaimForPurge(context.Context, string, time.Time, time.Time) (bool, error) {
	return true, nil
}
func (m *mockCampaignRepoForInvites) PurgeTrashed(context.Context, string) error { return nil }
func (m *mockCampaignRepoForInvites) SlugExists(context.Context, string) (bool, error) {
	return false, nil
}
func (m *mockCampaignRepoForInvites) CountAll(context.Context) (int, error) { return 0, nil }
func (m *mockCampaignRepoForInvites) RemoveMember(context.Context, string, string) error {
	return nil
}
func (m *mockCampaignRepoForInvites) ListFirstMembers(context.Context, string, []string, int) ([]CampaignMember, error) {
	return nil, nil
}
func (m *mockCampaignRepoForInvites) ListMembers(context.Context, string) ([]CampaignMember, error) {
	return nil, nil
}
func (m *mockCampaignRepoForInvites) UpdateMemberRole(context.Context, string, string, Role) error {
	return nil
}
func (m *mockCampaignRepoForInvites) UpdateMemberCharacter(context.Context, string, string, *string) error {
	return nil
}
func (m *mockCampaignRepoForInvites) GetMemberNavPins(context.Context, string, string) ([]string, error) {
	return nil, nil
}
func (m *mockCampaignRepoForInvites) GetMemberLookPicks(context.Context, string, string) (map[string]string, error) {
	return nil, nil
}
func (m *mockCampaignRepoForInvites) SetMemberLookPick(context.Context, string, string, string, string) error {
	return nil
}
func (m *mockCampaignRepoForInvites) SetMemberNavPins(context.Context, string, string, []string) error {
	return nil
}
func (m *mockCampaignRepoForInvites) FindOwnerMember(context.Context, string) (*CampaignMember, error) {
	return nil, nil
}
func (m *mockCampaignRepoForInvites) CreateTransfer(context.Context, *OwnershipTransfer) error {
	return nil
}
func (m *mockCampaignRepoForInvites) FindTransferByToken(context.Context, string) (*OwnershipTransfer, error) {
	return nil, nil
}
func (m *mockCampaignRepoForInvites) FindTransferByCampaign(context.Context, string) (*OwnershipTransfer, error) {
	return nil, nil
}
func (m *mockCampaignRepoForInvites) DeleteTransfer(context.Context, string) error { return nil }
func (m *mockCampaignRepoForInvites) UpdateBackdropPath(context.Context, string, *string) error {
	return nil
}
func (m *mockCampaignRepoForInvites) UpdateSettings(context.Context, string, string) error {
	return nil
}
func (m *mockCampaignRepoForInvites) UpdateSettingsKeys(context.Context, string, map[string]json.RawMessage) error {
	return nil
}
func (m *mockCampaignRepoForInvites) UpdateSidebarConfig(context.Context, string, string) error {
	return nil
}
func (m *mockCampaignRepoForInvites) UpdateDashboardLayout(context.Context, string, *string) error {
	return nil
}
func (m *mockCampaignRepoForInvites) UpdateOwnerDashboardLayout(context.Context, string, *string) error {
	return nil
}
func (m *mockCampaignRepoForInvites) TransferOwnership(context.Context, string, string, string) error {
	return nil
}
func (m *mockCampaignRepoForInvites) OwnerPresence(context.Context, []string) (map[string]OwnerPresence, error) {
	return nil, nil
}
func (m *mockCampaignRepoForInvites) ForceTransferOwnership(context.Context, string, string) error {
	return nil
}
func (m *mockCampaignRepoForInvites) ArchiveCampaign(context.Context, string) error   { return nil }
func (m *mockCampaignRepoForInvites) UnarchiveCampaign(context.Context, string) error { return nil }
func (m *mockCampaignRepoForInvites) SetJoinCode(context.Context, string, string) error {
	return nil
}
func (m *mockCampaignRepoForInvites) ClearJoinCode(context.Context, string) error { return nil }
func (m *mockCampaignRepoForInvites) FindByJoinCode(context.Context, string) (*Campaign, error) {
	return nil, fmt.Errorf("not found")
}
func (m *mockCampaignRepoForInvites) CreateGroup(context.Context, string, string, *string) (*CampaignGroup, error) {
	return nil, nil
}
func (m *mockCampaignRepoForInvites) ListGroups(context.Context, string) ([]CampaignGroup, error) {
	return nil, nil
}
func (m *mockCampaignRepoForInvites) GetGroup(context.Context, int) (*CampaignGroup, error) {
	return nil, nil
}
func (m *mockCampaignRepoForInvites) UpdateGroup(context.Context, int, string, *string) error {
	return nil
}
func (m *mockCampaignRepoForInvites) DeleteGroup(context.Context, int) error            { return nil }
func (m *mockCampaignRepoForInvites) AddGroupMember(context.Context, int, string) error { return nil }
func (m *mockCampaignRepoForInvites) RemoveGroupMember(context.Context, int, string) error {
	return nil
}
func (m *mockCampaignRepoForInvites) ListGroupMembers(context.Context, int) ([]GroupMemberInfo, error) {
	return nil, nil
}

// --- Tests ---

func TestCreateInvite_Success(t *testing.T) {
	inviteRepo := newMockInviteRepo()
	campaignRepo := newMockCampaignRepoForInvites()
	svc := NewInviteService(inviteRepo, campaignRepo, nil, "http://localhost:3000")

	invite, err := svc.CreateInvite(context.Background(), "camp-1", "user-1", CreateInviteInput{
		Email: "player@example.com",
		Role:  "player",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if invite.Email != "player@example.com" {
		t.Errorf("expected email player@example.com, got %s", invite.Email)
	}
	if invite.Role != "player" {
		t.Errorf("expected role player, got %s", invite.Role)
	}
	if invite.CampaignID != "camp-1" {
		t.Errorf("expected campaign camp-1, got %s", invite.CampaignID)
	}
	if invite.Token == "" {
		t.Error("expected non-empty token")
	}
}

func TestCreateInvite_InvalidRole(t *testing.T) {
	inviteRepo := newMockInviteRepo()
	campaignRepo := newMockCampaignRepoForInvites()
	svc := NewInviteService(inviteRepo, campaignRepo, nil, "http://localhost:3000")

	_, err := svc.CreateInvite(context.Background(), "camp-1", "user-1", CreateInviteInput{
		Email: "player@example.com",
		Role:  "owner",
	})
	if err == nil {
		t.Fatal("expected error for invalid role")
	}
}

func TestCreateInvite_EmptyEmail(t *testing.T) {
	inviteRepo := newMockInviteRepo()
	campaignRepo := newMockCampaignRepoForInvites()
	svc := NewInviteService(inviteRepo, campaignRepo, nil, "http://localhost:3000")

	_, err := svc.CreateInvite(context.Background(), "camp-1", "user-1", CreateInviteInput{
		Email: "",
		Role:  "player",
	})
	if err == nil {
		t.Fatal("expected error for empty email")
	}
}

func TestCreateInvite_DuplicatePending(t *testing.T) {
	inviteRepo := newMockInviteRepo()
	campaignRepo := newMockCampaignRepoForInvites()
	svc := NewInviteService(inviteRepo, campaignRepo, nil, "http://localhost:3000")

	// Create first invite.
	_, err := svc.CreateInvite(context.Background(), "camp-1", "user-1", CreateInviteInput{
		Email: "player@example.com",
		Role:  "player",
	})
	if err != nil {
		t.Fatalf("first invite failed: %v", err)
	}

	// Try duplicate.
	_, err = svc.CreateInvite(context.Background(), "camp-1", "user-1", CreateInviteInput{
		Email: "player@example.com",
		Role:  "player",
	})
	if err == nil {
		t.Fatal("expected error for duplicate invite")
	}
}

func TestAcceptInvite_Success(t *testing.T) {
	inviteRepo := newMockInviteRepo()
	campaignRepo := newMockCampaignRepoForInvites()
	svc := NewInviteService(inviteRepo, campaignRepo, nil, "http://localhost:3000")

	// Create invite.
	invite, _ := svc.CreateInvite(context.Background(), "camp-1", "user-1", CreateInviteInput{
		Email: "player@example.com",
		Role:  "scribe",
	})

	// Accept.
	accepted, err := svc.AcceptInvite(context.Background(), invite.Token, "user-2")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if accepted.CampaignID != "camp-1" {
		t.Errorf("expected campaign camp-1, got %s", accepted.CampaignID)
	}

	// Verify member was added.
	member, err := campaignRepo.FindMember(context.Background(), "camp-1", "user-2")
	if err != nil {
		t.Fatalf("member not found: %v", err)
	}
	if member.Role != RoleScribe {
		t.Errorf("expected role scribe, got %s", member.Role.String())
	}
}

// One link adds one person: a second person opening the same link is told
// it has been used, and is not added.
func TestAcceptInvite_SecondPersonIsRefused(t *testing.T) {
	inviteRepo := newMockInviteRepo()
	campaignRepo := newMockCampaignRepoForInvites()
	svc := NewInviteService(inviteRepo, campaignRepo, nil, "http://localhost:3000")
	invite, _ := svc.CreateInvite(context.Background(), "camp-1", "user-1", CreateInviteInput{
		Email: "player@example.com",
		Role:  "player",
	})
	if _, err := svc.AcceptInvite(context.Background(), invite.Token, "user-2"); err != nil {
		t.Fatalf("first accept: %v", err)
	}
	if _, err := svc.AcceptInvite(context.Background(), invite.Token, "user-3"); err == nil {
		t.Fatal("a second person accepted the same link")
	}
	if _, err := campaignRepo.FindMember(context.Background(), "camp-1", "user-3"); err == nil {
		t.Fatal("the second person was added")
	}
}

func TestAcceptInvite_Expired(t *testing.T) {
	inviteRepo := newMockInviteRepo()
	campaignRepo := newMockCampaignRepoForInvites()
	svc := NewInviteService(inviteRepo, campaignRepo, nil, "http://localhost:3000")

	// Create invite and manually expire it.
	invite, _ := svc.CreateInvite(context.Background(), "camp-1", "user-1", CreateInviteInput{
		Email: "player@example.com",
		Role:  "player",
	})
	// Set expiry to the past.
	inviteRepo.invites[invite.ID].ExpiresAt = time.Now().UTC().Add(-time.Hour)

	_, err := svc.AcceptInvite(context.Background(), invite.Token, "user-2")
	if err == nil {
		t.Fatal("expected error for expired invite")
	}
}

func TestAcceptInvite_AlreadyAccepted(t *testing.T) {
	inviteRepo := newMockInviteRepo()
	campaignRepo := newMockCampaignRepoForInvites()
	svc := NewInviteService(inviteRepo, campaignRepo, nil, "http://localhost:3000")

	invite, _ := svc.CreateInvite(context.Background(), "camp-1", "user-1", CreateInviteInput{
		Email: "player@example.com",
		Role:  "player",
	})

	// Accept once.
	_, _ = svc.AcceptInvite(context.Background(), invite.Token, "user-2")

	// Try again.
	_, err := svc.AcceptInvite(context.Background(), invite.Token, "user-3")
	if err == nil {
		t.Fatal("expected error for already accepted invite")
	}
}

func TestRevokeInvite(t *testing.T) {
	inviteRepo := newMockInviteRepo()
	campaignRepo := newMockCampaignRepoForInvites()
	svc := NewInviteService(inviteRepo, campaignRepo, nil, "http://localhost:3000")

	invite, _ := svc.CreateInvite(context.Background(), "camp-1", "user-1", CreateInviteInput{
		Email: "player@example.com",
		Role:  "player",
	})

	err := svc.RevokeInvite(context.Background(), "camp-1", invite.ID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify it's gone.
	invites, _ := svc.ListInvites(context.Background(), "camp-1")
	if len(invites) != 0 {
		t.Errorf("expected 0 invites after revoke, got %d", len(invites))
	}
}

func TestRevokeInvite_ScopedToCampaign(t *testing.T) {
	tests := []struct {
		name       string
		campaignID string
		inviteID   func(*Invite) string
		wantStatus int // 0 = revoked
		wantLeft   int
	}{
		{"own campaign", "camp-1", func(i *Invite) string { return i.ID }, 0, 0},
		{"another campaign's invite", "camp-2", func(i *Invite) string { return i.ID }, http.StatusNotFound, 1},
		{"unknown invite", "camp-1", func(*Invite) string { return "nope" }, http.StatusNotFound, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := NewInviteService(newMockInviteRepo(), newMockCampaignRepoForInvites(), nil, "http://localhost:3000")
			invite, _ := svc.CreateInvite(context.Background(), "camp-1", "user-1", CreateInviteInput{Email: "p@example.com", Role: "player"})

			err := svc.RevokeInvite(context.Background(), tt.campaignID, tt.inviteID(invite))
			if tt.wantStatus == 0 {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
			} else if !isHTTPStatus(err, tt.wantStatus) {
				t.Fatalf("err = %v, want status %d", err, tt.wantStatus)
			}
			left, _ := svc.ListInvites(context.Background(), "camp-1")
			if len(left) != tt.wantLeft {
				t.Errorf("invites left = %d, want %d", len(left), tt.wantLeft)
			}
		})
	}
}

func isHTTPStatus(err error, code int) bool {
	var ae *apperror.AppError
	return errors.As(err, &ae) && ae.Code == code
}

func TestListInvites(t *testing.T) {
	inviteRepo := newMockInviteRepo()
	campaignRepo := newMockCampaignRepoForInvites()
	svc := NewInviteService(inviteRepo, campaignRepo, nil, "http://localhost:3000")

	_, _ = svc.CreateInvite(context.Background(), "camp-1", "user-1", CreateInviteInput{
		Email: "p1@example.com", Role: "player",
	})
	_, _ = svc.CreateInvite(context.Background(), "camp-1", "user-1", CreateInviteInput{
		Email: "p2@example.com", Role: "scribe",
	})

	invites, err := svc.ListInvites(context.Background(), "camp-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(invites) != 2 {
		t.Errorf("expected 2 invites, got %d", len(invites))
	}
}

func TestCreateInvite_DefaultsToPlayer(t *testing.T) {
	inviteRepo := newMockInviteRepo()
	campaignRepo := newMockCampaignRepoForInvites()
	svc := NewInviteService(inviteRepo, campaignRepo, nil, "http://localhost:3000")

	invite, err := svc.CreateInvite(context.Background(), "camp-1", "user-1", CreateInviteInput{
		Email: "player@example.com",
		Role:  "",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if invite.Role != "player" {
		t.Errorf("expected role player (default), got %s", invite.Role)
	}
}

func (m *mockCampaignRepoForInvites) DeleteTransfersInvolving(context.Context, string) error {
	return nil
}
func (m *mockCampaignRepoForInvites) DeletePendingInvites(context.Context, string, string) error {
	return nil
}
func (m *mockCampaignRepoForInvites) DeleteTransfersInvolvingInCampaign(context.Context, string, string) error {
	return nil
}

func (m *mockCampaignRepoForInvites) ListOwnedByUser(context.Context, string) ([]OwnedCampaign, error) {
	return nil, nil
}

func (m *mockCampaignRepoForInvites) ListMemberCampaignIDs(context.Context, string) ([]string, error) {
	return nil, nil
}

func TestCreateInvite_RejectsUnsafeAddresses(t *testing.T) {
	for _, email := range []string{
		"a@b.com\r\nBcc: x@y.com",
		"Name <a@b.com>",
		"a@b.com, c@d.com",
		"not an address",
	} {
		svc := &inviteService{}
		if _, err := svc.CreateInvite(context.Background(), "camp-1", "u1", CreateInviteInput{Email: email, Role: "player"}); err == nil {
			t.Errorf("%q was accepted", email)
		}
	}
}

func (m *mockCampaignRepoForInvites) ListOwnedMembershipIDs(context.Context, string) ([]string, error) {
	return nil, nil
}
