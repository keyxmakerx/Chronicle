package worldturn

// The turn, its undo and the one-waiting-turn rule live in hand-written SQL,
// so they run here against a migrated scratch schema, through the service.
// Skips when CHRONICLE_TEST_DB_DSN is unset or no server answers.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/database"
)

const (
	camp  = "00000000-0000-0000-0000-000000000010"
	camp2 = "00000000-0000-0000-0000-000000000020"
	owner = "00000000-0000-0000-0000-000000000001"
	ash   = "00000000-0000-0000-0000-000000000011"
	briar = "00000000-0000-0000-0000-000000000012"
	other = "00000000-0000-0000-0000-000000000021"
)

// world is the campaign around the plugin: pages, clocks, the date and the
// add-on's switch.
type world struct {
	names  map[string]string
	clocks map[string]*Clock // by page
	lines  map[int64]string  // entry -> page
	next   int64
	refuse bool
	day    string
	hidden bool // the calendar is the Director's only
	on     bool
}

func (w *world) Names(_ context.Context, campaignID string, ids []string) (map[string]string, error) {
	out := map[string]string{}
	for _, id := range ids {
		if n, ok := w.names[id]; ok && campaignID == camp {
			out[id] = n
		}
	}
	return out, nil
}
func (w *world) Find(context.Context, string, string, Viewer) ([]Page, error) {
	return []Page{{ID: ash, Name: "Ash Court"}, {ID: briar, Name: "Briar"}}, nil
}
func (w *world) clocksOn(id string) []Clock {
	if c := w.clocks[id]; c != nil {
		return []Clock{*c}
	}
	return nil
}
func (w *world) Tick(_ context.Context, _, entityID, _, _ string, _ Viewer) (int64, error) {
	if w.refuse {
		return 0, errors.New("log full")
	}
	w.clocks[entityID].Value++
	w.next++
	w.lines[w.next] = entityID
	return w.next, nil
}
func (w *world) Untick(_ context.Context, _ string, id int64, _ Viewer) error {
	c := w.clocks[w.lines[id]]
	if c == nil {
		return apperror.NewNotFound("tracker not found")
	}
	c.Value--
	return nil
}
func (w *world) Today(_ context.Context, _ string, v Viewer) (string, error) {
	if w.hidden && !v.Director {
		return "", nil
	}
	return w.day, nil
}

type clocksOf struct{ *world }

func (c clocksOf) On(_ context.Context, _, id string, _ Viewer) ([]Clock, error) {
	return c.clocksOn(id), nil
}

type switchOf struct{ *world }

func (s switchOf) On(context.Context, string) (bool, error) { return s.on, nil }

var dir = Viewer{UserID: owner, Role: 3, Director: true}

func testDB(t *testing.T) *sql.DB {
	t.Helper()
	raw := os.Getenv("CHRONICLE_TEST_DB_DSN")
	if raw == "" {
		t.Skip("set CHRONICLE_TEST_DB_DSN to run the world turn's database tests")
	}
	cfg, err := mysql.ParseDSN(raw)
	if err != nil {
		t.Skipf("invalid CHRONICLE_TEST_DB_DSN: %v", err)
	}
	cfg.ParseTime, cfg.DBName = true, ""
	admin, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Skipf("no test DB: %v", err)
	}
	t.Cleanup(func() { admin.Close() })
	if err := admin.Ping(); err != nil {
		t.Skipf("no test DB reachable: %v", err)
	}
	name := fmt.Sprintf("chronicle_worldturn_%06d", rand.Intn(1000000)) //nolint:gosec // scratch schema name
	if _, err := admin.Exec("CREATE DATABASE `" + name + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci"); err != nil {
		t.Skipf("cannot create scratch schema: %v", err)
	}
	t.Cleanup(func() { _, _ = admin.Exec("DROP DATABASE IF EXISTS `" + name + "`") })
	cfg.DBName = name
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	root, _ := filepath.Abs(filepath.Join("..", "..", ".."))
	if err := database.RunMigrations(db, cfg.FormatDSN(), filepath.Join(root, "db", "migrations")); err != nil {
		t.Fatalf("core migrations: %v", err)
	}
	sub, err := fs.Sub(MigrationsFS, database.PluginMigrationsSubdir)
	if err != nil {
		t.Fatal(err)
	}
	for _, res := range database.RunPluginMigrations(db, []database.PluginSchema{{Slug: PluginSlug, MigrationsFS: sub}}) {
		if !res.Healthy {
			t.Fatalf("worldturn migrations: %v", res.Error)
		}
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec(`INSERT INTO users (id, email, display_name, password_hash) VALUES (?,?,?,?)`, owner, "o@example.test", "O", "x")
	for i, c := range []string{camp, camp2} {
		exec(`INSERT INTO campaigns (id, name, slug, created_by) VALUES (?,?,?,?)`, c, "C", fmt.Sprintf("c%d", i), owner)
		exec(`INSERT INTO entity_types (campaign_id, slug, name, name_plural) VALUES (?,?,?,?)`, c, "faction", "Faction", "Factions")
	}
	for id, c := range map[string]string{ash: camp, briar: camp, other: camp2} {
		exec(`INSERT INTO entities (id, campaign_id, entity_type_id, name, slug, is_private, visibility, created_by, created_at, updated_at)
			VALUES (?, ?, (SELECT id FROM entity_types WHERE campaign_id = ? AND slug = 'faction'), ?, ?, false, 'default', ?, NOW(), NOW())`,
			id, c, c, id, id, owner)
	}
	return db
}

func ptr[T any](v T) *T { return &v }

func TestDB_WorldTurn(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	w := &world{names: map[string]string{ash: "Ash Court", briar: "Briar"}, on: true, day: "3 Frost",
		clocks: map[string]*Clock{ash: {Ref: "t1", Was: "kind:k", Name: "Plan", Value: 3, Max: 6, Bounded: true, Shown: true}}, lines: map[int64]string{}}
	svc := NewService(NewRepository(db), w, clocksOf{w}, w, switchOf{w}).(*service)
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	screen := func() *ScreenView {
		t.Helper()
		v, _, err := svc.Screen(ctx, camp, dir)
		ok(err)
		return v
	}
	news := func() []News {
		t.Helper()
		list, _, _, err := svc.NewsForPlayers(ctx, camp)
		ok(err)
		return list
	}

	ok(svc.TimePassed(ctx, camp, CauseDay))
	if v := screen(); v.Turn != nil || v.Summary() != "No factions yet" {
		t.Fatalf("a turn with no factions: %+v", v)
	}

	ok(svc.AddFaction(ctx, camp, dir, ash))
	ok(svc.AddFaction(ctx, camp, dir, briar))
	if err := svc.AddFaction(ctx, camp, dir, other); err == nil {
		t.Error("another campaign's page became a faction")
	}
	// Picked before its first line gave the clock an id of its own.
	ok(svc.SaveFaction(ctx, camp, dir, ash, FactionInput{Clock: ptr("kind:k")}))
	ok(svc.AddMove(ctx, camp, dir, ash, MoveInput{Body: ptr("Bribe the guard"), News: ptr("The gate stands open.")}))
	ok(svc.AddMove(ctx, camp, dir, ash, MoveInput{Body: ptr("Take the bridge")}))

	ok(svc.TimePassed(ctx, camp, CauseDay))
	v := screen()
	if v.Turn == nil || len(v.Turn.Steps) != 2 || v.Waiting() != 1 {
		t.Fatalf("turn = %+v", v.Turn)
	}
	a, b := v.Turn.Steps[0], v.Turn.Steps[1]
	if !a.Keep || a.Body != "Bribe the guard" || !a.Told || a.Ring.Label != "3/6" || a.Ring.To <= a.Ring.Now {
		t.Errorf("first step = %+v", a)
	}
	if b.Keep || b.Body != "" {
		t.Errorf("a faction with no moves and no clock starts kept: %+v", b)
	}
	if len(news()) != 0 {
		t.Error("news was posted before the turn was kept")
	}

	// A second day does not pile up on a turn that still waits.
	id := v.Turn.ID
	ok(svc.TimePassed(ctx, camp, CauseDay))
	if got := screen().Turn; got.ID != id {
		t.Errorf("a waiting turn was replaced: %d, want %d", got.ID, id)
	}

	// Two cards: the second still shows the words the first has replaced.
	drawn := &StepWas{Keep: true, Body: a.Body, News: a.News}
	ok(svc.SaveStep(ctx, camp, dir, StepInput{ID: a.ID, News: ptr("The gate stood open at dawn.")}))
	_, err := svc.Keep(ctx, camp, dir, id, []StepInput{{ID: a.ID, Keep: ptr(true), Body: ptr(a.Body), News: ptr(a.News), Was: drawn}})
	if apperror.SafeCode(err) != 409 || len(news()) != 0 || screen().Turn.Steps[0].News != "The gate stood open at dawn." {
		t.Errorf("a card with old words: %v, told %+v", err, news())
	}
	ok(svc.SaveStep(ctx, camp, dir, StepInput{ID: a.ID, News: ptr(a.News)}))

	if _, err := svc.Keep(ctx, camp2, dir, id, nil); err == nil {
		t.Error("another campaign settled this turn")
	}
	missed, err := svc.Keep(ctx, camp, dir, id, []StepInput{{ID: b.ID, Keep: ptr(false)}})
	ok(err)
	if len(missed) != 0 || w.clocks[ash].Value != 4 {
		t.Errorf("kept: missed %v, clock %d", missed, w.clocks[ash].Value)
	}
	if n := news(); len(n) != 1 || n[0].Body != "The gate stands open." || n[0].GameLabel != "3 Frost" {
		t.Errorf("news = %+v", n)
	}
	if m := screen().Factions[0].Moves; len(m) != 1 || m[0].Body != "Take the bridge" {
		t.Errorf("moves ahead = %+v", m)
	}
	if _, err := svc.Keep(ctx, camp, dir, id, nil); apperror.SafeCode(err) != 409 || w.clocks[ash].Value != 4 {
		t.Errorf("a second press: %v, clock %d", err, w.clocks[ash].Value)
	}

	// Undo puts back the clock, the move and the news, and the turn waits.
	_, err = svc.Undo(ctx, camp, dir, id)
	ok(err)
	v = screen()
	if w.clocks[ash].Value != 3 || len(news()) != 0 || v.Turn == nil || len(v.Factions[0].Moves) != 2 {
		t.Errorf("undone: clock %d, news %v, turn %v, moves %v", w.clocks[ash].Value, news(), v.Turn, v.Factions[0].Moves)
	}

	// Kept again, the same day's played night brings no second turn; a night
	// on a later day does.
	_, err = svc.Keep(ctx, camp, dir, id, nil)
	ok(err)
	ok(svc.TimePassed(ctx, camp, CauseNight))
	if screen().Turn != nil {
		t.Error("a played night gave the same day a second turn")
	}
	w.day = "4 Frost"
	ok(svc.TimePassed(ctx, camp, CauseNight))
	v = screen()
	if v.Turn == nil {
		t.Fatal("a played night on a new day gave no turn")
	}

	// A full clock and one taken off its page both say so and tick nothing.
	w.clocks[ash].Value = 6
	if got := screen().Turn.Steps[0]; got.Told || got.Clock != "Its clock is full at 6 of 6, so nothing ticks." {
		t.Errorf("full clock = %+v", got)
	}
	gone := w.clocks[ash]
	w.clocks[ash] = nil
	if got := screen(); !got.Factions[0].Lost {
		t.Error("a deleted clock is not reported")
	}
	missed, err = svc.Keep(ctx, camp, dir, v.Turn.ID, nil)
	ok(err)
	if len(missed) != 0 {
		t.Errorf("a deleted clock counts as a failure: %v", missed)
	}
	w.clocks[ash] = gone

	// A clock that refuses is named; the rest of the turn stands.
	w.clocks[ash].Value, w.refuse, w.day = 1, true, "5 Frost"
	ok(svc.TimePassed(ctx, camp, CauseDay))
	missed, err = svc.Keep(ctx, camp, dir, screen().Turn.ID, nil)
	ok(err)
	if len(missed) != 1 || missed[0] != "Ash Court" {
		t.Errorf("missed = %v", missed)
	}

	// A page put in the trash leaves the card, so keeping the turn must not
	// tell its news either.
	w.refuse, w.day = false, "6 Frost"
	ok(svc.AddMove(ctx, camp, dir, briar, MoveInput{Body: ptr("Hide"), News: ptr("Briar is gone.")}))
	ok(svc.TimePassed(ctx, camp, CauseDay))
	w.names = map[string]string{ash: "Ash Court"}
	_, err = svc.Keep(ctx, camp, dir, screen().Turn.ID, nil)
	ok(err)
	if n := news(); len(n) != 1 {
		t.Errorf("a trashed faction's news was told: %+v", n)
	}
	w.names[briar] = "Briar"

	// Rolling: a 3 stays put until the Director says otherwise, a 4 moves.
	for _, n := range []int{3, 4} {
		svc.d6 = func() int { return n }
		ok(svc.SaveFaction(ctx, camp, dir, briar, FactionInput{Pace: ptr(PaceRoll)}))
		ok(svc.SaveFaction(ctx, camp, dir, ash, FactionInput{Pace: ptr(PaceWait)}))
		ok(svc.TimePassed(ctx, camp, CauseDay))
		tv := screen().Turn
		if len(tv.Steps) != 1 || tv.Steps[0].Moves != (n >= RollNeed) || tv.Steps[0].Rolled != n {
			t.Errorf("rolled %d: %+v", n, tv.Steps)
		}
		if n < RollNeed {
			ok(svc.SaveStep(ctx, camp, dir, StepInput{ID: tv.Steps[0].ID, Move: true}))
			if !screen().Turn.Steps[0].Moves {
				t.Error("Move anyway did not move them")
			}
		}
		ok(svc.Drop(ctx, camp, dir, tv.ID))
	}

	// A copy carries factions, moves ahead and news, never the clock itself.
	doc, err := svc.Export(ctx, camp)
	ok(err)
	if len(doc.Factions) != 2 || len(doc.News) != 1 || !doc.Factions[0].Clock {
		t.Errorf("export = %+v", doc)
	}

	// Under a calendar that is the Director's only, no line carries a date: not
	// one told before, not one a turn drafted then tells later. The Director's
	// card keeps its date, and a played night still finds the day it has had.
	dates := func() string {
		t.Helper()
		var out []string
		for _, n := range news() {
			out = append(out, n.GameLabel)
		}
		return strings.Join(out, "|")
	}
	if got := dates(); got != "3 Frost" {
		t.Fatalf("dates before hiding = %q", got)
	}
	w.hidden, w.day = true, "9 Frost"
	if got := dates(); got != "" {
		t.Errorf("a hidden calendar's date is told: %q", got)
	}
	ok(svc.AddNews(ctx, camp, dir, "Posted by hand."))
	ok(svc.AddMove(ctx, camp, dir, ash, MoveInput{Body: ptr("Wait"), News: ptr("Drafted while hidden.")}))
	ok(svc.TimePassed(ctx, camp, CauseDay))
	tv := screen().Turn
	if tv == nil {
		t.Fatal("no turn under a hidden calendar")
	}
	if last, err := svc.repo.Latest(ctx, camp); err != nil || last.GameLabel != "9 Frost" || last.NewsLabel != "" {
		t.Errorf("stored turn = %+v, %v", last, err)
	}
	w.hidden = false
	in := make([]StepInput, 0, len(tv.Steps))
	for _, st := range tv.Steps {
		in = append(in, StepInput{ID: st.ID, Keep: ptr(true), News: ptr("Told later.")})
	}
	_, err = svc.Keep(ctx, camp, dir, tv.ID, in)
	ok(err)
	if got, n := dates(), len(news()); n < 3 || strings.Trim(got, "|") != "3 Frost" {
		t.Errorf("dates after showing the calendar again = %q over %d lines", got, n)
	}
	w.hidden = true
	ok(svc.TimePassed(ctx, camp, CauseNight))
	if screen().Turn != nil {
		t.Error("a hidden calendar's day was given a second turn")
	}
	w.hidden = false

	// Off means off, for the players' block too.
	w.on = false
	if _, _, shown, _ := svc.NewsForPlayers(ctx, camp); shown {
		t.Error("the news shows with the add-on off")
	}
	ok(svc.TimePassed(ctx, camp, CauseDay))
	w.on = true
	if screen().Turn != nil {
		t.Error("a turn was offered with the add-on off")
	}
}
