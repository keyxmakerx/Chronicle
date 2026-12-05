package dmscreen

// Real-MariaDB tests for the level-up store. What the SQL does is the point:
// a start writes the night and one row per hero, starting a hero again
// withdraws the earlier open row in the same transaction, a withdrawn or
// finished row is never touched, rows go with their hero and campaign, and
// the migration applies twice and rolls back.
//
//	make test-db-up
//	CHRONICLE_TEST_DB_DSN='root@tcp(127.0.0.1:13306)/' go test ./internal/plugins/dmscreen/ -run TestDBLevelUp

import (
	"context"
	"database/sql"
	"io/fs"
	"strings"
	"testing"
)

// sqlStatements splits a migration into its statements, dropping comments.
func sqlStatements(script string) []string {
	var kept []string
	for _, line := range strings.Split(script, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "--") {
			continue
		}
		kept = append(kept, line)
	}
	var out []string
	for _, q := range strings.Split(strings.Join(kept, "\n"), ";") {
		if strings.TrimSpace(q) != "" {
			out = append(out, q)
		}
	}
	return out
}

func levelUpSeedHero(t *testing.T, db *sql.DB, camp, owner string) string {
	t.Helper()
	id := prefsID()
	var typeID int
	if err := db.QueryRow(`SELECT id FROM entity_types WHERE campaign_id = ? LIMIT 1`, camp).Scan(&typeID); err != nil {
		if _, err := db.Exec(`INSERT INTO entity_types (campaign_id, slug, name, name_plural, icon, color) VALUES (?, 'character', 'Character', 'Characters', 'fa-user', '#000')`, camp); err != nil {
			t.Fatalf("seed entity type: %v", err)
		}
		if err := db.QueryRow(`SELECT id FROM entity_types WHERE campaign_id = ? LIMIT 1`, camp).Scan(&typeID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO entities (id, campaign_id, entity_type_id, name, slug, created_by, created_at, updated_at) VALUES (?,?,?,?,?,?,NOW(),NOW())`,
		id, camp, typeID, "Hero", id, owner); err != nil {
		t.Fatalf("seed hero: %v", err)
	}
	return id
}

func TestDBLevelUpStartWithdrawAndCascade(t *testing.T) {
	db := prefsScratch(t)
	ctx := context.Background()
	dm := prefsSeedUser(t, db)
	camp := prefsSeedCampaign(t, db, dm)
	h1, h2 := levelUpSeedHero(t, db, camp, dm), levelUpSeedHero(t, db, camp, dm)
	repo := NewLevelUpRepository(db)

	night := func(items ...LevelUpItem) *LevelUpNight {
		return &LevelUpNight{
			ID: prefsID(), CampaignID: camp, CheckPicks: true, CreatedBy: dm,
			Extras: []LevelUpExtra{{Name: "Charm", Audience: ExtraAudience{Kind: "everyone"}}},
			Items:  items,
		}
	}
	item := func(hero string) LevelUpItem {
		return LevelUpItem{ID: prefsID(), EntityID: hero, From: 3, To: 4, Status: LevelUpOpen}
	}
	status := func(id string) string {
		var s string
		if err := db.QueryRow(`SELECT status FROM dm_screen_level_ups WHERE id = ?`, id).Scan(&s); err != nil {
			t.Fatalf("reading %s: %v", id, err)
		}
		return s
	}

	a1, a2 := item(h1), item(h2)
	if err := repo.Start(ctx, night(a1, a2)); err != nil {
		t.Fatal(err)
	}
	if status(a1.ID) != LevelUpOpen || status(a2.ID) != LevelUpOpen {
		t.Fatal("both heroes should be open")
	}

	// Starting h1 again withdraws only h1's earlier row.
	b1 := item(h1)
	if err := repo.Start(ctx, night(b1)); err != nil {
		t.Fatal(err)
	}
	if status(a1.ID) != LevelUpWithdrawn || status(b1.ID) != LevelUpOpen || status(a2.ID) != LevelUpOpen {
		t.Fatalf("after a restart: %s %s %s", status(a1.ID), status(b1.ID), status(a2.ID))
	}

	// A finished row is history; a restart leaves it alone.
	if _, err := db.Exec(`UPDATE dm_screen_level_ups SET status = 'done' WHERE id = ?`, a2.ID); err != nil {
		t.Fatal(err)
	}
	c2 := item(h2)
	if err := repo.Start(ctx, night(c2)); err != nil {
		t.Fatal(err)
	}
	if status(a2.ID) != "done" {
		t.Errorf("a done level-up was touched: %s", status(a2.ID))
	}

	// A failed insert rolls the whole start back, withdrawal included.
	bad := item(h1)
	bad.EntityID = "not-a-hero"
	if err := repo.Start(ctx, night(item(h1), bad)); err == nil {
		t.Fatal("a row for an unknown hero must fail")
	}
	if status(b1.ID) != LevelUpOpen {
		t.Errorf("the failed start withdrew the earlier row: %s", status(b1.ID))
	}

	// Live lists this campaign's open rows only: not the withdrawn a1, not
	// the finished a2, and nothing from another campaign.
	live, err := repo.Live(ctx, camp)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]LevelUpItem{}
	for _, it := range live {
		got[it.ID] = it
	}
	if len(live) != 2 || got[b1.ID].EntityID != h1 || got[b1.ID].To != 4 || got[b1.ID].Status != LevelUpOpen || got[c2.ID].EntityID != h2 {
		t.Fatalf("live = %+v, want only %s and %s", live, b1.ID, c2.ID)
	}
	if none, err := repo.Live(ctx, prefsID()); err != nil || len(none) != 0 {
		t.Fatalf("another campaign's live rows = %+v %v", none, err)
	}

	// Withdraw is scoped to the campaign.
	if ok, err := repo.Withdraw(ctx, prefsID(), b1.ID); err != nil || ok {
		t.Fatalf("another campaign withdrew it: %v %v", ok, err)
	}
	if ok, err := repo.Withdraw(ctx, camp, b1.ID); err != nil || !ok {
		t.Fatalf("withdraw: %v %v", ok, err)
	}
	if ok, _ := repo.Withdraw(ctx, camp, b1.ID); ok {
		t.Error("withdrawing twice must report nothing to withdraw")
	}
	if live, _ := repo.Live(ctx, camp); len(live) != 1 || live[0].ID != c2.ID {
		t.Errorf("withdrawing b1 must leave only c2 live: %+v", live)
	}

	count := func(table, col, id string) int {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM `+table+` WHERE `+col+` = ?`, id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if _, err := db.Exec(`DELETE FROM entities WHERE id = ?`, h2); err != nil {
		t.Fatal(err)
	}
	if n := count("dm_screen_level_ups", "entity_id", h2); n != 0 {
		t.Fatalf("rows left after their hero was deleted: %d", n)
	}
	if _, err := db.Exec(`DELETE FROM campaigns WHERE id = ?`, camp); err != nil {
		t.Fatal(err)
	}
	if count("dm_screen_level_ups", "campaign_id", camp)+count("dm_screen_level_up_nights", "campaign_id", camp) != 0 {
		t.Fatal("rows left after their campaign was deleted")
	}

	up, err := fs.ReadFile(MigrationsFS, "migrations/003_dm_screen_level_ups.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	down, err := fs.ReadFile(MigrationsFS, "migrations/003_dm_screen_level_ups.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	// The migration holds several statements and the test connection runs one
	// at a time, so each is sent on its own.
	for _, script := range []string{string(up), string(down), string(down), string(up)} {
		for _, q := range sqlStatements(script) {
			if _, err := db.Exec(q); err != nil {
				t.Fatalf("replaying the migration: %v", err)
			}
		}
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM dm_screen_level_ups`).Scan(new(int)); err != nil {
		t.Fatalf("the rebuilt table is unreadable: %v", err)
	}
}
