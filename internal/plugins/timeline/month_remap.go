package timeline

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// RemapMonthPositions moves standalone events with their month when the
// calendar their timeline is bound to has its months reordered, as the
// calendar does for its own events. remap maps an old 1-based position to its
// new one and holds only months that moved. An event in a removed month keeps
// its position. Linked events are the calendar's own rows and move there.
func (s *timelineService) RemapMonthPositions(ctx context.Context, campaignID, calendarID string, remap map[int]int) error {
	// An empty id must never come to mean every calendar.
	if campaignID == "" || calendarID == "" {
		return apperror.NewBadRequest("campaign and calendar are required")
	}
	if len(remap) == 0 {
		return nil
	}
	if err := s.repo.RemapMonthPositions(ctx, campaignID, calendarID, remap); err != nil {
		return apperror.NewInternal(fmt.Errorf("remapping timeline months for calendar %s: %w", calendarID, err))
	}
	return nil
}

// RemapMonthPositions rewrites both month columns in one UPDATE. Each CASE
// reads the row's old value, so two months that swap never chain.
func (r *timelineRepo) RemapMonthPositions(ctx context.Context, campaignID, calendarID string, remap map[int]int) error {
	olds := make([]int, 0, len(remap))
	for o := range remap {
		olds = append(olds, o)
	}
	if len(olds) == 0 {
		return nil
	}
	sort.Ints(olds)
	var cases strings.Builder
	var pairs []any
	for _, o := range olds {
		cases.WriteString(" WHEN ? THEN ?")
		pairs = append(pairs, o, remap[o])
	}
	args := append(append(append([]any{}, pairs...), pairs...), campaignID, calendarID)
	_, err := r.db.ExecContext(ctx,
		`UPDATE timeline_events e JOIN timelines t ON t.id = e.timeline_id
		 SET e.month = CASE e.month`+cases.String()+` ELSE e.month END,
		     e.end_month = CASE e.end_month`+cases.String()+` ELSE e.end_month END
		 WHERE t.campaign_id = ? AND t.calendar_id = ?`, args...)
	if err != nil {
		return fmt.Errorf("remap timeline months: %w", err)
	}
	return nil
}
