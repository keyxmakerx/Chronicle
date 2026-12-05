package entities

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/database"
	"github.com/keyxmakerx/chronicle/internal/database/dbtest"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities/sheetchangeschema"
)

// The sheet change table applies, a newer change replaces the waiting one for
// the same hero and field, and an answer is taken once.
func TestSheetChangeRepository_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}
	sub, err := fs.Sub(sheetchangeschema.MigrationsFS, database.PluginMigrationsSubdir)
	if err != nil {
		t.Fatalf("sub-FS: %v", err)
	}
	db := dbtest.Open(t, dbtest.Options{
		Prefix:           "chronicle_sheetch_",
		StrictMigrations: true,
		Plugins:          []dbtest.PluginMigrations{{Slug: sheetchangeschema.SchemaSlug, FS: sub}},
	})
	defer db.Close()
	ctx := context.Background()

	user, campaignID, id := testUUID(t), testUUID(t), testUUID(t)
	mustExec(t, db, `INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, ?, ?)`, user, "sc-"+user+"@example.test", "SC", "x")
	mustExec(t, db, `INSERT INTO campaigns (id, name, slug, created_by) VALUES (?, ?, ?, ?)`, campaignID, "SC", "sc-"+campaignID[:8], user)
	types := NewEntityTypeRepository(db)
	et := &EntityType{CampaignID: campaignID, Slug: "sc-pc", Name: "PC", NamePlural: "PCs", Icon: "fa-user", Color: "#111111", Fields: []FieldDefinition{}, Layout: DefaultLayout(), Enabled: true}
	mustCreate(t, types, ctx, et)
	mustExec(t, db, `INSERT INTO entities (id, campaign_id, entity_type_id, name, slug, created_by, fields_data, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, NOW(), NOW())`, id, campaignID, et.ID, "Ilsa", "ilsa", user, `{"gp":120}`)

	repo := NewSheetChangeRepository(db)
	file := func(v any) {
		t.Helper()
		if err := repo.File(ctx, &SheetChange{CampaignID: campaignID, EntityID: id, EntityName: "Ilsa", FieldKey: "gp", FieldLabel: "Coins",
			UserID: user, PlayerName: "Pat", Old: float64(120), New: v}); err != nil {
			t.Fatal(err)
		}
	}
	file(float64(500))
	file(float64(700))
	list, err := repo.Waiting(ctx, campaignID)
	if err != nil || len(list) != 1 || list[0].New != float64(700) || list[0].Old != float64(120) {
		t.Fatalf("waiting %+v, %v", list, err)
	}
	if took, _ := repo.Decide(ctx, campaignID, list[0].ID, SheetChangeApproved, user, time.Now()); !took {
		t.Fatal("first answer should take")
	}
	if took, _ := repo.Decide(ctx, campaignID, list[0].ID, SheetChangeTurnedDown, user, time.Now()); took {
		t.Error("second answer should not take")
	}
	if err := repo.Reopen(ctx, campaignID, list[0].ID); err != nil {
		t.Fatal(err)
	}
	if list, _ = repo.Waiting(ctx, campaignID); len(list) != 1 {
		t.Errorf("after reopen %+v", list)
	}
	if _, err := repo.Get(ctx, "other", list[0].ID); err == nil {
		t.Error("another campaign must not read it")
	}
}
