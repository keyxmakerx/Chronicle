package crafting

// Row-level tests for the crafting tables: versioned writes that refuse a
// stale version, unique names, the known list, and what happens to recipes,
// tags and knowers when an Armory page is deleted. Only the database can
// show these. Each test gets its own migrated scratch schema and skips
// (never fails) when no server is reachable.
//
//	tools/start-test-db.sh
//	CHRONICLE_TEST_DB_DSN='root@tcp(127.0.0.1:13306)/' go test ./internal/plugins/crafting/ -run TestRepoIntegration

import (
	"context"
	crand "crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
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

	"github.com/keyxmakerx/chronicle/internal/database"
)

func newScratchDB(t *testing.T) *sql.DB {
	t.Helper()
	raw := os.Getenv("CHRONICLE_TEST_DB_DSN")
	if raw == "" {
		t.Skip("set CHRONICLE_TEST_DB_DSN (tools/start-test-db.sh) to run the row-level tests")
	}
	cfg, err := mysql.ParseDSN(raw)
	if err != nil {
		t.Skipf("invalid CHRONICLE_TEST_DB_DSN: %v", err)
	}
	cfg.ParseTime = true
	serverCfg := *cfg
	serverCfg.DBName = ""
	admin, err := sql.Open("mysql", serverCfg.FormatDSN())
	if err != nil {
		t.Skipf("no test DB: %v", err)
	}
	t.Cleanup(func() { admin.Close() })
	if err := admin.Ping(); err != nil {
		t.Skipf("no test DB reachable: %v", err)
	}
	name := fmt.Sprintf("chronicle_crafting_%06d", rand.Intn(1000000)) //nolint:gosec // scratch schema name
	if _, err := admin.Exec("CREATE DATABASE `" + name + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci"); err != nil {
		t.Skipf("cannot create scratch schema: %v", err)
	}
	t.Cleanup(func() { _, _ = admin.Exec("DROP DATABASE IF EXISTS `" + name + "`") })
	scratch := *cfg
	scratch.DBName = name
	db, err := sql.Open("mysql", scratch.FormatDSN())
	if err != nil {
		t.Fatalf("open scratch: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	root, _ := filepath.Abs(filepath.Join("..", "..", ".."))
	if err := database.RunMigrations(db, scratch.FormatDSN(), filepath.Join(root, "db", "migrations")); err != nil {
		t.Skipf("core migrations did not apply: %v", err)
	}
	sub, err := fs.Sub(MigrationsFS, database.PluginMigrationsSubdir)
	if err != nil {
		t.Fatalf("sub-FS: %v", err)
	}
	for _, res := range database.RunPluginMigrations(db, []database.PluginSchema{{Slug: PluginSlug, MigrationsFS: sub}}) {
		if !res.Healthy {
			t.Fatalf("crafting migrations did not apply: %v", res.Error)
		}
	}
	return db
}

func newUUID(t *testing.T) string {
	t.Helper()
	var b [16]byte
	if _, err := crand.Read(b[:]); err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

type repoFixture struct {
	db       *sql.DB
	repo     Repository
	user     string
	campaign string
	other    string
	typeID   int64
}

func newRepoFixture(t *testing.T) *repoFixture {
	db := newScratchDB(t)
	f := &repoFixture{db: db, repo: NewRepository(db), user: newUUID(t), campaign: newUUID(t), other: newUUID(t)}
	if _, err := db.Exec(`INSERT INTO users (id, email, display_name, password_hash) VALUES (?,?,?,?)`, f.user, f.user+"@example.test", "Ana", "x"); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	for _, c := range []string{f.campaign, f.other} {
		if _, err := db.Exec(`INSERT INTO campaigns (id, name, slug, created_by) VALUES (?,?,?,?)`, c, "Table", c, f.user); err != nil {
			t.Fatalf("seed campaign: %v", err)
		}
	}
	res, err := db.Exec(`INSERT INTO entity_types (campaign_id, slug, name, name_plural, icon, color) VALUES (?,?,?,?,?,?)`, f.campaign, "item", "Item", "Items", "fa-box", "#000000")
	if err != nil {
		t.Fatalf("seed type: %v", err)
	}
	f.typeID, _ = res.LastInsertId()
	return f
}

func (f *repoFixture) entity(t *testing.T, name string) string {
	t.Helper()
	id := newUUID(t)
	if _, err := f.db.Exec(`INSERT INTO entities (id, campaign_id, entity_type_id, name, slug, created_by, created_at, updated_at) VALUES (?,?,?,?,?,?,NOW(),NOW())`,
		id, f.campaign, f.typeID, name, "s-"+id[:8], f.user); err != nil {
		t.Fatalf("seed entity: %v", err)
	}
	return id
}

func TestRepoIntegration_Settings(t *testing.T) {
	f := newRepoFixture(t)
	ctx := context.Background()
	got, err := f.repo.GetSettings(ctx, f.campaign)
	if err != nil || got != DefaultSettings() {
		t.Fatalf("before any save: %+v, %v", got, err)
	}
	want := Settings{Skin: "journal", Difficulty: "hard", Bane: false, Skip: false}
	for i := 0; i < 2; i++ { // the second save updates in place
		if err := f.repo.SaveSettings(ctx, f.campaign, want); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := f.repo.GetSettings(ctx, f.campaign); got != want {
		t.Fatalf("saved %+v, read %+v", want, got)
	}
	if got, _ := f.repo.GetSettings(ctx, f.other); got != DefaultSettings() {
		t.Fatal("one campaign's settings leaked into another's")
	}
}

func TestRepoIntegration_Recipes(t *testing.T) {
	f := newRepoFixture(t)
	ctx := context.Background()
	moss, potion, mira := f.entity(t, "Bloodmoss"), f.entity(t, "Healing potion"), f.entity(t, "Mira")
	r := Recipe{ID: newUUID(t), Name: "Healing potion", Template: "steady", Bench: "apothecary",
		Materials: []Material{{ItemID: moss, Qty: 1}, {Tag: "liquid", Qty: 2}}, Steps: []Step{{T: "add", Material: idx(0), To: "mortar"}, {T: "grind", Turns: 3}},
		Result: Result{ItemID: potion, Qty: 1}, Goal: 30, Stat: "reason", RollDeck: "11111111-2222-3333-4444-555555555555", Cost: Cost{Amount: 12.5, Currency: "gp"}, Who: "learned", Known: []string{mira},
		Colors: Colors{Final: "#ff4d6d"}, Rules: []Rule{}, Looks: map[string]*Look{}}
	if err := f.repo.CreateRecipe(ctx, f.campaign, f.user, r); err != nil {
		t.Fatal(err)
	}
	dup := r
	dup.ID = newUUID(t)
	if err := f.repo.CreateRecipe(ctx, f.campaign, f.user, dup); !errors.Is(err, errDuplicate) {
		t.Fatalf("a second recipe with the name: %v", err)
	}
	dup.Known = nil
	if err := f.repo.CreateRecipe(ctx, f.other, f.user, dup); err != nil {
		t.Fatalf("the same name in another campaign: %v", err)
	}
	got, ok, err := f.repo.GetRecipe(ctx, f.campaign, r.ID)
	if err != nil || !ok {
		t.Fatalf("get: %v %v", ok, err)
	}
	if got.Version != 1 || got.Cost.Amount != 12.5 || got.Materials[1].Tag != "liquid" || *got.Steps[0].Material != 0 || got.Colors.Final != "#ff4d6d" ||
		strings.Join(got.Known, ",") != mira || got.Result.ItemID != potion || got.RollDeck != "11111111-2222-3333-4444-555555555555" {
		t.Fatalf("read back %+v", got)
	}
	if _, ok, _ := f.repo.GetRecipe(ctx, f.other, r.ID); ok {
		t.Fatal("a recipe was read through another campaign")
	}

	got.Goal = 45
	got.Known = []string{}
	got.RollDeck = ""
	if ok, err := f.repo.UpdateRecipe(ctx, f.campaign, f.user, got, 1); !ok || err != nil {
		t.Fatalf("update: %v %v", ok, err)
	}
	if back, _, _ := f.repo.GetRecipe(ctx, f.campaign, r.ID); back.RollDeck != "" {
		t.Fatalf("a recipe set back to dice still has a deck: %q", back.RollDeck)
	}
	if ok, _ := f.repo.UpdateRecipe(ctx, f.campaign, f.user, got, 1); ok {
		t.Fatal("a stale version was written")
	}
	rules := []Rule{{When: []Cond{{Kind: "always"}}, Then: Effect{Kind: "edge"}, Players: "book"}}
	if ok, err := f.repo.UpdateRules(ctx, f.campaign, r.ID, rules, map[string]*Look{"success": {Spots: map[string]LookSpot{}}}, DefaultExtras(), 2); !ok || err != nil {
		t.Fatalf("rules: %v %v", ok, err)
	}
	if err := f.repo.SetDraft(ctx, f.campaign, r.ID, true); err != nil {
		t.Fatal(err)
	}
	got, _, _ = f.repo.GetRecipe(ctx, f.campaign, r.ID)
	if got.Goal != 45 || len(got.Known) != 0 || len(got.Rules) != 1 || got.Looks["success"] == nil || !got.Draft || got.Version != 4 {
		t.Fatalf("after updates %+v", got)
	}

	// The item it makes is deleted: the recipe stays, asking for a new one.
	got.Known = []string{mira}
	if ok, _ := f.repo.UpdateRecipe(ctx, f.campaign, f.user, got, 4); !ok {
		t.Fatal("re-adding the knower")
	}
	if known, _ := f.repo.KnownBy(ctx, f.campaign, []string{mira}); strings.Join(known[mira], ",") != r.ID {
		t.Fatalf("known by Mira: %v", known)
	}
	if _, err := f.db.Exec(`DELETE FROM entities WHERE id IN (?, ?)`, potion, mira); err != nil {
		t.Fatal(err)
	}
	got, _, _ = f.repo.GetRecipe(ctx, f.campaign, r.ID)
	if got.Result.ItemID != "" || len(got.Known) != 0 || got.Materials[0].ItemID != moss {
		t.Fatalf("after deleting pages: result %q, known %v, materials %+v", got.Result.ItemID, got.Known, got.Materials)
	}

	list, err := f.repo.ListRecipes(ctx, f.campaign)
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %d, %v", len(list), err)
	}
	if err := f.repo.DeleteRecipe(ctx, f.campaign, r.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := f.repo.GetRecipe(ctx, f.campaign, r.ID); ok {
		t.Fatal("deleted recipe still there")
	}
}

func TestRepoIntegration_TagsAndBenches(t *testing.T) {
	f := newRepoFixture(t)
	ctx := context.Background()
	moss := f.entity(t, "Bloodmoss")
	if err := f.repo.SetTags(ctx, f.campaign, moss, []string{"herb", "magic_essence"}); err != nil {
		t.Fatal(err)
	}
	if err := f.repo.SetTags(ctx, f.campaign, moss, []string{"herb"}); err != nil {
		t.Fatal(err)
	}
	if tags, _ := f.repo.ListTags(ctx, f.campaign); strings.Join(tags[moss], ",") != "herb" {
		t.Fatalf("tags replaced as %v", tags)
	}
	if _, err := f.db.Exec(`DELETE FROM entities WHERE id = ?`, moss); err != nil {
		t.Fatal(err)
	}
	if tags, _ := f.repo.ListTags(ctx, f.campaign); len(tags) != 0 {
		t.Fatalf("a deleted item kept its tags: %v", tags)
	}

	b := Bench{ID: newUUID(t), Name: "Herbalist's bench", Kind: "apothecary"}
	if err := f.repo.CreateBench(ctx, f.campaign, b); err != nil {
		t.Fatal(err)
	}
	if err := f.repo.CreateBench(ctx, f.campaign, Bench{ID: newUUID(t), Name: b.Name, Kind: "apothecary"}); !errors.Is(err, errDuplicate) {
		t.Fatalf("a second bench with the name: %v", err)
	}
	state := json.RawMessage(`{"look":{"wall":"stone"},"pieces":{}}`)
	if ok, err := f.repo.SaveArrangement(ctx, f.campaign, b.ID, "journal", state, 1); !ok || err != nil {
		t.Fatalf("arrangement: %v %v", ok, err)
	}
	if ok, _ := f.repo.SaveArrangement(ctx, f.campaign, b.ID, "desk", state, 1); ok {
		t.Fatal("a stale arrangement was written")
	}
	b.Name = "Renamed"
	if ok, err := f.repo.UpdateBench(ctx, f.campaign, b, 2); !ok || err != nil {
		t.Fatalf("rename: %v %v", ok, err)
	}
	got, ok, err := f.repo.GetBench(ctx, f.campaign, b.ID)
	if err != nil || !ok || got.Name != "Renamed" || got.Version != 3 || string(got.Journal) != string(state) || got.Desk != nil {
		t.Fatalf("bench read back %+v (desk %s, journal %s)", got, got.Desk, got.Journal)
	}
	if _, ok, _ := f.repo.GetBench(ctx, f.other, b.ID); ok {
		t.Fatal("a bench was read through another campaign")
	}
	if err := f.repo.DeleteBench(ctx, f.campaign, b.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := f.repo.ListBenches(ctx, f.campaign); len(list) != 0 {
		t.Fatalf("benches after delete: %v", list)
	}
}

func TestRepoIntegration_Projects(t *testing.T) {
	f := newRepoFixture(t)
	ctx := context.Background()
	store := f.repo.(ProjectStore)
	potion, mira, tobin := f.entity(t, "Healing potion"), f.entity(t, "Mira"), f.entity(t, "Tobin")
	r := Recipe{ID: newUUID(t), Name: "Healing potion", Template: "steady", Result: Result{ItemID: potion, Qty: 1}, Goal: 30,
		Who: "all", Rules: []Rule{}, Looks: map[string]*Look{}}
	if err := f.repo.CreateRecipe(ctx, f.campaign, f.user, r); err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	newProject := func(char string, at time.Time) Project {
		p := Project{ID: newUUID(t), CampaignID: f.campaign, CharacterID: char, RecipeID: r.ID, RecipeName: r.Name, Goal: 30, Stat: "reason",
			ResultItemID: potion, ResultQty: 1, Status: ProjectActive, Took: "2 × Bloodmoss, 25 gp", StartedBy: f.user, StartedAt: at}
		if err := store.CreateProject(ctx, p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	a := newProject(mira, start)
	b := newProject(mira, start.Add(time.Hour))
	c := newProject(tobin, start.Add(2*time.Hour))

	got, ok, err := store.GetProject(ctx, f.campaign, a.ID)
	if err != nil || !ok || got.Version != 1 || got.RecipeID != r.ID || got.Took != a.Took || got.FinishedAt != nil || got.Status != ProjectActive {
		t.Fatalf("get: %+v %v %v", got, ok, err)
	}
	if _, ok, _ := store.GetProject(ctx, f.other, a.ID); ok {
		t.Fatal("a project was read through another campaign")
	}
	if n, _ := store.CountActive(ctx, f.campaign, mira); n != 2 {
		t.Fatalf("Mira's active projects = %d, want 2", n)
	}
	list, _ := store.ListProjects(ctx, f.campaign, "", ProjectActive, 0)
	if len(list) != 3 || list[0].ID != a.ID || list[2].ID != c.ID {
		t.Fatalf("active list order wrong: %v", list)
	}

	// Two respites stack; a finished project gets none.
	if n, err := store.LogRespite(ctx, f.campaign, f.user, "1 Frostmoot"); err != nil || n != 3 {
		t.Fatalf("first respite: %d %v", n, err)
	}
	got, _, _ = store.GetProject(ctx, f.campaign, a.ID)
	got.Points, got.RollsReady = 30, 0
	done := start.Add(24 * time.Hour)
	got.Status, got.Delivered, got.FinishedAt = ProjectMade, true, &done
	if ok, err := store.UpdateProject(ctx, got, got.Version); !ok || err != nil {
		t.Fatalf("finish: %v %v", ok, err)
	}
	if ok, _ := store.UpdateProject(ctx, got, got.Version); ok {
		t.Fatal("a stale version was written")
	}
	if n, err := store.LogRespite(ctx, f.campaign, f.user, ""); err != nil || n != 2 {
		t.Fatalf("second respite: %d %v", n, err)
	}
	gotB, _, _ := store.GetProject(ctx, f.campaign, b.ID)
	if gotB.RollsReady != 2 || gotB.Version != 3 {
		t.Fatalf("b after two respites: %+v", gotB)
	}
	gotA, _, _ := store.GetProject(ctx, f.campaign, a.ID)
	if gotA.RollsReady != 0 || gotA.Status != ProjectMade || !gotA.Delivered || gotA.FinishedAt == nil || !gotA.FinishedAt.Equal(done) {
		t.Fatalf("a after finishing: %+v", gotA)
	}
	if last, err := store.LastRespite(ctx, f.campaign); err != nil || last == nil || last.Projects != 2 || last.DayLabel != "" {
		t.Fatalf("last respite: %+v %v", last, err)
	}
	if last, _ := store.LastRespite(ctx, f.other); last != nil {
		t.Fatal("one campaign's respite showed in another")
	}
	if made, _ := store.ListProjects(ctx, f.campaign, mira, ProjectMade, 5); len(made) != 1 || made[0].ID != a.ID {
		t.Fatalf("made list: %v", made)
	}

	if err := store.AddRoll(ctx, f.campaign, b.ID, f.user, WorkClean, "7,8", `[{"text":"2d10","n":15}]`, 15, 0, 15); err != nil {
		t.Fatal(err)
	}

	if err := store.AddRoll(ctx, f.campaign, b.ID, f.user, WorkClean, "10,10,2,3", `[{"text":"2d10","n":20},{"text":"A breakthrough: 2d10 again","n":5}]`, 25, 15, 30); err != nil {
		t.Fatal(err)
	}
	past := time.Now().UTC().Add(-time.Hour)
	if got, err := store.RolledSince(ctx, f.campaign, past); err != nil || len(got) != 2 ||
		!got[0].Breakthrough || got[1].Breakthrough || got[0].Total != 25 || got[0].CharacterID != b.CharacterID || got[0].To != gotB.Points || got[0].Status != ProjectActive {
		t.Fatalf("rolled since: %+v %v", got, err)
	}
	if got, _ := store.RolledSince(ctx, f.campaign, time.Now().UTC().Add(time.Hour)); len(got) != 0 {
		t.Fatalf("rolls from before the time came back: %+v", got)
	}
	if got, _ := store.RolledSince(ctx, f.other, past); len(got) != 0 {
		t.Fatalf("one campaign's rolls showed in another: %+v", got)
	}

	// The recipe and the item it makes are deleted: the project keeps its
	// name and goal. The hero deleted: their projects and rolls go.
	if _, err := f.db.Exec(`DELETE FROM crafting_recipes WHERE id = ?`, r.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`DELETE FROM entities WHERE id = ?`, potion); err != nil {
		t.Fatal(err)
	}
	gotB, _, _ = store.GetProject(ctx, f.campaign, b.ID)
	if gotB.RecipeID != "" || gotB.ResultItemID != "" || gotB.RecipeName != "Healing potion" || gotB.Goal != 30 {
		t.Fatalf("b after its recipe was deleted: %+v", gotB)
	}
	if _, err := f.db.Exec(`DELETE FROM entities WHERE id = ?`, mira); err != nil {
		t.Fatal(err)
	}
	var left, rolls int
	_ = f.db.QueryRow(`SELECT COUNT(*) FROM crafting_projects WHERE character_id = ?`, mira).Scan(&left)
	_ = f.db.QueryRow(`SELECT COUNT(*) FROM crafting_rolls`).Scan(&rolls)
	if left != 0 || rolls != 0 {
		t.Fatalf("a deleted hero left %d projects and %d rolls", left, rolls)
	}
}

func TestRepoIntegration_Turns(t *testing.T) {
	f := newRepoFixture(t)
	ctx := context.Background()
	store := f.repo.(ProjectStore)
	mira := f.entity(t, "Mira")
	if id, err := store.RespiteID(ctx, f.campaign); err != nil || id != 0 {
		t.Fatalf("respite before the first: %d %v", id, err)
	}
	take := func(kind, project string, rid int64) bool {
		t.Helper()
		ok, err := store.TakeTurn(ctx, f.campaign, mira, kind, project, rid)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if !take(TurnTry, "", 0) || take(TurnTry, "", 0) {
		t.Fatal("a try was taken twice at one respite")
	}
	if !take(TurnHelp, "p1", 0) || !take(TurnHelp, "p2", 0) || take(TurnHelp, "p1", 0) {
		t.Fatal("helping two projects once each went wrong")
	}
	got, err := store.TurnsTaken(ctx, f.campaign, mira, 0)
	if err != nil || len(got) != 3 || !got["try:"] || !got["help:p1"] {
		t.Fatalf("turns taken %v %v", got, err)
	}
	if err := store.ReturnTurn(ctx, f.campaign, mira, TurnTry, "", 0); err != nil || !take(TurnTry, "", 0) {
		t.Fatalf("a returned try couldn't be taken again: %v", err)
	}
	if _, err := store.LogRespite(ctx, f.campaign, f.user, ""); err != nil {
		t.Fatal(err)
	}
	rid, err := store.RespiteID(ctx, f.campaign)
	if err != nil || rid == 0 {
		t.Fatalf("respite id after one: %d %v", rid, err)
	}
	if got, _ := store.TurnsTaken(ctx, f.campaign, mira, rid); len(got) != 0 || !take(TurnTry, "", rid) {
		t.Fatalf("a new respite didn't give the turns back: %v", got)
	}
	if !take(TurnPass, "", rid) {
		t.Fatal("the Director couldn't move on")
	}
	if got, err := store.TurnsPassed(ctx, f.campaign, rid); err != nil || len(got) != 1 || !got[mira] {
		t.Fatalf("turns passed: %v %v", got, err)
	}
	if got, _ := store.TurnsPassed(ctx, f.campaign, rid-1); len(got) != 0 {
		t.Fatalf("a pass counted for another respite: %v", got)
	}
	// A respite Mira sat out gives her projects no roll, leaves her try spent
	// and keeps her moved on; Tobin's are freed.
	tobin := f.entity(t, "Tobin")
	if ok, err := store.TakeTurn(ctx, f.campaign, tobin, TurnTry, "", rid); err != nil || !ok {
		t.Fatalf("Tobin's turn: %v %v", ok, err)
	}
	if n, err := store.LogRespite(ctx, f.campaign, f.user, "", mira); err != nil {
		t.Fatalf("respite without Mira: %d %v", n, err)
	}
	sat, _ := store.RespiteID(ctx, f.campaign)
	if got, _ := store.TurnsTaken(ctx, f.campaign, mira, sat); len(got) != 2 || !got["try:"] {
		t.Fatalf("Mira's spent turn came back from a respite she sat out: %v", got)
	}
	if got, _ := store.TurnsPassed(ctx, f.campaign, sat); len(got) != 1 || !got[mira] {
		t.Fatalf("a respite Mira sat out asked her to roll again: %v", got)
	}
	if got, _ := store.TurnsTaken(ctx, f.campaign, tobin, sat); len(got) != 0 {
		t.Fatalf("Tobin rested but his turn stayed spent: %v", got)
	}
	if got, _ := store.TurnsTaken(ctx, f.other, mira, rid); len(got) != 0 {
		t.Fatal("turns were read through another campaign")
	}
}

func TestRepoIntegration_Spoils(t *testing.T) {
	f := newRepoFixture(t)
	ctx := context.Background()
	store := f.repo.(SpoilStore)
	troll, remnant, hide, tooth, mira := f.entity(t, "Troll"), f.entity(t, "Troll Remnant"), f.entity(t, "Troll hide"), f.entity(t, "Troll tooth"), f.entity(t, "Mira")

	// A drop list: new at version 1, a second new one refused, an edit
	// needs the version it read.
	d := DropList{PageID: troll, Lines: []DropLine{{ItemID: tooth, Mode: DropTake, Qty: 2}, {ItemID: hide, Mode: DropHarvest, Stat: "agility", Yields: []int{1, 2, 3}}}}
	if ok, err := store.SaveDrops(ctx, f.campaign, d, f.user, 0); err != nil || !ok {
		t.Fatalf("create drops: %v %v", ok, err)
	}
	if ok, _ := store.SaveDrops(ctx, f.campaign, d, f.user, 0); ok {
		t.Fatal("a second new list for one page was kept")
	}
	r := DropList{PageID: remnant, Also: troll, Lines: []DropLine{}}
	if ok, err := store.SaveDrops(ctx, f.campaign, r, f.user, 0); err != nil || !ok {
		t.Fatalf("create remnant drops: %v %v", ok, err)
	}
	r.Lines = []DropLine{{ItemID: hide, Mode: DropTake, Qty: 1}}
	if ok, err := store.SaveDrops(ctx, f.campaign, r, f.user, 1); err != nil || !ok {
		t.Fatalf("edit: %v %v", ok, err)
	}
	if ok, _ := store.SaveDrops(ctx, f.campaign, r, f.user, 1); ok {
		t.Fatal("a stale edit was kept")
	}
	got, ok, err := store.GetDrops(ctx, f.campaign, remnant)
	if err != nil || !ok || got.Version != 2 || got.Also != troll || len(got.Lines) != 1 {
		t.Fatalf("get drops: %+v %v %v", got, ok, err)
	}
	if _, ok, _ := store.GetDrops(ctx, f.other, remnant); ok {
		t.Fatal("drops read through another campaign")
	}
	byPage, err := store.DropsFor(ctx, f.campaign, []string{troll, remnant, mira})
	if err != nil || len(byPage) != 2 || !reflect.DeepEqual(byPage[troll].Lines, d.Lines) {
		t.Fatalf("drops for: %+v %v", byPage, err)
	}
	if all, err := store.ListDrops(ctx, f.campaign, 10); err != nil || len(all) != 2 {
		t.Fatalf("list drops: %+v %v", all, err)
	}

	// Two trolls drop; the tray lists them oldest first with their lines.
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	lines := []SpoilLine{{ItemID: tooth, ItemName: "Troll tooth", Mode: DropTake, Qty: 2},
		{ItemID: hide, ItemName: "Troll hide", Mode: DropHarvest, Stat: "agility", Yields: [3]int{1, 2, 3}}}
	s1 := Spoil{ID: newUUID(t), PageID: troll, PageName: "Troll", Copy: 1, Copies: 2, Origin: "Bridge ambush", CreatedBy: f.user, CreatedAt: at, Lines: lines}
	s2 := s1
	s2.ID, s2.Copy = newUUID(t), 2
	if err := store.AddSpoils(ctx, f.campaign, []Spoil{s1, s2}); err != nil {
		t.Fatalf("add spoils: %v", err)
	}
	if n, _ := store.CountWaiting(ctx, f.campaign); n != 4 {
		t.Fatalf("waiting %d, want 4", n)
	}

	// A fight's spoils remember their encounter; the count is per page,
	// from that encounter, since the moment asked about, in this campaign.
	enc := newUUID(t)
	s3 := s1
	s3.ID, s3.EncounterID, s3.Lines = newUUID(t), enc, lines[:1]
	if err := store.AddSpoils(ctx, f.campaign, []Spoil{s3}); err != nil {
		t.Fatalf("add encounter spoil: %v", err)
	}
	if got, err := store.FightCopies(ctx, f.campaign, enc, at.Add(-time.Hour)); err != nil || !reflect.DeepEqual(got, map[string]int{troll: 1}) {
		t.Fatalf("fight copies: %v %v", got, err)
	}
	if got, _ := store.FightCopies(ctx, f.campaign, enc, at.Add(time.Hour)); len(got) != 0 {
		t.Fatalf("fight copies past the window: %v", got)
	}
	if got, _ := store.FightCopies(ctx, f.other, enc, at.Add(-time.Hour)); len(got) != 0 {
		t.Fatalf("fight copies through another campaign: %v", got)
	}
	if _, err := store.ClearSpoil(ctx, f.campaign, s3.ID); err != nil {
		t.Fatal(err)
	}
	tray, err := store.ListTray(ctx, f.campaign)
	if err != nil || len(tray) != 2 || tray[0].ID != s1.ID || tray[1].Copy != 2 || len(tray[0].Lines) != 2 {
		t.Fatalf("tray: %+v %v", tray, err)
	}
	h := tray[0].Lines[1]
	if h.Mode != DropHarvest || h.Yields != [3]int{1, 2, 3} || h.Stat != "agility" || h.Status != SpoilWaiting {
		t.Fatalf("harvest line: %+v", h)
	}
	if other, _ := store.ListTray(ctx, f.other); len(other) != 0 {
		t.Fatal("the tray was read through another campaign")
	}

	// A claim wins once; a release puts it back; the history lists it.
	rolled := 13
	if ok, err := store.ClaimLine(ctx, f.campaign, h.ID, mira, f.user, 2, &rolled, at.Add(time.Hour)); err != nil || !ok {
		t.Fatalf("claim: %v %v", ok, err)
	}
	if ok, _ := store.ClaimLine(ctx, f.campaign, h.ID, mira, f.user, 2, &rolled, at); ok {
		t.Fatal("a line was claimed twice")
	}
	if ok, _ := store.ClaimLine(ctx, f.other, tray[0].Lines[0].ID, mira, f.user, 2, nil, at); ok {
		t.Fatal("a line was claimed through another campaign")
	}
	taken, err := store.ListTaken(ctx, f.campaign, 5)
	if err != nil || len(taken) != 1 || taken[0].CharacterID != mira || *taken[0].Rolled != 13 || taken[0].TakenQty != 2 {
		t.Fatalf("taken: %+v %v", taken, err)
	}
	if err := store.ReleaseLine(ctx, f.campaign, h.ID); err != nil {
		t.Fatal(err)
	}
	if l, _, _ := store.GetLine(ctx, f.campaign, h.ID); l.Status != SpoilWaiting || l.Rolled != nil || l.CharacterID != "" {
		t.Fatalf("released line: %+v", l)
	}

	// Clearing: a line, a spoil, the tray; each counts what it cleared.
	if n, err := store.ClearLine(ctx, f.campaign, h.ID); err != nil || n != 1 {
		t.Fatalf("clear line: %d %v", n, err)
	}
	if n, _ := store.ClearLine(ctx, f.campaign, h.ID); n != 0 {
		t.Fatal("a cleared line cleared again")
	}
	if n, err := store.ClearSpoil(ctx, f.campaign, s1.ID); err != nil || n != 1 {
		t.Fatalf("clear spoil: %d %v", n, err)
	}
	if n, err := store.ClearTray(ctx, f.other); err != nil || n != 0 {
		t.Fatalf("clear another campaign's tray: %d %v", n, err)
	}
	if n, err := store.ClearTray(ctx, f.campaign); err != nil || n != 2 {
		t.Fatalf("clear tray: %d %v", n, err)
	}
	if tray, _ := store.ListTray(ctx, f.campaign); len(tray) != 0 {
		t.Fatalf("tray after clearing: %+v", tray)
	}

	// Deleting the troll's page takes its list, keeps the spoils' names,
	// and leaves the Remnant's "also" empty.
	if _, err := f.db.ExecContext(ctx, `DELETE FROM entities WHERE id = ?`, troll); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := store.GetDrops(ctx, f.campaign, troll); ok {
		t.Fatal("a deleted page's drop list stayed")
	}
	if got, _, _ := store.GetDrops(ctx, f.campaign, remnant); got.Also != "" {
		t.Fatalf("remnant still drops a deleted page: %+v", got)
	}
	if err := store.DeleteDrops(ctx, f.campaign, remnant); err != nil {
		t.Fatal(err)
	}
	if all, _ := store.ListDrops(ctx, f.campaign, 10); len(all) != 0 {
		t.Fatalf("drops after delete: %+v", all)
	}
}

func TestRepoIntegration_Studies(t *testing.T) {
	f := newRepoFixture(t)
	ctx := context.Background()
	store, projects := f.repo.(SpoilStore), f.repo.(ProjectStore)
	troll, ichor, mira, tobin := f.entity(t, "Troll"), f.entity(t, "Grave ichor"), f.entity(t, "Mira"), f.entity(t, "Tobin")

	// A line that needs study keeps the mark through the tray.
	s := Spoil{ID: newUUID(t), PageID: troll, PageName: "Troll", Copy: 1, Copies: 1, CreatedBy: f.user, CreatedAt: time.Now().UTC(),
		Lines: []SpoilLine{{ItemID: ichor, ItemName: "Grave ichor", Mode: DropTake, Qty: 1, Study: true, StudyStat: "reason", Once: true}}}
	if err := store.AddSpoils(ctx, f.campaign, []Spoil{s}); err != nil {
		t.Fatal(err)
	}
	tray, err := store.ListTray(ctx, f.campaign)
	if err != nil || len(tray) != 1 {
		t.Fatalf("tray %+v %v", tray, err)
	}
	l := tray[0].Lines[0]
	if !l.Study || l.StudyStat != "reason" || !l.Once {
		t.Fatalf("line %+v", l)
	}

	// One study per hero per item until a respite.
	id, ok, err := store.StartStudy(ctx, f.campaign, Study{ItemID: ichor, LineID: l.ID, CharacterID: mira, CreatedBy: f.user})
	if err != nil || !ok {
		t.Fatalf("start: %v %v", ok, err)
	}
	if _, ok, _ := store.StartStudy(ctx, f.campaign, Study{ItemID: ichor, LineID: l.ID, CharacterID: mira}); ok {
		t.Fatal("a hero studied twice before a respite")
	}
	if _, ok, _ := store.StartStudy(ctx, f.other, Study{ItemID: ichor, CharacterID: tobin}); !ok {
		t.Fatal("another campaign's study was refused")
	}
	if err := store.FinishStudy(ctx, f.campaign, id, StudyMiss, 8, "", ""); err != nil {
		t.Fatal(err)
	}
	if recent, err := store.RecentStudies(ctx, f.campaign, 5); err != nil || len(recent) != 1 || recent[0].Outcome != StudyMiss || *recent[0].Rolled != 8 || recent[0].LineID != l.ID {
		t.Fatalf("recent %+v %v", recent, err)
	}
	tobinID, ok, err := store.StartStudy(ctx, f.campaign, Study{ItemID: ichor, LineID: l.ID, CharacterID: tobin})
	if err != nil || !ok {
		t.Fatalf("Tobin: %v %v", ok, err)
	}
	// A study still rolling is no history yet, but counts as a try.
	if recent, _ := store.RecentStudies(ctx, f.campaign, 5); len(recent) != 1 {
		t.Fatalf("recent with one rolling %+v", recent)
	}
	if tries, err := store.TriesSinceRespite(ctx, f.campaign, []string{ichor}); err != nil || len(tries) != 2 || tries[0].CharacterID != mira {
		t.Fatalf("tries %+v %v", tries, err)
	}
	if _, err := projects.LogRespite(ctx, f.campaign, f.user, ""); err != nil {
		t.Fatal(err)
	}
	if tries, _ := store.TriesSinceRespite(ctx, f.campaign, []string{ichor}); len(tries) != 0 {
		t.Fatalf("tries after a respite %+v", tries)
	}
	if _, ok, _ := store.StartStudy(ctx, f.campaign, Study{ItemID: ichor, CharacterID: mira}); !ok {
		t.Fatal("a respite didn't let the hero study again")
	}
	if _, ok, _ := store.StartStudy(ctx, f.campaign, Study{ItemID: ichor, CharacterID: mira}); ok {
		t.Fatal("a hero studied twice after one respite")
	}

	// A one chance miss loses the line, once.
	if ok, err := store.LoseLine(ctx, f.campaign, l.ID, tobin, f.user, 4, time.Now().UTC()); err != nil || !ok {
		t.Fatalf("lose: %v %v", ok, err)
	}
	if ok, _ := store.LoseLine(ctx, f.campaign, l.ID, tobin, f.user, 4, time.Now().UTC()); ok {
		t.Fatal("a line was lost twice")
	}
	if got, _, _ := store.GetLine(ctx, f.campaign, l.ID); got.Status != SpoilLost || got.CharacterID != tobin || *got.Rolled != 4 {
		t.Fatalf("lost line %+v", got)
	}
	if n, _ := store.CountWaiting(ctx, f.campaign); n != 0 {
		t.Fatalf("a lost line still waits: %d", n)
	}
	if err := store.FinishStudy(ctx, f.campaign, tobinID, StudyLost, 4, "", ""); err != nil {
		t.Fatal(err)
	}

	// What the party knows: the first identifier stays, recipes only grow.
	if err := store.MarkKnown(ctx, f.campaign, KnownItem{ItemID: ichor, CharacterID: mira, LearnedBy: f.user}); err != nil {
		t.Fatal(err)
	}
	if err := store.MarkKnown(ctx, f.campaign, KnownItem{ItemID: ichor, CharacterID: tobin, Recipes: true}); err != nil {
		t.Fatal(err)
	}
	if err := store.MarkKnown(ctx, f.campaign, KnownItem{ItemID: ichor}); err != nil {
		t.Fatal(err)
	}
	known, err := store.KnownItems(ctx, f.campaign, []string{ichor, troll})
	if err != nil || len(known) != 1 || known[ichor].CharacterID != mira || !known[ichor].Recipes {
		t.Fatalf("known %+v %v", known, err)
	}
	if other, _ := store.KnownItems(ctx, f.other, []string{ichor}); len(other) != 0 {
		t.Fatal("known read through another campaign")
	}
	if err := store.LogStudy(ctx, f.campaign, Study{ItemID: ichor, LineID: l.ID, Outcome: StudyRevealed, CreatedBy: f.user}); err != nil {
		t.Fatal(err)
	}
	if recent, _ := store.RecentStudies(ctx, f.campaign, 10); len(recent) != 3 || recent[0].Outcome != StudyRevealed || recent[0].CharacterID != "" {
		t.Fatalf("recent after a reveal %+v", recent)
	}

	// Deleting the hero keeps the history; deleting the item takes it all.
	if _, err := f.db.ExecContext(ctx, `DELETE FROM entities WHERE id = ?`, mira); err != nil {
		t.Fatal(err)
	}
	if known, _ := store.KnownItems(ctx, f.campaign, []string{ichor}); known[ichor].CharacterID != "" {
		t.Fatalf("a deleted hero still identified it: %+v", known)
	}
	if _, err := f.db.ExecContext(ctx, `DELETE FROM entities WHERE id = ?`, ichor); err != nil {
		t.Fatal(err)
	}
	if recent, _ := store.RecentStudies(ctx, f.campaign, 10); len(recent) != 0 {
		t.Fatalf("a deleted item's studies stayed: %+v", recent)
	}
}

func TestRepoIntegration_StudyTests(t *testing.T) {
	f := newRepoFixture(t)
	ctx := context.Background()
	store := f.repo.(SpoilStore)
	mira, tobin, water := f.entity(t, "Mira"), f.entity(t, "Tobin"), f.entity(t, "Black blood")

	// A carried line keeps its setup through the tray.
	s := Spoil{ID: newUUID(t), PageID: mira, PageName: "Carried by Mira", Copy: 1, Copies: 1, CreatedBy: f.user, CreatedAt: time.Now().UTC(),
		Lines: []SpoilLine{{ItemID: water, ItemName: "Black blood", Mode: DropCarried, Study: true, StudyStat: "reason", StudyDifficulty: "medium",
			StudySkills: []string{"Magic", "Alchemy"}, StudySays: map[string]string{"fail": "Troll blood."}, StudyRetry: RetrySay, CarriedBy: mira}}}
	if err := store.AddSpoils(ctx, f.campaign, []Spoil{s}); err != nil {
		t.Fatal(err)
	}
	tray, err := store.ListTray(ctx, f.campaign)
	if err != nil || len(tray) != 1 {
		t.Fatalf("tray %+v %v", tray, err)
	}
	l := tray[0].Lines[0]
	if l.Mode != DropCarried || l.CarriedBy != mira || l.StudyDifficulty != "medium" || !reflect.DeepEqual(l.StudySkills, []string{"Magic", "Alchemy"}) ||
		l.StudySays["fail"] != "Troll blood." || l.StudyRetry != RetrySay {
		t.Fatalf("line %+v", l)
	}

	// Waiting for the Director: a respite doesn't free the hero, allowing does.
	id, ok, err := store.StartStudy(ctx, f.campaign, Study{ItemID: water, LineID: l.ID, CharacterID: mira, Retry: RetrySay})
	if err != nil || !ok {
		t.Fatalf("start: %v %v", ok, err)
	}
	if err := store.FinishStudy(ctx, f.campaign, id, StudyMiss, 9, "fail_cost", "Troll blood."); err != nil {
		t.Fatal(err)
	}
	recent, err := store.RecentStudies(ctx, f.campaign, 5)
	if err != nil || len(recent) != 1 || recent[0].Result != "fail_cost" || recent[0].Says != "Troll blood." {
		t.Fatalf("recent %+v %v", recent, err)
	}
	if _, err := f.repo.(ProjectStore).LogRespite(ctx, f.campaign, f.user, ""); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := store.StartStudy(ctx, f.campaign, Study{ItemID: water, LineID: l.ID, CharacterID: mira, Retry: RetrySay}); ok {
		t.Fatal("a respite freed a hero who waits for the Director")
	}
	if _, ok, _ := store.StartStudy(ctx, f.campaign, Study{ItemID: water, LineID: l.ID, CharacterID: tobin, Retry: RetrySay}); !ok {
		t.Fatal("another hero was refused")
	}
	if open, err := store.OpenTries(ctx, f.campaign, []int64{l.ID}); err != nil || len(open) != 2 {
		t.Fatalf("open tries %+v %v", open, err)
	}
	if n, err := store.AllowRetry(ctx, f.campaign, l, mira); err != nil || n != 1 {
		t.Fatalf("allow: %d %v", n, err)
	}
	if n, _ := store.AllowRetry(ctx, f.campaign, l, mira); n != 0 {
		t.Fatalf("allowed twice: %d", n)
	}
	id, ok, err = store.StartStudy(ctx, f.campaign, Study{ItemID: water, LineID: l.ID, CharacterID: mira, Retry: RetrySay})
	if err != nil || !ok {
		t.Fatal("Mira wasn't freed")
	}

	// A study that died before its outcome is removed, and a leftover one
	// older than a minute is cleared by allowing a retry.
	if err := store.DeleteUnfinishedStudy(ctx, f.campaign, id); err != nil {
		t.Fatal(err)
	}
	id, ok, err = store.StartStudy(ctx, f.campaign, Study{ItemID: water, LineID: l.ID, CharacterID: mira, Retry: RetrySay})
	if err != nil || !ok {
		t.Fatalf("a removed unfinished row still blocks: %v %v", ok, err)
	}
	if n, _ := store.AllowRetry(ctx, f.campaign, l, mira); n != 0 {
		t.Fatalf("a study still being rolled was cleared: %d", n)
	}
	if _, err := f.db.Exec(`UPDATE crafting_studies SET created_at = NOW() - INTERVAL 5 MINUTE WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	if n, err := store.AllowRetry(ctx, f.campaign, l, mira); err != nil || n != 1 {
		t.Fatalf("an old unfinished row was not cleared: %d %v", n, err)
	}
}
