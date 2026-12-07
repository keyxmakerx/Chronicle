package calendar

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// fakeRevealRepo is an in-memory MoonRevealRepository over one calendar whose
// only moon is id 7.
type fakeRevealRepo struct {
	next    int
	reveals map[int][]MoonReveal
}

func newFakeRevealRepo() *fakeRevealRepo { return &fakeRevealRepo{reveals: map[int][]MoonReveal{}} }

func (f *fakeRevealRepo) RevealsFor(context.Context, string) (map[int][]MoonReveal, error) {
	out := map[int][]MoonReveal{}
	for id, rs := range f.reveals {
		out[id] = append([]MoonReveal(nil), rs...)
	}
	return out, nil
}
func (f *fakeRevealRepo) AddReveal(_ context.Context, _ string, moonID int, r MoonReveal) (int, bool, error) {
	if moonID != 7 {
		return 0, false, nil
	}
	f.next++
	r.ID = f.next
	f.reveals[moonID] = append(f.reveals[moonID], r)
	return r.ID, true, nil
}
func (f *fakeRevealRepo) DeleteReveal(_ context.Context, _ string, moonID, id int) (bool, error) {
	rs := f.reveals[moonID]
	for i := range rs {
		if rs[i].ID == id {
			f.reveals[moonID] = append(rs[:i:i], rs[i+1:]...)
			return true, nil
		}
	}
	return false, nil
}

func dd(y, m, d int) *DayDate { return &DayDate{Year: y, Month: m, Day: d} }

// revealEvents are the events a reveal can name: a one-day event, a three-day
// one, a yearly three-day one, one called off.
func revealEvents() map[string]Event {
	yearly := RecurrenceYearly
	return map[string]Event{
		"one":   {ID: "one", CalendarID: "cal", Name: "Vigil", Year: 5, Month: 1, Day: 4},
		"multi": {ID: "multi", CalendarID: "cal", Name: "Festival", Year: 5, Month: 1, Day: 10, EndYear: ip(5), EndMonth: ip(1), EndDay: ip(12)},
		"yearly": {ID: "yearly", CalendarID: "cal", Name: "Harvest", Year: 2, Month: 1, Day: 20, IsRecurring: true, RecurrenceType: &yearly,
			EndYear: ip(2), EndMonth: ip(1), EndDay: ip(21)},
		"now": {ID: "now", CalendarID: "cal", Name: "Eclipse week", Year: 5, Month: 2, Day: 9, EndYear: ip(5), EndMonth: ip(2), EndDay: ip(12)},
		"off": {ID: "off", CalendarID: "cal", Name: "Called off", Year: 5, Month: 1, Day: 6, Status: EventStatusCalledOff},
	}
}

// revealFixture is markFixture with a hidden Umbra (id 7) and the reveal
// store and events above. Today is year 5, month 2, day 10.
func revealFixture(t *testing.T, hidden bool, seed ...MoonReveal) (*calendarService, *fakeRevealRepo) {
	t.Helper()
	repo := newFakeRevealRepo()
	for _, r := range seed {
		if _, ok, _ := repo.AddReveal(context.Background(), "cal", 7, r); !ok {
			t.Fatal("seed refused")
		}
	}
	events := revealEvents()
	calRepo := &fakeCalendarRepo{
		getByIDFn: func(_ context.Context, id string) (*Calendar, error) {
			return &Calendar{ID: id, CampaignID: "camp", Name: "Reckoning", Mode: ModeFantasy,
				HoursPerDay: 24, MinutesPerHour: 60, SecondsPerMinute: 60,
				CurrentYear: 5, CurrentMonth: 2, CurrentDay: 10}, nil
		},
		getMonthsFn: func(context.Context, string) ([]Month, error) {
			return []Month{{Name: "One", Days: 30}, {Name: "Two", Days: 20}}, nil
		},
		getWeekdaysFn: func(context.Context, string) ([]Weekday, error) {
			return []Weekday{{Name: "a"}, {Name: "b"}, {Name: "c"}, {Name: "d"}, {Name: "e"}}, nil
		},
		getMoonsFn: func(context.Context, string) ([]Moon, error) {
			return []Moon{{ID: 7, CalendarID: "cal", Name: "Umbra", CycleDays: 30, PhaseMode: MoonCycle, HiddenFromPlayers: hidden}}, nil
		},
	}
	evRepo := &fakeEventRepo{getEventsByIDsFn: func(_ context.Context, _ string, ids []string) ([]Event, error) {
		var out []Event
		for _, id := range ids {
			if e, ok := events[id]; ok {
				out = append(out, e)
			}
		}
		return out, nil
	}}
	svc := newTestCalendarService(calRepo, evRepo, nil, nil).(*calendarService)
	svc.SetMoonRevealRepository(repo)
	return svc, repo
}

func evID(id string) *string { return &id }

func TestMoonShownOnDays(t *testing.T) {
	cal := &Calendar{Months: []Month{{Name: "One", Days: 30}, {Name: "Two", Days: 20}}, Moons: []Moon{
		{ID: 1, Name: "Hidden", HiddenFromPlayers: true, Reveals: []MoonReveal{
			{Kind: RevealDays, Start: dd(5, 1, 10), End: dd(5, 1, 12)},
			{Kind: RevealDays, Start: dd(5, 2, 3)},                     // a single day
			{Kind: RevealDays, Start: dd(5, 2, 40), End: dd(5, 2, 41)}, // no such day: dropped
		}},
		{ID: 2, Name: "Plain"},
		{ID: 3, Name: "Secret", HiddenFromPlayers: true},
	}}
	cal.indexMoonReveals(nil)
	abs := func(mo, d int) int { return cal.absDayIndex(5, mo, d) }
	tests := []struct {
		name string
		moon int
		day  int
		want bool
	}{
		{"day before the range", 0, abs(1, 9), false},
		{"first day of the range", 0, abs(1, 10), true},
		{"last day of the range", 0, abs(1, 12), true},
		{"day after the range", 0, abs(1, 13), false},
		{"a single-day reveal", 0, abs(2, 3), true},
		{"the day after a single-day reveal", 0, abs(2, 4), false},
		{"a moon that is not hidden is always shown", 1, abs(1, 1), true},
		{"a hidden moon with no reveal is never shown", 2, abs(1, 11), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := cal.MoonShownToPlayersOn(&cal.Moons[tt.moon], tt.day); got != tt.want {
				t.Errorf("shown = %v, want %v", got, tt.want)
			}
		})
	}
	if n := len(cal.Moons[0].revealSpans); n != 2 {
		t.Errorf("a reveal on a day the calendar lacks should be dropped, kept %d spans", n)
	}
}

func TestMoonShownOnEvent(t *testing.T) {
	ctx := context.Background()
	reveal := func(id string) MoonReveal { return MoonReveal{Kind: RevealEvent, EventID: evID(id)} }
	tests := []struct {
		name  string
		event string
		shown []DayDate
		not   []DayDate
	}{
		{"a one-day event", "one", []DayDate{*dd(5, 1, 4)}, []DayDate{*dd(5, 1, 3), *dd(5, 1, 5)}},
		{"a multi-day event covers every day it spans", "multi", []DayDate{*dd(5, 1, 10), *dd(5, 1, 11), *dd(5, 1, 12)}, []DayDate{*dd(5, 1, 9), *dd(5, 1, 13)}},
		{"a repeating event on every occurrence", "yearly",
			[]DayDate{*dd(2, 1, 20), *dd(2, 1, 21), *dd(3, 1, 20), *dd(3, 1, 21), *dd(5, 1, 21)},
			[]DayDate{*dd(2, 1, 19), *dd(2, 1, 22), *dd(3, 1, 22), *dd(4, 2, 1)}},
		{"a called-off event never reveals", "off", nil, []DayDate{*dd(5, 1, 6)}},
		{"an event that is gone reveals nothing", "missing", nil, []DayDate{*dd(5, 1, 4)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, _ := revealFixture(t, true, reveal(tt.event))
			cal, err := svc.GetCalendarForViewer(ctx, "cal", "camp", owner)
			if err != nil {
				t.Fatal(err)
			}
			m := &cal.Moons[0]
			for _, d := range tt.shown {
				if !cal.MoonShownToPlayersOn(m, cal.absDayIndex(d.Year, d.Month, d.Day)) {
					t.Errorf("not shown on %v", d)
				}
			}
			for _, d := range tt.not {
				if cal.MoonShownToPlayersOn(m, cal.absDayIndex(d.Year, d.Month, d.Day)) {
					t.Errorf("shown on %v", d)
				}
			}
		})
	}
}

func TestMoonRevealValidation(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name   string
		reveal MoonReveal
		want   int
	}{
		{"unknown kind", MoonReveal{Kind: "always"}, http.StatusUnprocessableEntity},
		{"days without a start", MoonReveal{Kind: RevealDays}, http.StatusUnprocessableEntity},
		{"a start the calendar lacks", MoonReveal{Kind: RevealDays, Start: dd(5, 2, 25)}, http.StatusUnprocessableEntity},
		{"an end the calendar lacks", MoonReveal{Kind: RevealDays, Start: dd(5, 1, 1), End: dd(5, 3, 1)}, http.StatusUnprocessableEntity},
		{"end before start", MoonReveal{Kind: RevealDays, Start: dd(5, 1, 9), End: dd(5, 1, 8)}, http.StatusUnprocessableEntity},
		{"event reveal without an event", MoonReveal{Kind: RevealEvent}, http.StatusUnprocessableEntity},
		{"event of another calendar", MoonReveal{Kind: RevealEvent, EventID: evID("elsewhere")}, http.StatusUnprocessableEntity},
		{"a valid days reveal", MoonReveal{Kind: RevealDays, Start: dd(5, 1, 8), End: dd(5, 1, 9)}, http.StatusOK},
		{"a valid event reveal", MoonReveal{Kind: RevealEvent, EventID: evID("one")}, http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, repo := revealFixture(t, true)
			m, err := svc.AddMoonReveal(ctx, "cal", "camp", 7, tt.reveal, owner)
			if got := apperror.SafeCode(err); err == nil && tt.want != http.StatusOK || err != nil && got != tt.want {
				t.Fatalf("add = %v, want %d", err, tt.want)
			}
			if tt.want == http.StatusOK && (len(m.Reveals) != 1 || len(repo.reveals[7]) != 1) {
				t.Errorf("stored %d, returned %+v", len(repo.reveals[7]), m.Reveals)
			}
			if tt.want != http.StatusOK && len(repo.reveals[7]) != 0 {
				t.Errorf("a refused reveal was stored: %+v", repo.reveals[7])
			}
		})
	}
}

func TestMoonRevealWrites(t *testing.T) {
	ctx := context.Background()
	svc, repo := revealFixture(t, true)

	if _, err := svc.AddMoonReveal(ctx, "cal", "camp", 99, MoonReveal{Kind: RevealDays, Start: dd(5, 1, 1)}, owner); apperror.SafeCode(err) != http.StatusNotFound {
		t.Errorf("another calendar's moon = %v, want 404", err)
	}
	if _, err := svc.AddMoonReveal(ctx, "cal", "camp", 7, MoonReveal{Kind: RevealDays, Start: dd(5, 1, 1)}, player); apperror.SafeCode(err) != http.StatusForbidden {
		t.Errorf("add by a player = %v, want 403", err)
	}
	if _, err := svc.RemoveMoonReveal(ctx, "cal", "camp", 7, 1, player); apperror.SafeCode(err) != http.StatusForbidden {
		t.Errorf("remove by a player = %v, want 403", err)
	}
	m, err := svc.AddMoonReveal(ctx, "cal", "camp", 7, MoonReveal{Kind: RevealDays, Start: dd(5, 1, 1)}, owner)
	if err != nil || len(m.Reveals) != 1 || m.Reveals[0].End == nil {
		t.Fatalf("add = %+v %v (a one-day reveal stores its end)", m, err)
	}
	id := m.Reveals[0].ID
	if _, err := svc.RemoveMoonReveal(ctx, "cal", "camp", 7, id+5, owner); apperror.SafeCode(err) != http.StatusNotFound {
		t.Errorf("removing a missing reveal = %v, want 404", err)
	}
	if m, err = svc.RemoveMoonReveal(ctx, "cal", "camp", 7, id, owner); err != nil || len(m.Reveals) != 0 || len(repo.reveals[7]) != 0 {
		t.Fatalf("remove = %+v %v", m, err)
	}

	for i := 0; i < maxMoonReveals; i++ {
		repo.reveals[7] = append(repo.reveals[7], MoonReveal{ID: 1000 + i, Kind: RevealDays, Start: dd(5, 1, 1), End: dd(5, 1, 1)})
	}
	if _, err := svc.AddMoonReveal(ctx, "cal", "camp", 7, MoonReveal{Kind: RevealDays, Start: dd(5, 1, 2)}, owner); apperror.SafeCode(err) != http.StatusUnprocessableEntity {
		t.Errorf("a reveal past the cap = %v, want 422", err)
	}
}

// A calendar built without a reveal store has no reveals: a hidden moon stays
// hidden and the writes refuse rather than panic.
func TestMoonRevealsNilRepoDegrades(t *testing.T) {
	ctx := context.Background()
	svc, _ := revealFixture(t, true)
	svc.SetMoonRevealRepository(nil)
	if _, err := svc.AddMoonReveal(ctx, "cal", "camp", 7, MoonReveal{Kind: RevealDays, Start: dd(5, 1, 1)}, owner); apperror.SafeCode(err) != http.StatusInternalServerError {
		t.Errorf("add without a store = %v, want 500", err)
	}
	cal, err := svc.GetCalendarForViewer(ctx, "cal", "camp", player)
	if err != nil || len(cal.Moons) != 0 {
		t.Fatalf("player moons = %+v %v, want none", cal.Moons, err)
	}
	if cal, err = svc.GetCalendarForViewer(ctx, "cal", "camp", owner); err != nil || len(cal.Moons) != 1 || len(cal.Moons[0].Reveals) != 0 {
		t.Fatalf("owner moons = %+v %v", cal.Moons, err)
	}
}

func TestPlayerCopyOfHiddenMoon(t *testing.T) {
	ctx := context.Background()
	days := func(a, b *DayDate) MoonReveal { return MoonReveal{Kind: RevealDays, Start: a, End: b} }
	tests := []struct {
		name    string
		hidden  bool
		seed    []MoonReveal
		want    bool
		ranges  [][2]DayDate
		revOnly bool
	}{
		{"hidden, no reveal: dropped", true, nil, false, nil, false},
		{"hidden, reveal only in the future: dropped", true, []MoonReveal{days(dd(5, 2, 11), dd(5, 2, 12))}, false, nil, false},
		{"hidden, reveal long past: kept", true, []MoonReveal{days(dd(5, 1, 3), dd(5, 1, 4))}, true, [][2]DayDate{{*dd(5, 1, 3), *dd(5, 1, 4)}}, true},
		{"ongoing range is clipped to today", true, []MoonReveal{days(dd(5, 2, 8), dd(5, 2, 18))}, true, [][2]DayDate{{*dd(5, 2, 8), *dd(5, 2, 10)}}, true},
		{"ranges after today are dropped, earlier ones kept", true,
			[]MoonReveal{days(dd(5, 1, 3), dd(5, 1, 3)), days(dd(5, 2, 15), dd(5, 2, 16))}, true, [][2]DayDate{{*dd(5, 1, 3), *dd(5, 1, 3)}}, true},
		{"overlapping ranges merge", true,
			[]MoonReveal{days(dd(5, 1, 3), dd(5, 1, 6)), days(dd(5, 1, 5), dd(5, 1, 9))}, true, [][2]DayDate{{*dd(5, 1, 3), *dd(5, 1, 9)}}, true},
		{"an event becomes its days, with no event id", true,
			[]MoonReveal{{Kind: RevealEvent, EventID: evID("multi")}}, true, [][2]DayDate{{*dd(5, 1, 10), *dd(5, 1, 12)}}, true},
		{"a repeating event becomes every occurrence", true,
			[]MoonReveal{{Kind: RevealEvent, EventID: evID("yearly")}}, true,
			[][2]DayDate{{*dd(2, 1, 20), *dd(2, 1, 21)}, {*dd(3, 1, 20), *dd(3, 1, 21)}, {*dd(4, 1, 20), *dd(4, 1, 21)}, {*dd(5, 1, 20), *dd(5, 1, 21)}}, true},
		{"not hidden: whole moon, no reveals sent", false, []MoonReveal{days(dd(5, 1, 3), dd(5, 1, 4))}, true, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, _ := revealFixture(t, tt.hidden, tt.seed...)
			cal, err := svc.GetCalendarForViewer(ctx, "cal", "camp", player)
			if err != nil {
				t.Fatal(err)
			}
			if !tt.want {
				if len(cal.Moons) != 0 {
					t.Fatalf("moons = %+v, want none", cal.Moons)
				}
				return
			}
			if len(cal.Moons) != 1 {
				t.Fatalf("moons = %+v, want one", cal.Moons)
			}
			m := cal.Moons[0]
			if m.RevealedOnly != tt.revOnly {
				t.Errorf("RevealedOnly = %v, want %v", m.RevealedOnly, tt.revOnly)
			}
			if len(m.Reveals) != len(tt.ranges) {
				t.Fatalf("reveals = %+v, want %v", m.Reveals, tt.ranges)
			}
			for i, r := range m.Reveals {
				if r.Kind != RevealDays || r.EventID != nil || r.ID != 0 || *r.Start != tt.ranges[i][0] || *r.End != tt.ranges[i][1] {
					t.Errorf("reveal %d = %+v, want days %v", i, r, tt.ranges[i])
				}
			}
			raw, _ := json.Marshal(m)
			if strings.Contains(raw2s(raw), "event") {
				t.Errorf("a player's moon names an event: %s", raw)
			}
		})
	}
}

func raw2s(b []byte) string { return string(b) }

// The player copy keeps at most maxPlayerRevealRanges, the most recent.
func TestPlayerRevealRangesAreCapped(t *testing.T) {
	cal := &Calendar{Months: []Month{{Name: "One", Days: 30}, {Name: "Two", Days: 30}}, CurrentYear: 5000, CurrentMonth: 1, CurrentDay: 30}
	m := Moon{ID: 1, Name: "Veiled", HiddenFromPlayers: true}
	for y := 1; y <= maxPlayerRevealRanges+50; y++ {
		m.Reveals = append(m.Reveals, MoonReveal{Kind: RevealDays, Start: dd(y, 1, 1)})
	}
	cal.Moons = []Moon{m}
	cal.indexMoonReveals(nil)
	got, ok := cal.moonForPlayer(cal.Moons[0])
	if !ok || len(got.Reveals) != maxPlayerRevealRanges {
		t.Fatalf("kept %d ranges (ok %v), want %d", len(got.Reveals), ok, maxPlayerRevealRanges)
	}
	if first := got.Reveals[0].Start.Year; first != 51 {
		t.Errorf("oldest kept year %d, want 51 (the most recent are kept)", first)
	}
}

func TestOwnerCopyKeepsRawReveals(t *testing.T) {
	svc, _ := revealFixture(t, true,
		MoonReveal{Kind: RevealEvent, EventID: evID("multi")},
		MoonReveal{Kind: RevealDays, Start: dd(5, 2, 15), End: dd(5, 2, 16)})
	cal, err := svc.GetCalendarForViewer(context.Background(), "cal", "camp", owner)
	if err != nil || len(cal.Moons) != 1 {
		t.Fatalf("owner calendar = %+v %v", cal, err)
	}
	m := cal.Moons[0]
	if m.RevealedOnly || len(m.Reveals) != 2 || m.Reveals[0].EventID == nil || *m.Reveals[0].EventID != "multi" || m.Reveals[1].Start.Day != 15 {
		t.Errorf("owner moon = %+v", m)
	}
}

// Everything that names a moon on today's date leaves out a RevealedOnly moon
// on a day it is not shown, and names it on a day it is.
func TestTodayReadsHonourReveals(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name string
		seed []MoonReveal
		want bool
	}{
		{"revealed today", []MoonReveal{{Kind: RevealDays, Start: dd(5, 2, 10)}}, true},
		{"revealed through an event spanning today", []MoonReveal{{Kind: RevealEvent, EventID: evID("now")}}, true},
		{"an event that does not span today", []MoonReveal{{Kind: RevealEvent, EventID: evID("yearly")}}, false},
		{"revealed earlier, not today", []MoonReveal{{Kind: RevealDays, Start: dd(5, 2, 9)}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, _ := revealFixture(t, true, tt.seed...)
			cal, err := svc.GetCalendarForViewer(ctx, "cal", "camp", player)
			if err != nil || len(cal.Moons) != 1 || !cal.Moons[0].RevealedOnly {
				t.Fatalf("player calendar = %+v %v", cal.Moons, err)
			}
			if got := len(todayMoons(cal)) == 1; got != tt.want {
				t.Errorf("header line names the moon = %v, want %v", got, tt.want)
			}
			if got := cal.MoonNamedToday(&cal.Moons[0]); got != tt.want {
				t.Errorf("MoonNamedToday = %v, want %v", got, tt.want)
			}
		})
	}

	// The lore chip.
	for _, tt := range tests {
		t.Run("chip, "+tt.name, func(t *testing.T) {
			svc, _ := revealFixture(t, true, tt.seed...)
			base := svc.calRepo.(*fakeCalendarRepo)
			base.listByCampaignFn = func(context.Context, string) ([]Calendar, error) {
				return []Calendar{{ID: "cal", CampaignID: "camp", Name: "Reckoning", Mode: ModeFantasy, Visibility: "everyone",
					CurrentYear: 5, CurrentMonth: 2, CurrentDay: 10}}, nil
			}
			base.getMoonsFn = func(context.Context, string) ([]Moon, error) {
				return []Moon{{ID: 7, CalendarID: "cal", Name: "Umbra", CycleDays: 30, PhaseMode: MoonCycle, HiddenFromPlayers: true, LoreEntityID: strp("ent")}}, nil
			}
			refs, err := svc.MoonsForEntity(ctx, "camp", "ent", player)
			if err != nil {
				t.Fatal(err)
			}
			if got := len(refs) == 1; got != tt.want {
				t.Errorf("chips = %+v, want named %v", refs, tt.want)
			}
			if refs, err = svc.MoonsForEntity(ctx, "camp", "ent", owner); err != nil || len(refs) != 1 {
				t.Errorf("the owner's chips = %+v %v, want one", refs, err)
			}
		})
	}
}

// Marks on a hidden manual moon are still cut to the shown ones when a reveal
// lets the player see it.
func TestRevealedManualMoonKeepsOnlyShownMarks(t *testing.T) {
	cal := &Calendar{Months: []Month{{Name: "One", Days: 30}}, CurrentYear: 5, CurrentMonth: 1, CurrentDay: 20}
	cal.Moons = []Moon{{ID: 1, Name: "Umbra", PhaseMode: MoonManual, HiddenFromPlayers: true,
		Marks:   []MoonMark{{Year: 5, Month: 1, Day: 2, State: MoonFull, Shown: true}, {Year: 5, Month: 1, Day: 4, State: MoonVanished}},
		Reveals: []MoonReveal{{Kind: RevealDays, Start: dd(5, 1, 1), End: dd(5, 1, 9)}}}}
	cal.indexMoonMarks()
	cal.indexMoonReveals(nil)
	got, ok := cal.moonForPlayer(cal.Moons[0])
	if !ok || len(got.Marks) != 1 || got.Marks[0].State != MoonFull {
		t.Fatalf("player moon = %+v %v", got, ok)
	}
}
