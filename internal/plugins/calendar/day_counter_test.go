package calendar

import (
	"context"
	"testing"
)

// The month view rolls a night that has arrived and keeps the result, so a
// line that asks for a season or a moon must see them there too.
func TestMonthViewRollKnowsSeasonAndMoon(t *testing.T) {
	for _, tt := range []struct{ name, when string }{
		{"season", `{"season":["winter"]}`},
		{"moon", `{"moon":{"phase":"full"}}`},
		{"not a season", `{"not":{"season":["summer"]}}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tb := &RollTable{Name: "Omens", Entries: []RollTableEntry{{Name: "Frost", Weight: 1, When: raw(tt.when)}}}
			svc, rolls := tableRoll(t, tb, nil)
			repo := svc.calRepo.(*fakeCalendarRepo)
			repo.getSeasonsFn = func(context.Context, string) ([]Season, error) {
				return []Season{{Name: "Winter", StartMonth: 1, StartDay: 1, EndMonth: 2, EndDay: 20}}, nil
			}
			night := DayDate{Year: 5, Month: 2, Day: 3}
			repo.getMoonsFn = func(context.Context, string) ([]Moon, error) {
				cal := Calendar{Months: []Month{{Days: 30}, {Days: 20}}}
				// Full on the night itself.
				return []Moon{{ID: 1, Name: "Umbra", CycleDays: 30, PhaseMode: MoonCycle,
					PhaseOffset: float64(15 - cal.AbsoluteDay(night.Year, night.Month, night.Day)%30)}}, nil
			}
			if _, err := svc.ListMonthRolls(context.Background(), "cal", "camp", 5, 2, player); err != nil {
				t.Fatal(err)
			}
			if n, ok := rolls.nights["ev-blood"][night]; !ok || n.Entry != "Frost" {
				t.Errorf("night = %+v (kept %v), want Frost", n, ok)
			}
		})
	}
}

// A hidden moon shown on a repeating event keeps showing however long ago
// the event began.
func TestRevealsReachTodayForAnOldEvent(t *testing.T) {
	cal := &Calendar{Months: []Month{{Days: 30}, {Days: 30}, {Days: 30}, {Days: 30}, {Days: 30}, {Days: 30},
		{Days: 30}, {Days: 30}, {Days: 30}, {Days: 30}, {Days: 30}, {Days: 30}}}
	monthly := RecurrenceMonthly
	e := Event{ID: "e", Year: 1, Month: 1, Day: 10, IsRecurring: true, RecurrenceType: &monthly}
	today := DayDate{Year: 400, Month: 6, Day: 15}
	on := func(spans []revealSpan, d DayDate) int {
		n := 0
		for _, s := range spans {
			if s.from == d {
				n++
			}
		}
		return n
	}
	x := newExpander(cal, nil, nil)
	spans, truncated := eventRevealSpans(x, &e, today)
	for _, d := range []DayDate{{400, 6, 10}, {400, 1, 10}, {390, 2, 10}} {
		if on(spans, d) != 1 {
			t.Errorf("shown %d times on %v, want once", on(spans, d), d)
		}
	}
	if !truncated {
		t.Error("days before the reach are missing, which must be said")
	}
	if used := expandBudgetDays - x.budget; used > revealScans*x.capDays {
		t.Errorf("%d day tests, more than %d scans", used, revealScans)
	}
	e.Year = 398
	if spans, truncated = eventRevealSpans(newExpander(cal, nil, nil), &e, today); truncated || len(spans) != 30 || on(spans, DayDate{398, 1, 10}) != 1 {
		t.Errorf("a young event: %d spans, truncated %v; want all 30", len(spans), truncated)
	}
}

// An hour need not be sixty minutes.
func TestEventTimesFollowTheCalendarsHour(t *testing.T) {
	cal := &Calendar{HoursPerDay: 10, MinutesPerHour: 100, Months: []Month{{Name: "One", Days: 30}}}
	n := func(v int) *int { return &v }
	for _, tt := range []struct {
		sh, sm, eh, em int
		ok             bool
	}{{1, 90, 2, 10, true}, {2, 10, 1, 90, false}, {1, 90, 1, 89, false}, {1, 90, 1, 90, true}} {
		err := validateEventDates(cal, &Event{Year: 1, Month: 1, Day: 1, StartHour: n(tt.sh), StartMinute: n(tt.sm), EndHour: n(tt.eh), EndMinute: n(tt.em)})
		if (err == nil) != tt.ok {
			t.Errorf("%d:%d to %d:%d: %v", tt.sh, tt.sm, tt.eh, tt.em, err)
		}
	}
}
