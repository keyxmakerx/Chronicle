package campaigns

import (
	"context"
	"testing"
)

// The faces on My campaigns come from one query for every card: the owner
// first, at most the asked number each, and only from campaigns the viewer
// belongs to. Skipped under -short; same database setup as
// TestNavPins_Integration.
func TestFirstMembers_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}
	db := openNavPinsTestDB(t)
	ctx := context.Background()
	svc := NewCampaignService(NewCampaignRepository(db), &mockUserFinder{}, nil, nil, "http://localhost")

	names := []string{"Zed", "Abe", "Bea", "Cal"}
	users := make([]string, len(names))
	for i, n := range names {
		users[i] = navPinsUUID(t)
		navPinsExec(t, db, `INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, ?, 'x')`,
			users[i], "faces-"+users[i]+"@example.test", n)
	}
	mine, theirs := navPinsUUID(t), navPinsUUID(t)
	for _, id := range []string{mine, theirs} {
		navPinsExec(t, db, `INSERT INTO campaigns (id, name, slug, created_by) VALUES (?, 'Faces', ?, ?)`,
			id, "faces-"+id[:8], users[0])
	}
	defer func() {
		navPinsExec(t, db, `DELETE FROM campaigns WHERE id IN (?, ?)`, mine, theirs)
		for _, u := range users {
			navPinsExec(t, db, `DELETE FROM users WHERE id = ?`, u)
		}
	}()
	for i, u := range users {
		role := "player"
		if i == 0 {
			role = "owner"
		}
		navPinsExec(t, db, `INSERT INTO campaign_members (campaign_id, user_id, role) VALUES (?, ?, ?)`, mine, u, role)
	}
	navPinsExec(t, db, `INSERT INTO campaign_members (campaign_id, user_id, role) VALUES (?, ?, 'owner')`, theirs, users[0])

	got, err := svc.FirstMembers(ctx, users[1], []string{mine, theirs}, 3)
	if err != nil {
		t.Fatalf("FirstMembers: %v", err)
	}
	if len(got[theirs]) != 0 {
		t.Errorf("a campaign the viewer is not in gave %d faces", len(got[theirs]))
	}
	want := []string{"Zed", "Abe", "Bea"}
	if len(got[mine]) != len(want) {
		t.Fatalf("faces = %+v, want %v", got[mine], want)
	}
	for i, m := range got[mine] {
		if m.DisplayName != want[i] {
			t.Errorf("face %d = %q, want %q", i, m.DisplayName, want[i])
		}
		if m.Email != "" {
			t.Error("a face carries the member's address")
		}
	}
	if none, err := svc.FirstMembers(ctx, users[1], nil, 3); err != nil || len(none) != 0 {
		t.Errorf("no campaigns = %v, %v", none, err)
	}
}
