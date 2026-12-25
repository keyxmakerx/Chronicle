package mysteries

// The board, the found mark and what players read live in hand-written SQL, so
// they run here against a migrated scratch schema, through the service. Skips
// when CHRONICLE_TEST_DB_DSN is unset or no server answers.

import (
	"context"
	"database/sql"
	"encoding/json"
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
	camp   = "00000000-0000-0000-0000-000000000010"
	camp2  = "00000000-0000-0000-0000-000000000020"
	owner  = "00000000-0000-0000-0000-000000000001"
	ash    = "00000000-0000-0000-0000-000000000011"
	briar  = "00000000-0000-0000-0000-000000000012"
	letter = "00000000-0000-0000-0000-000000000013"
	other  = "00000000-0000-0000-0000-000000000021"
)

// world is the campaign around the plugin.
type world struct {
	names   map[string]string // live pages of camp
	secret  map[string]bool   // pages only a Director may open
	seen    map[string]bool
	rumours map[string][]Rumour
	on      bool
}

func (w *world) Names(_ context.Context, campaignID string, ids []string) (map[string]string, error) {
	out := map[string]string{}
	for _, id := range ids {
		if n, ok := w.names[id]; ok && campaignID != "" {
			out[id] = n
		}
	}
	return out, nil
}

func (w *world) Openable(ctx context.Context, campaignID string, ids []string, v Viewer) (map[string]string, error) {
	out, err := w.Names(ctx, campaignID, ids)
	for id := range out {
		if w.secret[id] && !v.Director {
			delete(out, id)
		}
	}
	return out, err
}

func (w *world) Find(context.Context, string, string, Viewer) ([]Page, error) {
	return []Page{{ID: ash, Name: "Old abbot"}, {ID: briar, Name: "Ferryman"}}, nil
}

func (w *world) Seen(context.Context, string, []string) (map[string]bool, error) { return w.seen, nil }

type rumoursOf struct{ *world }

func (r rumoursOf) On(_ context.Context, _, id string, _ Viewer) ([]Rumour, error) {
	return r.rumours[id], nil
}

type switchOf struct{ *world }

func (s switchOf) On(context.Context, string) (bool, error) { return s.on, nil }

var (
	dir    = Viewer{UserID: owner, Role: 3, Director: true}
	scribe = Viewer{UserID: "s", Role: 2}
)

func testDB(t *testing.T) *sql.DB {
	t.Helper()
	raw := os.Getenv("CHRONICLE_TEST_DB_DSN")
	if raw == "" {
		t.Skip("set CHRONICLE_TEST_DB_DSN to run the mysteries' database tests")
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
	name := fmt.Sprintf("chronicle_mysteries_%06d", rand.Intn(1000000)) //nolint:gosec // scratch schema name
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
			t.Fatalf("mysteries migrations: %v", res.Error)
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
	for id, c := range map[string]string{ash: camp, briar: camp, letter: camp, other: camp2} {
		exec(`INSERT INTO entities (id, campaign_id, entity_type_id, name, slug, is_private, visibility, created_by, created_at, updated_at)
			VALUES (?, ?, (SELECT id FROM entity_types WHERE campaign_id = ? AND slug = 'faction'), ?, ?, false, 'default', ?, NOW(), NOW())`,
			id, c, c, id, id, owner)
	}
	return db
}

func ptr[T any](v T) *T { return &v }

type rig struct {
	t   *testing.T
	ctx context.Context
	w   *world
	svc Service
	db  *sql.DB
}

func newRig(t *testing.T) *rig {
	db := testDB(t)
	w := &world{names: map[string]string{ash: "Old abbot", briar: "Ferryman", letter: "Court letter"},
		secret: map[string]bool{}, seen: map[string]bool{}, rumours: map[string][]Rumour{}, on: true}
	return &rig{t: t, ctx: context.Background(), w: w, db: db,
		svc: NewService(NewRepository(db), w, w, rumoursOf{w}, switchOf{w})}
}

func (r *rig) ok(err error) {
	r.t.Helper()
	if err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) made(id int64, err error) int64 {
	r.t.Helper()
	r.ok(err)
	return id
}

func (r *rig) answer(id int64) AnswerView {
	r.t.Helper()
	v, _, err := r.svc.Screen(r.ctx, camp, dir)
	r.ok(err)
	for _, m := range v.Mysteries {
		for _, a := range m.Answers {
			if a.ID == id {
				return a
			}
		}
	}
	r.t.Fatalf("no answer %d on the card", id)
	return AnswerView{}
}

// players is what a Scribe reads, as one string.
func (r *rig) players() string {
	r.t.Helper()
	groups, _, err := r.svc.ForPlayers(r.ctx, camp, scribe)
	r.ok(err)
	var b strings.Builder
	for _, g := range groups {
		b.WriteString("[" + g.Heading + "]")
		for _, l := range g.Lines {
			b.WriteString(l.Body + "@" + l.Page + ";")
		}
	}
	return b.String()
}

func TestDB_WaysInAreCounted(t *testing.T) {
	r := newRig(t)
	m := r.made(r.svc.AddMystery(r.ctx, camp, dir, "Who drowned the saint?"))
	a := r.made(r.svc.AddAnswer(r.ctx, camp, dir, m, "Her own priests drowned her"))
	if got := r.answer(a); !got.Risk || got.Sub != "No way in yet. Add 3" {
		t.Errorf("no ways: %+v", got)
	}
	first := r.made(r.svc.AddWay(r.ctx, camp, dir, a, WayInput{Page: ash, Hint: ptr("He crosses himself")}))
	if got := r.answer(a); got.Sub != "Only 1 way in. Add 2 more" || !strings.Contains(got.Tip, "Old abbot") || got.Fresh != 1 {
		t.Errorf("one way: %+v", got)
	}
	if _, err := r.svc.AddWay(r.ctx, camp, dir, a, WayInput{Page: ash}); apperror.SafeCode(err) != 409 {
		t.Errorf("the same page twice: %v", err)
	}
	if _, err := r.svc.AddWay(r.ctx, camp, dir, a, WayInput{Page: other}); apperror.SafeCode(err) != 404 {
		t.Errorf("another campaign's page became a way in: %v", err)
	}
	r.made(r.svc.AddWay(r.ctx, camp, dir, a, WayInput{Page: briar}))
	third := r.made(r.svc.AddWay(r.ctx, camp, dir, a, WayInput{Page: letter}))
	if got := r.answer(a); got.Risk || got.Sub != "3 ways in" || got.Tip != "" {
		t.Errorf("three ways: %+v", got)
	}

	// Only a record says a page was seen; a rumour is heard already.
	r.w.seen[ash] = true
	if got := r.answer(a); got.Risk || got.Sub != "3 ways in, 1 already seen" || got.Fresh != 2 || got.Spent != 1 {
		t.Errorf("one seen: %+v", got)
	}
	r.w.rumours[letter] = []Rumour{{ID: "r1", Quote: "The priests wept"}}
	if err := r.svc.SaveWay(r.ctx, camp, dir, third, WayInput{Rumour: ptr("nope")}); err == nil {
		t.Error("a rumour that is not on the page was taken")
	}
	r.ok(r.svc.SaveWay(r.ctx, camp, dir, third, WayInput{Rumour: ptr("r1")}))
	if got := r.answer(a); got.Sub != "3 ways in, 2 already seen or heard" {
		t.Errorf("seen and heard: %q", got.Sub)
	}
	r.w.seen[briar] = true
	if got := r.answer(a); !got.Risk || got.Sub != "Every clue seen, still not found" {
		t.Errorf("all spent: %+v", got)
	}

	// A page in the trash stops counting until it is back.
	r.w.seen = map[string]bool{}
	delete(r.w.names, ash)
	got := r.answer(a)
	if got.Sub != "Only 2 ways in. Add 1 more" || !got.Ways[0].Trashed || got.Ways[0].ID != first {
		t.Errorf("trashed page: %+v", got)
	}
	r.ok(r.svc.RemoveWay(r.ctx, camp, dir, first))
	if n := len(r.answer(a).Ways); n != 2 {
		t.Errorf("%d ways after removing one", n)
	}
}

func TestDB_PlayersReadOnlyWhatTheyAreShown(t *testing.T) {
	r := newRig(t)
	m := r.made(r.svc.AddMystery(r.ctx, camp, dir, "Who drowned the saint?"))
	a := r.made(r.svc.AddAnswer(r.ctx, camp, dir, m, "Brenn owes the Ashen Court"))
	b := r.made(r.svc.AddAnswer(r.ctx, camp, dir, m, "Her own priests drowned her"))
	r.made(r.svc.AddWay(r.ctx, camp, dir, a, WayInput{Page: ash, Hint: ptr("SECRET HINT")}))

	// Found privately: nothing for players until it is shown from the same row.
	r.ok(r.svc.Find(r.ctx, camp, dir, a, FoundInput{Page: ash, Line: "ignored", Heading: "ignored"}))
	if got := r.players(); got != "" {
		t.Fatalf("players read a private find: %q", got)
	}
	if err := r.svc.Find(r.ctx, camp, dir, a, FoundInput{}); apperror.SafeCode(err) != 409 {
		t.Errorf("found twice: %v", err)
	}
	if err := r.svc.Tell(r.ctx, camp, dir, b, FoundInput{Line: "x"}); apperror.SafeCode(err) != 409 {
		t.Errorf("an answer nobody found was shown: %v", err)
	}
	r.ok(r.svc.Tell(r.ctx, camp, dir, a, FoundInput{Line: "Brenn is in debt.", Heading: "The drowned saint"}))
	want := "[The drowned saint]Brenn is in debt.@Old abbot;"
	if got := r.players(); got != want {
		t.Fatalf("players read %q, want %q", got, want)
	}

	// The Director's own words change nothing players read.
	r.ok(r.svc.SaveMystery(r.ctx, camp, dir, m, MysteryInput{Title: ptr("SECRET TITLE")}))
	r.ok(r.svc.SaveAnswer(r.ctx, camp, dir, a, AnswerInput{Body: ptr("SECRET ANSWER")}))
	if got := r.players(); got != want {
		t.Errorf("renaming reached players: %q", got)
	}
	r.ok(r.svc.SaveAnswer(r.ctx, camp, dir, a, AnswerInput{Told: ptr("Brenn is deep in debt.")}))
	if got := r.players(); got != "[The drowned saint]Brenn is deep in debt.@Old abbot;" {
		t.Errorf("an edited line reads %q", got)
	}

	// The source page is checked for the reader each time.
	r.w.secret[ash] = true
	if got := r.players(); got != "[The drowned saint]Brenn is deep in debt.@;" {
		t.Errorf("a page hidden since is still named: %q", got)
	}
	raw, _, err := r.svc.ForPlayers(r.ctx, camp, scribe)
	r.ok(err)
	doc, _ := json.Marshal(raw)
	for _, s := range []string{"SECRET", "priests", ash, "Old abbot"} {
		if strings.Contains(string(doc), s) {
			t.Errorf("players are sent %q: %s", s, doc)
		}
	}
	r.w.on = false
	if _, on, _ := r.svc.ForPlayers(r.ctx, camp, scribe); on {
		t.Error("the block reads with the add-on off")
	}
	r.w.on = true

	// Undo puts back a heading reworded in the press it undoes.
	before := r.players()
	r.ok(r.svc.Find(r.ctx, camp, dir, b, FoundInput{Show: true, Line: "The priests did it.", Heading: "Who did it"}))
	if got := r.players(); !strings.HasPrefix(got, "[Who did it]") {
		t.Errorf("the reworded heading reads %q", got)
	}
	r.ok(r.svc.UndoFind(r.ctx, camp, dir, b, UndoInput{Heading: ptr("The drowned saint")}))
	if got := r.players(); got != before {
		t.Errorf("after Undo players read %q, want %q", got, before)
	}
	r.ok(r.svc.Find(r.ctx, camp, dir, b, FoundInput{}))
	r.ok(r.svc.UndoFind(r.ctx, camp, dir, b, UndoInput{}))
	if got := r.players(); got != before {
		t.Errorf("undoing a private mark changed %q to %q", before, got)
	}

	// Taking it back in any way takes the players' line too.
	r.ok(r.svc.Unfind(r.ctx, camp, dir, a))
	if got := r.players(); got != "" || r.answer(a).FoundAt != nil {
		t.Errorf("after untick players read %q", got)
	}
	show := FoundInput{Show: true, Line: "In debt.", Heading: "H"}
	r.ok(r.svc.Find(r.ctx, camp, dir, a, show))
	r.ok(r.svc.Untell(r.ctx, camp, dir, a))
	if got := r.players(); got != "" || r.answer(a).FoundAt == nil {
		t.Errorf("after hiding players read %q", got)
	}
	r.ok(r.svc.Tell(r.ctx, camp, dir, a, show))
	r.ok(r.svc.RemoveAnswer(r.ctx, camp, dir, a))
	if got := r.players(); got != "" {
		t.Errorf("after removing the answer players read %q", got)
	}
	r.ok(r.svc.Find(r.ctx, camp, dir, b, show))
	r.ok(r.svc.RemoveMystery(r.ctx, camp, dir, m))
	if got := r.players(); got != "" {
		t.Errorf("after removing the mystery players read %q", got)
	}
}

func TestDB_OnlyADirectorUsesIt(t *testing.T) {
	r := newRig(t)
	m := r.made(r.svc.AddMystery(r.ctx, camp, dir, "Q"))
	a := r.made(r.svc.AddAnswer(r.ctx, camp, dir, m, "A"))
	w := r.made(r.svc.AddWay(r.ctx, camp, dir, a, WayInput{Page: ash}))
	for name, try := range map[string]func(string, Viewer) error{
		"screen": func(c string, v Viewer) error { _, _, err := r.svc.Screen(r.ctx, c, v); return err },
		"page":   func(c string, v Viewer) error { _, _, err := r.svc.OnPage(r.ctx, c, ash, v); return err },
		"add":    func(c string, v Viewer) error { _, err := r.svc.AddMystery(r.ctx, c, v, "x"); return err },
		"save": func(c string, v Viewer) error {
			return r.svc.SaveMystery(r.ctx, c, v, m, MysteryInput{Title: ptr("x")})
		},
		"answer": func(c string, v Viewer) error { _, err := r.svc.AddAnswer(r.ctx, c, v, m, "x"); return err },
		"edit":   func(c string, v Viewer) error { return r.svc.SaveAnswer(r.ctx, c, v, a, AnswerInput{Body: ptr("x")}) },
		"pages":  func(c string, v Viewer) error { _, err := r.svc.FindPages(r.ctx, c, v, a, "x"); return err },
		"way": func(c string, v Viewer) error {
			_, err := r.svc.AddWay(r.ctx, c, v, a, WayInput{Page: briar})
			return err
		},
		"hint":    func(c string, v Viewer) error { return r.svc.SaveWay(r.ctx, c, v, w, WayInput{Hint: ptr("x")}) },
		"find":    func(c string, v Viewer) error { return r.svc.Find(r.ctx, c, v, a, FoundInput{}) },
		"tell":    func(c string, v Viewer) error { return r.svc.Tell(r.ctx, c, v, a, FoundInput{Line: "x"}) },
		"unfind":  func(c string, v Viewer) error { return r.svc.Unfind(r.ctx, c, v, a) },
		"undo":    func(c string, v Viewer) error { return r.svc.UndoFind(r.ctx, c, v, a, UndoInput{Heading: ptr("x")}) },
		"untell":  func(c string, v Viewer) error { return r.svc.Untell(r.ctx, c, v, a) },
		"cut way": func(c string, v Viewer) error { return r.svc.RemoveWay(r.ctx, c, v, w) },
		"cut a":   func(c string, v Viewer) error { return r.svc.RemoveAnswer(r.ctx, c, v, a) },
		"cut m":   func(c string, v Viewer) error { return r.svc.RemoveMystery(r.ctx, c, v, m) },
	} {
		if err := try(camp, scribe); apperror.SafeCode(err) != 404 {
			t.Errorf("%s: a Scribe got %v", name, err)
		}
		// Another campaign's Director reaches nothing here, whatever it answers.
		_ = try(camp2, dir)
	}
	got := r.answer(a)
	if got.Body != "A" || got.Question != "Q" || got.FoundAt != nil || len(got.Ways) != 1 || got.Ways[0].Hint != "" {
		t.Errorf("another campaign changed it: %+v", got)
	}
}

func TestDB_PageBlockAndCopy(t *testing.T) {
	r := newRig(t)
	m := r.made(r.svc.AddMystery(r.ctx, camp, dir, "Who drowned the saint?"))
	a := r.made(r.svc.AddAnswer(r.ctx, camp, dir, m, "The silver is the chapel's"))
	b := r.made(r.svc.AddAnswer(r.ctx, camp, dir, m, "Her own priests drowned her"))
	r.ok(r.svc.SaveAnswer(r.ctx, camp, dir, b, AnswerInput{Up: true}))
	r.made(r.svc.AddWay(r.ctx, camp, dir, a, WayInput{Page: ash, Hint: ptr("The maker's mark")}))
	r.made(r.svc.AddWay(r.ctx, camp, dir, a, WayInput{Page: briar}))
	r.ok(r.svc.Find(r.ctx, camp, dir, a, FoundInput{Page: ash, Show: true, Line: "Chapel silver.", Heading: "The saint"}))

	v, _, err := r.svc.OnPage(r.ctx, camp, ash, dir)
	r.ok(err)
	if len(v.Here) != 1 || v.Here[0].Way.Hint != "The maker's mark" || v.Here[0].Answer.FoundOn != "Old abbot" {
		t.Errorf("page block = %+v", v.Here)
	}
	if len(v.Could) != 1 || len(v.Could[0].Answers) != 1 || v.Could[0].Answers[0].ID != b {
		t.Errorf("answers it could give = %+v", v.Could)
	}

	doc, err := r.svc.Export(r.ctx, camp)
	r.ok(err)
	raw, _ := json.Marshal(doc)
	var back Archive
	r.ok(json.Unmarshal(raw, &back))
	left, err := r.svc.Import(r.ctx, camp2, &back, func(id string) (string, bool) { return id, id == ash })
	r.ok(err)
	if len(left) != 1 || !strings.Contains(left[0], "Ferryman") {
		t.Errorf("left behind = %q", left)
	}
	again, _, err := r.svc.Screen(r.ctx, camp2, dir)
	r.ok(err)
	if len(again.Mysteries) != 1 || len(again.Mysteries[0].Answers) != 2 {
		t.Fatalf("copy = %+v", again)
	}
	first, second := again.Mysteries[0].Answers[0], again.Mysteries[0].Answers[1]
	if first.Body != "Her own priests drowned her" || second.Told != "Chapel silver." || second.FoundPage != ash ||
		!second.FoundAt.Equal(*r.answer(a).FoundAt) || second.Heading != "The saint" {
		t.Errorf("copied answers = %+v / %+v", first, second)
	}
}
