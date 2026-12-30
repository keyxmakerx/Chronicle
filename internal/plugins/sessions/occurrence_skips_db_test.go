package sessions

import (
	"context"
	"testing"
)

// The skip rows round-trip through MariaDB: recorded, read back onto the
// series by FindByID, carried to the row Mark Complete makes, and their
// link to the one-off cleared when that night is deleted.
func TestDB_SkippedNightsRoundTrip(t *testing.T) {
	if testing.Short() {
		t.Skip("row-level test")
	}
	db := newScratchDB(t)
	campID, userID := seedCampaign(t, db)
	repo := NewSessionRepository(db)
	ctx := context.Background()

	series := seedSession(t, db, campID, userID, "Thursday game")
	next := seedSession(t, db, campID, userID, "Thursday game")
	oneOff := seedSession(t, db, campID, userID, "Thursday game")
	if _, err := db.Exec(`UPDATE sessions SET is_recurring = 1, recurrence_type = 'weekly', scheduled_date = '2026-12-10'
	                      WHERE id IN (?, ?)`, series, next); err != nil {
		t.Fatalf("make series: %v", err)
	}

	if err := repo.SkipOccurrence(ctx, series, "2026-12-24", &oneOff, ""); err != nil {
		t.Fatalf("SkipOccurrence: %v", err)
	}
	if err := repo.SkipOccurrence(ctx, series, "2026-12-17", nil, ""); err != nil {
		t.Fatalf("SkipOccurrence: %v", err)
	}
	// Skipping the same night again only updates where it went.
	if err := repo.SkipOccurrence(ctx, series, "2026-12-24", &oneOff, ""); err != nil {
		t.Fatalf("SkipOccurrence again: %v", err)
	}

	got, err := repo.FindByID(ctx, series)
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	if len(got.Skipped) != 2 || !got.Skipped["2026-12-24"] || !got.Skipped["2026-12-17"] {
		t.Fatalf("Skipped = %v, want the 17th and 24th", got.Skipped)
	}

	// Mark Complete continues the series from the 24th: only that skip moves on.
	if err := repo.CarrySkips(ctx, series, next, "2026-12-24"); err != nil {
		t.Fatalf("CarrySkips: %v", err)
	}
	if err := repo.CarrySkips(ctx, series, next, "2026-12-24"); err != nil {
		t.Fatalf("CarrySkips twice must be harmless: %v", err)
	}
	cont, err := repo.FindByID(ctx, next)
	if err != nil {
		t.Fatalf("FindByID next: %v", err)
	}
	if len(cont.Skipped) != 1 || !cont.Skipped["2026-12-24"] {
		t.Fatalf("carried Skipped = %v, want only the 24th", cont.Skipped)
	}

	// Deleting the one-off row clears the link, and the night stays skipped.
	if _, err := db.Exec(`DELETE FROM sessions WHERE id = ?`, oneOff); err != nil {
		t.Fatalf("delete one-off: %v", err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM session_occurrence_skips
	                       WHERE occurrence_date = '2026-12-24' AND moved_to_session_id IS NULL`).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 2 {
		t.Fatalf("%d skips of the 24th lost their link, want 2", n)
	}
}
