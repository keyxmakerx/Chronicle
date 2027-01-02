package entities

import (
	"context"
	"fmt"
	"testing"
)

// TestHiddenNames_Integration: only a page that its own setting hides from
// everyone is listed, and only under a name that is its alone.
func TestHiddenNames_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}
	db := openTestDB(t)
	defer db.Close()
	ctx := context.Background()
	user, camp, other := testUUID(t), testUUID(t), testUUID(t)
	mustExec(t, db, `INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, 'H', 'x')`, user, "hid-"+user+"@example.test")
	types := map[string]int64{}
	for _, c := range []string{camp, other} {
		mustExec(t, db, `INSERT INTO campaigns (id, name, slug, created_by) VALUES (?, 'H', ?, ?)`, c, "hid-"+c[:8], user)
	}
	defer func() {
		mustExec(t, db, `DELETE FROM campaigns WHERE id IN (?, ?)`, camp, other)
		mustExec(t, db, `DELETE FROM users WHERE id = ?`, user)
	}()
	for key, v := range map[string][2]string{"place": {camp, ""}, "adventure": {camp, PresetCategoryAdventures}, "other": {other, ""}} {
		res, err := db.ExecContext(ctx, `INSERT INTO entity_types (campaign_id, slug, name, name_plural, preset_category) VALUES (?, ?, 'T', 'Ts', NULLIF(?, ''))`, v[0], key, v[1])
		if err != nil {
			t.Fatal(err)
		}
		types[key], _ = res.LastInsertId()
	}
	page := func(name, typ, visibility string, private bool) string {
		c, id := camp, testUUID(t)
		if typ == "other" {
			c = other
		}
		mustExec(t, db, `INSERT INTO entities (id, campaign_id, entity_type_id, name, slug, visibility, is_private, created_by, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, NOW(), NOW())`, id, c, types[typ], name, "p-"+id[:8], visibility, private, user)
		return id
	}
	page("Ilse", "place", "default", true)
	page("Ilse Varn", "place", "default", true)
	page("Open Inn", "place", "default", false)
	page("Shared With Some", "place", "custom", true)
	page("The Secret Act", "adventure", "default", true)
	page("Elsewhere", "other", "default", true)
	page("Io", "place", "default", true)
	page("Twin", "place", "default", true)
	page("Twin", "place", "default", false)
	mustExec(t, db, `UPDATE entities SET deleted_at = NOW() WHERE id = ?`, page("Gone", "place", "default", true))
	tagged := page("Opened By A Tag", "place", "default", true)
	res, err := db.ExecContext(ctx, `INSERT INTO tags (campaign_id, name, slug) VALUES (?, 'T', 't')`, camp)
	if err != nil {
		t.Fatal(err)
	}
	tag, _ := res.LastInsertId()
	mustExec(t, db, `INSERT INTO entity_tags (entity_id, tag_id, created_at) VALUES (?, ?, NOW())`, tagged, tag)
	mustExec(t, db, `INSERT INTO tag_permissions (tag_id, subject_type, subject_id, created_by) VALUES (?, 'role', '1', ?)`, tag, user)

	got, err := NewHiddenNames(db).HiddenNames(ctx, camp)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, n := range got {
		names = append(names, n.Name)
	}
	if want := "[Ilse Varn Ilse]"; fmt.Sprint(names) != want {
		t.Errorf("hidden names %v, want %s", names, want)
	}
}
