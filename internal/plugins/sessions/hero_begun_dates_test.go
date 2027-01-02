package sessions

import (
	"slices"
	"testing"
	"time"
)

func TestBegunDates(t *testing.T) {
	now := time.Date(2026, 12, 30, 20, 0, 0, 0, time.UTC)
	date, weekly := func(d string) *string { return &d }, RecurrenceWeekly
	tests := []struct {
		name string
		s    Session
		want []string
	}{
		{"single night", Session{ScheduledDate: date("2026-12-26")}, []string{"2026-12-26"}},
		{"still to come", Session{ScheduledDate: date("2027-01-02")}, nil},
		{"undated", Session{}, nil},
		{"series up to today", Session{ScheduledDate: date("2026-12-14"), IsRecurring: true, RecurrenceType: &weekly},
			[]string{"2026-12-14", "2026-12-21", "2026-12-28"}},
		{"skipped dates left out", Session{ScheduledDate: date("2026-12-14"), IsRecurring: true, RecurrenceType: &weekly,
			Skipped: map[string]bool{"2026-12-14": true, "2026-12-21": true}}, []string{"2026-12-28"}},
		{"marked played is one night", Session{ScheduledDate: date("2026-12-14"), IsRecurring: true, RecurrenceType: &weekly,
			Status: StatusCompleted}, []string{"2026-12-14"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := BegunDates(tt.s, now); !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}
