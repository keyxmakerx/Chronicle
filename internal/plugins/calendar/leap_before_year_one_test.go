package calendar

import "testing"

// Every day before year 1 gets its own day number, one more than the day
// before it, leap days included, and the count runs on into year 1 without a
// gap. A leap-unaware count gave a leap year's leap day and the next day the
// same number, so the same weekday and two hits for a weekly event.
func TestAbsDayIndexCountsLeapDaysBeforeYearOne(t *testing.T) {
	for _, offset := range []int{0, 1, -3} {
		cal := &Calendar{
			LeapYearEvery: 4, LeapYearOffset: offset,
			Months:   []Month{{Days: 31}, {Days: 28, LeapYearDays: 1}, {Days: 31}},
			Weekdays: []Weekday{{Name: "1"}, {Name: "2"}, {Name: "3"}, {Name: "4"}, {Name: "5"}, {Name: "6"}, {Name: "7"}},
		}
		prev, first := 0, true
		for y := -9; y <= 2; y++ {
			for m := 1; m <= len(cal.Months); m++ {
				for d := 1; d <= cal.MonthDays(m-1, y); d++ {
					abs := cal.absDayIndex(y, m, d)
					if !first && abs != prev+1 {
						t.Fatalf("offset %d: %d-%d-%d is day %d, want %d", offset, y, m, d, abs, prev+1)
					}
					if !first && cal.WeekdayIndex(y, m, d) != (cal.weekdayAt(m, d, prev)+1)%7 {
						t.Fatalf("offset %d: %d-%d-%d repeats the day before's weekday", offset, y, m, d)
					}
					prev, first = abs, false
				}
			}
		}
	}
}

// A weekly event in a leap year 0 lands once a week, never on both the leap
// day and the day after it.
func TestWeeklyEventInLeapYearZeroLandsOnce(t *testing.T) {
	cal := &Calendar{
		LeapYearEvery: 4,
		Months:        []Month{{Days: 31}, {Days: 28, LeapYearDays: 1}, {Days: 31}},
		Weekdays:      []Weekday{{Name: "1"}, {Name: "2"}, {Name: "3"}, {Name: "4"}, {Name: "5"}, {Name: "6"}, {Name: "7"}},
	}
	rt := RecurrenceWeekly
	e := Event{Year: 0, Month: 2, Day: 22, IsRecurring: true, RecurrenceType: &rt}
	if !e.OccursOn(cal, 0, 2, 29) || e.OccursOn(cal, 0, 3, 1) {
		t.Fatalf("weekly from 0-2-22: on 0-2-29 %v, on 0-3-1 %v; want only 0-2-29",
			e.OccursOn(cal, 0, 2, 29), e.OccursOn(cal, 0, 3, 1))
	}
}

// Week rows on a calendar whose months start new weeks run on through year 0
// and negative leap years: never back, never skipping a row.
func TestWeekRowIndexConsecutiveBeforeYearOne(t *testing.T) {
	cal := &Calendar{
		LeapYearEvery: 4, MonthStartsNewWeek: true,
		Months:   []Month{{Days: 28, LeapYearDays: 1}, {Days: 28}},
		Weekdays: []Weekday{{Name: "1"}, {Name: "2"}, {Name: "3"}, {Name: "4"}, {Name: "5"}, {Name: "6"}, {Name: "7"}},
	}
	prev, first := 0, true
	for y := -9; y <= 2; y++ {
		for m := 1; m <= len(cal.Months); m++ {
			for d := 1; d <= cal.MonthDays(m-1, y); d++ {
				r := cal.weekRowIndex(y, m, d)
				// Each month starts a new row; inside a month a row runs on or
				// steps by one.
				if !first && (r < prev || r > prev+1 || (d == 1 && r != prev+1)) {
					t.Fatalf("%d-%d-%d is row %d after row %d", y, m, d, r, prev)
				}
				prev, first = r, false
			}
		}
	}
}
