// look_back_test.go: which events wait to be looked back on, how the day
// looked back up to follows today, and who may ring a bell.
package calendar

import (
	"context"
	"reflect"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/permissions"
)

func TestAppendPassed(t *testing.T) {
	weekly := RecurrenceWeekly
	from, to := DayDate{Year: 5, Month: 1, Day: 9}, DayDate{Year: 5, Month: 1, Day: 12}
	tests := []struct {
		name string
		evt  Event
		want []DayDate // the dates asked about
	}{
		{name: "a planned one-off on a passed day", evt: Event{ID: "a", Year: 5, Month: 1, Day: 10}, want: []DayDate{{5, 1, 10}}},
		{name: "the first passed day counts", evt: Event{ID: "a", Year: 5, Month: 1, Day: 9}, want: []DayDate{{5, 1, 9}}},
		{name: "the new today has not passed", evt: Event{ID: "a", Year: 5, Month: 1, Day: 12}},
		{name: "before the jump is not asked again", evt: Event{ID: "a", Year: 5, Month: 1, Day: 8}},
		{name: "already answered", evt: Event{ID: "a", Year: 5, Month: 1, Day: 10, Status: EventStatusHappened}},
		{name: "a span that ends on a passed day", evt: Event{ID: "a", Year: 5, Month: 1, Day: 7, EndYear: ptr(5), EndMonth: ptr(1), EndDay: ptr(10)}, want: []DayDate{{5, 1, 7}}},
		{name: "a span still running is not asked", evt: Event{ID: "a", Year: 5, Month: 1, Day: 10, EndYear: ptr(5), EndMonth: ptr(1), EndDay: ptr(14)}},
		{name: "each date of a repeating event, skipped ones left out",
			evt: Event{ID: "r", Year: 5, Month: 1, Day: 1, IsRecurring: true, RecurrenceType: &weekly,
				Occurrences: []Occurrence{{Year: 5, Month: 1, Day: 8}, {Year: 5, Month: 1, Day: 9}, {Year: 5, Month: 1, Day: 10, Skipped: true}, {Year: 5, Month: 1, Day: 11}}},
			want: []DayDate{{5, 1, 9}, {5, 1, 11}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			evt := tt.evt
			seen := map[string]bool{}
			got := appendPassed(nil, &evt, from, to, seen)
			got = appendPassed(got, &evt, from, to, seen) // a second month read adds nothing
			if len(got) != len(tt.want) {
				t.Fatalf("got %d rows %+v, want %v", len(got), got, tt.want)
			}
			for i, p := range got {
				if (DayDate{p.Year, p.Month, p.Day}) != tt.want[i] {
					t.Errorf("row %d = %d-%d-%d, want %v", i, p.Year, p.Month, p.Day, tt.want[i])
				}
				if p.Repeating != evt.isRepeating() {
					t.Errorf("row %d repeating = %v", i, p.Repeating)
				}
			}
		})
	}
}

// markedCalendar sets today, the day looked back up to (nil for none) and,
// for a calendar that asks at a night's end, the day the last night ended.
func markedCalendar(today DayDate, mark, night *DayDate) func(*Calendar) {
	return func(c *Calendar) {
		c.AskWhenDayPasses, c.AskAtNightEnd = true, night != nil
		c.CurrentYear, c.CurrentMonth, c.CurrentDay = today.Year, today.Month, today.Day
		if mark != nil {
			c.LookedBackYear, c.LookedBackMonth, c.LookedBackDay = &mark.Year, &mark.Month, &mark.Day
		}
		if night != nil {
			c.LookBackToYear, c.LookBackToMonth, c.LookBackToDay = &night.Year, &night.Month, &night.Day
		}
	}
}

// lookBackFixture is setDateFixture's calendar (months of 30 and 20 days)
// whose event repo answers each month from byMonth.
func lookBackFixture(t *testing.T, mut func(*Calendar), byMonth map[[2]int][]Event) CalendarService {
	t.Helper()
	svc, _ := setDateFixture(t, mut)
	svc.(*calendarService).eventRepo = &fakeEventRepo{
		listForMonthFn: func(_ context.Context, _ string, y, m, _ int) ([]Event, error) {
			var out []Event
			for _, e := range byMonth[[2]int{y, m}] {
				e.CalendarID = "cal-1"
				out = append(out, e)
			}
			return out, nil
		},
	}
	return svc
}

func TestListLookBack(t *testing.T) {
	journey := Event{ID: "span", Name: "Journey", AskAfter: true, Year: 1000, Month: 1, Day: 30, EndYear: ptr(1000), EndMonth: ptr(2), EndDay: ptr(2)}
	months := map[[2]int][]Event{
		{1000, 1}: {
			{ID: "b", Name: "Ambush", AskAfter: true, Year: 1000, Month: 1, Day: 29, Visibility: "dm_only"},
			{ID: "a", Name: "Arrival", AskAfter: true, Year: 1000, Month: 1, Day: 29, Visibility: "everyone", Outcome: ptr("a note")},
			{ID: "silent", Name: "Market day", Year: 1000, Month: 1, Day: 29},
			{ID: "done", Name: "Done", AskAfter: true, Year: 1000, Month: 1, Day: 29, Status: EventStatusCalledOff},
			journey,
		},
		{1000, 2}: {journey, {ID: "today", Name: "Today", AskAfter: true, Year: 1000, Month: 2, Day: 5}},
	}
	day := func(y, m, d int) *DayDate { return &DayDate{y, m, d} }
	tests := []struct {
		name      string
		cal       func(*Calendar)
		wantIDs   []string
		wantTo    *DayDate
		truncated bool
	}{
		{name: "rung events only, by day then name", cal: markedCalendar(*day(1000, 2, 5), day(1000, 1, 28), nil),
			wantIDs: []string{"b", "a", "span"}, wantTo: day(1000, 2, 5)},
		{name: "a journey still going does not ask", cal: markedCalendar(*day(1000, 2, 2), day(1000, 1, 28), nil),
			wantIDs: []string{"b", "a"}, wantTo: day(1000, 2, 2)},
		{name: "today has never moved", cal: markedCalendar(*day(1000, 2, 5), nil, nil)},
		{name: "looked back already", cal: markedCalendar(*day(1000, 2, 5), day(1000, 2, 5), nil)},
		{name: "turned off", cal: func(c *Calendar) {
			markedCalendar(*day(1000, 2, 5), day(1000, 1, 28), nil)(c)
			c.AskWhenDayPasses = false
		}},
		{name: "at a night's end, up to that night's day", cal: markedCalendar(*day(1000, 2, 5), day(1000, 1, 28), day(1000, 1, 30)),
			wantIDs: []string{"b", "a"}, wantTo: day(1000, 1, 30)},
		{name: "a night that ended later than today now is", cal: markedCalendar(*day(1000, 1, 30), day(1000, 1, 28), day(1000, 2, 5)),
			wantIDs: []string{"b", "a"}, wantTo: day(1000, 1, 30)},
		{name: "asking at a night's end, none played yet", cal: func(c *Calendar) {
			markedCalendar(*day(1000, 2, 5), day(1000, 1, 28), nil)(c)
			c.AskAtNightEnd = true
		}},
		{name: "a jump of years keeps the latest stretch", cal: markedCalendar(*day(1100, 1, 1), day(1000, 1, 1), nil),
			wantTo: day(1100, 1, 1), truncated: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := lookBackFixture(t, tt.cal, months)
			out, err := svc.ListLookBack(context.Background(), "cal-1", testCampaignA, ownerViewer("u-owner"))
			if err != nil {
				t.Fatalf("ListLookBack: %v", err)
			}
			var ids []string
			for _, e := range out.Events {
				ids = append(ids, e.ID)
			}
			if !reflect.DeepEqual(ids, tt.wantIDs) {
				t.Errorf("ids = %v, want %v", ids, tt.wantIDs)
			}
			if !reflect.DeepEqual(out.To, tt.wantTo) || out.Truncated != tt.truncated {
				t.Errorf("to = %v truncated %v, want %v %v", out.To, out.Truncated, tt.wantTo, tt.truncated)
			}
		})
	}
}

func TestListLookBackCapsTheList(t *testing.T) {
	var many []Event
	for i := 0; i < maxPassedEvents+5; i++ {
		many = append(many, Event{ID: "e" + string(rune('a'+i%26)) + string(rune('a'+i/26)), Name: "E", AskAfter: true, Year: 1000, Month: 1, Day: 3})
	}
	svc := lookBackFixture(t, markedCalendar(DayDate{1000, 1, 5}, &DayDate{1000, 1, 1}, nil), map[[2]int][]Event{{1000, 1}: many})
	out, err := svc.ListLookBack(context.Background(), "cal-1", testCampaignA, ownerViewer("u-owner"))
	if err != nil {
		t.Fatalf("ListLookBack: %v", err)
	}
	if len(out.Events) != maxPassedEvents || !out.Truncated {
		t.Errorf("got %d events, truncated %v; want %d and truncated", len(out.Events), out.Truncated, maxPassedEvents)
	}
}

func TestTodayMovesTheDayLookedBackUpTo(t *testing.T) {
	day := func(d int) *DayDate { return &DayDate{1000, 1, d} }
	rung := Event{ID: "a", Name: "Arrival", AskAfter: true, Year: 1000, Month: 1, Day: 7}
	tests := []struct {
		name      string
		mark      *DayDate
		night     *DayDate
		off       bool
		events    []Event
		d         int // today, from day 10
		want      *DayDate
		wantNight *DayDate
	}{
		{name: "the first move forward starts at the old today", d: 14, want: day(10)},
		{name: "a first move back starts nothing", d: 8},
		{name: "an event still waiting keeps the count", mark: day(6), events: []Event{rung}, d: 14, want: day(6)},
		{name: "with nothing waiting the count moves along", mark: day(6), d: 14, want: day(10)},
		{name: "with asking off it moves along too", mark: day(6), events: []Event{rung}, off: true, d: 14, want: day(10)},
		{name: "one waiting for the next night keeps the count", mark: day(6), night: day(6), events: []Event{rung}, d: 14, want: day(6), wantNight: day(6)},
		{name: "a small step back leaves what still waits", mark: day(6), events: []Event{rung}, d: 8, want: day(6)},
		{name: "a step back past it takes it along", mark: day(10), d: 7, want: day(7)},
		{name: "a step back past a night's end takes that along", mark: day(3), night: day(9), d: 7, want: day(3), wantNight: day(7)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mut := markedCalendar(*day(10), tt.mark, tt.night)
			svc := lookBackFixture(t, func(c *Calendar) { mut(c); c.AskWhenDayPasses = !tt.off }, map[[2]int][]Event{{1000, 1}: tt.events})
			var updates []Calendar
			svc.(*calendarService).calRepo.(*fakeCalendarRepo).updateFn = func(_ context.Context, c *Calendar) error { updates = append(updates, *c); return nil }
			if err := svc.SetCurrentDate(context.Background(), "cal-1", testCampaignA, 1000, 1, tt.d, 8, 0); err != nil {
				t.Fatalf("SetCurrentDate: %v", err)
			}
			got := updates[len(updates)-1]
			if !reflect.DeepEqual(got.lookedBack(), tt.want) || !reflect.DeepEqual(got.nightEnd(), tt.wantNight) {
				t.Errorf("looked back to %v, night %v; want %v, %v", got.lookedBack(), got.nightEnd(), tt.want, tt.wantNight)
			}
		})
	}
}

func TestARestoredCalendarStartsNoCount(t *testing.T) {
	c := Calendar{CurrentYear: 1000, CurrentMonth: 1, CurrentDay: 9}
	c.keepLookedBack(DayDate{Year: 1000}, true)
	if c.lookedBack() != nil {
		t.Errorf("looked back to %v, want none", c.lookedBack())
	}
}

func TestSetLookedBack(t *testing.T) {
	tests := []struct {
		name    string
		day     DayDate
		wantErr bool
	}{
		{name: "up to today", day: DayDate{1000, 2, 5}},
		{name: "an undo", day: DayDate{1000, 1, 2}},
		{name: "past today", day: DayDate{1000, 2, 6}, wantErr: true},
		{name: "not a day of this calendar", day: DayDate{999, 2, 25}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, _ := setDateFixture(t, markedCalendar(DayDate{1000, 2, 5}, nil, nil))
			repo := svc.(*calendarService).calRepo.(*fakeCalendarRepo)
			err := svc.SetLookedBack(context.Background(), "cal-1", testCampaignA, tt.day)
			if tt.wantErr {
				wantValidationErr(t, err, tt.name)
				if repo.lookedBack != nil {
					t.Error("a refused day must not be stored")
				}
				return
			}
			if err != nil || repo.lookedBack == nil || *repo.lookedBack != tt.day {
				t.Errorf("stored %v (%v), want %v", repo.lookedBack, err, tt.day)
			}
		})
	}
	svc, _ := setDateFixture(t, nil)
	if err := svc.SetLookedBack(context.Background(), "cal-1", testCampaignB, DayDate{1000, 1, 1}); err == nil {
		t.Error("a calendar of another campaign must be refused")
	}
}

func TestSetLookBackSettings(t *testing.T) {
	svc, _ := setDateFixture(t, nil)
	var got []bool
	svc.(*calendarService).calRepo.(*fakeCalendarRepo).setAskFn = func(_ context.Context, _ string, ask, night bool) error {
		got = append(got, ask, night)
		return nil
	}
	pub := &recordingPublisher{}
	svc.(*calendarService).SetEventPublisher(pub)
	if err := svc.SetLookBackSettings(context.Background(), "cal-1", testCampaignA, true, true); err != nil {
		t.Fatalf("SetLookBackSettings: %v", err)
	}
	if !reflect.DeepEqual(got, []bool{true, true}) || len(pub.got) != 1 || pub.got[0].eventType != PubStructureUpdated {
		t.Errorf("stored %v, published %+v", got, pub.got)
	}
	if err := svc.SetLookBackSettings(context.Background(), "cal-1", testCampaignB, false, false); err == nil || len(got) != 2 {
		t.Error("a calendar of another campaign must be refused")
	}
}

func TestOnlyADirectorRingsTheBell(t *testing.T) {
	scribe := permissions.RequestViewer(permissions.RoleScribe, "u-scribe")
	tests := []struct {
		name string
		v    permissions.Viewer
		in   UpdateEventInput
		ok   bool
	}{
		{name: "owner rings it", v: ownerViewer("u-owner"), in: UpdateEventInput{AskAfter: patch.Of(true)}, ok: true},
		{name: "scribe may not ring it", v: scribe, in: UpdateEventInput{AskAfter: patch.Of(true)}},
		{name: "scribe sends it unchanged", v: scribe, in: UpdateEventInput{Name: patch.Of("Fair"), AskAfter: patch.Of(false)}, ok: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, _ := eventDatesFixture(t)
			var saved *Event
			repo := svc.(*calendarService).eventRepo.(*fakeEventRepo)
			repo.updateEventFn = func(_ context.Context, e *Event) error { c := *e; saved = &c; return nil }
			repo.getEventFn = func(context.Context, string) (*Event, error) {
				return &Event{ID: "evt-1", CalendarID: "cal-1", Name: "Feast", Year: 1000, Month: 1, Day: 1, Visibility: "everyone"}, nil
			}
			err := svc.UpdateEvent(context.Background(), "evt-1", "cal-1", testCampaignA, tt.in, tt.v)
			if (err == nil) != tt.ok || (saved != nil) != tt.ok {
				t.Fatalf("err = %v, saved = %v, want ok %v", err, saved != nil, tt.ok)
			}
			if want, _ := tt.in.AskAfter.Get(); tt.ok && saved.AskAfter != want {
				t.Errorf("bell = %v, want %v", saved.AskAfter, want)
			}
		})
	}
}

// Foundry's calendar sync and older clients send no bell.
func TestASaveThatLeavesTheBellOutKeepsIt(t *testing.T) {
	svc, _ := eventDatesFixture(t)
	var saved Event
	repo := svc.(*calendarService).eventRepo.(*fakeEventRepo)
	repo.updateEventFn = func(_ context.Context, e *Event) error { saved = *e; return nil }
	repo.getEventFn = func(context.Context, string) (*Event, error) {
		return &Event{ID: "evt-1", CalendarID: "cal-1", Name: "Feast", AskAfter: true, Year: 1000, Month: 1, Day: 1, Visibility: "everyone"}, nil
	}
	for _, v := range []permissions.Viewer{ownerViewer("u-owner"), scribeViewer("u-scribe")} {
		if err := svc.UpdateEvent(context.Background(), "evt-1", "cal-1", testCampaignA, UpdateEventInput{Name: patch.Of("Fair")}, v); err != nil {
			t.Fatalf("UpdateEvent: %v", err)
		}
		if saved.Name != "Fair" || !saved.AskAfter {
			t.Errorf("role %d saved %q with the bell %v, want it kept", v.Role(), saved.Name, saved.AskAfter)
		}
	}
}

func TestPlayersNeverReadTheBell(t *testing.T) {
	svc := lookBackFixture(t, nil, map[[2]int][]Event{{1000, 1}: {{ID: "a", Name: "Arrival", AskAfter: true, Year: 1000, Month: 1, Day: 1, Visibility: "everyone"}}})
	for _, tt := range []struct {
		v    permissions.Viewer
		want bool
	}{{ownerViewer("u-owner"), true}, {permissions.RequestViewer(permissions.RolePlayer, "u-player"), false}} {
		got, err := svc.ListEventsForMonth(context.Background(), "cal-1", testCampaignA, 1000, 1, tt.v)
		if err != nil || len(got) != 1 {
			t.Fatalf("list: %v %v", got, err)
		}
		if got[0].AskAfter != tt.want {
			t.Errorf("role %d reads the bell as %v, want %v", tt.v.Role(), got[0].AskAfter, tt.want)
		}
	}
}
