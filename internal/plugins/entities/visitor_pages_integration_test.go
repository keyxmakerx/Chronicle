package entities

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// The front page shows strangers a public world's pages, so it may offer only
// what a stranger could open anyway, in words a stranger could read there.
func TestVisitorPages_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}
	db := openTestDB(t)
	defer db.Close()
	ctx := context.Background()

	owner, camp, bare := testUUID(t), testUUID(t), testUUID(t)
	mustExec(t, db, `INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, 'VP', 'x')`, owner, "vp-"+owner+"@example.test")
	for _, c := range []string{camp, bare} {
		mustExec(t, db, `INSERT INTO campaigns (id, name, slug, created_by, is_public) VALUES (?, 'VP', ?, ?, 1)`, c, "vp-"+c[:8], owner)
	}
	defer func() {
		mustExec(t, db, `DELETE FROM campaigns WHERE id IN (?, ?)`, camp, bare)
		mustExec(t, db, `DELETE FROM users WHERE id = ?`, owner)
	}()
	types := NewEntityTypeRepository(db)
	svc := NewEntityService(NewEntityRepository(db), types, NewEntityPermissionRepository(db)).(*entityService)
	adv, _, err := svc.EnsureAdventures(ctx, camp)
	if err != nil {
		t.Fatal(err)
	}
	lore := &EntityType{CampaignID: camp, Slug: "lore", Name: "Lore", NamePlural: "Lore", Icon: "fa-book", Color: "#112233", Enabled: true}
	mustCreate(t, types, ctx, lore)

	// Each page is an hour newer than the one before it, so every hidden one
	// below is newer than the last readable one.
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	page := func(c string, typ int, name, html string) string {
		at = at.Add(time.Hour)
		id := testUUID(t)
		mustExec(t, db, `INSERT INTO entities (id, campaign_id, entity_type_id, name, slug, entry_html, created_by, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, id, c, typ, name, "p-"+id[:8], html, owner, at, at)
		return id
	}
	set := func(id, sets string) {
		mustExec(t, db, `UPDATE entities SET `+sets+`, updated_at = updated_at WHERE id = ?`, id)
	}
	hiddenID := page(camp, lore.ID, "The Traitor", "<p>It was the baker.</p>")
	set(hiddenID, "is_private = 1")
	page(camp, lore.ID, "Old News", "<p>Long ago.</p>")
	page(camp, lore.ID, "Cinder Quay", `<h2>Overview</h2><p><span data-secret="true">The mayor lies.</span></p><p>Every boat pays <a data-mention-id="`+hiddenID+`" href="/e">@The Traitor</a> first.</p>`)
	quiet := page(camp, lore.ID, "Quiet Page", "<p>Words kept off the hover card.</p>")
	set(quiet, `popup_config = '{"showEntry":false}'`)
	shared := page(camp, lore.ID, "Shared With All", "<p>Custom, for everyone.</p>")
	set(shared, "visibility = 'custom'")
	mustExec(t, db, `INSERT INTO entity_permissions (entity_id, subject_type, subject_id, permission) VALUES (?, 'role', '0', 'view')`, shared)
	lastSeen := at

	late := page(camp, lore.ID, "Late Secret", "<p>Hidden and newest.</p>")
	set(late, "is_private = 1")
	page(camp, adv.ID, "The Trial", "<p>For the DM.</p>")
	players := page(camp, lore.ID, "Players Only", "<p>Not for strangers.</p>")
	set(players, "visibility = 'custom'")
	mustExec(t, db, `INSERT INTO entity_permissions (entity_id, subject_type, subject_id, permission) VALUES (?, 'role', '1', 'view')`, players)
	good := page(camp, lore.ID, "Crowbar", "<p>Two coins.</p>")
	set(good, "shop_good = 1")
	gone := page(camp, lore.ID, "Trashed", "<p>Gone.</p>")
	set(gone, "deleted_at = NOW()")
	bareType := &EntityType{CampaignID: bare, Slug: "lore", Name: "Lore", NamePlural: "Lore", Icon: "fa-book", Color: "#112233", Enabled: true}
	mustCreate(t, types, ctx, bareType)
	set(page(bare, bareType.ID, "All Hidden", "<p>Hidden.</p>"), "is_private = 1")

	v := NewVisitorPages(db, &Handler{service: svc})
	changed, err := v.LastChanged(ctx, []string{camp, bare})
	if err != nil {
		t.Fatal(err)
	}
	if got := changed[camp]; !got.Equal(lastSeen) {
		t.Errorf("last changed = %v, want %v, the newest page a stranger can open", got, lastSeen)
	}
	if got, ok := changed[bare]; ok {
		t.Errorf("a world whose only page is hidden says it changed at %v", got)
	}
	if none, err := v.LastChanged(ctx, nil); err != nil || len(none) != 0 {
		t.Errorf("no worlds: %v, %v", none, err)
	}

	pages, err := v.Newest(ctx, camp, 3)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, p := range pages {
		lines = append(lines, p.Name+" / "+p.Kind+" / "+p.Line)
	}
	want := []string{"Shared With All / Lore / Custom, for everyone.", "Cinder Quay / Lore / Every boat pays a hidden page first.", "Old News / Lore / Long ago."}
	if strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Errorf("pages:\n%s\nwant:\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}

	// With room for more, the page with no words to show comes last.
	pages, err = v.Newest(ctx, camp, 9)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(pages); n != 4 || pages[3].Name != "Quiet Page" || pages[3].Line != "" {
		t.Errorf("all pages = %+v, want four with the quiet one last and bare", pages)
	}

	// A page rewritten for the calendar's current era is offered as it reads
	// now, not as it once was, with the same parts kept back.
	eraName, eraText := "Ashen Quay", `<p><span data-secret="true">The mayor fled.</span></p><p>The boats burned.</p>`
	inEra := NewVisitorPages(db, &Handler{service: svc, eraPages: &fakeEraPages{
		set:      &PageEraSet{CurrentID: 2, Eras: []PageEra{{ID: 2, Name: "Ash"}}},
		versions: map[int]*PageEraVersion{2: {Name: &eraName, Entry: &eraText, EntryHTML: &eraText}},
	}})
	now, err := inEra.Newest(ctx, camp, 1)
	if err != nil || len(now) != 1 || now[0].Name != eraName || now[0].Line != "The boats burned." {
		t.Errorf("in the current era = %+v, %v", now, err)
	}

	// What it offers, its own address opens.
	for _, p := range pages {
		if a, err := svc.CheckEntityAccess(ctx, p.ID, permissions.RoleNone, ""); err != nil || !a.CanView {
			t.Errorf("%s is offered but does not open: %v", p.Name, err)
		}
	}

	// A share through a tag lists the page without opening its address.
	res, err := db.Exec(`INSERT INTO tags (campaign_id, name, slug) VALUES (?, 'Open', ?)`, camp, "vp-"+camp[:8])
	if err != nil {
		t.Fatal(err)
	}
	tag, _ := res.LastInsertId()
	mustExec(t, db, `INSERT INTO entity_tags (entity_id, tag_id) VALUES (?, ?)`, late, tag)
	mustExec(t, db, `INSERT INTO tag_permissions (tag_id, subject_type, subject_id, created_by) VALUES (?, 'role', '0', ?)`, tag, owner)
	pages, err = v.Newest(ctx, camp, 9)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pages {
		a, err := svc.CheckEntityAccess(ctx, p.ID, permissions.RoleNone, "")
		if err != nil || !a.CanView {
			t.Errorf("%s is offered but does not open", p.Name)
		}
	}
}
