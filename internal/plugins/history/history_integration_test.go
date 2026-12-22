package history

import (
	"context"
	"crypto/rand"
	"database/sql"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/database"
	"github.com/keyxmakerx/chronicle/internal/database/dbtest"
	"github.com/keyxmakerx/chronicle/internal/plugins/history/historyschema"
)

func uid(t *testing.T) string {
	t.Helper()
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func exec(t *testing.T, db *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := db.Exec(q, args...); err != nil {
		t.Fatalf("exec %q: %v", q, err)
	}
}

func one(t *testing.T, db *sql.DB, q string, args ...any) string {
	t.Helper()
	var s sql.NullString
	if err := db.QueryRow(q, args...).Scan(&s); err != nil && err != sql.ErrNoRows {
		t.Fatalf("query %q: %v", q, err)
	}
	return s.String
}

type countingHooks struct{ disconnects, resyncs, flushes int }

func (h *countingHooks) Disconnect(string)                    { h.disconnects++ }
func (h *countingHooks) Resync(context.Context, string) error { h.resyncs++; return nil }
func (h *countingHooks) FlushCaches(context.Context) error    { h.flushes++; return nil }

// A save point taken, the campaign changed, then going back: pages, their
// children and the campaign's words return; a page made since is gone; notes
// stay as they are; another campaign is untouched; a "Before going back" copy
// holds the state that was replaced, and going back to it returns there.
func TestGoBack_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}
	sub, err := fs.Sub(historyschema.MigrationsFS, database.PluginMigrationsSubdir)
	if err != nil {
		t.Fatal(err)
	}
	db := dbtest.Open(t, dbtest.Options{
		Prefix: "chronicle_history_", StrictMigrations: true,
		Plugins: []dbtest.PluginMigrations{{Slug: historyschema.SchemaSlug, FS: sub}},
	})
	defer db.Close()
	ctx := context.Background()

	if problems, err := PlanProblems(ctx, db); err != nil {
		t.Fatal(err)
	} else {
		for _, p := range problems {
			// Plugin tables are not in this core-only schema, so anything
			// listed but absent says nothing here; the rest is real.
			if !strings.HasPrefix(p, "listed but not a ") {
				t.Errorf("plan problem: %s", p)
			}
		}
	}

	user := uid(t)
	exec(t, db, `INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, ?, 'x')`, user, user+"@example.test", "Robin")
	mk := func(name string) (string, int64) {
		id := uid(t)
		exec(t, db, `INSERT INTO campaigns (id, name, slug, created_by) VALUES (?, ?, ?, ?)`, id, name, "h-"+id[:8], user)
		res, err := db.Exec(`INSERT INTO entity_types (campaign_id, slug, name, name_plural) VALUES (?, 'pc', 'PC', 'PCs')`, id)
		if err != nil {
			t.Fatal(err)
		}
		et, _ := res.LastInsertId()
		return id, et
	}
	camp, et := mk("Therin")
	other, otherET := mk("Elsewhere")
	page := func(c string, et int64, name string) string {
		id := uid(t)
		exec(t, db, `INSERT INTO entities (id, campaign_id, entity_type_id, name, slug, created_by, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, NOW(), NOW())`,
			id, c, et, name, "s-"+id[:8], user)
		return id
	}
	tyne := page(camp, et, "Tyne")
	secret := page(camp, et, "The Hidden King")
	exec(t, db, `UPDATE entities SET is_private = 1 WHERE id = ?`, secret)
	saltreach := page(camp, et, "Saltreach")
	otherPage := page(other, otherET, "Far away")

	player := uid(t)
	exec(t, db, `INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, ?, 'x')`, player, player+"@example.test", "Mira")
	exec(t, db, `INSERT INTO campaign_members (campaign_id, user_id, role) VALUES (?, ?, 'player')`, camp, player)
	exec(t, db, `UPDATE campaigns SET settings = ? WHERE id = ?`, `{"dm_grant_ids":["`+player+`"],"accent_color":"#111111"}`, camp)
	exec(t, db, `UPDATE entities SET is_private = 0, visibility = 'default', player_notes = '"old note"' WHERE id = ?`, tyne)
	// Field lists as saved: nothing hidden yet.
	exec(t, db, `UPDATE entity_types SET fields = ? WHERE id = ?`, `[{"key":"bio","label":"Old bio"},{"key":"plot","label":"Plot"}]`, et)
	exec(t, db, `UPDATE entities SET field_overrides = ? WHERE id = ?`, `{"added":[{"key":"oath","label":"Oath"}]}`, tyne)

	repo := NewRepository(db)
	hooks := &countingHooks{}
	svc := NewService(db, repo, NewPause(), hooks)
	exec(t, db, `UPDATE entities SET updated_at = '2020-01-01 00:00:00' WHERE campaign_id = ?`, camp)
	sp, err := svc.MakeSavePoint(ctx, camp, "Before the siege", KindYours, user, "")
	if err != nil {
		t.Fatal(err)
	}
	if sp.Pages != 3 || sp.RowCount == 0 || sp.SizeBytes == 0 {
		t.Errorf("save point summary = %+v", sp)
	}

	// The heroes' tokens were first kept after the save point. History is not
	// tied to the encounters plugin, so its table comes from its migration.
	ddl, err := os.ReadFile("../encounters/migrations/005_encounter_party_pools.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec(t, db, string(ddl))
	exec(t, db, `INSERT INTO encounter_party_pools (campaign_id, label, amount, played_at) VALUES (?, 'Hero tokens', 1, NOW())`, camp)

	// Change things after the save point.
	exec(t, db, `UPDATE campaigns SET name = 'Therin (ruined)' WHERE id = ?`, camp)
	exec(t, db, `UPDATE entities SET name = 'Tyne the Fallen' WHERE id = ?`, tyne)
	exec(t, db, `DELETE FROM entities WHERE id = ?`, saltreach)
	newer := page(camp, et, "Made later")
	note := uid(t)
	exec(t, db, `INSERT INTO notes (id, campaign_id, user_id, title, content) VALUES (?, ?, ?, 'mine', '{}')`, note, camp, user)
	exec(t, db, `UPDATE entities SET name = 'Still far' WHERE id = ?`, otherPage)
	// The secret page was renamed and shown to players since.
	exec(t, db, `UPDATE entities SET name = 'A traveller', is_private = 0 WHERE id = ?`, secret)
	// Access changed since: the co-DM is a player again, Tyne is hidden, a
	// player wrote on Tyne, and the player's character is the later page.
	exec(t, db, `UPDATE campaigns SET settings = ? WHERE id = ?`, `{"accent_color":"#222222"}`, camp)
	exec(t, db, `UPDATE entities SET is_private = 1, visibility = 'custom', player_notes = '"new note"' WHERE id = ?`, tyne)
	exec(t, db, `UPDATE campaign_members SET character_entity_id = ? WHERE campaign_id = ? AND user_id = ?`, newer, camp, player)
	exec(t, db, `INSERT INTO entity_permissions (entity_id, subject_type, subject_id, permission) VALUES (?, 'user', ?, 'view')`, newer, player)
	// Fields hidden from players since: one on the category, one on Tyne alone.
	exec(t, db, `UPDATE entity_types SET fields = ? WHERE id = ?`, `[{"key":"bio","label":"Bio"},{"key":"plot","label":"Plot","gm_only":true}]`, et)
	exec(t, db, `UPDATE entities SET field_overrides = ? WHERE id = ?`, `{"added":[{"key":"oath","label":"Oath","owner_only":true}]}`, tyne)

	goBack := func(to string) {
		t.Helper()
		svc.mu.Lock()
		svc.lastBack = nil // the wait between presses is not under test here
		svc.mu.Unlock()
		if _, err := svc.GoBack(ctx, camp, to, user); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(30 * time.Second)
		for {
			if p := svc.Progress(camp); p != nil && (p.Done || p.Failed) {
				if p.Failed {
					t.Fatalf("going back failed: %s", p.Problem)
				}
				svc.ClearProgress(camp)
				return
			}
			if time.Now().After(deadline) {
				t.Fatal("going back did not finish")
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	beforeBack := one(t, db, `SELECT NOW()`)
	goBack(sp.ID)

	// Foundry drops a copy older than the version it recorded, so going back
	// must stamp pages as changed now rather than restore their old times.
	if got := one(t, db, `SELECT MIN(updated_at >= ?) FROM entities WHERE campaign_id = ?`, beforeBack, camp); got != "1" {
		t.Errorf("pages put back should be stamped as changed now, got %s", got)
	}

	if got := one(t, db, `SELECT name FROM campaigns WHERE id = ?`, camp); got != "Therin" {
		t.Errorf("campaign name = %q, want Therin", got)
	}
	if got := one(t, db, `SELECT name FROM entities WHERE id = ?`, tyne); got != "Tyne" {
		t.Errorf("Tyne = %q", got)
	}
	if got := one(t, db, `SELECT name FROM entities WHERE id = ?`, saltreach); got != "Saltreach" {
		t.Errorf("a deleted page should return, got %q", got)
	}
	if got := one(t, db, `SELECT name FROM entities WHERE id = ?`, newer); got != "" {
		t.Errorf("a page made since should be gone, got %q", got)
	}
	if got := one(t, db, `SELECT CONCAT(name, '/', is_private) FROM entities WHERE id = ?`, secret); got != "The Hidden King/1" {
		t.Errorf("old words come back only under the stricter audience: got %q, want the secret name still hidden", got)
	}
	if got := one(t, db, `SELECT JSON_SEARCH(review, 'one', ?) FROM campaign_rewinds WHERE campaign_id = ?`, secret, camp); got == "" {
		t.Error("a row put back under the stricter audience should be listed for the Director")
	}
	if got := one(t, db, `SELECT amount FROM encounter_party_pools WHERE campaign_id = ?`, camp); got != "1" {
		t.Errorf("tonight's hero tokens must stay as they are, got %q", got)
	}
	if got := one(t, db, `SELECT title FROM notes WHERE id = ?`, note); got != "mine" {
		t.Error("notes must stay as they are")
	}
	if got := one(t, db, `SELECT name FROM entities WHERE id = ?`, otherPage); got != "Still far" {
		t.Errorf("another campaign must be untouched, got %q", got)
	}
	if got := one(t, db, `SELECT JSON_UNQUOTE(JSON_EXTRACT(settings, '$.accent_color')) FROM campaigns WHERE id = ?`, camp); got != "#111111" {
		t.Errorf("the campaign's look should go back, accent = %q", got)
	}
	if got := one(t, db, `SELECT JSON_EXTRACT(settings, '$.dm_grant_ids') FROM campaigns WHERE id = ?`, camp); got != "" {
		t.Errorf("going back must not make a removed co-DM a co-DM again, dm_grant_ids = %s", got)
	}
	if got := one(t, db, `SELECT CONCAT(is_private, '/', visibility, '/', JSON_UNQUOTE(player_notes)) FROM entities WHERE id = ?`, tyne); got != "1/custom/new note" {
		t.Errorf("who may see a page and players' notes on it stay as they are now, got %q", got)
	}
	if got := one(t, db, `SELECT CONCAT(JSON_UNQUOTE(JSON_EXTRACT(fields, '$[0].label')), '/', JSON_EXTRACT(fields, '$[1].gm_only')) FROM entity_types WHERE id = ?`, et); got != "Old bio/true" {
		t.Errorf("a category's fields go back but a field hidden since stays hidden, got %q", got)
	}
	if got := one(t, db, `SELECT JSON_EXTRACT(field_overrides, '$.added[0].owner_only') FROM entities WHERE id = ?`, tyne); got != "true" {
		t.Errorf("a page's own field hidden since stays hidden, got %q", got)
	}
	if got := one(t, db, `SELECT COALESCE(character_entity_id, 'none') FROM campaign_members WHERE campaign_id = ? AND user_id = ?`, camp, player); got != "none" {
		t.Errorf("a member's link to a page going back removed should be cleared, got %q", got)
	}
	if got := one(t, db, `SELECT COUNT(*) FROM entity_permissions WHERE entity_id = ?`, newer); got != "0" {
		t.Errorf("permissions on a page going back removed should go with it, got %s", got)
	}
	if svc.pause.Paused(camp) {
		t.Error("the campaign should be open again")
	}
	if hooks.disconnects == 0 || hooks.resyncs != 1 || hooks.flushes != 1 {
		t.Errorf("hooks = %+v", hooks)
	}
	rws, err := repo.Rewinds(ctx, camp, 10)
	if err != nil || len(rws) != 1 || rws[0].Status != RewindDone || rws[0].BeforeID == "" {
		t.Fatalf("rewinds = %+v, %v", rws, err)
	}

	// The copy made before going back returns to the changed state.
	goBack(rws[0].BeforeID)
	if got := one(t, db, `SELECT name FROM entities WHERE id = ?`, tyne); got != "Tyne the Fallen" {
		t.Errorf("after returning, Tyne = %q", got)
	}
	if got := one(t, db, `SELECT name FROM entities WHERE id = ?`, newer); got != "Made later" {
		t.Errorf("after returning, the later page should be back, got %q", got)
	}
	if got := one(t, db, `SELECT name FROM campaigns WHERE id = ?`, camp); got != "Therin (ruined)" {
		t.Errorf("after returning, campaign name = %q", got)
	}

	// Going back twice at once is refused.
	svc.pause.Begin(camp)
	if _, err := svc.GoBack(ctx, camp, sp.ID, user); err == nil {
		t.Error("a second go-back while one runs should be refused")
	}
	svc.pause.End(camp)
}
