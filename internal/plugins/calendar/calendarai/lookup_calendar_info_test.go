package calendarai

import (
	"context"
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/calendar"
)

type fakeWeatherSettings struct{ ws calendar.WeatherSettings }

func (f fakeWeatherSettings) GetWeatherSettings(context.Context, string, string, permissions.Viewer) (*calendar.WeatherSettings, error) {
	return &f.ws, nil
}

func calendarWorld() *Lookups {
	c := newCal()
	label := "DR"
	c.cal.EpochName = &label
	c.cal.HoursPerDay = 24
	c.cal.CurrentYear, c.cal.CurrentMonth, c.cal.CurrentDay = 1492, 1, 5
	c.cal.Weekdays = []calendar.Weekday{{Name: "First"}, {Name: "Rest", IsRestDay: true}}
	c.cal.Seasons = []calendar.Season{{Name: "Winter", StartMonth: 1, StartDay: 1, EndMonth: 1, EndDay: 30}}
	c.cal.Moons = []calendar.Moon{{Name: "Selune", CycleDays: 10, Color: "#eeeeee"}}
	end := 1400
	c.cal.Eras = []calendar.Era{{Name: "Old Age", StartYear: 1, StartMonth: 1, StartDay: 1, EndYear: &end}}
	return &Lookups{Cal: c, Weather: fakeWeatherSettings{calendar.WeatherSettings{
		Climate: "tundra", Continuity: 0.7, ForecastDays: 3, ForecastsEnabled: true,
		Kinds: []calendar.WeatherKind{{ID: "ember-rain", Name: "Ember rain", Like: "rain", Look: &calendar.WeatherKindLook{Effect: "embers"}}},
	}}}
}

func TestLookups_Calendar(t *testing.T) {
	ans := calendarWorld().Answer(context.Background(), camp, owner, []Record{lookup(WhatCalendar, nil)})[0]
	if ans.Error != "" {
		t.Fatal(ans.Error)
	}
	for _, want := range []string{
		"Year label: DR", "Today: Hammer 5 1492 DR", "Winter",
		"1. Hammer: 30 days", "2. Alturiak: 30 days", "First, Rest (rest day)",
		"Winter: Hammer 1 to Hammer 30", "Selune: a 10-day cycle", "next full moon",
		"Old Age: from Hammer 1 1 to the end of 1400",
		"Climate: Tundra (`tundra`)", "forecast 3 days ahead", "Ember rain",
	} {
		if !strings.Contains(ans.Text, want) {
			t.Errorf("answer lacks %q:\n%s", want, ans.Text)
		}
	}
}

func TestLookups_WeatherKinds(t *testing.T) {
	ans := calendarWorld().Answer(context.Background(), camp, owner, []Record{lookup("weather-kinds", nil)})[0]
	if ans.Error != "" {
		t.Fatal(ans.Error)
	}
	// Every list comes from the server's own tables, so a new entry appears.
	for _, c := range calendar.WeatherClimates {
		if !strings.Contains(ans.Text, "`"+c.ID+"`") {
			t.Errorf("climate %s missing", c.ID)
		}
	}
	for _, p := range calendar.WeatherPresets() {
		if !strings.Contains(ans.Text, p.Label) {
			t.Errorf("weather %s missing", p.Label)
		}
	}
	for _, e := range calendar.WeatherEffects() {
		if !strings.Contains(ans.Text, "`"+e.ID+"`") {
			t.Errorf("effect %s missing", e.ID)
		}
	}
	if !strings.Contains(ans.Text, "Ember rain: like rain, drawn as embers") {
		t.Errorf("owner's kind missing:\n%s", ans.Text)
	}
}

func TestNextPhases(t *testing.T) {
	c := newCal().cal
	m := calendar.Moon{Name: "Selune", CycleDays: 7.5, PhaseOffset: 2}
	today := calDate{1492, 1, 28}
	nm, fm := nextPhases(&c, m, today)
	pn := m.MoonPhase(c.AbsoluteDay(nm.Y, nm.M, nm.D))
	pf := m.MoonPhase(c.AbsoluteDay(fm.Y, fm.M, fm.D))
	if math.Min(pn, 1-pn) > 1/7.5 || math.Abs(pf-0.5) > 1/7.5 {
		t.Fatalf("new %v (phase %.2f) full %v (phase %.2f)", nm, pn, fm, pf)
	}
	if fm.Before(today) || nm.Before(today) {
		t.Fatal("phases must be today or later")
	}
}

// A real-time calendar's moon runs on the real day count, so the next full
// moon named is a real one: 24 December 2026 (and new on 7 January 2027).
func TestNextPhases_RealMoon(t *testing.T) {
	c := calendar.Calendar{Mode: calendar.ModeRealLife, TracksRealTime: true}
	for i, d := range []int{31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31} {
		c.Months = append(c.Months, calendar.Month{Name: strconv.Itoa(i + 1), Days: d})
	}
	const cycle = 29.530588853
	epoch := c.DayNumber(2000, 1, 6) // a new moon, 18:14 UTC
	nm, fm := nextPhases(&c, calendar.Moon{CycleDays: cycle, PhaseOffset: -(float64(epoch) + 0.26)}, calDate{2026, 12, 21})
	near := func(got, want calDate) bool {
		n := c.DayNumber(got.Y, got.M, got.D) - c.DayNumber(want.Y, want.M, want.D)
		return n >= -1 && n <= 1
	}
	if !near(fm, calDate{2026, 12, 24}) || !near(nm, calDate{2027, 1, 7}) {
		t.Errorf("next full %v, next new %v", fm, nm)
	}
}

// A hidden moon a reader sees only on revealed days is named on those days
// without its cycle or next phases, and not at all on any other.
func TestLookups_CalendarRevealedOnlyMoon(t *testing.T) {
	for _, tt := range []struct {
		name  string
		start int
		named bool
	}{{"revealed today", 5, true}, {"revealed another day", 4, false}} {
		t.Run(tt.name, func(t *testing.T) {
			w := calendarWorld()
			cal := &w.Cal.(*fakeCal).cal
			cal.Moons = append(cal.Moons, calendar.Moon{ID: 9, Name: "Veiled", CycleDays: 10, HiddenFromPlayers: true, RevealedOnly: true,
				Reveals: []calendar.MoonReveal{{Kind: calendar.RevealDays, Start: &calendar.DayDate{Year: 1492, Month: 1, Day: tt.start}}}})
			cal.IndexMoonReveals()
			ans := w.Answer(context.Background(), camp, owner, []Record{lookup(WhatCalendar, nil)})[0]
			if got := strings.Contains(ans.Text, "Veiled"); got != tt.named {
				t.Errorf("names the moon = %v, want %v:\n%s", got, tt.named, ans.Text)
			}
			if strings.Contains(ans.Text, "Veiled: a 10-day cycle") {
				t.Errorf("a revealed-only moon's cycle was given:\n%s", ans.Text)
			}
		})
	}
}

// A Director reads each hidden moon's reveals in words; anyone below does not.
func TestLookups_CalendarListsRevealsToDirectorOnly(t *testing.T) {
	ev := "ev-1"
	for _, tt := range []struct {
		name  string
		actor Actor
		want  bool
	}{{"owner", owner, true}, {"player", player, false}} {
		t.Run(tt.name, func(t *testing.T) {
			w := calendarWorld()
			c := w.Cal.(*fakeCal)
			c.stored = []calendar.Event{{ID: ev, Name: "Umbra turns to blood"}}
			c.cal.Moons = append(c.cal.Moons, calendar.Moon{ID: 9, Name: "Umbra", CycleDays: 10, HiddenFromPlayers: true,
				Reveals: []calendar.MoonReveal{
					{Kind: calendar.RevealDays, Start: &calendar.DayDate{Year: 1492, Month: 1, Day: 20}, End: &calendar.DayDate{Year: 1492, Month: 1, Day: 22}},
					{Kind: calendar.RevealEvent, EventID: &ev}}})
			ans := w.Answer(context.Background(), camp, tt.actor, []Record{lookup(WhatCalendar, nil)})[0]
			for _, want := range []string{"shown to players Hammer 20 1492 to Hammer 22 1492; during \"Umbra turns to blood\", each time"} {
				if got := strings.Contains(ans.Text, want); got != tt.want {
					t.Errorf("lists reveals = %v, want %v:\n%s", got, tt.want, ans.Text)
				}
			}
		})
	}
}
