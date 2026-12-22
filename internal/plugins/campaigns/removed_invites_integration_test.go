package campaigns

import (
	"context"
	"net/http"
	"testing"
)

// A removed person's unused invites go with them, an invite to another
// address does not let them back, and a new one sent to them does. Skipped
// under -short.
func TestRemovedMemberInvites_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}
	db := openNavPinsTestDB(t)
	ctx := context.Background()
	repo := NewCampaignRepository(db)
	svc := NewCampaignService(repo, &mockUserFinder{}, nil, nil, "http://localhost")
	invites := NewInviteService(NewInviteRepository(db), repo, nil, "http://localhost")

	owner, rex, campaignID := navPinsUUID(t), navPinsUUID(t), navPinsUUID(t)
	mail := func(id string) string { return "removed-" + id + "@example.test" }
	for _, u := range []string{owner, rex} {
		navPinsExec(t, db, `INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, 'R', 'x')`, u, mail(u))
	}
	navPinsExec(t, db, `INSERT INTO campaigns (id, name, slug, created_by) VALUES (?, 'Removed Int', ?, ?)`,
		campaignID, "removed-"+campaignID[:8], owner)
	navPinsExec(t, db, `INSERT INTO campaign_members (campaign_id, user_id, role) VALUES (?, ?, 'owner'), (?, ?, 'player')`,
		campaignID, owner, campaignID, rex)
	defer func() {
		navPinsExec(t, db, `DELETE FROM campaigns WHERE id = ?`, campaignID)
		navPinsExec(t, db, `DELETE FROM users WHERE id IN (?, ?)`, owner, rex)
	}()

	invite := func(email string) *Invite {
		t.Helper()
		inv, err := invites.CreateInvite(ctx, campaignID, owner, CreateInviteInput{Email: email, Role: "scribe"})
		if err != nil {
			t.Fatalf("CreateInvite(%s): %v", email, err)
		}
		return inv
	}
	old, other := invite(mail(rex)), invite("someone-else-"+rex+"@example.test")

	if err := svc.RemoveMember(ctx, campaignID, rex); err != nil {
		t.Fatalf("RemoveMember: %v", err)
	}
	if _, err := invites.AcceptInvite(ctx, old.Token, rex); err == nil {
		t.Error("the old invite still works")
	}
	_, err := invites.AcceptInvite(ctx, other.Token, rex)
	assertAppError(t, err, http.StatusForbidden)
	if _, err := repo.FindMember(ctx, campaignID, rex); err == nil {
		t.Fatal("the removed person is back in")
	}
	if _, err := invites.AcceptInvite(ctx, invite(mail(rex)).Token, rex); err != nil {
		t.Fatalf("a new invite sent to them: %v", err)
	}
}
