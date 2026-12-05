package syncapi

// The open-problem store is hand-written SQL whose counting-again and
// settle-once rules matter; this runs it against a migrated scratch schema.
// Skips when no server is reachable.
//
//	tools/start-test-db.sh
//	CHRONICLE_TEST_DB_DSN='root@tcp(127.0.0.1:13306)/' go test ./internal/plugins/syncapi/ -run TestSyncAttentionIntegration

import (
	"context"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

func TestSyncAttentionIntegration(t *testing.T) {
	db := newSyncStatsScratchDB(t)
	ctx := context.Background()
	uid, cid, other := "u-att-000000000000000000000000000001", "c-att-000000000000000000000000000001", "c-att-000000000000000000000000000002"
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO users (id, email, display_name, password_hash) VALUES (?,?,?,?)`, []any{uid, "att@example.test", "Ren", "x"}},
		{`INSERT INTO campaigns (id, name, slug, created_by) VALUES (?,?,?,?)`, []any{cid, "Synced", "synced", uid}},
		{`INSERT INTO campaigns (id, name, slug, created_by) VALUES (?,?,?,?)`, []any{other, "Other", "other", uid}},
	} {
		if _, err := db.Exec(q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewSyncAttentionRepository(db)
	now := time.Now().UTC().Truncate(time.Millisecond)
	s := func(v string) *string { return &v }

	gone := &AttentionItem{Kind: AttentionFailed, ResourceKind: "page", ResourceID: "p-bell", ResourceName: "The Drowned Bell", Call: "PUT /entities/:entityID/fields", Status: "404", Message: "not found", OpenedAt: now.Add(-3 * time.Minute)}
	first, err := repo.Open(ctx, cid, gone)
	if err != nil {
		t.Fatal(err)
	}
	again := *gone
	again.OpenedAt, again.Message = now.Add(-time.Minute), "still not found"
	second, err := repo.Open(ctx, cid, &again)
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatalf("the same failure opened a second problem: %d then %d", first, second)
	}
	clash := &AttentionItem{Kind: AttentionClash, ResourceKind: "page", ResourceID: "p-ressa", ResourceName: "Captain Ressa", Call: "PUT /entities/:entityID", Status: "409", OpenedAt: now,
		Foundry: &ClashCopy{Entry: s("<p>north road</p>")}, Chronicle: &ClashCopy{Name: s("Captain Ressa"), Entry: s("<p>smugglers</p>")}}
	clashID, err := repo.Open(ctx, cid, clash)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Open(ctx, other, &AttentionItem{Kind: AttentionFailed, ResourceID: "p-x", Call: "POST /entities", Status: "400", OpenedAt: now}); err != nil {
		t.Fatal(err)
	}

	n, err := repo.CountOpen(ctx, cid)
	if err != nil || n != 2 {
		t.Fatalf("CountOpen = %d, %v; want 2", n, err)
	}
	open, err := repo.ListOpen(ctx, cid, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(open) != 2 || open[0].ID != clashID || open[1].ID != first {
		t.Fatalf("ListOpen order = %+v; want the clash then the failure", open)
	}
	if open[1].Repeats != 2 || open[1].Message != "still not found" || !open[1].OpenedAt.Equal(gone.OpenedAt) {
		t.Fatalf("counted again wrong: %+v", open[1])
	}
	if open[0].Foundry != nil || open[0].Chronicle != nil {
		t.Fatal("ListOpen carried the copies; only Get may")
	}

	got, err := repo.Get(ctx, cid, clashID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Foundry == nil || got.Foundry.Name != nil || *got.Foundry.Entry != "<p>north road</p>" || got.Chronicle == nil || *got.Chronicle.Name != "Captain Ressa" {
		t.Fatalf("copies came back wrong: %+v / %+v", got.Foundry, got.Chronicle)
	}
	if _, err := repo.Get(ctx, other, clashID); apperror.SafeCode(err) != 404 {
		t.Fatalf("another campaign read the clash: %v", err)
	}

	// A later success on another call leaves it open; on the same call it closes.
	if n, err := repo.CloseFixed(ctx, cid, "p-bell", "PUT /entities/:entityID/image", now); err != nil || n != 0 {
		t.Fatalf("a different call closed it: %d, %v", n, err)
	}
	if n, err := repo.CloseFixed(ctx, cid, "p-bell", "PUT /entities/:entityID/fields", now); err != nil || n != 1 {
		t.Fatalf("CloseFixed = %d, %v; want 1", n, err)
	}
	if n, err := repo.CloseFixed(ctx, cid, "p-ressa", "PUT /entities/:entityID", now); err != nil || n != 0 {
		t.Fatalf("a success closed a clash, which only the DM settles: %d, %v", n, err)
	}

	// Settled once; a second press is a conflict, another campaign a 404.
	if err := repo.Resolve(ctx, other, clashID, uid, ResolvedKeep, now); apperror.SafeCode(err) != 404 {
		t.Fatalf("another campaign settled the clash: %v", err)
	}
	if err := repo.Resolve(ctx, cid, clashID, uid, ResolvedFoundry, now); err != nil {
		t.Fatal(err)
	}
	if err := repo.Resolve(ctx, cid, clashID, uid, ResolvedKeep, now); apperror.SafeCode(err) != 409 {
		t.Fatalf("a settled problem settled again: %v", err)
	}
	// A failed write puts it back, but only while it carries that choice.
	if err := repo.Reopen(ctx, cid, clashID, ResolvedKeep); err != nil {
		t.Fatal(err)
	}
	if n, _ := repo.CountOpen(ctx, cid); n != 0 {
		t.Fatalf("Reopen with another choice reopened it: open = %d", n)
	}
	if err := repo.Reopen(ctx, cid, clashID, ResolvedFoundry); err != nil {
		t.Fatal(err)
	}
	if n, _ := repo.CountOpen(ctx, cid); n != 1 {
		t.Fatalf("Reopen left open = %d; want the clash back", n)
	}
	if err := repo.Resolve(ctx, cid, clashID, uid, ResolvedFoundry, now); err != nil {
		t.Fatal(err)
	}
	if n, _ := repo.CountOpen(ctx, cid); n != 0 {
		t.Fatalf("CountOpen after settling = %d", n)
	}
	settled, _ := repo.Get(ctx, cid, clashID)
	if settled.ResolvedAt == nil || settled.Resolution != ResolvedFoundry {
		t.Fatalf("settled problem reads %+v", settled)
	}

	// A new failure after one was fixed opens a new problem.
	later := *gone
	later.OpenedAt = now
	reopened, err := repo.Open(ctx, cid, &later)
	if err != nil || reopened == first {
		t.Fatalf("a fixed problem was counted again instead of opening anew: %d, %v", reopened, err)
	}

	// Prune goes by when a problem was settled or last seen: a quiet one
	// goes, one opened as long ago that keeps recurring stays.
	quiet := &AttentionItem{Kind: AttentionFailed, ResourceID: "p-quiet", Call: "PUT /entities/:entityID/fields", Status: "422", OpenedAt: now.Add(-10 * time.Minute)}
	if _, err := repo.Open(ctx, cid, quiet); err != nil {
		t.Fatal(err)
	}
	loud := &AttentionItem{Kind: AttentionFailed, ResourceID: "p-loud", Call: "PUT /entities/:entityID/fields", Status: "422", OpenedAt: now.Add(-10 * time.Minute)}
	if _, err := repo.Open(ctx, cid, loud); err != nil {
		t.Fatal(err)
	}
	loudAgain := *loud
	loudAgain.OpenedAt = now
	if _, err := repo.Open(ctx, cid, &loudAgain); err != nil {
		t.Fatal(err)
	}
	if n, err := repo.PruneOlderThan(ctx, now.Add(-5*time.Minute)); err != nil || n != 1 {
		t.Fatalf("PruneOlderThan = %d, %v; want the quiet failure only", n, err)
	}
	if n, _ := repo.CountOpen(ctx, cid); n != 2 {
		t.Fatalf("after pruning, open = %d; want the reopened and the recurring failure", n)
	}
}
