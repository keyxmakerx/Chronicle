package rolls

// Row-level tests for the roll log: the audience rule in visibleTo, the
// replay key on a Foundry message, paging and the table's look. Each test
// gets its own migrated scratch schema and skips (never fails) when no
// server is reachable.
//
//	tools/start-test-db.sh
//	CHRONICLE_TEST_DB_DSN='root@tcp(127.0.0.1:13306)/' go test ./internal/plugins/rolls/ -run TestRepoIntegration

import (
	"context"
	"database/sql"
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
	"github.com/google/uuid"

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
	name := fmt.Sprintf("chronicle_rolls_%06d", rand.Intn(1000000)) //nolint:gosec // scratch schema name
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
			t.Fatalf("rolls migrations did not apply: %v", res.Error)
		}
	}
	return db
}

func TestRepoIntegration(t *testing.T) {
	db := newScratchDB(t)
	ctx := context.Background()
	user, campaign := uuid.New().String(), uuid.New().String()
	if _, err := db.Exec(`INSERT INTO users (id, email, display_name, password_hash) VALUES (?,?,?,?)`, user, user+"@example.test", "Ana", "x"); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO campaigns (id, name, slug, created_by) VALUES (?,?,?,?)`, campaign, "Table", campaign, user); err != nil {
		t.Fatalf("seed campaign: %v", err)
	}
	repo := NewRepository(db)
	at := time.Date(2026, 10, 28, 12, 0, 0, 0, time.UTC)
	add := func(mode, roller, originID string, i int) string {
		r := Roll{ID: uuid.New().String(), CampaignID: campaign, Origin: OriginChronicle, Source: SourceTable, RollerID: roller,
			RollerName: "Ana", Label: mode, Formula: "1d20", Dice: []Die{{Sides: 20, Value: 7}}, Total: 7, Mode: mode, CreatedAt: at.Add(time.Duration(i) * time.Second)}
		if originID != "" {
			r.Origin, r.OriginID = OriginFoundry, originID
		}
		id, dup, err := repo.Insert(ctx, r)
		if err != nil || dup {
			t.Fatalf("insert %s: %v %v", mode, err, dup)
		}
		return id
	}
	add(ModePublic, user, "", 1)
	add(ModeGM, user, "", 2)
	add(ModeBlind, user, "", 3)
	add(ModeSelf, user, "", 4)
	fid := add(ModeGM, "", "msg-1", 5)

	t.Run("a replay of the same message is not added", func(t *testing.T) {
		r := Roll{ID: uuid.New().String(), CampaignID: campaign, Origin: OriginFoundry, OriginID: "msg-1", Source: SourceFoundry, Dice: []Die{}, Mode: ModePublic, CreatedAt: at}
		id, dup, err := repo.Insert(ctx, r)
		if err != nil || !dup || id != fid {
			t.Fatalf("replay: id %s dup %v err %v", id, dup, err)
		}
	})

	count := func(v Viewer) map[string]int {
		rows, err := repo.List(ctx, campaign, v, "", 50)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]int{}
		for _, r := range rows {
			out[r.Mode]++
		}
		return out
	}
	t.Run("the roller", func(t *testing.T) {
		got := count(Viewer{UserID: user})
		if got[ModePublic] != 1 || got[ModeGM] != 1 || got[ModeBlind] != 1 || got[ModeSelf] != 1 {
			t.Fatalf("got %v", got)
		}
	})
	t.Run("a director", func(t *testing.T) {
		got := count(Viewer{UserID: uuid.New().String(), Director: true})
		if got[ModePublic] != 1 || got[ModeGM] != 2 || got[ModeBlind] != 1 || got[ModeSelf] != 0 {
			t.Fatalf("got %v", got)
		}
	})
	t.Run("another player", func(t *testing.T) {
		got := count(Viewer{UserID: uuid.New().String()})
		if got[ModePublic] != 1 || len(got) != 1 {
			t.Fatalf("got %v", got)
		}
	})
	t.Run("search keeps the audience rule and filters by day and name", func(t *testing.T) {
		other := uuid.New().String()
		rows, err := repo.Search(ctx, campaign, Viewer{UserID: other}, Filter{}, 50)
		if err != nil || len(rows) != 1 || rows[0].Mode != ModePublic {
			t.Fatalf("another player: %+v %v", rows, err)
		}
		rows, err = repo.Search(ctx, campaign, Viewer{UserID: other, Director: true}, Filter{Day: at, Who: "an"}, 50)
		if err != nil || len(rows) != 4 || rows[0].OriginID != "msg-1" {
			t.Fatalf("a director, that day, newest first: %+v %v", rows, err)
		}
		if rows, _ := repo.Search(ctx, campaign, Viewer{UserID: user}, Filter{Day: at.AddDate(0, 0, 1)}, 50); len(rows) != 0 {
			t.Fatalf("the next day: %+v", rows)
		}
		if rows, _ := repo.Search(ctx, campaign, Viewer{UserID: user}, Filter{Who: "%"}, 50); len(rows) != 0 {
			t.Fatalf("a literal %% is not a wildcard: %+v", rows)
		}
		if rows, _ := repo.Search(ctx, campaign, Viewer{UserID: user}, Filter{Who: "zzz"}, 50); len(rows) != 0 {
			t.Fatalf("no such roller: %+v", rows)
		}
	})
	t.Run("paging walks back", func(t *testing.T) {
		v := Viewer{UserID: user, Director: true}
		first, err := repo.List(ctx, campaign, v, "", 2)
		if err != nil || len(first) != 2 || first[0].Label != ModeGM || first[0].OriginID != "msg-1" || len(first[0].Dice) != 1 {
			t.Fatalf("first page %+v %v", first, err)
		}
		rest, err := repo.List(ctx, campaign, v, first[1].ID, 10)
		if err != nil || len(rest) != 3 || rest[0].Label != ModeBlind {
			t.Fatalf("rest %+v %v", rest, err)
		}
	})
	t.Run("the campaign's dice", func(t *testing.T) {
		got, err := repo.Settings(ctx, campaign)
		if err != nil || got.Look != "" || !got.PlayersPick || got.DiceSet != "" || len(got.DiceOffered) != 0 {
			t.Fatalf("unset settings = %+v %v", got, err)
		}
		all := Settings{Look: LookRune, DiceSet: "oak", DiceColour: "walnut", CritSucc: "dragoneye", CritFail: "rift", Quality: QualityHD, PlayersPick: false, DiceOffered: []string{"bone", "oak"}}
		if err := repo.SaveSettings(ctx, campaign, all, []string{"look", "diceSet", "diceColour", "critSucc", "critFail", "quality", "playersPick", "diceOffered"}); err != nil {
			t.Fatal(err)
		}
		if got, _ := repo.Settings(ctx, campaign); !reflect.DeepEqual(got, all) {
			t.Fatalf("saved %+v, read %+v", all, got)
		}
		// Only the named column changes, even if the rest of the value is stale.
		stale := Settings{Look: LookNone, DiceSet: "bone", DiceColour: "pale", PlayersPick: true}
		if err := repo.SaveSettings(ctx, campaign, stale, []string{"diceColour"}); err != nil {
			t.Fatal(err)
		}
		want := all
		want.DiceColour = "pale"
		if got, _ := repo.Settings(ctx, campaign); !reflect.DeepEqual(got, want) {
			t.Fatalf("partial save: got %+v want %+v", got, want)
		}
		if err := repo.SaveSettings(ctx, campaign, all, []string{"drop table"}); err == nil {
			t.Fatal("an unknown setting name was accepted")
		}
		// A mix of every crit of each kind fits the widened columns.
		mix := want
		mix.CritSucc, mix.CritFail = strings.Join(CritSuccKeys, ","), strings.Join(CritFailKeys, ",")
		if err := repo.SaveSettings(ctx, campaign, mix, []string{"critSucc", "critFail"}); err != nil {
			t.Fatal(err)
		}
		if got, _ := repo.Settings(ctx, campaign); !reflect.DeepEqual(got, mix) {
			t.Fatalf("every crit: saved %+v, read %+v", mix, got)
		}
	})
	t.Run("a member's own dice", func(t *testing.T) {
		if got, err := repo.DicePick(ctx, campaign, user); err != nil || !got.IsZero() {
			t.Fatalf("no pick yet = %+v %v", got, err)
		}
		pick := DicePick{Set: "clockwork", Colour: "brass", CritSucc: "seal"}
		if err := repo.SaveDicePick(ctx, campaign, user, pick); err != nil {
			t.Fatal(err)
		}
		pick.CritFail = "rot"
		if err := repo.SaveDicePick(ctx, campaign, user, pick); err != nil {
			t.Fatal(err)
		}
		if got, _ := repo.DicePick(ctx, campaign, user); got != pick {
			t.Fatalf("saved %+v, read %+v", pick, got)
		}
		mix := DicePick{Set: "vampire", CritSucc: strings.Join(CritSuccKeys, ","), CritFail: "coffin,grasp"}
		if err := repo.SaveDicePick(ctx, campaign, user, mix); err != nil {
			t.Fatal(err)
		}
		// A retired name in a stored mix reads as the crit that replaced it.
		if got, _ := repo.DicePick(ctx, campaign, user); got.CritSucc != mix.CritSucc || got.CritFail != "coffin,pit" {
			t.Fatalf("saved %+v, read %+v", mix, got)
		}
		if err := repo.SaveDicePick(ctx, campaign, user, DicePick{}); err != nil {
			t.Fatal(err)
		}
		if got, _ := repo.DicePick(ctx, campaign, user); !got.IsZero() {
			t.Fatalf("a cleared pick reads %+v", got)
		}
	})
	t.Run("only current members' dice are listed", func(t *testing.T) {
		if _, err := db.Exec(`INSERT INTO campaign_members (campaign_id, user_id, role) VALUES (?,?,?)`, campaign, user, "player"); err != nil {
			t.Fatalf("seed member: %v", err)
		}
		pick := DicePick{Set: "vampire", Colour: "night", CritFail: "coffin"}
		if err := repo.SaveDicePick(ctx, campaign, user, pick); err != nil {
			t.Fatal(err)
		}
		if got, err := repo.DicePicks(ctx, campaign); err != nil || len(got) != 1 || got[user] != pick {
			t.Fatalf("a member's pick lists as %+v %v", got, err)
		}
		if _, err := db.Exec(`DELETE FROM campaign_members WHERE campaign_id = ? AND user_id = ?`, campaign, user); err != nil {
			t.Fatal(err)
		}
		if got, err := repo.DicePicks(ctx, campaign); err != nil || len(got) != 0 {
			t.Fatalf("after leaving, the pick still lists as %+v %v", got, err)
		}
		if err := repo.SaveDicePick(ctx, campaign, user, DicePick{}); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("a roll keeps the dice it was thrown in", func(t *testing.T) {
		look := &DiceLook{Set: "clockwork", Colour: "brass", CritSucc: "godlight", CritFail: "pit", Own: true}
		r := Roll{ID: uuid.New().String(), CampaignID: campaign, Origin: OriginChronicle, Source: SourceTable, RollerID: user,
			RollerName: "Ana", Formula: "1d20", Dice: []Die{{Sides: 20, Value: 3}}, Total: 3, Mode: ModePublic, RollerDice: look, CreatedAt: at.Add(time.Minute)}
		if _, _, err := repo.Insert(ctx, r); err != nil {
			t.Fatal(err)
		}
		rows, err := repo.List(ctx, campaign, Viewer{UserID: uuid.New().String()}, "", 1)
		if err != nil || len(rows) != 1 || rows[0].RollerDice == nil || *rows[0].RollerDice != *look {
			t.Fatalf("read back %+v %v", rows, err)
		}
		old, _ := repo.List(ctx, campaign, Viewer{UserID: user, Director: true}, rows[0].ID, 1)
		if len(old) != 1 || old[0].RollerDice != nil {
			t.Fatalf("a roll saved without dice reads %+v", old)
		}
	})
}

// A roll keeps the hero it was made for without the log naming it, and a bend
// is one conditional update: of many at once exactly one lands.
func TestRepoBendIntegration(t *testing.T) {
	db := newScratchDB(t)
	ctx := context.Background()
	user, campaign, hero := uuid.New().String(), uuid.New().String(), uuid.New().String()
	if _, err := db.Exec(`INSERT INTO users (id, email, display_name, password_hash) VALUES (?,?,?,?)`, user, user+"@example.test", "Ana", "x"); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO campaigns (id, name, slug, created_by) VALUES (?,?,?,?)`, campaign, "Table", campaign, user); err != nil {
		t.Fatalf("seed campaign: %v", err)
	}
	repo := NewRepository(db)
	at := time.Date(2026, 10, 28, 12, 0, 0, 0, time.UTC)
	r := Roll{ID: uuid.New().String(), CampaignID: campaign, Origin: OriginChronicle, Source: SourceTable, RollerID: user, RollerName: "Ana",
		Label: "Might, bane", Formula: "2d10-1", Dice: []Die{{Sides: 10, Value: 4}, {Sides: 10, Value: 5}}, Modifier: -1, Total: 8,
		Mode: ModePublic, CharacterID: hero, CreatedAt: at}
	if _, _, err := repo.Insert(ctx, r); err != nil {
		t.Fatal(err)
	}
	plain := r
	plain.ID, plain.CharacterID = uuid.New().String(), ""
	if _, _, err := repo.Insert(ctx, plain); err != nil {
		t.Fatal(err)
	}

	t.Run("the row keeps the hero and the log does not", func(t *testing.T) {
		got, found, err := repo.Get(ctx, campaign, r.ID)
		if err != nil || !found || got.CharacterID != hero || got.BentAt != nil || got.Bent != "" || len(got.Dice) != 2 {
			t.Fatalf("get = %+v %v %v", got, found, err)
		}
		if got, _, _ := repo.Get(ctx, campaign, plain.ID); got.CharacterID != "" {
			t.Fatalf("a roll with no hero reads %q", got.CharacterID)
		}
		if _, found, err := repo.Get(ctx, uuid.New().String(), r.ID); err != nil || found {
			t.Fatalf("another campaign's read found %v %v", found, err)
		}
		rows, err := repo.List(ctx, campaign, Viewer{UserID: user, Director: true}, "", 10)
		if err != nil || len(rows) != 2 {
			t.Fatalf("list = %+v %v", rows, err)
		}
		for _, x := range rows {
			if x.CharacterID != "" {
				t.Errorf("the log named hero %q", x.CharacterID)
			}
		}
	})

	t.Run("only one of many bends lands", func(t *testing.T) {
		const n = 8
		wins := make(chan int, n)
		for i := 0; i < n; i++ {
			go func(i int) {
				a := amendment{Dice: []Die{{Sides: 10, Value: 4}, {Sides: 10, Value: 5}}, Modifier: 3, Total: 12, Formula: "2d10+3",
					Label: "Might, edge", Note: "Card " + string(rune('A'+i)) + ": bane turned into an edge", At: at.Add(time.Minute),
					Before: bentBefore{Total: 8, Label: "Might, bane", Formula: "2d10-1"}, ByCopy: "copy-" + string(rune('A'+i))}
				won, err := repo.Bend(ctx, campaign, r.ID, a)
				if err != nil {
					t.Error(err)
				}
				if won {
					wins <- i
				}
			}(i)
		}
		time.Sleep(500 * time.Millisecond)
		close(wins)
		var winners []int
		for w := range wins {
			winners = append(winners, w)
		}
		if len(winners) != 1 {
			t.Fatalf("%d bends landed, want 1", len(winners))
		}
		got, _, _ := repo.Get(ctx, campaign, r.ID)
		if got.BentAt == nil || got.Total != 12 || got.Formula != "2d10+3" || got.Label != "Might, edge" || got.Modifier != 3 {
			t.Fatalf("stored = %+v", got)
		}
		if want := "Card " + string(rune('A'+winners[0])) + ": bane turned into an edge"; got.Bent != want {
			t.Errorf("note = %q, want the winner's %q", got.Bent, want)
		}
		if got.BentByCopy != "copy-"+string(rune('A'+winners[0])) || got.BentBefore == nil || got.BentBefore.Label != "Might, bane" || got.BentBefore.Total != 8 {
			t.Errorf("the winner's copy and the roll as it fell read back as %q and %+v", got.BentByCopy, got.BentBefore)
		}
		var before string
		if err := db.QueryRow(`SELECT bent_before FROM campaign_rolls WHERE id = ?`, r.ID).Scan(&before); err != nil || before == "" {
			t.Errorf("the roll as it fell was not kept: %q %v", before, err)
		}
		rows, _ := repo.List(ctx, campaign, Viewer{UserID: user}, "", 10)
		seen := false
		for _, x := range rows {
			if x.ID == r.ID {
				seen = x.Bent == got.Bent
			}
		}
		if !seen {
			t.Error("the log does not carry the bend's note")
		}
		if won, err := repo.Bend(ctx, campaign, r.ID, amendment{At: at}); err != nil || won {
			t.Errorf("a later bend: won %v err %v", won, err)
		}
		if won, err := repo.Bend(ctx, uuid.New().String(), plain.ID, amendment{At: at}); err != nil || won {
			t.Errorf("another campaign's bend: won %v err %v", won, err)
		}
	})

	t.Run("the migration goes down and up again, twice", func(t *testing.T) {
		down, err := MigrationsFS.ReadFile("migrations/004_roll_bend.down.sql")
		if err != nil {
			t.Fatal(err)
		}
		up, err := MigrationsFS.ReadFile("migrations/004_roll_bend.up.sql")
		if err != nil {
			t.Fatal(err)
		}
		for _, step := range []struct {
			name string
			sql  []byte
		}{{"down", down}, {"down again", down}, {"up", up}, {"up again", up}} {
			if _, err := db.Exec(string(step.sql)); err != nil {
				t.Fatalf("%s: %v", step.name, err)
			}
		}
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = 'campaign_rolls'
			AND column_name IN ('character_id','bent_at','bent_note','bent_before')`).Scan(&n); err != nil || n != 4 {
			t.Fatalf("columns after up: %d %v", n, err)
		}
	})
}
