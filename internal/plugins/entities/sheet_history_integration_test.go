package entities

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/changesource"
	"github.com/keyxmakerx/chronicle/internal/database"
	"github.com/keyxmakerx/chronicle/internal/database/dbtest"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities/sheethistoryschema"
)

// The sheet history tables apply; a row round-trips its changes and the
// person's name; a fold lands only on the version read; pruning keeps the
// newest rows; and access grants replace one another.
func TestSheetHistoryRepository_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}
	sub, err := fs.Sub(sheethistoryschema.MigrationsFS, database.PluginMigrationsSubdir)
	if err != nil {
		t.Fatalf("sub-FS: %v", err)
	}
	db := dbtest.Open(t, dbtest.Options{
		Prefix:           "chronicle_sheethist_",
		StrictMigrations: true,
		Plugins:          []dbtest.PluginMigrations{{Slug: sheethistoryschema.SchemaSlug, FS: sub}},
	})
	defer db.Close()
	ctx := context.Background()

	user, campaignID, id := testUUID(t), testUUID(t), testUUID(t)
	mustExec(t, db, `INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, ?, ?)`, user, "sh-"+user+"@example.test", "Robin", "x")
	mustExec(t, db, `INSERT INTO campaigns (id, name, slug, created_by) VALUES (?, ?, ?, ?)`, campaignID, "SH", "sh-"+campaignID[:8], user)
	types := NewEntityTypeRepository(db)
	et := &EntityType{CampaignID: campaignID, Slug: "sh-pc", Name: "PC", NamePlural: "PCs", Icon: "fa-user", Color: "#111111", Fields: []FieldDefinition{}, Layout: DefaultLayout(), Enabled: true}
	mustCreate(t, types, ctx, et)
	mustExec(t, db, `INSERT INTO entities (id, campaign_id, entity_type_id, name, slug, created_by, fields_data, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, NOW(), NOW())`, id, campaignID, et.ID, "Tyne", "tyne", user, `{}`)

	repo := NewSheetHistoryRepository(db)
	now := time.Now().UTC().Truncate(time.Millisecond)
	row := &SheetHistoryEntry{CampaignID: campaignID, EntityID: id, UserID: user, SourceKind: changesource.KindWeb,
		Changes:   []SheetFieldChange{{Key: "domains", Old: []any{"Life", "War"}, New: []any{"Life"}}, {Key: "level", Old: float64(1), New: float64(2)}},
		CreatedAt: now, UpdatedAt: now}
	if err := repo.Add(ctx, row); err != nil || row.ID == 0 {
		t.Fatalf("add: %v id=%d", err, row.ID)
	}
	got, err := repo.Get(ctx, id, row.ID)
	if err != nil || got == nil || got.UserName != "Robin" || len(got.Changes) != 2 || got.Changes[1].New != float64(2) {
		t.Fatalf("get: %+v, %v", got, err)
	}

	later := now.Add(time.Second)
	if ok, err := repo.Fold(ctx, row.ID, got.UpdatedAt, []SheetFieldChange{{Key: "level", Old: float64(1), New: float64(3)}}, later); err != nil || !ok {
		t.Fatalf("fold on the version read: %v %v", ok, err)
	}
	if ok, _ := repo.Fold(ctx, row.ID, got.UpdatedAt, nil, later); ok {
		t.Error("a fold on a stale version must not land")
	}

	for i := 0; i < 5; i++ {
		if err := repo.Add(ctx, &SheetHistoryEntry{CampaignID: campaignID, EntityID: id, Changes: []SheetFieldChange{{Key: "stamina", New: float64(i)}},
			CreatedAt: now, UpdatedAt: now}); err != nil {
			t.Fatal(err)
		}
	}
	// Everything older than the cutoff past the newest 2 goes; a ceiling of 4 then caps the rest.
	if err := repo.Prune(ctx, id, now.Add(time.Hour), 2, 4); err != nil {
		t.Fatal(err)
	}
	list, _ := repo.List(ctx, id, 100)
	if len(list) != 2 {
		t.Errorf("after prune: %d rows, want 2", len(list))
	}
	if since, _ := repo.Since(ctx, id, list[1].ID, 10); len(since) != 1 || since[0].ID != list[0].ID {
		t.Errorf("since = %+v", since)
	}

	until := now.Add(24 * time.Hour)
	if err := repo.SetAccess(ctx, campaignID, SheetAudiencePlayers, &until, user); err != nil {
		t.Fatal(err)
	}
	if err := repo.SetAccess(ctx, campaignID, SheetAudiencePlayers, nil, user); err != nil {
		t.Fatal(err)
	}
	acc, _ := repo.Access(ctx, campaignID)
	if len(acc) != 1 || acc[0].Until != nil {
		t.Errorf("access = %+v, want one grant with no end", acc)
	}
	if err := repo.RemoveAccess(ctx, campaignID, SheetAudiencePlayers); err != nil {
		t.Fatal(err)
	}
	if acc, _ = repo.Access(ctx, campaignID); len(acc) != 0 {
		t.Errorf("access after removal = %+v", acc)
	}
}
