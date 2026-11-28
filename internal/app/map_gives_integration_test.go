package app

// map_gives_integration_test.go pins armory's give record against a real
// database: the grant is a row only Give writes, read back by line, and it
// goes with its line, so a take-back leaves nothing a later line could reuse.
//
// Run against tools/start-test-db.sh's MariaDB with
// `CHRONICLE_TEST_DB_DSN='root@tcp(127.0.0.1:13306)/' go test ./internal/app/ -run MapGives -v`.

import (
	"context"
	"io/fs"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/database"
	"github.com/keyxmakerx/chronicle/internal/plugins/armory"
	"github.com/keyxmakerx/chronicle/internal/plugins/maps"
)

func TestMapGives_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration")
	}
	db := openGalleryTestDB(t)
	// Maps first, as at startup: the give record points at maps.
	var plugins []database.PluginSchema
	for _, p := range []struct {
		slug string
		fsys fs.FS
	}{{maps.PluginSlug, maps.MigrationsFS}, {armory.AddonSlug, armory.MigrationsFS}} {
		sub, err := fs.Sub(p.fsys, database.PluginMigrationsSubdir)
		if err != nil {
			t.Fatal(err)
		}
		plugins = append(plugins, database.PluginSchema{Slug: p.slug, MigrationsFS: sub})
	}
	for _, res := range database.RunPluginMigrations(db, plugins) {
		if !res.Healthy {
			t.Fatalf("%s plugin migrations did not apply: %v", res.Slug, res.Error)
		}
	}

	uid, cid := galleryTestUUID(t), galleryTestUUID(t)
	mustGalleryExec(t, db, `INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, ?, ?)`, uid, uid+"@example.test", "Greta", "x")
	mustGalleryExec(t, db, `INSERT INTO campaigns (id, name, slug, created_by) VALUES (?, ?, ?, ?)`, cid, "Table", cid, uid)
	res, err := db.Exec(`INSERT INTO entity_types (campaign_id, slug, name, name_plural) VALUES (?, ?, ?, ?)`, cid, "item", "Item", "Items")
	if err != nil {
		t.Fatal(err)
	}
	tid, _ := res.LastInsertId()
	hero, page := galleryTestUUID(t), galleryTestUUID(t)
	for _, e := range []string{hero, page} {
		mustGalleryExec(t, db, `INSERT INTO entities (id, campaign_id, entity_type_id, name, slug, created_by, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, NOW(), NOW())`,
			e, cid, tid, "E "+e[:8], "s-"+e[:8], uid)
	}
	mapID := galleryTestUUID(t)
	mustGalleryExec(t, db, `INSERT INTO maps (id, campaign_id, name) VALUES (?, ?, ?)`, mapID, cid, "Harbour")
	res, err = db.Exec(`INSERT INTO entity_relations (campaign_id, source_entity_id, target_entity_id, relation_type, reverse_relation_type, created_by) VALUES (?, ?, ?, 'Has Item', 'In Inventory Of', ?)`,
		cid, hero, page, uid)
	if err != nil {
		t.Fatal(err)
	}
	lineID, _ := res.LastInsertId()
	line := int(lineID)

	ctx := context.Background()
	repo := armory.NewStashRepository(db)
	if got, err := repo.MapGivesFor(ctx, cid, []int{line}); err != nil || len(got) != 0 {
		t.Fatalf("before the give: %v %v, want none", got, err)
	}
	if err := repo.RecordMapGive(ctx, cid, line, mapID, uid); err != nil {
		t.Fatal(err)
	}
	if err := repo.RecordMapGive(ctx, cid, line, mapID, uid); err != nil {
		t.Fatalf("a second give of the same line: %v", err)
	}
	if got, err := repo.MapGivesFor(ctx, cid, []int{line, line + 999}); err != nil || got[line] != mapID || len(got) != 1 {
		t.Fatalf("after the give: %v %v, want line %d -> %s", got, err, line, mapID)
	}
	if got, _ := repo.MapGivesFor(ctx, galleryTestUUID(t), []int{line}); len(got) != 0 {
		t.Fatalf("another campaign read %v", got)
	}
	mustGalleryExec(t, db, `DELETE FROM entity_relations WHERE id = ?`, line)
	if got, err := repo.MapGivesFor(ctx, cid, []int{line}); err != nil || len(got) != 0 {
		t.Fatalf("after the line went: %v %v, want none", got, err)
	}
}
