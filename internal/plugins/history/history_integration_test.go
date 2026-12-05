package history

import (
	"context"
	"crypto/rand"
	"database/sql"
	"fmt"
	"io/fs"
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
			// Plugin tables are not in this core-only schema; only a core
			// campaign table left unsorted is a real problem here.
			if len(p) > 9 && p[:9] == "campaign " {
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
	saltreach := page(camp, et, "Saltreach")
	otherPage := page(other, otherET, "Far away")

	repo := NewRepository(db)
	hooks := &countingHooks{}
	svc := NewService(db, repo, NewPause(), hooks)
	sp, err := svc.MakeSavePoint(ctx, camp, "Before the siege", KindYours, user, "")
	if err != nil {
		t.Fatal(err)
	}
	if sp.Pages != 2 || sp.RowCount == 0 || sp.SizeBytes == 0 {
		t.Errorf("save point summary = %+v", sp)
	}

	// Change things after the save point.
	exec(t, db, `UPDATE campaigns SET name = 'Therin (ruined)' WHERE id = ?`, camp)
	exec(t, db, `UPDATE entities SET name = 'Tyne the Fallen' WHERE id = ?`, tyne)
	exec(t, db, `DELETE FROM entities WHERE id = ?`, saltreach)
	newer := page(camp, et, "Made later")
	note := uid(t)
	exec(t, db, `INSERT INTO notes (id, campaign_id, user_id, title, content) VALUES (?, ?, ?, 'mine', '{}')`, note, camp, user)
	exec(t, db, `UPDATE entities SET name = 'Still far' WHERE id = ?`, otherPage)

	goBack := func(to string) {
		t.Helper()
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
	goBack(sp.ID)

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
	if got := one(t, db, `SELECT title FROM notes WHERE id = ?`, note); got != "mine" {
		t.Error("notes must stay as they are")
	}
	if got := one(t, db, `SELECT name FROM entities WHERE id = ?`, otherPage); got != "Still far" {
		t.Errorf("another campaign must be untouched, got %q", got)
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
