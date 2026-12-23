package entities

import (
	"context"
	"database/sql"
	"io/fs"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/database"
	"github.com/keyxmakerx/chronicle/internal/database/dbtest"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities/companionschema"
)

// The reconcile statement against a real MariaDB: a companion takes its hero's
// owner and stays off the roster, whichever way the hero moved; a second run
// changes nothing; an untie clears the owner and leaves playable alone; and
// deleting either page removes the tie.
func TestCompanionReconcile_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}
	sub, err := fs.Sub(companionschema.MigrationsFS, database.PluginMigrationsSubdir)
	if err != nil {
		t.Fatalf("sub-FS: %v", err)
	}
	db := dbtest.Open(t, dbtest.Options{
		Prefix:           "chronicle_comp_",
		StrictMigrations: true,
		Plugins:          []dbtest.PluginMigrations{{Slug: companionschema.SchemaSlug, FS: sub}},
	})
	defer db.Close()
	ctx := context.Background()

	dana, rue, campaignID := testUUID(t), testUUID(t), testUUID(t)
	for _, u := range []struct{ id, name string }{{dana, "Dana"}, {rue, "Rue"}} {
		mustExec(t, db, `INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, ?, ?)`, u.id, "cp-"+u.id+"@example.test", u.name, "x")
	}
	mustExec(t, db, `INSERT INTO campaigns (id, name, slug, created_by) VALUES (?, ?, ?, ?)`, campaignID, "CP", "cp-"+campaignID[:8], dana)
	types := NewEntityTypeRepository(db)
	et := &EntityType{CampaignID: campaignID, Slug: "cp-pc", Name: "PC", NamePlural: "PCs", Icon: "fa-user", Color: "#111111", Fields: []FieldDefinition{}, Layout: DefaultLayout(), Enabled: true}
	mustCreate(t, types, ctx, et)
	page := func(name string) string {
		id := testUUID(t)
		mustExec(t, db, `INSERT INTO entities (id, campaign_id, entity_type_id, name, slug, created_by, fields_data, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, '{}', NOW(), NOW())`, id, campaignID, et.ID, name, name, dana)
		return id
	}
	hero, ash, bram := page("Tyne"), page("Ash"), page("Bram")

	repo := NewCompanionRepository(db)
	for _, c := range []string{ash, bram} {
		if err := repo.Link(ctx, campaignID, c, hero, dana); err != nil {
			t.Fatal(err)
		}
	}
	state := func(id string) (owner sql.NullString, playable bool) {
		t.Helper()
		if err := db.QueryRow(`SELECT owner_user_id, playable FROM entities WHERE id = ?`, id).Scan(&owner, &playable); err != nil {
			t.Fatal(err)
		}
		return
	}

	// The hero is claimed (playable) by Dana; both companions follow, unplayable.
	mustExec(t, db, `UPDATE entities SET owner_user_id = ?, playable = 1 WHERE id = ?`, dana, hero)
	changed, err := repo.Reconcile(ctx, campaignID)
	if err != nil || len(changed) != 2 {
		t.Fatalf("first reconcile changed %v, %v; want both companions", changed, err)
	}
	for _, c := range []string{ash, bram} {
		if o, p := state(c); !o.Valid || o.String != dana || p {
			t.Errorf("companion %s: owner %v playable %v, want Dana and unplayable", c, o, p)
		}
	}
	if changed, err = repo.Reconcile(ctx, campaignID); err != nil || len(changed) != 0 {
		t.Errorf("second reconcile changed %v, %v; want nothing", changed, err)
	}

	// The hero moves to Rue; a release marks everything playable and unowned.
	mustExec(t, db, `UPDATE entities SET owner_user_id = ? WHERE id = ?`, rue, hero)
	if changed, _ = repo.Reconcile(ctx, campaignID); len(changed) != 2 {
		t.Errorf("after a reassign changed %v", changed)
	}
	mustExec(t, db, `UPDATE entities SET owner_user_id = NULL, playable = 1 WHERE id IN (?, ?, ?)`, hero, ash, bram)
	if changed, _ = repo.Reconcile(ctx, campaignID); len(changed) != 2 {
		t.Errorf("after a release changed %v", changed)
	}
	if o, p := state(ash); o.Valid || p {
		t.Errorf("released companion: owner %v playable %v, want unowned and unplayable", o, p)
	}
	if o, p := state(hero); o.Valid || !p {
		t.Errorf("the hero must stay as released: owner %v playable %v", o, p)
	}

	// Untie clears the owner and leaves playable as it was.
	mustExec(t, db, `UPDATE entities SET owner_user_id = ? WHERE id = ?`, dana, hero)
	if _, err := repo.ReconcileOne(ctx, ash); err != nil {
		t.Fatal(err)
	}
	if was, err := repo.Unlink(ctx, ash); err != nil || !was {
		t.Fatalf("unlink %v, %v", was, err)
	}
	if err := repo.ClearOwner(ctx, ash); err != nil {
		t.Fatal(err)
	}
	if o, p := state(ash); o.Valid || p {
		t.Errorf("untied companion: owner %v playable %v", o, p)
	}

	// Deleting a page removes its tie.
	mustExec(t, db, `DELETE FROM entities WHERE id = ?`, bram)
	links, err := repo.Links(ctx, campaignID)
	if err != nil || len(links) != 0 {
		t.Errorf("links after deleting the companion: %v, %v", links, err)
	}
}

// TestCompanionHeroFieldsOf_Integration pins that HeroFieldsOf reads every
// given companion's hero fields in one statement,
// and skips a companion with no tie or whose hero is in the Trash.
func TestCompanionHeroFieldsOf_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}
	sub, err := fs.Sub(companionschema.MigrationsFS, database.PluginMigrationsSubdir)
	if err != nil {
		t.Fatalf("sub-FS: %v", err)
	}
	db := dbtest.Open(t, dbtest.Options{
		Prefix:           "chronicle_comp_",
		StrictMigrations: true,
		Plugins:          []dbtest.PluginMigrations{{Slug: companionschema.SchemaSlug, FS: sub}},
	})
	defer db.Close()
	ctx := context.Background()

	dana, campaignID := testUUID(t), testUUID(t)
	mustExec(t, db, `INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, ?, ?)`, dana, "hf-"+dana+"@example.test", "Dana", "x")
	mustExec(t, db, `INSERT INTO campaigns (id, name, slug, created_by) VALUES (?, ?, ?, ?)`, campaignID, "HF", "hf-"+campaignID[:8], dana)
	types := NewEntityTypeRepository(db)
	et := &EntityType{CampaignID: campaignID, Slug: "hf-pc", Name: "PC", NamePlural: "PCs", Icon: "fa-user", Color: "#111111", Fields: []FieldDefinition{}, Layout: DefaultLayout(), Enabled: true}
	mustCreate(t, types, ctx, et)
	page := func(name, fields string) string {
		id := testUUID(t)
		mustExec(t, db, `INSERT INTO entities (id, campaign_id, entity_type_id, name, slug, created_by, fields_data, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, NOW(), NOW())`, id, campaignID, et.ID, name, name, dana, fields)
		return id
	}
	heroA := page("Tyne", `{"class":"Beastheart","stamina_max":40}`)
	heroB := page("Rue", `{"class":"Fury","stamina_max":60}`)
	ash, bram, loose, orphan := page("Ash", `{}`), page("Bram", `{}`), page("Loose", `{}`), page("Orphan", `{}`)
	repo := NewCompanionRepository(db)
	for c, h := range map[string]string{ash: heroA, bram: heroB, orphan: heroB} {
		if err := repo.Link(ctx, campaignID, c, h, dana); err != nil {
			t.Fatal(err)
		}
	}
	mustExec(t, db, `UPDATE entities SET deleted_at = NOW() WHERE id = ?`, heroB)

	got, err := repo.(*companionRepository).HeroFieldsOf(ctx, []string{ash, bram, loose, orphan})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[ash]["class"] != "Beastheart" || got[ash]["stamina_max"] != float64(40) {
		t.Errorf("got %v, want only Ash's hero (Bram's hero is trashed, Loose has no tie)", got)
	}
}
