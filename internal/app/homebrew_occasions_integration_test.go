package app

// homebrew_occasions_integration_test.go runs the used occasions, a run's
// fight-end mark and the order of finished runs against the real tables on a
// scratch database. Skipped under -short and without a database.

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/database"
	"github.com/keyxmakerx/chronicle/internal/database/dbtest"
	"github.com/keyxmakerx/chronicle/internal/plugins/homebrew"
)

func TestHomebrewOccasionsStored(t *testing.T) {
	if testing.Short() {
		t.Skip("DB integration test")
	}
	sub, err := fs.Sub(homebrew.MigrationsFS, database.PluginMigrationsSubdir)
	if err != nil {
		t.Fatal(err)
	}
	db := dbtest.Open(t, dbtest.Options{Prefix: "chronicle_hbocc_", Plugins: []dbtest.PluginMigrations{{Slug: homebrew.PluginSlug, FS: sub}}})
	owner, camp := galleryTestUUID(t), galleryTestUUID(t)
	mustGalleryExec(t, db, `INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, 'U', 'x')`, owner, owner+"@example.test")
	mustGalleryExec(t, db, `INSERT INTO campaigns (id, name, slug, created_by) VALUES (?, 'Days', ?, ?)`, camp, "c-"+camp[:8], owner)
	ctx := context.Background()
	runs := homebrew.NewRunStore(db)
	now := time.Now().UTC().Truncate(time.Second)

	for _, step := range []struct {
		name, recipe, rule string
		keys               []string
		at                 time.Time
		fresh              bool
	}{
		{"first time", "r1", "a", []string{"day:c:1", "day:c:2"}, now, true},
		{"the same days again", "r1", "a", []string{"day:c:2", "day:c:1"}, now.Add(time.Hour), false},
		{"one new day", "r1", "a", []string{"day:c:2", "day:c:3"}, now, true},
		{"another rule", "r1", "b", []string{"day:c:1"}, now, true},
		{"another recipe", "r2", "a", []string{"day:c:1"}, now, true},
		{"a fight, no recipe", "", "", []string{"fight:1"}, now, true},
		{"still the same fight", "", "", []string{"fight:1"}, now.Add(time.Hour), false},
		{"nothing to claim", "r1", "a", nil, now, false},
	} {
		n, err := runs.ClaimOccasions(ctx, camp, step.recipe, step.rule, step.keys, step.at)
		if err != nil || (n > 0) != step.fresh {
			t.Errorf("%s: %d, %v; want fresh %v", step.name, n, err, step.fresh)
		}
	}
	if err := runs.ForgetOccasions(ctx, camp, "r1"); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := db.QueryRow(`SELECT COUNT(*) FROM homebrew_occasions WHERE campaign_id = ?`, camp).Scan(&left); err != nil || left != 2 {
		t.Errorf("%d occasions left, %v; want the other recipe's and the fight's", left, err)
	}

	// An old held run finished just now heads the finished ones, and pruning
	// keeps it.
	rule := homebrew.Rule{When: homebrew.When{Event: "respite.logged"}, Timing: homebrew.TimingEncounterEnd}
	for i, id := range []string{"old", "mid", "new"} {
		at := now.Add(time.Duration(i-10) * time.Hour)
		r := homebrew.Run{ID: id, CampaignID: camp, RecipeID: "r1", RecipeName: "R", What: "w", Rule: rule, Status: homebrew.RunDone, CreatedAt: at, DoneAt: &at}
		if id == "old" {
			r.Status, r.DoneAt, r.AtFightEnd = homebrew.RunHeld, nil, true
		}
		if err := runs.CreateRun(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	got, ok, err := runs.GetRun(ctx, camp, "old")
	if err != nil || !ok || !got.AtFightEnd {
		t.Fatalf("the mark was not kept: %+v %v", got, err)
	}
	got.Status, got.DoneAt = homebrew.RunDone, &now
	if ok, err := runs.FinishRun(ctx, got, homebrew.RunHeld); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if err := runs.PruneRuns(ctx, camp, 2); err != nil {
		t.Fatal(err)
	}
	done, err := runs.ListRuns(ctx, camp, false, 10)
	if err != nil || len(done) != 2 || done[0].ID != "old" || done[1].ID != "new" {
		t.Errorf("finished runs = %+v, %v", done, err)
	}
}
