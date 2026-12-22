package app

// homebrew_test_tries_integration_test.go runs the retry state and a run's
// carried outcome against the real tables on a scratch database. Skipped
// under -short and without a database.

import (
	"context"
	"fmt"
	"io/fs"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/database"
	"github.com/keyxmakerx/chronicle/internal/database/dbtest"
	"github.com/keyxmakerx/chronicle/internal/plugins/homebrew"
)

func TestHomebrewTestTriesAndRunOutcomeStored(t *testing.T) {
	if testing.Short() {
		t.Skip("DB integration test")
	}
	sub, err := fs.Sub(homebrew.MigrationsFS, database.PluginMigrationsSubdir)
	if err != nil {
		t.Fatal(err)
	}
	db := dbtest.Open(t, dbtest.Options{Prefix: "chronicle_hbtries_", Plugins: []dbtest.PluginMigrations{{Slug: homebrew.PluginSlug, FS: sub}}})
	owner, camp := galleryTestUUID(t), galleryTestUUID(t)
	mustGalleryExec(t, db, `INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, 'U', 'x')`, owner, owner+"@example.test")
	mustGalleryExec(t, db, `INSERT INTO campaigns (id, name, slug, created_by) VALUES (?, 'Tries', ?, ?)`, camp, "c-"+camp[:8], owner)
	ctx := context.Background()

	tries := homebrew.NewTryStore(db)
	k := homebrew.TryKey{CampaignID: camp, RecipeID: "r1", Step: "abc", Hero: "hero-1"}
	if _, ok, err := tries.Get(ctx, k); err != nil || ok {
		t.Fatalf("a hero who never tried: ok=%v err=%v", ok, err)
	}
	if ok, err := tries.Allow(ctx, k); err != nil || ok {
		t.Fatalf("allowing a hero who never tried: ok=%v err=%v", ok, err)
	}
	at := time.Now().UTC().Truncate(time.Second)
	if err := tries.Record(ctx, k, at); err != nil {
		t.Fatal(err)
	}
	if got, ok, err := tries.Get(ctx, k); err != nil || !ok || got.Allowed || !got.At.Equal(at) {
		t.Fatalf("after a try: %+v ok=%v err=%v", got, ok, err)
	}
	if ok, err := tries.Allow(ctx, k); err != nil || !ok {
		t.Fatalf("allow: ok=%v err=%v", ok, err)
	}
	if got, _, _ := tries.Get(ctx, k); !got.Allowed {
		t.Error("allowing did not stick")
	}
	// A second try takes the allowance back.
	if err := tries.Record(ctx, k, at.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := tries.Get(ctx, k); got.Allowed || !got.At.Equal(at.Add(time.Minute)) {
		t.Errorf("after a second try: %+v", got)
	}
	other := k
	other.Hero = "hero-2"
	if _, ok, _ := tries.Get(ctx, other); ok {
		t.Error("another hero shares the state")
	}

	if err := tries.Record(ctx, other, at); err != nil {
		t.Fatal(err)
	}
	if err := tries.DeleteRecipe(ctx, camp, "r1"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := tries.Get(ctx, k); ok {
		t.Error("a deleted recipe's try is still kept")
	}
	if _, ok, _ := tries.Get(ctx, other); ok {
		t.Error("a deleted recipe's other hero's try is still kept")
	}

	runs := homebrew.NewRunStore(db)
	run := homebrew.Run{ID: galleryTestUUID(t), CampaignID: camp, RecipeID: "r1", RecipeName: "R", What: "w", Status: homebrew.RunHeld,
		Rule: homebrew.Rule{When: homebrew.When{Event: "e"}, Then: []homebrew.Do{{Action: "make-test"}}}, CreatedAt: time.Now().UTC(), Asked: 1}
	if err := runs.CreateRun(ctx, run); err != nil {
		t.Fatal(err)
	}
	run.Status, run.Payload = homebrew.RunDone, []byte(`{"outcome":"success"}`)
	if ok, err := runs.FinishRun(ctx, run, homebrew.RunHeld); err != nil || !ok {
		t.Fatalf("finish: ok=%v err=%v", ok, err)
	}
	got, _, err := runs.GetRun(ctx, camp, run.ID)
	if err != nil || string(got.Payload) != `{"outcome":"success"}` {
		t.Fatalf("payload = %s, %v", got.Payload, err)
	}

	// A run left running by a restart is ended with its lines kept; one
	// claimed just now is not.
	now := time.Now().UTC().Truncate(time.Second)
	claim := func(at time.Time, lines []string) string {
		r := run
		r.ID, r.Status, r.Lines, r.DoneAt = galleryTestUUID(t), homebrew.RunHeld, lines, nil
		if err := runs.CreateRun(ctx, r); err != nil {
			t.Fatal(err)
		}
		r.Status, r.DoneAt = homebrew.RunRunning, &at
		if ok, err := runs.FinishRun(ctx, r, homebrew.RunHeld); err != nil || !ok {
			t.Fatalf("claim: ok=%v err=%v", ok, err)
		}
		return r.ID
	}
	old := claim(now.Add(-time.Hour), []string{`Said "hello".`})
	bare := claim(now.Add(-time.Hour), nil)
	fresh := claim(now, nil)
	if n, err := runs.EndRunning(ctx, now.Add(-10*time.Minute), now, "Stopped."); err != nil || n != 2 {
		t.Fatalf("ended %d, %v; want 2", n, err)
	}
	for id, want := range map[string]string{old: `failed [Said "hello". Stopped.]`, bare: "failed [Stopped.]", fresh: "running []"} {
		r, _, err := runs.GetRun(ctx, camp, id)
		if have := fmt.Sprintf("%s %v", r.Status, r.Lines); err != nil || have != want {
			t.Errorf("run = %s, %v; want %s", have, err, want)
		}
	}
}
