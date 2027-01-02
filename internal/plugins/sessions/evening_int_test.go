package sessions

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"
)

// TestDB_Evening proves the evening's SQL: a night nobody touched reads as
// empty, changes made at once all land, the row follows its night, and a
// deleted session takes it along.
func TestDB_Evening(t *testing.T) {
	db := newScratchDB(t)
	repo, lines := NewEveningRepository(db), NewNightLineRepository(db)
	ctx := context.Background()
	campID, userID := seedCampaign(t, db)
	sid := seedSession(t, db, campID, userID, "Weekly")
	other := seedSession(t, db, campID, userID, "Next")

	if r, err := repo.Get(ctx, sid, "2026-10-10"); err != nil || r.EndedAt != nil || r.Notes.ForNextTime != "" {
		t.Fatalf("untouched = %+v, %v", r, err)
	}
	var wg sync.WaitGroup
	for i := range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := repo.Change(ctx, sid, "2026-10-10", func(r *EveningRow) {
				r.Notes.LeftOut = append(r.Notes.LeftOut, fmt.Sprint("fight:", i))
			}); err != nil {
				t.Errorf("change %d: %v", i, err)
			}
		}()
	}
	wg.Wait()
	at := time.Date(2026, 10, 10, 22, 30, 0, 0, time.UTC)
	if err := repo.Change(ctx, sid, "2026-10-10", func(r *EveningRow) { r.EndedAt = &at }); err != nil {
		t.Fatal(err)
	}
	r, err := repo.Get(ctx, sid, "2026-10-10")
	if err != nil || len(r.Notes.LeftOut) != 6 || r.EndedAt == nil || !r.EndedAt.Equal(at) {
		t.Fatalf("after changes = %+v, %v", r, err)
	}
	if err := lines.MoveNightLog(ctx, sid, "2026-10-10", sid, "2026-10-12"); err != nil {
		t.Fatal(err)
	}
	if err := lines.MoveNightLogFrom(ctx, sid, other, "2026-10-11"); err != nil {
		t.Fatal(err)
	}
	if r, err := repo.Get(ctx, other, "2026-10-12"); err != nil || len(r.Notes.LeftOut) != 6 {
		t.Errorf("the evening did not follow its night: %+v, %v", r, err)
	}
	if _, err := db.Exec(`DELETE FROM sessions WHERE id = ?`, other); err != nil {
		t.Fatal(err)
	}
	if r, _ := repo.Get(ctx, other, "2026-10-12"); len(r.Notes.LeftOut) != 0 {
		t.Errorf("a deleted session left its evening: %+v", r)
	}
}
