package dmscreen

// Real-MariaDB tests for the picks columns (migration 004) and the player
// flow's store calls: what a pick stores comes back, a settle only wins once,
// and the migration applies twice and rolls back without touching the rest of
// the row.
//
//	CHRONICLE_TEST_DB_DSN='root@tcp(127.0.0.1:13306)/' go test ./internal/plugins/dmscreen/ -run TestDBLevelUpPicks

import (
	"context"
	"io/fs"
	"reflect"
	"testing"
)

func TestDBLevelUpPicksRoundTrip(t *testing.T) {
	db := prefsScratch(t)
	ctx := context.Background()
	dm := prefsSeedUser(t, db)
	camp := prefsSeedCampaign(t, db, dm)
	hero := levelUpSeedHero(t, db, camp, dm)
	repo := NewLevelUpRepository(db)

	extras := []LevelUpExtra{{Name: "Charm", Description: "d", Audience: ExtraAudience{Kind: audiencePlayers, UserIDs: []string{dm}}}}
	item := LevelUpItem{ID: prefsID(), EntityID: hero, From: 3, To: 4, Status: LevelUpOpen}
	if err := repo.Start(ctx, &LevelUpNight{ID: prefsID(), CampaignID: camp, CheckPicks: true, CreatedBy: dm, Extras: extras, Items: []LevelUpItem{item}}); err != nil {
		t.Fatal(err)
	}

	rec, err := repo.Get(ctx, camp, item.ID)
	if err != nil || rec == nil {
		t.Fatalf("get: %v %v", rec, err)
	}
	if rec.EntityID != hero || rec.From != 3 || rec.To != 4 || rec.Status != LevelUpOpen || !rec.CheckPicks ||
		rec.Picks != nil || rec.LaterAt != nil || rec.ReviewNote != "" || !reflect.DeepEqual(rec.Extras, extras) {
		t.Fatalf("a fresh row = %+v", rec)
	}
	if other, err := repo.Get(ctx, prefsID(), item.ID); err != nil || other != nil {
		t.Fatalf("another campaign read the row: %+v %v", other, err)
	}
	if none, err := repo.Get(ctx, camp, "nope"); err != nil || none != nil {
		t.Fatalf("unknown id: %+v %v", none, err)
	}

	live, err := repo.LiveForHero(ctx, camp, hero)
	if err != nil || live == nil || live.ID != item.ID {
		t.Fatalf("live for hero: %+v %v", live, err)
	}

	if err := repo.MarkLater(ctx, camp, item.ID); err != nil {
		t.Fatal(err)
	}
	if rec, _ := repo.Get(ctx, camp, item.ID); rec.LaterAt == nil || rec.Status != LevelUpOpen {
		t.Fatalf("later: %+v", rec)
	}

	picks := &LevelUpPicks{Asks: map[string][]string{"a1": {"Lore"}, "a3": {"Ear", "Hand"}}, Extras: []string{"Charm"}}
	// Settling from a status the row does not have changes nothing.
	if ok, err := repo.Settle(ctx, camp, item.ID, LevelUpWaiting, LevelUpDone, picks); err != nil || ok {
		t.Fatalf("settle from the wrong status: %v %v", ok, err)
	}
	if ok, err := repo.Settle(ctx, prefsID(), item.ID, LevelUpOpen, LevelUpWaiting, picks); err != nil || ok {
		t.Fatalf("settle in another campaign: %v %v", ok, err)
	}
	if ok, err := repo.Settle(ctx, camp, item.ID, LevelUpOpen, LevelUpWaiting, picks); err != nil || !ok {
		t.Fatalf("settle: %v %v", ok, err)
	}
	if ok, _ := repo.Settle(ctx, camp, item.ID, LevelUpOpen, LevelUpWaiting, picks); ok {
		t.Fatal("a second settle from open must lose")
	}
	rec, _ = repo.Get(ctx, camp, item.ID)
	if rec.Status != LevelUpWaiting || !reflect.DeepEqual(rec.Picks, picks) {
		t.Fatalf("after settle: %+v", rec)
	}
	if live, _ := repo.LiveForHero(ctx, camp, hero); live == nil || live.Status != LevelUpWaiting {
		t.Fatalf("a waiting row is still live: %+v", live)
	}

	// Putting it back clears the picks.
	if ok, err := repo.Settle(ctx, camp, item.ID, LevelUpWaiting, LevelUpOpen, nil); err != nil || !ok {
		t.Fatal(err)
	}
	if rec, _ := repo.Get(ctx, camp, item.ID); rec.Picks != nil {
		t.Fatalf("picks kept after a reopen: %+v", rec.Picks)
	}

	// Done is not live, and a done row cannot be put away.
	if ok, _ := repo.Settle(ctx, camp, item.ID, LevelUpOpen, LevelUpDone, picks); !ok {
		t.Fatal("settle done")
	}
	if live, _ := repo.LiveForHero(ctx, camp, hero); live != nil {
		t.Fatalf("a done row is live: %+v", live)
	}
}

func TestDBLevelUpPicksMigration(t *testing.T) {
	db := prefsScratch(t)
	read := func(name string) string {
		b, err := fs.ReadFile(MigrationsFS, "migrations/"+name)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	up, down := read("004_dm_screen_level_up_picks.up.sql"), read("004_dm_screen_level_up_picks.down.sql")
	has := func(col string) bool {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = 'dm_screen_level_ups' AND column_name = ?`, col).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n == 1
	}
	cols := []string{"picks", "review_note", "later_at"}
	for _, c := range cols {
		if !has(c) {
			t.Fatalf("column %s missing after the migration", c)
		}
	}
	// Up twice, down twice, up again: each must apply on top of itself.
	for _, script := range []string{up, down, down, up, up} {
		for _, q := range sqlStatements(script) {
			if _, err := db.Exec(q); err != nil {
				t.Fatalf("replaying the migration: %v", err)
			}
		}
	}
	for _, c := range cols {
		if !has(c) {
			t.Fatalf("column %s missing after replay", c)
		}
	}
	for _, q := range sqlStatements(down) {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range cols {
		if has(c) {
			t.Fatalf("column %s still there after down", c)
		}
	}
	for _, c := range []string{"status", "to_level", "entity_id"} {
		if !has(c) {
			t.Fatalf("down removed the original column %s", c)
		}
	}
}

// The Director's side against a real database: waiting rows with their picks,
// a reopen that keeps the picks and wins once, and the latest night's finished
// rows only.
func TestDBLevelUpReviewStore(t *testing.T) {
	db := prefsScratch(t)
	ctx := context.Background()
	dm := prefsSeedUser(t, db)
	camp := prefsSeedCampaign(t, db, dm)
	other := prefsSeedCampaign(t, db, dm)
	hero1, hero2 := levelUpSeedHero(t, db, camp, dm), levelUpSeedHero(t, db, camp, dm)
	otherHero := levelUpSeedHero(t, db, other, dm)
	repo := NewLevelUpRepository(db)

	start := func(c string, heroes ...string) []LevelUpItem {
		var items []LevelUpItem
		for _, h := range heroes {
			items = append(items, LevelUpItem{ID: prefsID(), EntityID: h, From: 3, To: 4, Status: LevelUpOpen})
		}
		if err := repo.Start(ctx, &LevelUpNight{ID: prefsID(), CampaignID: c, CheckPicks: true, CreatedBy: dm, Items: items}); err != nil {
			t.Fatal(err)
		}
		return items
	}
	picks := &LevelUpPicks{Asks: map[string][]string{"a1": {"Lore"}}, Extras: []string{"Charm"}}

	night1 := start(camp, hero1, hero2)
	_ = start(other, otherHero)
	if got, err := repo.Waiting(ctx, camp); err != nil || len(got) != 0 {
		t.Fatalf("nothing waits yet: %v %v", got, err)
	}
	for _, it := range night1 {
		if ok, err := repo.Settle(ctx, camp, it.ID, LevelUpOpen, LevelUpWaiting, picks); err != nil || !ok {
			t.Fatalf("settle: %v %v", ok, err)
		}
	}
	got, err := repo.Waiting(ctx, camp)
	if err != nil || len(got) != 2 {
		t.Fatalf("waiting = %v %v, want both rows and not the other campaign's", got, err)
	}
	for _, rec := range got {
		if rec.CampaignID != camp || rec.Status != LevelUpWaiting || !reflect.DeepEqual(rec.Picks, picks) {
			t.Errorf("waiting row = %+v", rec)
		}
	}

	// Reopen: one winner, picks kept, note stored, later cleared, scoped to the campaign.
	first := night1[0]
	if err := repo.MarkLater(ctx, camp, first.ID); err != nil {
		t.Fatal(err)
	}
	if ok, err := repo.Reopen(ctx, other, first.ID, "no"); err != nil || ok {
		t.Fatalf("reopen in another campaign: %v %v", ok, err)
	}
	if ok, err := repo.Reopen(ctx, camp, first.ID, "Pick another skill"); err != nil || !ok {
		t.Fatalf("reopen: %v %v", ok, err)
	}
	if ok, _ := repo.Reopen(ctx, camp, first.ID, "again"); ok {
		t.Fatal("a second reopen must lose: the row is no longer waiting")
	}
	rec, _ := repo.Get(ctx, camp, first.ID)
	if rec.Status != LevelUpOpen || rec.ReviewNote != "Pick another skill" || !reflect.DeepEqual(rec.Picks, picks) || rec.LaterAt != nil {
		t.Fatalf("after reopen: %+v", rec)
	}
	if got, _ := repo.Waiting(ctx, camp); len(got) != 1 {
		t.Fatalf("waiting after one reopen = %d", len(got))
	}
	// The player's card reads the note on the live row.
	if live, _ := repo.LiveForHero(ctx, camp, hero1); live == nil || live.ReviewNote != "Pick another skill" {
		t.Fatalf("live row = %+v", live)
	}

	// Allow's two steps: done, then back to waiting with the picks if the write fails.
	second := night1[1]
	if ok, err := repo.Settle(ctx, camp, second.ID, LevelUpWaiting, LevelUpDone, picks); err != nil || !ok {
		t.Fatal(err)
	}
	if ok, err := repo.Settle(ctx, camp, second.ID, LevelUpDone, LevelUpWaiting, picks); err != nil || !ok {
		t.Fatal(err)
	}
	if rec, _ := repo.Get(ctx, camp, second.ID); rec.Status != LevelUpWaiting || !reflect.DeepEqual(rec.Picks, picks) {
		t.Fatalf("after the rollback: %+v", rec)
	}

	// Only the newest night's finished rows are listed.
	if ok, _ := repo.Settle(ctx, camp, second.ID, LevelUpWaiting, LevelUpDone, picks); !ok {
		t.Fatal("settle done")
	}
	done, err := repo.DoneOnLatestNight(ctx, camp)
	if err != nil || len(done) != 1 || done[0].ID != second.ID {
		t.Fatalf("latest night's done rows = %+v %v", done, err)
	}
	night2 := start(camp, hero1)
	if done, _ := repo.DoneOnLatestNight(ctx, camp); len(done) != 0 {
		t.Fatalf("a newer night has no finished rows yet, got %+v", done)
	}
	if ok, _ := repo.Settle(ctx, camp, night2[0].ID, LevelUpOpen, LevelUpDone, picks); !ok {
		t.Fatal("settle done")
	}
	done, _ = repo.DoneOnLatestNight(ctx, camp)
	if len(done) != 1 || done[0].ID != night2[0].ID {
		t.Fatalf("latest night's done rows = %+v", done)
	}
	if done, _ := repo.DoneOnLatestNight(ctx, other); len(done) != 0 {
		t.Fatalf("another campaign's done rows leaked: %+v", done)
	}
}
