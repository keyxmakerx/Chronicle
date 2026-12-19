package sessions

import (
	"context"
	"log/slog"
	"time"
)

// TidyResult counts what one TidyBlankEntries pass saw and removed.
type TidyResult struct {
	Checked int
	Removed int
}

// TidyBlankEntries removes the game-night entries made before entries
// started on request: notes nobody wrote in, for a night that is cancelled,
// deleted, moved away from, still ahead, or long over. The notes side makes
// the final call that a note is blank (see NightJournal.DeleteBlankEntry),
// so anything with writing is kept whatever its night. Entries for tonight
// and last night are left alone, since someone may be about to write in one.
// Idempotent: a pass over what an earlier pass tidied finds nothing.
func (s *nightEntryService) TidyBlankEntries(ctx context.Context, now time.Time) (TidyResult, error) {
	var res TidyResult
	list, err := s.entries.ListEntryNights(ctx)
	if err != nil {
		return res, err
	}
	today := now.UTC().Format("2006-01-02")
	yesterday := now.UTC().AddDate(0, 0, -1).Format("2006-01-02")
	for _, e := range list {
		res.Checked++
		if !tidyMayRemove(e, today, yesterday) {
			continue
		}
		gone, err := s.journal.DeleteBlankEntry(ctx, e.Session.CampaignID, e.NoteID, e.UserID, nightEntryTitle(e.Session.Name, e.Date))
		if err != nil {
			slog.Warn("tidying a game-night entry failed", slog.String("session_id", e.SessionID), slog.Any("error", err))
			continue
		}
		if !gone {
			continue
		}
		if err := s.entries.DeleteNightEntry(ctx, e.SessionID, e.Date, e.UserID); err != nil {
			return res, err
		}
		res.Removed++
	}
	return res, nil
}

// tidyMayRemove says whether an entry's night leaves room to remove it if it
// is blank: every case but a live night of today or yesterday.
func tidyMayRemove(e EntryNightState, today, yesterday string) bool {
	sess := e.Session
	if e.Deleted || sess.Status == StatusCancelled {
		return true
	}
	if len(occurrenceDates(sess, e.Date, e.Date)) == 0 {
		return true // the night moved away from this date
	}
	return e.Date < yesterday || e.Date > today
}
