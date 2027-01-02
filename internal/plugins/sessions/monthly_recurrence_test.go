package sessions

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/patch"
)

// A monthly series started on the 31st must clamp to short months and come
// back to the 31st, not drift to the 3rd.
func TestMonthlyRecurrenceFromThe31st(t *testing.T) {
	monthly := RecurrenceMonthly
	start := "2025-01-31"
	sess := Session{ScheduledDate: &start, IsRecurring: true, RecurrenceType: &monthly}

	t.Run("occurrenceAt counts from the series start", func(t *testing.T) {
		tests := []struct {
			n    int
			want string
		}{
			{0, "2025-01-31"}, {1, "2025-02-28"}, {2, "2025-03-31"}, {3, "2025-04-30"},
			{4, "2025-05-31"}, {11, "2025-12-31"}, {13, "2026-02-28"}, {37, "2028-02-29"},
		}
		for _, tt := range tests {
			if got := occurrenceAt(&sess, tt.n); got != tt.want {
				t.Errorf("occurrenceAt(%d) = %s, want %s", tt.n, got, tt.want)
			}
		}
	})

	t.Run("computeNextOccurrence clamps instead of overflowing", func(t *testing.T) {
		if got := computeNextOccurrence(&sess); got != "2025-02-28" {
			t.Errorf("next = %s, want 2025-02-28", got)
		}
	})

	t.Run("occurrenceDates", func(t *testing.T) {
		want := []string{"2025-01-31", "2025-02-28", "2025-03-31", "2025-04-30", "2025-05-31"}
		if got := occurrenceDates(sess, "2025-01-01", "2025-05-31"); !reflect.DeepEqual(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})

	t.Run("nextUpcomingOccurrenceDate", func(t *testing.T) {
		tests := []struct{ today, want string }{
			{"2025-02-01", "2025-02-28"},
			{"2025-03-01", "2025-03-31"},
			{"2025-04-01", "2025-04-30"},
		}
		for _, tt := range tests {
			if got := nextUpcomingOccurrenceDate(&sess, tt.today); got != tt.want {
				t.Errorf("today %s: got %s, want %s", tt.today, got, tt.want)
			}
		}
	})
}

// Mark Complete builds the next night from the completed one. A series on the
// 31st must come back to the 31st after February, not stay on the 28th.
func TestMonthlySeriesKeepsItsDayThroughMarkComplete(t *testing.T) {
	repo := &mockSessionRepo{createFn: func(_ context.Context, _ string, s *Session) error { return nil }}
	svc := newTestSessionService(repo).(*sessionService)
	monthly := RecurrenceMonthly
	start := "2025-01-31"
	cur := &Session{ID: "s1", ScheduledDate: &start, IsRecurring: true, RecurrenceType: &monthly}
	stampSeriesDay(cur)

	var got []string
	for i := 0; i < 4; i++ {
		cur, _ = svc.generateNextOccurrence(context.Background(), cur)
		if cur == nil {
			t.Fatalf("step %d: want the next night", i)
		}
		got = append(got, *cur.ScheduledDate)
	}
	want := []string{"2025-02-28", "2025-03-31", "2025-04-30", "2025-05-31"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	// The row that starts on the clamped night lists the series' own days.
	feb := "2025-02-28"
	row := Session{ScheduledDate: &feb, IsRecurring: true, RecurrenceType: &monthly, RecurrenceDayOfMonth: cur.RecurrenceDayOfMonth}
	if dates := occurrenceDates(row, "2025-02-01", "2025-04-30"); !reflect.DeepEqual(dates, []string{"2025-02-28", "2025-03-31", "2025-04-30"}) {
		t.Fatalf("listed %v", dates)
	}
}

func TestSeriesDay(t *testing.T) {
	day := func(d int) *int { return &d }
	tests := []struct {
		name  string
		start string
		day   *int
		want  int
	}{
		{"no stored day counts from the date", "2025-02-28", nil, 28},
		{"the 31st clamped into February", "2025-02-28", day(31), 31},
		{"the 30th clamped into February of a leap year", "2024-02-29", day(30), 30},
		{"a series moved off its day counts from its new date", "2025-03-10", day(31), 10},
		{"a stored day that is not a day counts from the date", "2025-02-28", day(40), 28},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			start, _ := time.Parse("2006-01-02", tt.start)
			if got := seriesDay(&Session{RecurrenceDayOfMonth: tt.day}, start); got != tt.want {
				t.Fatalf("got %d, want %d", got, tt.want)
			}
		})
	}
}

// An edit that leaves the date and repeat alone keeps the series' day; a new
// date sets it afresh; a series saved before the day was kept gets one.
func TestUpdateSessionSeriesDay(t *testing.T) {
	monthly := RecurrenceMonthly
	tests := []struct {
		name   string
		stored *int
		input  UpdateSessionInput
		want   *int
	}{
		{"a rename keeps the day", intPtr(31), UpdateSessionInput{Name: patch.Of("Game"), ScheduledDate: patch.Of("2025-02-28")}, intPtr(31)},
		{"a new date sets it", intPtr(31), UpdateSessionInput{ScheduledDate: patch.Of("2025-02-14")}, intPtr(14)},
		{"an old series gets one", nil, UpdateSessionInput{Name: patch.Of("Game")}, intPtr(28)},
		{"no longer monthly clears it", intPtr(31), UpdateSessionInput{RecurrenceType: patch.Of(RecurrenceWeekly)}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			date := "2025-02-28"
			var saved *Session
			repo := &mockSessionRepo{
				findByIDFn: func(_ context.Context, _ string) (*Session, error) {
					return &Session{ID: "s1", Name: "Game", Status: StatusPlanned, ScheduledDate: &date, IsRecurring: true, RecurrenceType: &monthly, RecurrenceDayOfMonth: tt.stored}, nil
				},
				updateFn: func(_ context.Context, s *Session) error { saved = s; return nil },
			}
			if _, err := newTestSessionService(repo).UpdateSession(context.Background(), "s1", tt.input); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(saved.RecurrenceDayOfMonth, tt.want) {
				t.Fatalf("day = %v, want %v", saved.RecurrenceDayOfMonth, tt.want)
			}
		})
	}
}

// An imported series' own day is kept only where it fits the imported date.
func TestCreateSessionRestoresSeriesDay(t *testing.T) {
	monthly := RecurrenceMonthly
	tests := []struct {
		name, date string
		day        int
		want       int
	}{
		{"the 31st on a clamped Feb 28", "2025-02-28", 31, 31},
		{"a day that does not fit the date", "2025-03-10", 31, 10},
		{"a day that is not a day", "2025-02-28", 40, 28},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var saved *Session
			repo := &mockSessionRepo{createFn: func(_ context.Context, _ string, s *Session) error { saved = s; return nil }}
			date, day := tt.date, tt.day
			if _, err := newTestSessionService(repo).CreateSession(context.Background(), "c1", CreateSessionInput{
				Name: "Moot", ScheduledDate: &date, IsRecurring: true, RecurrenceType: &monthly, RecurrenceDayOfMonth: &day, CreatedBy: "u1",
			}); err != nil {
				t.Fatal(err)
			}
			if saved.RecurrenceDayOfMonth == nil || *saved.RecurrenceDayOfMonth != tt.want {
				t.Fatalf("day = %v, want %d", saved.RecurrenceDayOfMonth, tt.want)
			}
		})
	}
}
