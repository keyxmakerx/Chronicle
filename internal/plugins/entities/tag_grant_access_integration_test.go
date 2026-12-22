package entities

import (
	"context"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// The page's settings tell its owner it is "also visible to Players via" a
// tag, so whoever the lists show the page to can open it, and nobody else.
// Sharing by tag never lets anyone edit.
func TestTagGrantOpensThePageItLists_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}
	db := openTestDB(t)
	ctx := context.Background()
	repo := NewEntityRepository(db)
	svc := &entityService{entities: repo, types: NewEntityTypeRepository(db), permissions: NewEntityPermissionRepository(db)}
	owner, friend, camp := testUUID(t), testUUID(t), testUUID(t)
	for _, u := range []string{owner, friend} {
		mustExec(t, db, `INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, 'TG', 'x')`, u, "tg-"+u+"@example.test")
	}
	mustExec(t, db, `INSERT INTO campaigns (id, name, slug, created_by) VALUES (?, 'TG', ?, ?)`, camp, "tg-"+camp[:8], owner)
	t.Cleanup(func() {
		mustExec(t, db, `DELETE FROM campaigns WHERE id = ?`, camp)
		mustExec(t, db, `DELETE FROM users WHERE id IN (?, ?)`, owner, friend)
	})
	category := func(preset any) int {
		res, err := db.Exec(`INSERT INTO entity_types (campaign_id, slug, name, name_plural, preset_category) VALUES (?, ?, 'NPC', 'NPCs', ?)`, camp, "tg-"+testUUID(t)[:8], preset)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := res.LastInsertId()
		return int(id)
	}
	people, adventures := category(nil), category("adventures")
	page := func(typeID int, visibility string, private bool, subject, who string) string {
		now := time.Now().UTC()
		e := &Entity{ID: testUUID(t), CampaignID: camp, EntityTypeID: typeID, Name: "Vane", Slug: "tg-" + testUUID(t)[:8], IsPrivate: private,
			FieldsData: map[string]any{}, CreatedBy: owner, CreatedAt: now, UpdatedAt: now}
		if err := repo.Create(ctx, e); err != nil {
			t.Fatal(err)
		}
		mustExec(t, db, `UPDATE entities SET visibility = ? WHERE id = ?`, visibility, e.ID)
		if subject != "" {
			res, err := db.Exec(`INSERT INTO tags (campaign_id, name, slug) VALUES (?, 'Revealed', ?)`, camp, "tg-"+testUUID(t)[:8])
			if err != nil {
				t.Fatal(err)
			}
			tag, _ := res.LastInsertId()
			mustExec(t, db, `INSERT INTO entity_tags (entity_id, tag_id) VALUES (?, ?)`, e.ID, tag)
			mustExec(t, db, `INSERT INTO tag_permissions (tag_id, subject_type, subject_id, created_by) VALUES (?, ?, ?, ?)`, tag, subject, who, owner)
		}
		return e.ID
	}
	shared := page(people, "default", false, "", "")
	mustExec(t, db, `UPDATE entities SET visibility = 'custom' WHERE id = ?`, shared)
	mustExec(t, db, `INSERT INTO entity_permissions (entity_id, subject_type, subject_id, permission) VALUES (?, 'public', '', 'view')`, shared)

	tests := []struct {
		name, id string
		role     int
		user     string
		view     bool
	}{
		{"private, tag shared with players, a player", page(people, "default", true, "role", "1"), permissions.RolePlayer, friend, true},
		{"private, tag shared with players, a visitor", page(people, "default", true, "role", "1"), permissions.RoleNone, "", false},
		{"private, tag shared with this person", page(people, "default", true, "user", friend), permissions.RolePlayer, friend, true},
		{"private, tag shared with someone else", page(people, "default", true, "user", owner), permissions.RolePlayer, friend, false},
		{"shared with chosen people, and by tag", page(people, "custom", false, "role", "1"), permissions.RolePlayer, friend, true},
		{"private, tag shared, a scribe", page(people, "default", true, "role", "1"), permissions.RoleScribe, friend, true},
		{"private, no tag", page(people, "default", true, "", ""), permissions.RoleScribe, friend, false},
		{"a DM-only category's page, tag shared", page(adventures, "default", true, "role", "1"), permissions.RolePlayer, friend, false},
		{"shared with everyone, a visitor", shared, permissions.RoleNone, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ep, err := svc.CheckEntityAccess(ctx, tt.id, tt.role, tt.user)
			if err != nil {
				t.Fatal(err)
			}
			listed, err := repo.FilterViewableEntityIDs(ctx, camp, []string{tt.id}, tt.role, tt.user)
			if err != nil {
				t.Fatal(err)
			}
			if ep.CanView != tt.view || listed[tt.id] != tt.view || ep.CanEdit {
				t.Errorf("opens %v, listed %v, edits %v; want %v, %v, false", ep.CanView, listed[tt.id], ep.CanEdit, tt.view, tt.view)
			}
		})
	}
}
