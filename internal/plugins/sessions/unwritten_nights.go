package sessions

// The nights that were played and never written up, which the logbook holds a
// place for. It answers from the game nights themselves; which of them already
// have a recap is the caller's to say, so that a recap a reader may not see
// still counts as written.

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// unwrittenPerSeries caps how many nights one repeating game night adds, the
// latest ones: a series left running unattended would otherwise bury the
// written story under empty places.
const unwrittenPerSeries = 8

// unwrittenSeriesDays is how far back a series is walked for them.
const unwrittenSeriesDays = 730

// UnwrittenNight is a past night with no recap.
type UnwrittenNight struct {
	SessionID, Name string
	Date            string // YYYY-MM-DD
	// Slot is the night's dated record, "" for the row's own date.
	Slot string
}

// nightKey names one night of a game night.
func nightKey(sessionID, date string) string { return sessionID + "|" + date }

// UnwrittenNights lists, oldest first, the not cancelled nights dated from
// `from` ("" for any) up to the day before today whose nightKey is not in
// written.
func (s *sessionService) UnwrittenNights(ctx context.Context, campaignID string, written map[string]bool, from, today string) ([]UnwrittenNight, error) {
	t, err := time.Parse("2006-01-02", today)
	if err != nil {
		return nil, apperror.NewBadRequest("today must be YYYY-MM-DD")
	}
	list, err := s.repo.ListByCampaign(ctx, campaignID)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("listing sessions for unwritten nights: %w", err))
	}
	to := t.AddDate(0, 0, -1).Format("2006-01-02")
	var out []UnwrittenNight
	for _, n := range list {
		if n.Status == StatusCancelled {
			continue
		}
		start := from
		if repeatsOn(&n) {
			start = max(from, t.AddDate(0, 0, -unwrittenSeriesDays).Format("2006-01-02"))
		}
		var mine []UnwrittenNight
		for _, date := range occurrenceDates(n, start, to) {
			if !written[nightKey(n.ID, date)] {
				mine = append(mine, UnwrittenNight{SessionID: n.ID, Name: n.Name, Date: date, Slot: recapSlot(&n, date)})
			}
		}
		out = append(out, mine[max(0, len(mine)-unwrittenPerSeries):]...)
	}
	slices.SortStableFunc(out, func(a, b UnwrittenNight) int {
		return strings.Compare(a.Date, b.Date)
	})
	return out, nil
}

// seriesUnwritten is the latest begun nights of one series, before today, with
// nothing written. A long-running series is walked from near its end.
func seriesUnwritten(s *Session, written map[string]bool, today string) []UnwrittenNight {
	t, err := time.Parse("2006-01-02", today)
	if err != nil || s.Status == StatusCancelled || s.ScheduledDate == nil {
		return nil
	}
	from := max(*s.ScheduledDate, t.AddDate(0, 0, -unwrittenSeriesDays).Format("2006-01-02"))
	var out []UnwrittenNight
	for _, date := range occurrenceDates(*s, from, t.AddDate(0, 0, -1).Format("2006-01-02")) {
		if !written[nightKey(s.ID, date)] {
			out = append(out, UnwrittenNight{SessionID: s.ID, Name: s.Name, Date: date, Slot: recapSlot(s, date)})
		}
	}
	return out[max(0, len(out)-unwrittenPerSeries):]
}
