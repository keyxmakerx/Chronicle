package entities

import (
	"context"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// A page written long ago and shown to players since reads as revealed, for
// the players who may now open it and no one else; an ordinary save of a
// page players could always see records no reveal.
func TestPagesRevealed_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}
	db := openTestDB(t)
	defer db.Close()
	ctx := context.Background()

	owner, bea, cal, camp := testUUID(t), testUUID(t), testUUID(t), testUUID(t)
	for _, u := range []string{owner, bea, cal} {
		mustExec(t, db, `INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, ?, ?)`, u, "rev-"+u+"@example.test", "Rev", "x")
	}
	mustExec(t, db, `INSERT INTO campaigns (id, name, slug, created_by) VALUES (?, ?, ?, ?)`, camp, "Rev", "rev-"+camp[:8], owner)
	defer func() {
		mustExec(t, db, `DELETE FROM campaigns WHERE id = ?`, camp)
		mustExec(t, db, `DELETE FROM users WHERE id IN (?, ?, ?)`, owner, bea, cal)
	}()
	res, err := db.ExecContext(ctx, `INSERT INTO entity_types (campaign_id, slug, name, name_plural) VALUES (?, 'place', 'Place', 'Places')`, camp)
	if err != nil {
		t.Fatal(err)
	}
	typ, _ := res.LastInsertId()
	old := time.Now().UTC().Add(-30 * 24 * time.Hour)
	page := func(name string, private bool) string {
		id := testUUID(t)
		mustExec(t, db, `INSERT INTO entities (id, campaign_id, entity_type_id, name, slug, is_private, visibility, created_by, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, 'default', ?, ?, ?)`, id, camp, typ, name, "r-"+id[:8], private, owner, old, old)
		return id
	}
	mines, vault, open, cult := page("The Salt Mines", true), page("Vault", true), page("Harbour", false), page("Cult", true)

	repo := NewEntityRepository(db)
	perms := NewEntityPermissionRepository(db)
	cutoff := time.Now().UTC().Add(-time.Minute)

	// Revealed to everyone with the reveal toggle.
	if err := repo.UpdatePrivate(ctx, mines, false); err != nil {
		t.Fatal(err)
	}
	// Shown to Cal alone.
	if err := perms.SetPermissions(ctx, vault, []PermissionGrant{{SubjectType: SubjectUser, SubjectID: cal, Permission: PermView}}); err != nil {
		t.Fatal(err)
	}
	if err := perms.UpdateVisibility(ctx, vault, VisibilityCustom); err != nil {
		t.Fatal(err)
	}
	// An ordinary save of a page that was always visible.
	e, err := repo.FindByID(ctx, open)
	if err != nil {
		t.Fatal(err)
	}
	e.UpdatedAt = time.Now().UTC()
	if err := repo.Update(ctx, e); err != nil {
		t.Fatal(err)
	}
	// A save that keeps a private page private.
	c, err := repo.FindByID(ctx, cult)
	if err != nil {
		t.Fatal(err)
	}
	c.UpdatedAt = time.Now().UTC()
	if err := repo.Update(ctx, c); err != nil {
		t.Fatal(err)
	}

	r := NewPagesSinceReader(db)
	names := func(p PagesSince) []string {
		var out []string
		for _, n := range p.Newest {
			out = append(out, n.Name)
		}
		return out
	}
	for _, tt := range []struct {
		who  string
		uid  string
		want []string
	}{
		{"Bea sees only the page shown to everyone", bea, []string{"The Salt Mines"}},
		{"Cal also sees the page shown to Cal", cal, []string{"Vault", "The Salt Mines"}},
	} {
		got, err := r.Revealed(ctx, camp, cutoff, int(permissions.RolePlayer), tt.uid, 5)
		if err != nil {
			t.Fatal(err)
		}
		if got.Count != len(tt.want) || len(names(got)) != len(tt.want) {
			t.Errorf("%s: got %d %v, want %v", tt.who, got.Count, names(got), tt.want)
			continue
		}
		seen := map[string]bool{}
		for _, n := range names(got) {
			seen[n] = true
		}
		for _, w := range tt.want {
			if !seen[w] {
				t.Errorf("%s: %q missing from %v", tt.who, w, names(got))
			}
		}
	}
	// Adding Bea to a page Cal already had, or opening to everyone a page
	// every player could already see, tells no one it is new.
	shared, everyone := page("Shared map", false), page("Notice board", false)
	mustExec(t, db, `UPDATE entities SET visibility = 'custom' WHERE id IN (?, ?)`, shared, everyone)
	mustExec(t, db, `INSERT INTO entity_permissions (entity_id, subject_type, subject_id, permission) VALUES (?, 'user', ?, 'view'), (?, 'role', '1', 'view')`, shared, cal, everyone)
	if err := perms.SetPermissions(ctx, shared, []PermissionGrant{{SubjectType: SubjectUser, SubjectID: cal, Permission: PermView}, {SubjectType: SubjectUser, SubjectID: bea, Permission: PermView}}); err != nil {
		t.Fatal(err)
	}
	if err := perms.UpdateVisibility(ctx, everyone, VisibilityDefault); err != nil {
		t.Fatal(err)
	}
	var stamped int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM entities WHERE id IN (?, ?) AND revealed_at IS NOT NULL`, shared, everyone).Scan(&stamped); err != nil {
		t.Fatal(err)
	}
	if stamped != 0 {
		t.Errorf("%d pages players already had were stamped as revealed", stamped)
	}

	// A page written after the cut-off is new, not revealed, even if shown.
	fresh := testUUID(t)
	now := time.Now().UTC()
	mustExec(t, db, `INSERT INTO entities (id, campaign_id, entity_type_id, name, slug, is_private, visibility, created_by, created_at, updated_at)
		VALUES (?, ?, ?, 'Fresh', ?, 1, 'default', ?, ?, ?)`, fresh, camp, typ, "r-"+fresh[:8], owner, now, now)
	if err := repo.UpdatePrivate(ctx, fresh, false); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.Revealed(ctx, camp, cutoff, int(permissions.RolePlayer), bea, 5); got.Count != 1 {
		t.Errorf("a fresh page counted as revealed: %v", names(got))
	}
}
