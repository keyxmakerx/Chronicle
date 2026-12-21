package entities

import (
	"context"
	"testing"
	"time"
)

// TestEntityRepository_UpdateKeepsOthersChanges_Integration pins that a save
// built on an older read writes only what it changed: a rename must not make
// a page public again, or bring back text and sheet values, that someone else
// changed after the renamer's copy was read.
func TestEntityRepository_UpdateKeepsOthersChanges_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}
	db := openTestDB(t)
	defer db.Close()
	ctx := context.Background()

	user, campaignID, id := testUUID(t), testUUID(t), testUUID(t)
	mustExec(t, db, `INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, ?, ?)`,
		user, "race-int-"+user+"@example.test", "Race Int Test", "x")
	mustExec(t, db, `INSERT INTO campaigns (id, name, slug, created_by) VALUES (?, ?, ?, ?)`,
		campaignID, "Race Int Test", "race-int-"+campaignID[:8], user)
	defer func() {
		mustExec(t, db, `DELETE FROM campaigns WHERE id = ?`, campaignID)
		mustExec(t, db, `DELETE FROM users WHERE id = ?`, user)
	}()
	et := &EntityType{
		CampaignID: campaignID, Slug: "race-place", Name: "Place", NamePlural: "Places",
		Icon: "fa-map", Color: "#111111", Fields: []FieldDefinition{}, Layout: DefaultLayout(), Enabled: true,
	}
	mustCreate(t, NewEntityTypeRepository(db), ctx, et)
	mustExec(t, db, `INSERT INTO entities (id, campaign_id, entity_type_id, name, slug, fields_data, created_by, created_at, updated_at)
		VALUES (?, ?, ?, 'Keep', 'keep', '{"gold":1}', ?, NOW(), NOW())`, id, campaignID, et.ID, user)
	repo := NewEntityRepository(db)

	read := func() *Entity {
		t.Helper()
		e, err := repo.FindByID(ctx, id)
		if err != nil {
			t.Fatalf("FindByID: %v", err)
		}
		return e
	}

	renamed := read()
	before := *renamed

	// Someone else, meanwhile: the page goes private, gets text and gold.
	other := read()
	otherBefore := *other
	other.IsPrivate = true
	other.FieldsData = map[string]any{"gold": 2}
	other.changedFrom = &otherBefore
	if err := repo.Update(ctx, other); err != nil {
		t.Fatalf("other Update: %v", err)
	}
	if err := repo.UpdateEntry(ctx, id, `{"type":"doc"}`, "<p>New words</p>", "New words"); err != nil {
		t.Fatalf("UpdateEntry: %v", err)
	}

	renamed.Name, renamed.Slug = "Hold", "hold"
	renamed.UpdatedAt = time.Now().UTC()
	renamed.changedFrom = &before
	if err := repo.Update(ctx, renamed); err != nil {
		t.Fatalf("rename Update: %v", err)
	}

	got := read()
	if got.Name != "Hold" || got.Slug != "hold" {
		t.Errorf("name %q slug %q, want the rename kept", got.Name, got.Slug)
	}
	if !got.IsPrivate {
		t.Error("the rename made a private page public")
	}
	if got.EntryHTML == nil || *got.EntryHTML != "<p>New words</p>" {
		t.Errorf("entry_html = %v, want the newer text", got.EntryHTML)
	}
	if got.FieldsData["gold"] != float64(2) {
		t.Errorf("fields = %v, want the newer value", got.FieldsData)
	}
	var search string
	if err := db.QueryRow(`SELECT search_text FROM entities WHERE id = ?`, id).Scan(&search); err != nil || search != "New words" {
		t.Errorf("search_text = %q (%v), want the newer text's", search, err)
	}
}
