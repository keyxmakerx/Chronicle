package calendar

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func changes(cs []MoonChange) string {
	var out []string
	for _, c := range cs {
		out = append(out, fmt.Sprintf("%s %d", c.State, c.Day))
	}
	return strings.Join(out, ",")
}

func TestMoonChangesBetween(t *testing.T) {
	cycling := &Moon{Name: "Selene", CycleDays: 28}
	set := &Moon{Name: "Umbra", PhaseMode: MoonManual, marksIndexed: true,
		Marks: []MoonMark{{State: MoonDark, abs: 5}, {State: MoonVanished, abs: 9}, {State: MoonDark, abs: 12}}}
	for _, tt := range []struct {
		name     string
		moon     *Moon
		from, to int
		want     string
	}{
		{"no time", cycling, 3, 3, ""},
		{"still dark", cycling, 0, 1, ""},
		{"dark to crescent", cycling, 0, 2, "crescent 2"},
		{"to full, past gibbous", cycling, 8, 14, "full 13"},
		{"into gibbous is no change", cycling, 8, 10, ""},
		{"a month, each state in turn", cycling, 0, 28, "crescent 2,half 6,full 13,half 20,crescent 23,dark 27"},
		{"set by hand", set, 0, 5, "dark 5"},
		{"dark again after vanishing", set, 0, 20, "dark 5,vanished 9,dark 12"},
		{"set by hand, unchanged", set, 12, 40, ""},
	} {
		if got := changes(tt.moon.changesBetween(tt.from, tt.to)); got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
}

type heardDays struct{ log []string }

func (h *heardDays) DayMoved(_, calendarID string, from, to DayDate) {
	h.log = append(h.log, fmt.Sprintf("moved %s %d-%d-%d to %d-%d-%d", calendarID, from.Year, from.Month, from.Day, to.Year, to.Month, to.Day))
}
func (h *heardDays) DayChanged(_ string, s DayStory) {
	h.log = append(h.log, fmt.Sprintf("today %+v", s))
}

// Story reads the nights after the first day up to the last, across a month's
// end, and a very long jump tells only its last stretch.
func TestStoryRolls(t *testing.T) {
	cfg := bloodnight()
	_ = cfg.Normalize()
	ctx := context.Background()
	svc, rolls := rollFixture(t, &cfg, nil)
	night := func(y, m int) RollNight { return RollNight{Year: y, Month: m, Day: 3, Entry: "Red Tide"} }
	if err := rolls.PutNights(ctx, "ev-blood", []RollNight{night(5, 1), night(5, 2), night(6, 1)}, false); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name     string
		from, to DayDate
		want     int
	}{
		{"the night itself is left behind", DayDate{5, 1, 3}, DayDate{5, 2, 2}, 0},
		{"onto the night", DayDate{5, 1, 20}, DayDate{5, 2, 3}, 1},
		{"over a year's end", DayDate{5, 2, 1}, DayDate{6, 1, 5}, 2},
		{"backwards", DayDate{5, 2, 10}, DayDate{5, 1, 1}, 0},
		{"many years looks at the last one", DayDate{1, 1, 1}, DayDate{6, 1, 5}, 2},
	} {
		got, err := svc.Story(ctx, "camp", "cal", tt.from, tt.to)
		if err != nil || len(got.Rolls) != tt.want {
			t.Errorf("%s: %+v, %v; want %d rolls", tt.name, got, err, tt.want)
		}
		if len(got.Rolls) > 0 && (got.Rolls[0].Event+got.Rolls[0].Result != "BloodnightRed Tide" || got.Rolls[0].Day <= 0 || got.CalendarID != "cal") {
			t.Errorf("%s: %+v", tt.name, got.Rolls[0])
		}
	}
}

// A long move keeps every night, the rare one early on among them, in the
// order they came.
func TestStoryKeepsEveryNightOfALongMove(t *testing.T) {
	byRule := RecurrenceByRule
	daily := &RecurrenceRule{Every: 1, Match: []RuleCondition{{Kind: RuleMonths, Months: []int{1, 2}}}}
	cfg := bloodnight()
	_ = cfg.Normalize()
	ctx := context.Background()
	svc, rolls := rollFixture(t, &cfg, func(e *Event) { e.RecurrenceType, e.RecurrenceRule, e.Day = &byRule, daily, 1 })
	var nights []RollNight
	for m := 1; m <= 2; m++ {
		for d := 1; d <= 30; d++ {
			nights = append(nights, RollNight{Year: 5, Month: m, Day: d, Entry: "Thin blood"})
		}
	}
	nights[2].Entry = "Red Tide"
	if err := rolls.PutNights(ctx, "ev-blood", nights, false); err != nil {
		t.Fatal(err)
	}
	got, err := svc.Story(ctx, "camp", "cal", DayDate{5, 1, 1}, DayDate{5, 2, 20})
	if err != nil || len(got.Rolls) != 49 || got.Rolls[1].Result != "Red Tide" {
		t.Fatalf("%d rolls, %v: %+v", len(got.Rolls), err, got.Rolls)
	}
	for i := 1; i < len(got.Rolls); i++ {
		if got.Rolls[i].Day < got.Rolls[i-1].Day {
			t.Fatalf("out of order at %d: %+v", i, got.Rolls)
		}
	}
}

func TestTellDayMoved(t *testing.T) {
	h := &heardDays{}
	s := &calendarService{dayMoves: h}
	cal := &Calendar{ID: "cal", CurrentYear: 5, CurrentMonth: 2, CurrentDay: 10}
	s.tellDayMoved(cal, "camp", DayDate{5, 2, 9})
	s.tellDayMoved(cal, "camp", DayDate{5, 2, 10})
	s.tellDayMoved(cal, "camp", DayDate{5, 3, 1})
	cal.TracksRealTime = true
	s.tellDayMoved(cal, "camp", DayDate{5, 2, 1})
	if got := strings.Join(h.log, ";"); got != "moved cal 5-2-9 to 5-2-10" {
		t.Errorf("heard %q", got)
	}
}
