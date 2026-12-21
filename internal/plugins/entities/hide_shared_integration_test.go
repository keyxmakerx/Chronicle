package entities

import (
	"context"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// Hide takes a page from the people it was shared with, and Reveal gives it
// back to them alone, on the real rules: also when the people have left since
// or there never were any, and through a page save as well as the switch.
func TestHideShared_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}
	db := openTestDB(t)
	defer db.Close()
	ctx := context.Background()

	owner, bea, cal, camp := testUUID(t), testUUID(t), testUUID(t), testUUID(t)
	for _, u := range []string{owner, bea, cal} {
		mustExec(t, db, `INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, 'Hide', 'x')`, u, "hide-"+u+"@example.test")
	}
	mustExec(t, db, `INSERT INTO campaigns (id, name, slug, created_by) VALUES (?, 'Hide', ?, ?)`, camp, "hide-"+camp[:8], owner)
	defer func() {
		mustExec(t, db, `DELETE FROM campaigns WHERE id = ?`, camp)
		mustExec(t, db, `DELETE FROM users WHERE id IN (?, ?, ?)`, owner, bea, cal)
	}()
	res, err := db.ExecContext(ctx, `INSERT INTO entity_types (campaign_id, slug, name, name_plural) VALUES (?, 'npc', 'NPC', 'NPCs')`, camp)
	if err != nil {
		t.Fatal(err)
	}
	typ, _ := res.LastInsertId()
	svc := NewEntityService(NewEntityRepository(db), NewEntityTypeRepository(db), NewEntityPermissionRepository(db))
	// Shared pages here carry the private flag from before they were shared,
	// as every page shared from hidden does.
	page := func(people ...string) string {
		id := testUUID(t)
		mustExec(t, db, `INSERT INTO entities (id, campaign_id, entity_type_id, name, slug, is_private, visibility, created_by, created_at, updated_at)
			VALUES (?, ?, ?, 'Vosk', ?, 1, 'default', ?, NOW(), NOW())`, id, camp, typ, "h-"+id[:8], owner)
		grants := make([]PermissionGrant, 0, len(people))
		for _, p := range people {
			grants = append(grants, PermissionGrant{SubjectType: SubjectUser, SubjectID: p, Permission: PermView})
		}
		if err := svc.SetEntityPermissions(ctx, id, SetPermissionsInput{Visibility: VisibilityCustom, Permissions: grants}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	sees := func(id, user string) bool {
		t.Helper()
		m, err := svc.FilterViewableEntityIDs(ctx, camp, []string{id}, permissions.RolePlayer, user)
		if err != nil {
			t.Fatal(err)
		}
		a, err := svc.CheckEntityAccess(ctx, id, permissions.RolePlayer, user)
		if err != nil {
			t.Fatal(err)
		}
		if m[id] != a.CanView {
			t.Fatalf("list says %v and the page itself %v", m[id], a.CanView)
		}
		return a.CanView
	}
	check := func(when, id string, wantBea bool) {
		t.Helper()
		if got := sees(id, bea); got != wantBea {
			t.Errorf("%s: Bea sees the page = %v, want %v", when, got, wantBea)
		}
		if sees(id, cal) {
			t.Errorf("%s: Cal sees a page never shared with them", when)
		}
	}
	set := func(id string, private bool) {
		t.Helper()
		if err := svc.SetPrivateInCampaign(ctx, id, camp, private); err != nil {
			t.Fatal(err)
		}
	}

	vosk := page(bea)
	check("shared", vosk, true)
	set(vosk, true)
	check("hidden", vosk, false)
	set(vosk, true)
	set(vosk, false)
	check("shown again", vosk, true)
	if g, err := svc.GetEntityPermissions(ctx, vosk); err != nil || len(g) != 1 {
		t.Errorf("grants after hide and show = %+v (%v), want only Bea's", g, err)
	}

	set(vosk, true)
	no := false
	if _, err := svc.Update(ctx, vosk, UpdateEntityInput{Name: patch.Of("Vosk"), IsPrivate: &no}); err != nil {
		t.Fatal(err)
	}
	check("shown by a page save", vosk, true)

	copyOf := func(id string) string {
		c, err := svc.Clone(ctx, camp, owner, id)
		if err != nil {
			t.Fatal(err)
		}
		return c.ID
	}
	set(vosk, true)
	dup := copyOf(vosk)
	check("copy of a hidden page", dup, false)
	set(dup, false)
	check("copy shown", dup, true)

	byCard := page(bea)
	for range 2 {
		if err := svc.SetEntityPermissions(ctx, byCard, SetPermissionsInput{Visibility: VisibilityDefault, IsPrivate: true}); err != nil {
			t.Fatal(err)
		}
		check("made GM only", byCard, false)
	}
	set(byCard, false)
	check("GM only, then shown", byCard, true)

	taken := page(bea)
	set(taken, true)
	if err := svc.DropUserGrants(ctx, taken, []string{bea}); err != nil {
		t.Fatal(err)
	}
	set(taken, false)
	check("taken back while hidden", taken, false)

	nobody := page()
	set(nobody, true)
	set(nobody, false)
	check("shared with nobody", nobody, false)

	left := page(bea)
	set(left, true)
	if err := NewMemberGrants(db).DropInCampaign(ctx, camp, bea); err != nil {
		t.Fatal(err)
	}
	set(left, false)
	check("its one person left", left, false)
}
