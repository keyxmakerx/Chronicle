package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/database"
	"github.com/keyxmakerx/chronicle/internal/database/dbtest"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/armory"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/maps"
	"github.com/keyxmakerx/chronicle/internal/plugins/syncapi"
)

// The street Foundry's players get is sent to every one of them, so on the
// real services it must hold nothing a player with no share of their own
// can't open: no hidden shop, none shared only with chosen people, no hidden
// town's name or look, and no word of the hidden shop a dealer stands beside.
func TestShopStreetForPlayers_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}
	var plugins []dbtest.PluginMigrations
	// Maps first, as at startup: armory's tables point at maps.
	for _, p := range []struct {
		slug string
		fsys fs.FS
	}{{maps.PluginSlug, maps.MigrationsFS}, {armory.AddonSlug, armory.MigrationsFS}} {
		sub, err := fs.Sub(p.fsys, database.PluginMigrationsSubdir)
		if err != nil {
			t.Fatal(err)
		}
		plugins = append(plugins, dbtest.PluginMigrations{Slug: p.slug, FS: sub})
	}
	db := dbtest.Open(t, dbtest.Options{Prefix: "chronicle_shopstreet_", Plugins: plugins})
	ctx := context.Background()
	owner, bea, camp := galleryTestUUID(t), galleryTestUUID(t), galleryTestUUID(t)
	for _, u := range []string{owner, bea} {
		mustGalleryExec(t, db, `INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, 'U', 'x')`, u, u+"@example.test")
	}
	mustGalleryExec(t, db, `INSERT INTO campaigns (id, name, slug, created_by) VALUES (?, 'Street', ?, ?)`, camp, "s-"+camp[:8], owner)
	mustGalleryExec(t, db, `INSERT INTO campaign_members (campaign_id, user_id, role) VALUES (?, ?, 'owner'), (?, ?, 'player')`, camp, owner, camp, bea)
	mustGalleryExec(t, db, `INSERT INTO entity_types (campaign_id, slug, name, name_plural) VALUES (?, 'shop', 'Shop', 'Shops')`, camp)
	page := func(name, parent string, hidden bool) string {
		id := galleryTestUUID(t)
		mustGalleryExec(t, db, `INSERT INTO entities (id, campaign_id, entity_type_id, name, slug, parent_id, is_private, visibility, created_by, created_at, updated_at)
			VALUES (?, ?, (SELECT id FROM entity_types WHERE campaign_id = ? AND slug = 'shop'), ?, ?, ?, ?, 'default', ?, NOW(), NOW())`,
			id, camp, camp, name, "p-"+id[:8], sql.NullString{String: parent, Valid: parent != ""}, hidden, owner)
		return id
	}
	ents := entities.NewEntityService(entities.NewEntityRepository(db), entities.NewEntityTypeRepository(db), entities.NewEntityPermissionRepository(db))
	fronts := armory.NewShopFrontRepository(db)

	secretTown := page("Hollowdeep", "", true)
	open := page("Open Anvil", secretTown, false)
	hidden := page("Hidden Vault", "", true)
	shared := page("Shared Nook", "", false)
	if err := ents.SetEntityPermissions(ctx, shared, entities.SetPermissionsInput{Visibility: entities.VisibilityCustom,
		Permissions: []entities.PermissionGrant{{SubjectType: entities.SubjectUser, SubjectID: bea, Permission: entities.PermView}}}); err != nil {
		t.Fatal(err)
	}
	dealer := page("Night Pedlar", "", false)
	f := armory.DefaultShopFront()
	f.Dealer = &armory.ShopFrontDealer{Figure: "pedlar", When: "always", By: hidden}
	raw, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	if err := fronts.Upsert(ctx, camp, dealer, owner, raw); err != nil {
		t.Fatal(err)
	}
	if err := fronts.SaveLook(ctx, camp, secretTown, owner, json.RawMessage(`{"place":"shadow","weather":"ash","hour":"night","follow":false}`)); err != nil {
		t.Fatal(err)
	}

	street := &syncShopStreetAdapter{svc: armory.NewShopStreetService(fronts, &armoryShopCheckerAdapter{svc: ents}, &armoryShopListerAdapter{svc: ents}, nil)}
	secrets := []string{hidden, "Hidden Vault", shared, "Shared Nook", secretTown, "Hollowdeep", "shadow"}

	// The owner's own view holds them all, so their absence below means something.
	all, err := street.Street(ctx, camp, "", permissions.RoleOwner, owner)
	if err != nil {
		t.Fatal(err)
	}
	whole, err := json.Marshal(all)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range secrets {
		if !strings.Contains(string(whole), s) {
			t.Fatalf("the owner's street lacks %q: %s", s, whole)
		}
	}

	h := syncapi.NewAPIHandler(nil, nil, nil, nil)
	h.SetShopStreetReader(street)
	read := func(query string) string {
		t.Helper()
		rec := httptest.NewRecorder()
		c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/?audience=players"+query, nil), rec)
		c.SetPathValues(echo.PathValues{{Name: "id", Value: camp}})
		if err := h.GetShopStreet(c); err != nil {
			t.Fatal(err)
		}
		return rec.Body.String()
	}
	got := read("")
	for _, s := range secrets {
		if strings.Contains(got, s) {
			t.Errorf("players are sent %q: %s", s, got)
		}
	}
	for _, s := range []string{open, dealer} {
		if !strings.Contains(got, s) {
			t.Errorf("players are not sent %q: %s", s, got)
		}
	}
	for _, id := range []string{hidden, shared} {
		if one := read("&shop=" + id); !strings.Contains(one, `"shops":[]`) || !strings.Contains(one, `"looks":{}`) {
			t.Errorf("asking for shop %s by id answers %s", id, one)
		}
	}
}
