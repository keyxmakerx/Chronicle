package sessions

import (
	"context"
	"testing"
)

// The calendar keeps a played night on its day, greyed, while every other
// list stays planned-only.
func TestListCalendarNightsKeepsPlayedNights(t *testing.T) {
	str := func(s string) *string { return &s }
	repo := &mockSessionRepo{
		listByDateRangeFn: func(context.Context, string, string, string) ([]Session, error) {
			return []Session{{ID: "next", Name: "Next", Status: StatusPlanned, ScheduledDate: str("2026-12-19")}}, nil
		},
		listPlayedByDateRangeFn: func(context.Context, string, string, string) ([]Session, error) {
			return []Session{{ID: "tonight", Name: "Tonight", Status: StatusCompleted, ScheduledDate: str("2026-12-12")}}, nil
		},
	}
	svc := newTestSessionService(repo)
	ctx := context.Background()

	cal, err := svc.ListCalendarNights(ctx, "c1", "2026-12-01", "2026-12-31", "2026-12-12", nil)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]GameNight{}
	for _, n := range cal {
		got[n.SessionID] = n
	}
	tests := []struct {
		id           string
		played, past bool
	}{
		{"tonight", true, true},
		{"next", false, false},
	}
	for _, tc := range tests {
		n, ok := got[tc.id]
		if !ok {
			t.Fatalf("%s missing from the calendar's nights", tc.id)
		}
		if n.Played != tc.played || n.Past != tc.past {
			t.Errorf("%s: played=%v past=%v, want %v %v", tc.id, n.Played, n.Past, tc.played, tc.past)
		}
	}

	plain, err := svc.ListGameNights(ctx, "c1", "2026-12-01", "2026-12-31", "2026-12-12", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(plain) != 1 || plain[0].SessionID != "next" {
		t.Errorf("ListGameNights should stay planned-only, got %+v", plain)
	}
}
