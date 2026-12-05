package campaigns

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// The player group table and repository on a real database: the unique name
// ignoring case, the per-campaign limit, scoping to the campaign, cascade on
// campaign delete, and members who left being skipped on resolve. Skipped
// under -short; same database setup as TestNavPins_Integration.
func TestPlayerGroups_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}
	db := openNavPinsTestDB(t)
	ctx := context.Background()
	repo := NewPlayerGroupRepository(db)
	camps := NewCampaignRepository(db)
	svc := NewPlayerGroupService(repo, camps)

	owner, wren, mira, c1, c2 := navPinsUUID(t), navPinsUUID(t), navPinsUUID(t), navPinsUUID(t), navPinsUUID(t)
	for _, u := range []string{owner, wren, mira} {
		navPinsExec(t, db, `INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, ?, ?)`,
			u, "pg-"+u+"@example.test", "Group Int", "x")
	}
	for i, c := range []string{c1, c2} {
		navPinsExec(t, db, `INSERT INTO campaigns (id, name, slug, created_by) VALUES (?, ?, ?, ?)`,
			c, "Groups Int", "pg-"+c[:8]+string(rune('a'+i)), owner)
	}
	navPinsExec(t, db, `INSERT INTO campaign_members (campaign_id, user_id, role) VALUES (?, ?, 'owner'), (?, ?, 'player'), (?, ?, 'player')`,
		c1, owner, c1, wren, c1, mira)
	navPinsExec(t, db, `INSERT INTO campaign_members (campaign_id, user_id, role) VALUES (?, ?, 'owner')`, c2, owner)
	defer func() {
		navPinsExec(t, db, `DELETE FROM campaigns WHERE id IN (?, ?)`, c1, c2)
		navPinsExec(t, db, `DELETE FROM users WHERE id IN (?, ?, ?)`, owner, wren, mira)
	}()

	g, err := svc.Create(ctx, c1, true, CreatePlayerGroupInput{Name: "The Salt Crew", UserIDs: []string{wren, mira}})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if !slices.Equal(g.UserIDs, []string{wren, mira}) || g.CreatedAt.IsZero() {
		t.Fatalf("created = %+v", g)
	}

	// Names are unique per campaign without regard to case, and per campaign only.
	_, err = svc.Create(ctx, c1, true, CreatePlayerGroupInput{Name: "the salt CREW"})
	assertAppError(t, err, 409)
	if _, err := svc.Create(ctx, c2, true, CreatePlayerGroupInput{Name: "The Salt Crew"}); err != nil {
		t.Errorf("same name in another campaign: %v", err)
	}
	other, err := svc.Create(ctx, c1, true, CreatePlayerGroupInput{Name: "Other"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.Rename(ctx, c1, true, other.ID, "THE SALT CREW")
	assertAppError(t, err, 409)

	// A partial update changes only what it names, in the database too.
	got, err := svc.Rename(ctx, c1, true, g.ID, "Salt Crew")
	if err != nil || got.Name != "Salt Crew" || !slices.Equal(got.UserIDs, []string{wren, mira}) {
		t.Fatalf("rename = %+v, %v", got, err)
	}
	got, err = svc.SetMembers(ctx, c1, true, g.ID, []string{mira})
	if err != nil || got.Name != "Salt Crew" || !slices.Equal(got.UserIDs, []string{mira}) {
		t.Fatalf("set members = %+v, %v", got, err)
	}
	if _, err := svc.SetMembers(ctx, c1, true, g.ID, nil); err != nil {
		t.Fatalf("emptying: %v", err)
	}
	list, err := svc.List(ctx, c1, true)
	if err != nil || len(list) != 2 || list[0].Name != "Other" || list[1].UserIDs == nil || len(list[1].UserIDs) != 0 {
		t.Fatalf("list = %+v, %v", list, err)
	}

	// Another campaign's group is not found through this one.
	theirs, _ := repo.List(ctx, c2)
	assertAppError(t, svc.Delete(ctx, c1, true, theirs[0].ID), 404)
	_, err = svc.Rename(ctx, c1, true, theirs[0].ID, "Mine")
	assertAppError(t, err, 404)
	if _, found, _ := svc.ResolveMembers(ctx, c1, theirs[0].ID); found {
		t.Error("resolved another campaign's group")
	}

	// A member who leaves is skipped when the group resolves, and counts again
	// if they return, because the stored list is untouched.
	if _, err := svc.SetMembers(ctx, c1, true, g.ID, []string{wren, mira}); err != nil {
		t.Fatal(err)
	}
	navPinsExec(t, db, `DELETE FROM campaign_members WHERE campaign_id = ? AND user_id = ?`, c1, wren)
	ids, found, err := svc.ResolveMembers(ctx, c1, g.ID)
	if err != nil || !found || !slices.Equal(ids, []string{mira}) {
		t.Errorf("after wren left: %v %v %v", ids, found, err)
	}
	navPinsExec(t, db, `INSERT INTO campaign_members (campaign_id, user_id, role) VALUES (?, ?, 'player')`, c1, wren)
	if ids, _, _ = svc.ResolveMembers(ctx, c1, g.ID); !slices.Equal(ids, []string{wren, mira}) {
		t.Errorf("after wren rejoined: %v", ids)
	}

	// The limit is enforced by the insert itself.
	for i := len(list); i < maxPlayerGroups; i++ {
		if _, err := svc.Create(ctx, c1, true, CreatePlayerGroupInput{Name: "fill " + strings.Repeat("x", i)}); err != nil {
			t.Fatalf("filling to the limit (%d): %v", i, err)
		}
	}
	_, err = svc.Create(ctx, c1, true, CreatePlayerGroupInput{Name: "one more"})
	assertAppError(t, err, 400)

	if err := svc.Delete(ctx, c1, true, g.ID); err != nil {
		t.Fatal(err)
	}
	assertAppError(t, svc.Delete(ctx, c1, true, g.ID), 404)

	// Deleting a campaign takes its groups with it.
	navPinsExec(t, db, `DELETE FROM campaigns WHERE id = ?`, c2)
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM campaign_player_groups WHERE campaign_id = ?`, c2).Scan(&n); err != nil || n != 0 {
		t.Errorf("groups left after the campaign was deleted: %d, %v", n, err)
	}
}
