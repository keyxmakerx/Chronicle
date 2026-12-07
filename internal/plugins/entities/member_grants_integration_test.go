package entities

import (
	"context"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// A page or tag shared with someone by name stops reaching them once they
// are no longer a member: removal drops their grants in that campaign only,
// and the boot prune drops grants left by earlier removals while keeping
// members' grants.
func TestMemberGrants_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}
	db := openTestDB(t)
	ctx := context.Background()
	repo := NewEntityRepository(db)

	owner, kept, removed, stale := testUUID(t), testUUID(t), testUUID(t), testUUID(t)
	camp, other := testUUID(t), testUUID(t)
	for _, u := range []string{owner, kept, removed, stale} {
		mustExec(t, db, `INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, ?, 'x')`, u, "mg-"+u+"@example.test", "MG")
	}
	t.Cleanup(func() {
		mustExec(t, db, `DELETE FROM campaigns WHERE id IN (?, ?)`, camp, other)
		mustExec(t, db, `DELETE FROM users WHERE id IN (?, ?, ?, ?)`, owner, kept, removed, stale)
	})
	now := time.Now().UTC()
	page := func(c string) (string, int64) {
		mustExec(t, db, `INSERT IGNORE INTO campaigns (id, name, slug, created_by) VALUES (?, 'MG', ?, ?)`, c, "mg-"+c[:8], owner)
		res, err := db.Exec(`INSERT INTO entity_types (campaign_id, slug, name, name_plural) VALUES (?, ?, 'NPC', 'NPCs')`, c, "mg-"+testUUID(t)[:8])
		if err != nil {
			t.Fatal(err)
		}
		et, _ := res.LastInsertId()
		e := &Entity{ID: testUUID(t), CampaignID: c, EntityTypeID: int(et), Name: "Secret", Slug: "mg-" + testUUID(t)[:8],
			FieldsData: map[string]any{}, CreatedBy: owner, CreatedAt: now, UpdatedAt: now}
		if err := repo.Create(ctx, e); err != nil {
			t.Fatal(err)
		}
		mustExec(t, db, `UPDATE entities SET visibility = 'custom' WHERE id = ?`, e.ID)
		res, err = db.Exec(`INSERT INTO tags (campaign_id, name, slug) VALUES (?, 'Cult', ?)`, c, "mg-"+testUUID(t)[:8])
		if err != nil {
			t.Fatal(err)
		}
		tag, _ := res.LastInsertId()
		return e.ID, tag
	}
	p1, tag1 := page(camp)
	p2, _ := page(other)
	for _, u := range []string{kept, removed} {
		mustExec(t, db, `INSERT INTO campaign_members (campaign_id, user_id, role) VALUES (?, ?, 'player')`, camp, u)
	}
	mustExec(t, db, `INSERT INTO campaign_members (campaign_id, user_id, role) VALUES (?, ?, 'player')`, other, removed)
	for _, u := range []string{kept, removed, stale} {
		mustExec(t, db, `INSERT INTO entity_permissions (entity_id, subject_type, subject_id, permission) VALUES (?, 'user', ?, 'view')`, p1, u)
		mustExec(t, db, `INSERT INTO tag_permissions (tag_id, subject_type, subject_id, created_by) VALUES (?, 'user', ?, ?)`, tag1, u, owner)
	}
	mustExec(t, db, `INSERT INTO entity_permissions (entity_id, subject_type, subject_id, permission) VALUES (?, 'user', ?, 'view')`, p2, removed)

	sees := func(u, id string) bool {
		t.Helper()
		got, err := repo.FilterViewableEntityIDs(ctx, camp, []string{id}, permissions.RoleNone, u)
		if err != nil {
			t.Fatal(err)
		}
		return got[id]
	}
	count := func(q string, args ...any) int {
		t.Helper()
		var n int
		if err := db.QueryRow(q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if !sees(removed, p1) {
		t.Fatal("setup: the grant should show the page")
	}

	// Removal: the membership goes, then the hook drops their grants here.
	mustExec(t, db, `DELETE FROM campaign_members WHERE campaign_id = ? AND user_id = ?`, camp, removed)
	g := NewMemberGrants(db)
	if err := g.DropInCampaign(ctx, camp, removed); err != nil {
		t.Fatal(err)
	}
	if sees(removed, p1) {
		t.Error("a removed member still sees a page shared with them by name")
	}
	if n := count(`SELECT COUNT(*) FROM tag_permissions WHERE tag_id = ? AND subject_id = ?`, tag1, removed); n != 0 {
		t.Errorf("a removed member's tag grant survived: %d", n)
	}
	if n := count(`SELECT COUNT(*) FROM entity_permissions WHERE entity_id = ? AND subject_id = ?`, p2, removed); n != 1 {
		t.Errorf("their grant in a campaign they're still in must stay, got %d", n)
	}

	// Boot prune: a grant to someone who was never cleaned up goes; members keep theirs.
	n, err := g.PruneNonMembers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n < 2 {
		t.Errorf("pruned %d rows, want at least the stale page and tag grants", n)
	}
	if sees(stale, p1) {
		t.Error("a grant left by an earlier removal still shows the page")
	}
	if !sees(kept, p1) || count(`SELECT COUNT(*) FROM tag_permissions WHERE tag_id = ? AND subject_id = ?`, tag1, kept) != 1 {
		t.Error("a current member's grants must stay")
	}
	if again, err := g.PruneNonMembers(ctx); err != nil || again != 0 {
		t.Errorf("a second prune removed %d (err %v), want 0", again, err)
	}
}
