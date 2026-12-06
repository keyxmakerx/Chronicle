package sessions

import (
	"testing"
	"time"
)

// One week a month off: a block saved with a monthly cadence must be in force
// every week except the chosen week of each month, checked against real
// calendar dates.

func TestMonthlyCadence_SkipsOnlyItsWeek(t *testing.T) {
	cases := []struct {
		name    string
		cadence int
		off     []int // days of January 2027 the block must NOT apply
	}{
		{"1st week", CadenceSkipWeek1, []int{1, 2, 3, 4, 5, 6, 7}},
		{"2nd week", CadenceSkipWeek2, []int{8, 9, 10, 11, 12, 13, 14}},
		{"3rd week", CadenceSkipWeek3, []int{15, 16, 17, 18, 19, 20, 21}},
		{"4th week", CadenceSkipWeek4, []int{22, 23, 24, 25, 26, 27, 28}},
		{"last week", CadenceSkipLastWeek, []int{25, 26, 27, 28, 29, 30, 31}},
	}
	for _, c := range cases {
		off := map[int]bool{}
		for _, d := range c.off {
			off[d] = true
		}
		for day := 1; day <= 31; day++ {
			got := cadenceApplies(c.cadence, cd(2027, time.January, day))
			if got == off[day] {
				t.Errorf("%s: 2027-01-%02d applies=%v, want %v", c.name, day, got, !off[day])
			}
		}
	}
}

// The last week follows the month's length, including a leap February.
func TestMonthlyCadence_LastWeekFollowsMonthLength(t *testing.T) {
	for _, c := range []struct {
		y, m, firstOff, lastDay int
	}{
		{2027, 2, 22, 28}, // 28-day February
		{2028, 2, 23, 29}, // leap year
		{2027, 4, 24, 30},
	} {
		for day := 1; day <= c.lastDay; day++ {
			got := cadenceApplies(CadenceSkipLastWeek, cd(c.y, time.Month(c.m), day))
			want := day < c.firstOff
			if got != want {
				t.Errorf("%d-%02d-%02d: applies=%v, want %v", c.y, c.m, day, got, want)
			}
		}
	}
}

// A day in the 5th stretch (29th-31st) is never skipped by "1st".."4th".
func TestMonthlyCadence_FifthStretchIsNeverAFixedWeek(t *testing.T) {
	for v := CadenceSkipWeek1; v <= CadenceSkipWeek4; v++ {
		if !cadenceApplies(v, cd(2027, time.January, 30)) {
			t.Fatalf("cadence %d skipped 30 January", v)
		}
	}
}

func TestMonthlyCadence_IsValidAndNeighboursAreNot(t *testing.T) {
	for v := CadenceSkipWeek1; v <= CadenceSkipLastWeek; v++ {
		if !ValidWeekCadence(v) {
			t.Fatalf("monthly cadence %d refused", v)
		}
	}
	for _, v := range []int{3, 10, 16, -1} {
		if ValidWeekCadence(v) {
			t.Fatalf("cadence %d accepted; the store takes only known values", v)
		}
	}
}

// The picker's "next: 8 to 14 Jan" label must name exactly the stretch the
// projection skips, and a stretch already under way starts today.
func TestNextSkippedWeek(t *testing.T) {
	cases := []struct {
		cadence    int
		from       [3]int
		first, end string
	}{
		{CadenceSkipWeek2, [3]int{2027, 1, 3}, "2027-01-08", "2027-01-14"},
		{CadenceSkipWeek2, [3]int{2027, 1, 20}, "2027-02-08", "2027-02-14"},
		{CadenceSkipWeek2, [3]int{2027, 1, 10}, "2027-01-10", "2027-01-14"},
		{CadenceSkipLastWeek, [3]int{2027, 2, 1}, "2027-02-22", "2027-02-28"},
		{CadenceSkipWeek1, [3]int{2026, 12, 31}, "2027-01-01", "2027-01-07"},
	}
	for _, c := range cases {
		first, last := NextSkippedWeek(c.cadence, cd(c.from[0], time.Month(c.from[1]), c.from[2]))
		if first.String() != c.first || last.String() != c.end {
			t.Errorf("cadence %d from %v: got %s..%s, want %s..%s", c.cadence, c.from, first.String(), last.String(), c.first, c.end)
		}
		for d := first; d.String() <= last.String(); d = d.AddDays(1) {
			if cadenceApplies(c.cadence, d) {
				t.Errorf("cadence %d: label day %s is not actually skipped", c.cadence, d.String())
			}
		}
	}
	if f, _ := NextSkippedWeek(CadenceWeekA, cd(2027, 1, 1)); f.Year != 0 {
		t.Fatalf("a non-monthly cadence got a skipped week")
	}
}

// Changing one day starts from that date's usual hours; a monthly block in its
// skipped week is not one of them.
func TestComposeDay_LeavesOutABlockInItsSkippedWeek(t *testing.T) {
	recurring := []AvailabilityBlock{{DayOfWeek: int(time.Friday), StartMinute: 18 * 60, EndMinute: 22 * 60, State: AvailAvailable, WeekCadence: CadenceSkipWeek2}}
	// 2027-01-08 is the 2nd-week Friday; 2027-01-15 is the next.
	skipped, err := composeOfferedDay("2027-01-08", nil, recurring, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(skipped) != 0 {
		t.Fatalf("2nd-week Friday started from %v, want no usual hours", skipped)
	}
	normal, err := composeOfferedDay("2027-01-15", nil, recurring, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(normal) != 1 || normal[0].StartMinute != 18*60 {
		t.Fatalf("an ordinary Friday started from %v, want 6pm-10pm", normal)
	}
}
