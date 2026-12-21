package calendar

import (
	"context"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// A repeating event players hear of on the day shows them only the dates that
// have arrived, and never the repeat that would tell the others.
func TestOnDayRepeatShowsOnlyArrivedDates(t *testing.T) {
	weekly, onDay, ahead := RecurrenceWeekly, AnnouncedOnDay, AnnouncedAhead
	cal := &Calendar{ID: "cal-1", CampaignID: testCampaignA, Mode: ModeFantasy, Visibility: "everyone",
		CurrentYear: 1000, CurrentMonth: 1, CurrentDay: 10}
	week := make([]Weekday, 7)
	months := []Month{{Name: "First", Days: 30}, {Name: "Second", Days: 30}}
	mk := func(id string, announced *string) Event {
		return Event{ID: id, CalendarID: "cal-1", Name: id, Year: 1000, Month: 1, Day: 2, Visibility: "everyone",
			IsRecurring: true, RecurrenceType: &weekly, Announced: announced}
	}
	events := []Event{mk("rite", &onDay), mk("market", &ahead)}
	svc := newTestCalendarService(&fakeCalendarRepo{
		getByIDFn:     func(context.Context, string) (*Calendar, error) { c := *cal; return &c, nil },
		getMonthsFn:   func(context.Context, string) ([]Month, error) { return months, nil },
		getWeekdaysFn: func(context.Context, string) ([]Weekday, error) { return week, nil },
	}, &fakeEventRepo{
		listForMonthFn: func(context.Context, string, int, int, int) ([]Event, error) {
			return append([]Event(nil), events...), nil
		},
		getEventFn: func(context.Context, string) (*Event, error) { e := events[0]; return &e, nil },
	}, &fakeEventKindRepo{listFn: func(context.Context, string) ([]EventKind, error) { return nil, nil }}, nil)

	for _, tt := range []struct {
		name            string
		v               permissions.Viewer
		month           int
		rite, market    int
		seesRiteRepeats bool
	}{
		{"player, this month", playerViewer("p"), 1, 2, 5, false},
		{"guest, this month", publicViewer(), 1, 2, 5, false},
		{"player, next month", playerViewer("p"), 2, 0, 4, false},
		{"scribe keeps the repeat its form saves", permissions.RequestViewer(permissions.RoleScribe, "s"), 1, 2, 5, true},
		{"owner, this month", ownerViewer("o"), 1, 5, 5, true},
		{"owner, next month", ownerViewer("o"), 2, 4, 4, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := svc.ListEventsForMonth(context.Background(), "cal-1", testCampaignA, 1000, tt.month, tt.v)
			if err != nil {
				t.Fatal(err)
			}
			n := map[string]int{}
			for _, e := range got {
				n[e.ID] = len(e.Occurrences)
				if e.ID == "rite" && (e.IsRecurring != tt.seesRiteRepeats || (e.RecurrenceType != nil) != tt.seesRiteRepeats) {
					t.Errorf("repeat told = %v, want %v", e.IsRecurring, tt.seesRiteRepeats)
				}
			}
			if n["rite"] != tt.rite || n["market"] != tt.market {
				t.Errorf("dates = %v, want rite %d, market %d", n, tt.rite, tt.market)
			}
			one, err := svc.GetEventForViewer(context.Background(), "rite", "cal-1", testCampaignA, tt.v)
			if err != nil || one.IsRecurring != tt.seesRiteRepeats {
				t.Errorf("single read: %+v, %v", one, err)
			}
		})
	}
}
