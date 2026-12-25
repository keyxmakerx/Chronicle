package herothreads

// Hero threads live in hand-written SQL, so these run through the service
// against a migrated scratch schema. They skip when CHRONICLE_TEST_DB_DSN is
// unset or no server answers.

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io/fs"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/database"
	"github.com/keyxmakerx/chronicle/internal/templates/layouts"
)

const (
	camp   = "00000000-0000-0000-0000-000000000010"
	camp2  = "00000000-0000-0000-0000-000000000020"
	owner  = "00000000-0000-0000-0000-000000000001"
	bex    = "00000000-0000-0000-0000-000000000011"
	cole   = "00000000-0000-0000-0000-000000000012"
	chapel = "00000000-0000-0000-0000-000000000013"
	ilva   = "00000000-0000-0000-0000-000000000014"
	npc    = "00000000-0000-0000-0000-000000000015"
	other  = "00000000-0000-0000-0000-000000000021"
)

// world is the campaign around the plugin.
type world struct {
	names   map[string]string
	secret  map[string]bool // pages only a Director may open
	heroes  map[string]Hero
	seen    map[string]string
	played  []PlayedNight
	planned []PlannedNight
	on      bool
}

func (w *world) Hero(_ context.Context, campaignID, id string) (Hero, bool, error) {
	if w.names[id] == "" || campaignID != camp {
		return Hero{}, false, nil
	}
	h := w.heroes[id]
	h.ID = id
	return h, true, nil
}

func (w *world) Openable(_ context.Context, _ string, ids []string, v Viewer) (map[string]string, error) {
	out := map[string]string{}
	for _, id := range ids {
		if n := w.names[id]; n != "" && (v.Role >= 3 || !w.secret[id]) {
			out[id] = n
		}
	}
	return out, nil
}

func (w *world) Find(_ context.Context, _, _ string, v Viewer) ([]Page, error) {
	var out []Page
	for _, id := range []string{bex, chapel, ilva} {
		if v.Director || !w.secret[id] {
			out = append(out, Page{ID: id, Name: w.names[id]})
		}
	}
	return out, nil
}

func (w *world) Played(context.Context, string) ([]PlayedNight, error) { return w.played, nil }
func (w *world) Planned(context.Context, string, time.Time) ([]PlannedNight, error) {
	return w.planned, nil
}
func (w *world) LastSeen(context.Context, string, []string) (map[string]string, error) {
	return w.seen, nil
}

type switchOf struct{ *world }

func (s switchOf) On(context.Context, string) (bool, error) { return s.on, nil }

var (
	dir    = Viewer{UserID: owner, Role: 3, Director: true}
	tam    = Viewer{UserID: "tam", Role: 1}
	jo     = Viewer{UserID: "jo", Role: 1}
	scribe = Viewer{UserID: "s", Role: 2}
	guest  = Viewer{}
)

func testDB(t *testing.T) *sql.DB {
	t.Helper()
	raw := os.Getenv("CHRONICLE_TEST_DB_DSN")
	if raw == "" {
		t.Skip("set CHRONICLE_TEST_DB_DSN to run the hero threads' database tests")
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
	name := fmt.Sprintf("chronicle_herothreads_%06d", rand.Intn(1000000)) //nolint:gosec // scratch schema name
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
			t.Fatalf("hero threads migrations: %v", res.Error)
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
		exec(`INSERT INTO entity_types (campaign_id, slug, name, name_plural) VALUES (?,?,?,?)`, c, "character", "Character", "Characters")
	}
	for id, c := range map[string]string{bex: camp, cole: camp, chapel: camp, ilva: camp, npc: camp, other: camp2} {
		exec(`INSERT INTO entities (id, campaign_id, entity_type_id, name, slug, is_private, visibility, created_by, created_at, updated_at)
			VALUES (?, ?, (SELECT id FROM entity_types WHERE campaign_id = ? AND slug = 'character'), ?, ?, false, 'default', ?, NOW(), NOW())`,
			id, c, c, id, id, owner)
	}
	return db
}

func ptr[T any](v T) *T { return &v }

type rig struct {
	t   *testing.T
	ctx context.Context
	w   *world
	svc *service
	db  *sql.DB
}

func newRig(t *testing.T) *rig {
	db := testDB(t)
	w := &world{
		names:  map[string]string{bex: "Bex", cole: "Cole", chapel: "The drowned chapel", ilva: "Sister Ilva", npc: "Innkeeper"},
		secret: map[string]bool{ilva: true}, seen: map[string]string{}, on: true,
		heroes: map[string]Hero{bex: {PlayerID: "tam", PlayerName: "Tam"}, cole: {PlayerID: "jo", PlayerName: "Jo"}},
	}
	svc := NewService(NewRepository(db), w, w, switchOf{w}).(*service)
	r := &rig{t: t, ctx: context.Background(), w: w, db: db, svc: svc}
	r.on("2026-01-01")
	return r
}

// on sets the clock to a day.
func (r *rig) on(date string) {
	at, _ := time.Parse(day, date)
	r.svc.now = func() time.Time { return at.Add(12 * time.Hour) }
}

func (r *rig) ok(err error) {
	r.t.Helper()
	if err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) add(hero string, v Viewer, body, about string) int64 {
	r.t.Helper()
	id, err := r.svc.Add(r.ctx, camp, hero, v, ThreadInput{Body: &body, About: &about})
	r.ok(err)
	return id
}

func (r *rig) dm(hero string) *HeroView {
	r.t.Helper()
	_, v, ok, err := r.svc.OnPage(r.ctx, camp, hero, dir)
	r.ok(err)
	if !ok {
		r.t.Fatal("the Director gets no block")
	}
	return v
}

func (r *rig) state(hero string) string {
	r.t.Helper()
	return r.dm(hero).Threads[0].State
}

func nights(dates ...string) (out []PlayedNight) {
	for _, d := range dates {
		out = append(out, PlayedNight{Date: d, Missed: map[string]bool{}})
	}
	return out
}

// draw is the page block as a reader is sent it, "" when they get none.
func (r *rig) draw(hero string, v Viewer) string {
	r.t.Helper()
	mine, dm, ok, err := r.svc.OnPage(r.ctx, camp, hero, v)
	r.ok(err)
	if !ok {
		return ""
	}
	var b strings.Builder
	r.ok(PageBlock(mine, dm).Render(r.ctx, &b))
	return b.String()
}

func TestOnlyThePlayerAndDirectorsReachAThread(t *testing.T) {
	r := newRig(t)
	id := r.add(bex, tam, "My sister went missing", chapel)
	for name, v := range map[string]Viewer{"other player": jo, "scribe": scribe, "guest": guest} {
		if got := r.draw(bex, v); got != "" {
			t.Errorf("%s is sent %q", name, got)
		}
		_, addErr := r.svc.Add(r.ctx, camp, bex, v, ThreadInput{Body: ptr("x")})
		_, findErr := r.svc.FindPages(r.ctx, camp, bex, "x", v)
		_, _, partyErr := r.svc.Party(r.ctx, camp, v)
		for what, err := range map[string]error{
			"add": addErr, "find": findErr, "party": partyErr,
			"save":   r.svc.Save(r.ctx, camp, v, id, ThreadInput{Body: ptr("x")}),
			"settle": r.svc.Settle(r.ctx, camp, v, id, true),
			"remove": r.svc.Remove(r.ctx, camp, v, id),
		} {
			if !isNotFound(err) {
				t.Errorf("%s may %s: %v", name, what, err)
			}
		}
	}
	// What only Directors may do is refused to the hero's own player too.
	for what, err := range map[string]error{
		"plan":      r.svc.Plan(r.ctx, camp, tam, id, PlanInput{}),
		"came up":   r.svc.CameUp(r.ctx, camp, tam, id),
		"undo":      r.svc.UndoCameUp(r.ctx, camp, tam, id, ""),
		"follow":    r.svc.Follow(r.ctx, camp, tam, id, chapel),
		"unfollow":  r.svc.Unfollow(r.ctx, camp, tam, id, chapel),
		"elsewhere": r.svc.Remove(r.ctx, camp2, dir, id),
	} {
		if !isNotFound(err) {
			t.Errorf("%s: %v", what, err)
		}
	}
	// A player who can't open their hero's page reaches nothing on it.
	r.w.secret[bex] = true
	if got := r.draw(bex, tam); got != "" {
		t.Errorf("a hidden hero's player is sent %q", got)
	}
}

func TestThePlayerIsNeverToldWhatDirectorsKeep(t *testing.T) {
	r := newRig(t)
	id := r.add(bex, tam, "My sister went missing", chapel)
	r.add(bex, tam, "I owe the guild", "")
	before := r.draw(bex, tam)

	r.ok(r.svc.Follow(r.ctx, camp, dir, id, ilva))
	r.w.played = nights("2026-01-09", "2026-01-16", "2026-01-23", "2026-01-30")
	r.on("2026-01-31")
	r.w.planned = []PlannedNight{{SessionID: "n1", Date: "2026-02-06", OneOff: true, Next: true}}
	if got := r.state(bex); got != "quiet for 4 nights" {
		t.Errorf("state = %q", got)
	}
	r.ok(r.svc.Plan(r.ctx, camp, dir, id, PlanInput{Session: "n1", Date: "2026-02-06"}))
	r.ok(r.svc.CameUp(r.ctx, camp, dir, id))
	if after := r.draw(bex, tam); after != before {
		t.Errorf("the player's block changed:\n%s\n---\n%s", before, after)
	}
	if !strings.Contains(before, "Only you and the "+layouts.DefaultGMTerm+" see this") {
		t.Error("the block does not say who reads it")
	}
	// The type itself has nowhere to put a Director's part.
	pt := reflect.TypeOf(PlayerThread{})
	var fields []string
	for i := range pt.NumField() {
		fields = append(fields, pt.Field(i).Name)
	}
	if got := strings.Join(fields, " "); got != "ID Body About Settled" {
		t.Errorf("PlayerThread holds %q", got)
	}
}

func TestAboutIsNamedOnlyWhileTheReaderCanOpenIt(t *testing.T) {
	r := newRig(t)
	id := r.add(bex, dir, "Someone lied to me", ilva)
	if got := r.draw(bex, tam); strings.Contains(got, "Ilva") || strings.Contains(got, ilva) {
		t.Error("a hidden page is named to the player")
	}
	if !strings.Contains(r.draw(bex, dir), "Sister Ilva") {
		t.Error("the Director doesn't see the page")
	}
	// Changing the words keeps a page the player isn't shown.
	r.ok(r.svc.Save(r.ctx, camp, tam, id, ThreadInput{Body: ptr("Someone lied")}))
	r.w.secret[ilva] = false
	if !strings.Contains(r.draw(bex, tam), "Sister Ilva") {
		t.Error("an opened page is not named to the player")
	}
	r.w.secret[ilva] = true
	// A player can't tell a hidden page from one that isn't there.
	hidden := r.svc.Save(r.ctx, camp, tam, id, ThreadInput{About: ptr(ilva)})
	missing := r.svc.Save(r.ctx, camp, tam, id, ThreadInput{About: ptr(other)})
	if hidden == nil || missing == nil || apperror.SafeMessage(hidden) != apperror.SafeMessage(missing) {
		t.Errorf("hidden %v, missing %v", hidden, missing)
	}
	list, err := r.svc.FindPages(r.ctx, camp, bex, "x", tam)
	r.ok(err)
	if len(list) != 1 || list[0].ID != chapel {
		t.Errorf("the player finds %v", list)
	}
}

func TestQuietCounting(t *testing.T) {
	r := newRig(t)
	id := r.add(bex, tam, "I owe the guild", chapel)
	r.on("2026-02-28")
	if got := r.state(bex); got != "not come up yet" {
		t.Errorf("new: %q", got)
	}
	// A page seen before the thread was written says nothing about it.
	r.w.seen[chapel] = "2025-12-20"
	r.w.played = nights("2025-12-20", "2026-01-01", "2026-01-09", "2026-01-16", "2026-01-23")
	if got := r.dm(bex).Threads[0]; got.State != "quiet for 3 nights" || !got.Quiet {
		t.Errorf("three nights: %+v", got)
	}
	// Nights the hero's player missed don't count.
	r.w.played[3].Missed["tam"] = true
	if got := r.dm(bex).Threads[0]; got.State != "quiet for 2 nights" || got.Quiet {
		t.Errorf("one missed: %+v", got)
	}
	r.w.played[3].Missed = map[string]bool{"jo": true}
	// Any followed page counts, the Director's own too.
	r.ok(r.svc.Follow(r.ctx, camp, dir, id, ilva))
	r.w.seen[ilva] = "2026-01-16"
	if got := r.state(bex); got != "quiet for 1 night" {
		t.Errorf("followed: %q", got)
	}
	r.w.seen[ilva] = "2026-01-23"
	if got := r.dm(bex).Threads[0]; got.State != "came up last game" || got.CanMark {
		t.Errorf("seen last: %+v", got)
	}
	r.ok(r.svc.Unfollow(r.ctx, camp, dir, id, ilva))
	if got := r.state(bex); got != "quiet for 3 nights" {
		t.Errorf("unfollowed: %q", got)
	}
}

func TestCameUpAndItsUndo(t *testing.T) {
	r := newRig(t)
	id := r.add(bex, tam, "I owe the guild", "")
	r.w.played = nights("2026-01-09", "2026-01-16", "2026-01-23")
	r.on("2026-01-17")
	r.ok(r.svc.CameUp(r.ctx, camp, dir, id))
	r.on("2026-01-24")
	if got := r.dm(bex).Threads[0]; got.State != "quiet for 1 night" || got.Was != "2026-01-17" {
		t.Errorf("after the mark: %+v", got)
	}
	r.ok(r.svc.CameUp(r.ctx, camp, dir, id))
	if got := r.state(bex); got != "came up last game" {
		t.Errorf("marked again: %q", got)
	}
	r.ok(r.svc.UndoCameUp(r.ctx, camp, dir, id, "2026-01-17"))
	if got := r.state(bex); got != "quiet for 1 night" {
		t.Errorf("undone: %q", got)
	}
	r.ok(r.svc.UndoCameUp(r.ctx, camp, dir, id, ""))
	if got := r.state(bex); got != "quiet for 3 nights" {
		t.Errorf("undone to never: %q", got)
	}
	for _, bad := range []string{"tomorrow", "2026-01-25"} {
		if r.svc.UndoCameUp(r.ctx, camp, dir, id, bad) == nil {
			t.Errorf("%q is taken as a day it came up", bad)
		}
	}
}

func TestPlanLastsOnlyAsLongAsItsNight(t *testing.T) {
	r := newRig(t)
	id := r.add(bex, tam, "I owe the guild", "")
	r.w.played = nights("2026-01-09", "2026-01-16", "2026-01-23")
	r.on("2026-01-24")
	friday := PlannedNight{SessionID: "n1", Date: "2026-01-30", Next: true}
	if r.svc.Plan(r.ctx, camp, dir, id, PlanInput{Session: "n1", Date: "2026-01-30"}) == nil {
		t.Error("planned with no night ahead")
	}
	if !strings.Contains(r.draw(bex, dir), "No game night is planned") {
		t.Error("the block doesn't say why it can't be planned")
	}
	r.w.planned = []PlannedNight{friday}
	if r.svc.Plan(r.ctx, camp, dir, id, PlanInput{Session: "n1", Date: "2026-02-06"}) == nil {
		t.Error("planned for a night that isn't the next one")
	}
	if !strings.Contains(r.draw(bex, dir), "Plan it for Fri 30 Jan") {
		t.Error("the button doesn't name the night")
	}
	r.ok(r.svc.Plan(r.ctx, camp, dir, id, PlanInput{Session: "n1", Date: "2026-01-30"}))
	is := func(when, want string) {
		t.Helper()
		if got := r.state(bex); got != want {
			t.Errorf("%s: %q, want %q", when, got, want)
		}
	}
	is("planned", "planned for Fri 30 Jan")
	r.w.planned = nil
	is("cancelled or deleted", "quiet for 3 nights")
	r.w.planned = []PlannedNight{{SessionID: "n1", Date: "2026-01-31", Next: true}}
	is("a series without that night", "quiet for 3 nights")
	r.w.planned[0].OneOff = true
	is("a one-off night that moved", "planned for Sat 31 Jan")
	r.w.planned = []PlannedNight{{SessionID: "n2", Date: "2026-01-30", Next: true}}
	is("a series handed on", "planned for Fri 30 Jan")

	r.w.planned[0].OneOff = true
	is("another one-off night on that day", "quiet for 3 nights")

	// Played without it: the nudge is back. It came up that night: it isn't.
	r.w.planned = nil
	r.w.played = append(r.w.played, nights("2026-01-30")...)
	is("played", "quiet for 4 nights")
	r.w.planned = []PlannedNight{friday}
	r.w.played = r.w.played[:3]
	r.on("2026-01-30")
	if !r.dm(bex).Threads[0].CanMark {
		t.Error("it can't be marked on the night itself")
	}
	r.ok(r.svc.CameUp(r.ctx, camp, dir, id))
	is("came up on the night", "came up last game")
	r.ok(r.svc.Plan(r.ctx, camp, dir, id, PlanInput{}))
}

func TestOrderSettlingAndHandingOver(t *testing.T) {
	r := newRig(t)
	first := r.add(bex, tam, "First", "")
	r.add(bex, dir, "Second", "")
	r.ok(r.svc.Save(r.ctx, camp, tam, first, ThreadInput{Body: ptr("First, changed")}))
	r.w.played = nights("2026-01-09", "2026-01-16", "2026-01-23")
	r.on("2026-01-24")
	r.ok(r.svc.CameUp(r.ctx, camp, dir, first))
	mine := func() string { return r.draw(bex, tam) }
	if a, b := strings.Index(mine(), "First, changed"), strings.Index(mine(), "Second"); a < 0 || b < a {
		t.Error("the player's threads are not in the order they were written")
	}
	party := func() *HeroView {
		t.Helper()
		m, ok, err := r.svc.Party(r.ctx, camp, dir)
		r.ok(err)
		if !ok {
			t.Fatal("no party")
		}
		return m[bex]
	}
	if l := party().Lead(); l == nil || l.Body != "Second" || !l.Quiet {
		t.Errorf("lead = %+v", l)
	}
	r.ok(r.svc.Settle(r.ctx, camp, tam, first, true))
	if n := len(party().Threads); n != 1 {
		t.Errorf("a settled thread is still in the party card: %d", n)
	}
	if !strings.Contains(mine(), "Reopen") {
		t.Error("a settled thread can't be reopened")
	}
	r.ok(r.svc.Settle(r.ctx, camp, tam, first, false))

	if !strings.Contains(r.draw(bex, dir), "Tam no longer does") {
		t.Error("the Director isn't told what handing the hero over does")
	}
	r.w.heroes[bex] = Hero{PlayerID: "jo", PlayerName: "Jo"}
	if mine() != "" || !strings.Contains(r.draw(bex, jo), "Second") {
		t.Error("the threads did not follow the hero to its new player")
	}
	r.w.heroes[bex] = Hero{Playable: true}
	if r.draw(bex, jo) != "" || r.draw(bex, tam) != "" || !strings.Contains(r.draw(bex, dir), "until someone claims the hero") {
		t.Error("an unclaimed hero's threads are not the Directors' alone")
	}
	// A page that is nobody's hero stays clear of the block.
	if got := r.draw(npc, dir); got != "" {
		t.Errorf("an NPC gets %q", got)
	}
	r.w.on = false
	if r.draw(bex, dir) != "" {
		t.Error("the block draws with the add-on off")
	}
	r.ok(r.svc.Remove(r.ctx, camp, dir, first))
}

func TestLimits(t *testing.T) {
	r := newRig(t)
	for _, body := range []string{"", "  \n ", strings.Repeat("é", MaxBody+1)} {
		if _, err := r.svc.Add(r.ctx, camp, bex, tam, ThreadInput{Body: &body}); err == nil {
			t.Errorf("%d characters were taken", len(body))
		}
	}
	if _, err := r.svc.Add(r.ctx, camp, bex, tam, ThreadInput{}); err == nil {
		t.Error("a thread without words was taken")
	}
	for i := range MaxThreads {
		r.add(bex, tam, fmt.Sprint("t", i), "")
	}
	if _, err := r.svc.Add(r.ctx, camp, bex, tam, ThreadInput{Body: ptr("one more")}); err == nil {
		t.Error("there is no limit")
	}
}

func TestArchiveKeepsThreadsAndLeavesPlans(t *testing.T) {
	r := newRig(t)
	id := r.add(bex, tam, "My sister went missing", chapel)
	r.ok(r.svc.Follow(r.ctx, camp, dir, id, ilva))
	r.w.seen[ilva] = "2026-01-09"
	r.on("2026-01-20")
	r.w.planned = []PlannedNight{{SessionID: "n1", Date: "2026-01-30", Next: true}}
	r.ok(r.svc.Plan(r.ctx, camp, dir, id, PlanInput{Session: "n1", Date: "2026-01-30"}))
	r.ok(r.svc.Settle(r.ctx, camp, tam, r.add(bex, tam, "Done with", ""), true))
	r.add(cole, jo, "Lost hero", "")
	r.add(npc, dir, "In the trash", "")
	r.w.names[npc] = ""
	doc, err := r.svc.Export(r.ctx, camp)
	r.ok(err)
	raw, err := json.Marshal(doc)
	r.ok(err)
	if strings.Contains(string(raw), "2026-01-30") {
		t.Error("a plan is in the copy")
	}
	var back Archive
	r.ok(json.Unmarshal(raw, &back))
	_, err = r.db.Exec(`DELETE FROM hero_threads`)
	r.ok(err)
	r.w.seen, r.w.played = nil, nights("2026-01-09", "2026-01-16")
	left, err := r.svc.Import(r.ctx, camp, &back, func(id string) (string, bool) { return id, id != "" && id != cole })
	r.ok(err)
	if len(left) != 1 {
		t.Errorf("left = %q", left)
	}
	v := r.dm(bex)
	if len(v.Threads) != 2 || v.Threads[0].About == nil || len(v.Threads[0].Follows) != 1 ||
		v.Threads[0].Was != "2026-01-09" || v.Threads[0].State != "quiet for 1 night" || !v.Threads[1].Settled {
		t.Errorf("came back as %+v", v.Threads)
	}
}
