package calendar

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// The upcoming list carries each repeating event once, at its next date, and
// judges what a player may know by that date.
func TestListUpcomingEvents_RepeatsOnceAtTheirNextDate(t *testing.T) {
	weekly, yearly, ahead, onDay := RecurrenceWeekly, RecurrenceYearly, AnnouncedAhead, AnnouncedOnDay
	n := func(v int) *int { return &v }
	mk := func(id string, day int, rtype, announced *string) Event {
		return Event{ID: id, CalendarID: "cal-1", Name: id, Year: 1000, Month: 1, Day: day, Visibility: "everyone",
			IsRecurring: true, RecurrenceType: rtype, Announced: announced}
	}
	market := mk("market", 2, &weekly, &ahead) // 9, 16, ...
	rite := mk("rite", 5, &weekly, &onDay)     // 12, 19, ...
	vigil := mk("vigil", 3, &weekly, &onDay)   // 10 is today
	ended := mk("ended", 1, &weekly, &ahead)
	ended.RecurrenceEndYear, ended.RecurrenceEndMonth, ended.RecurrenceEndDay = n(1000), n(1), n(9)
	fair := mk("fair", 4, &yearly, nil)
	fair.EndYear, fair.EndMonth, fair.EndDay = n(1000), n(1), n(6)
	once := Event{ID: "once", CalendarID: "cal-1", Name: "once", Year: 1000, Month: 1, Day: 14, Visibility: "everyone", Announced: &ahead}
	start := mk("start", 20, &weekly, &ahead) // also returned by the plain query

	svc := newTestCalendarService(&fakeCalendarRepo{
		getByIDFn: func(context.Context, string) (*Calendar, error) {
			return &Calendar{ID: "cal-1", CampaignID: testCampaignA, Mode: ModeFantasy, Visibility: "everyone",
				CurrentYear: 1000, CurrentMonth: 1, CurrentDay: 10}, nil
		},
		getMonthsFn: func(context.Context, string) ([]Month, error) {
			return []Month{{Name: "First", Days: 30}, {Name: "Second", Days: 30}}, nil
		},
		getWeekdaysFn: func(context.Context, string) ([]Weekday, error) { return make([]Weekday, 7), nil },
	}, &fakeEventRepo{
		listUpcomingFn: func(context.Context, string, int, int, int, int, int) ([]Event, error) {
			return []Event{once, start}, nil
		},
		listRepeatingFn: func(context.Context, string, int) ([]Event, error) {
			return []Event{market, rite, vigil, ended, fair, start}, nil
		},
		listOverridesFn: func(context.Context, []string) (map[string][]OccurrenceOverride, error) {
			return map[string][]OccurrenceOverride{"market": {{EventID: "market", Year: 1000, Month: 1, Day: 16, Action: OverrideSkip}}}, nil
		},
	}, &fakeEventKindRepo{listFn: func(context.Context, string) ([]EventKind, error) { return nil, nil }}, nil)

	for _, tt := range []struct {
		name  string
		v     permissions.Viewer
		limit int
		want  string
	}{
		{"owner", ownerViewer("o"), 0, "vigil 1/10, rite 1/12, once 1/14, start 1/20, market 1/23, fair 1/4"},
		{"player hears of an on-the-day event on its day alone", playerViewer("p"), 0, "vigil 1/10, once 1/14, start 1/20, market 1/23, fair 1/4"},
		{"the limit counts both kinds", ownerViewer("o"), 2, "vigil 1/10, rite 1/12"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := svc.ListUpcomingEvents(context.Background(), "cal-1", testCampaignA, tt.limit, tt.v)
			if err != nil {
				t.Fatal(err)
			}
			var parts []string
			for _, e := range got {
				parts = append(parts, fmt.Sprintf("%s %d/%d", e.Name, e.Month, e.Day))
				if e.ID == "fair" && (e.Year != 1001 || *e.EndYear != 1001 || *e.EndDay != 6) {
					t.Errorf("next year's fair = %d to %d/%d/%d", e.Year, *e.EndYear, *e.EndMonth, *e.EndDay)
				}
			}
			if s := strings.Join(parts, ", "); s != tt.want {
				t.Errorf("got  %s\nwant %s", s, tt.want)
			}
		})
	}
}

// A new real-world calendar that does not follow the clock still keeps real
// leap years, weekdays and moon; one made without the leap pair is left alone.
func TestManualRealWorldCalendarKeepsRealDays(t *testing.T) {
	ir, err := GregorianImportResult()
	if err != nil {
		t.Fatal(err)
	}
	cal := &Calendar{Mode: ModeRealLife, LeapYearEvery: ir.Settings.LeapYearEvery, LeapYearOffset: ir.Settings.LeapYearOffset}
	for _, m := range ir.Months {
		cal.Months = append(cal.Months, Month{Name: m.Name, Days: m.Days, LeapYearDays: m.LeapYearDays})
	}
	for _, w := range ir.Weekdays {
		cal.Weekdays = append(cal.Weekdays, Weekday{Name: w.Name})
	}
	for _, d := range []struct {
		y, m, d int
		want    string
	}{{1890, 5, 1, "Thursday"}, {2026, 12, 21, "Monday"}, {2028, 2, 29, "Tuesday"}, {2100, 3, 1, "Monday"}} {
		if got := cal.Weekdays[cal.WeekdayIndex(d.y, d.m, d.d)].Name; got != d.want {
			t.Errorf("%d-%d-%d is a %s, want %s", d.y, d.m, d.d, got, d.want)
		}
	}
	if a, b := cal.MonthDays(1, 2028), cal.MonthDays(1, 2100); a != 29 || b != 28 {
		t.Errorf("February has %d and %d days, want 29 and 28", a, b)
	}
	for _, d := range []struct {
		year int
		ok   bool
	}{{2028, true}, {2100, false}, {2027, false}} {
		if err := validateImportCurrentDate(ir, d.year, 2, 29); (err == nil) != d.ok {
			t.Errorf("29 February %d as today: %v", d.year, err)
		}
	}
	old := *cal
	old.LeapYearEvery, old.LeapYearOffset = 0, 0
	if old.countsGregorian() || old.MonthDays(1, 2028) != 28 {
		t.Error("a calendar made without the pair must keep its own count")
	}
	old.LeapYearEvery = 4
	if old.countsGregorian() {
		t.Error("an owner's own every-4 rule must keep its own count")
	}
	clock := Calendar{Mode: ModeRealLife, TracksRealTime: true, Months: cal.Months}
	fantasy := *cal
	fantasy.Mode = ModeFantasy
	for _, r := range []struct {
		name          string
		cal           *Calendar
		every, offset int
	}{{"new real world", cal, 4, 2000}, {"follows the clock", &clock, 4, 2000}, {"own every-4 rule", &old, 4, 0}, {"fantasy with the pair", &fantasy, 4, 0}} {
		if every, offset := r.cal.LeapRule(); every != r.every || offset != r.offset {
			t.Errorf("%s: leap rule (%d, %d), want (%d, %d)", r.name, every, offset, r.every, r.offset)
		}
	}
	edited := *cal
	edited.Months = append([]Month{{Name: "Extra", Days: 5}}, cal.Months...)
	if edited.countsGregorian() {
		t.Error("changed months are no longer the real calendar")
	}
}
