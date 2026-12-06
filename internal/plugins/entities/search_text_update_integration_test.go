package entities

import (
	"context"
	"strings"
	"testing"
	"time"
)

// A whole-page save (the page form, the sync API, AI Import) rebuilds the
// page's search text, so search stops matching and quoting words the save
// took away or hid in a secret block, and still finds the page by its field
// values.
func TestUpdate_RebuildsSearchText_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}
	db := openTestDB(t)
	ctx := context.Background()
	repo := NewEntityRepository(db)

	ownerID, campaignID := testUUID(t), testUUID(t)
	mustExec(t, db, `INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, ?, ?)`,
		ownerID, "search-upd-"+ownerID+"@example.test", "Search Update Test", "x")
	mustExec(t, db, `INSERT INTO campaigns (id, name, slug, created_by) VALUES (?, ?, ?, ?)`,
		campaignID, "Search Update Test", "search-upd-"+campaignID[:8], ownerID)
	t.Cleanup(func() {
		mustExec(t, db, `DELETE FROM campaigns WHERE id = ?`, campaignID)
		mustExec(t, db, `DELETE FROM users WHERE id = ?`, ownerID)
	})
	res, err := db.Exec(`INSERT INTO entity_types (campaign_id, slug, name, name_plural) VALUES (?,?,?,?)`,
		campaignID, "search-upd-npc", "NPC", "NPCs")
	if err != nil {
		t.Fatal(err)
	}
	typeID, _ := res.LastInsertId()

	now := time.Now().UTC()
	html := `<p>The ferryman smuggles moonstone.</p>`
	e := &Entity{ID: testUUID(t), CampaignID: campaignID, EntityTypeID: int(typeID), Name: "Ferryman",
		Slug: "ferryman-" + testUUID(t)[:6], EntryHTML: &html, FieldsData: map[string]any{"title": "Harbormaster"},
		CreatedBy: ownerID, CreatedAt: now, UpdatedAt: now}
	e.searchFields = map[string]any{"title": "Harbormaster"}
	if err := repo.Create(ctx, e); err != nil {
		t.Fatal(err)
	}

	hidden := `<p>The ferryman rows the dead.</p><p><span data-secret="true">He smuggles moonstone.</span></p>`
	e.EntryHTML = &hidden
	e.UpdatedAt = time.Now().UTC()
	if err := repo.Update(ctx, e); err != nil {
		t.Fatal(err)
	}
	var st string
	if err := db.QueryRow(`SELECT search_text FROM entities WHERE id = ?`, e.ID).Scan(&st); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(st, "moonstone") {
		t.Errorf("search text still holds words now inside a secret block: %q", st)
	}
	if !strings.Contains(st, "rows the dead") || !strings.Contains(st, "Harbormaster") {
		t.Errorf("search text lost the page's visible words or field values: %q", st)
	}
}

// The service hands Update the page's searchable field values, leaving out
// GM-only ones, so the rebuilt search text keeps the fields players may see.
func TestServiceUpdate_PassesSearchFields(t *testing.T) {
	stored := &Entity{ID: "e1", CampaignID: "camp-1", EntityTypeID: 7, Name: "Ferryman",
		FieldsData: map[string]any{"title": "Harbormaster", "gm_notes": "spy"}}
	var got map[string]any
	repo := &mockEntityRepo{
		findByIDFn: func(_ context.Context, _ string) (*Entity, error) { e := *stored; return &e, nil },
		updateFn:   func(_ context.Context, e *Entity) error { got = e.searchFields; return nil },
	}
	types := &mockEntityTypeRepo{findByIDFn: func(_ context.Context, _ int) (*EntityType, error) {
		return &EntityType{ID: 7, Fields: []FieldDefinition{{Key: "title"}, {Key: "gm_notes", GMOnly: true}}}, nil
	}}
	svc := newTestService(repo, types)
	if _, err := svc.Update(context.Background(), "e1", UpdateEntityInput{}); err != nil {
		t.Fatal(err)
	}
	if got["title"] != "Harbormaster" {
		t.Errorf("visible field missing from the search fields: %v", got)
	}
	if _, leaked := got["gm_notes"]; leaked {
		t.Errorf("GM-only field in the search fields: %v", got)
	}
}
