package sessions

import (
	"time"

	"github.com/keyxmakerx/chronicle/internal/timeutil"
)

// Week cadence for recurring availability.
//
// A block carries a CADENCE: every week, or one of two alternating tracks,
// so a group that plays every other week does not need a hand-punched
// per-date exception every fortnight. The tracks are deliberately NOT called
// "odd/even" anywhere a person can see; the UI names them by an actual date
// ("week of 16 Aug") derived from these functions.

// Week cadence values, stored in member_availability.week_parity.
//
// CadenceEveryWeek is 0 so that the column's DEFAULT 0 makes every row written
// before this feature existed mean exactly what it meant then — every week.
// That is the whole reason 0 is not one of the two tracks.
const (
	CadenceEveryWeek = 0
	CadenceWeekA     = 1
	CadenceWeekB     = 2
)

// Monthly cadences: every week EXCEPT one week of each month, for a member
// who is away one week a month (a work rotation, a standing commitment).
// CadenceSkipWeek1..4 skip days 1-7, 8-14, 15-21 or 22-28 of the month;
// CadenceSkipLastWeek skips the month's last seven days. Weeks are counted by
// day of month, not by Sunday-started weeks, so "the 2nd week" is the same
// dates every month and holds every weekday's 2nd occurrence (the 2nd Monday,
// the 2nd Tuesday...), the way people already say "the 2nd Tuesday".
const (
	CadenceSkipWeek1    = 11
	CadenceSkipWeek2    = 12
	CadenceSkipWeek3    = 13
	CadenceSkipWeek4    = 14
	CadenceSkipLastWeek = 15
)

// cadenceEpoch is the Sunday alternating weeks are counted from: 1970-01-04,
// a Sunday, matching day_of_week's 0=Sunday convention. It is fixed and
// global on purpose — if each campaign or member counted from its own start,
// two members could disagree about which track a given real week is, and the
// overlay would silently combine incompatible answers.
var cadenceEpoch = time.Date(1970, time.January, 4, 0, 0, 0, 0, time.UTC)

// ValidWeekCadence reports whether v is a cadence the store accepts.
func ValidWeekCadence(v int) bool {
	return v == CadenceEveryWeek || v == CadenceWeekA || v == CadenceWeekB || isMonthlyCadence(v)
}

// isMonthlyCadence reports whether v is one of the skip-a-week-a-month values.
func isMonthlyCadence(v int) bool {
	return v >= CadenceSkipWeek1 && v <= CadenceSkipLastWeek
}

// inSkippedWeek reports whether d falls in the week of its month that the
// monthly cadence v leaves out.
func inSkippedWeek(v int, d timeutil.CivilDate) bool {
	if v == CadenceSkipLastWeek {
		return d.Day > daysInMonth(d.Year, d.Month)-7
	}
	return (d.Day-1)/7+1 == v-CadenceSkipWeek1+1
}

// daysInMonth counts the days of month m in year y.
func daysInMonth(y int, m time.Month) int {
	return time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// NextSkippedWeek is the first and last date of the next stretch, on or after
// from (so a stretch already under way starts at from), that the monthly cadence v leaves out, so the picker can say "next:
// 8 to 14 January" rather than leave the member to work out what "the 2nd
// week" means. Both are zero for a cadence that is not monthly.
func NextSkippedWeek(v int, from timeutil.CivilDate) (first, last timeutil.CivilDate) {
	if !isMonthlyCadence(v) {
		return
	}
	// A skipped stretch is at most seven days and recurs every month, so the
	// end of it is always within the next 31 days.
	for i := 0; i <= 31; i++ {
		d := from.AddDays(i)
		if !inSkippedWeek(v, d) {
			continue
		}
		first, last = d, d
		for inSkippedWeek(v, last.AddDays(1)) {
			last = last.AddDays(1)
		}
		return
	}
	return
}

// weekIndexOf returns how many whole Sunday-started weeks separate d from the
// epoch. Negative for dates before 1970, which is why the modulo below is
// normalised rather than trusted.
func weekIndexOf(d timeutil.CivilDate) int {
	utcMidnight := time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC)
	days := int(utcMidnight.Sub(cadenceEpoch).Hours() / 24)
	// Floor division, not truncation: Go's / rounds toward zero, so a date
	// before the epoch would land in the wrong week and the two tracks would
	// swap over on 1970-01-04. Nobody schedules a game in 1969, but a wrong
	// answer that only shows up for one input is exactly the kind of thing that
	// survives review, so it is handled rather than assumed away.
	if days < 0 {
		days -= 6
	}
	return days / 7
}

// WeekCadenceFor returns which alternating track the real date d falls in —
// CadenceWeekA or CadenceWeekB. It never returns CadenceEveryWeek: "every week"
// is a property a BLOCK can have, not a property a date can have.
func WeekCadenceFor(d timeutil.CivilDate) int {
	if weekIndexOf(d)%2 == 0 {
		return CadenceWeekA
	}
	return CadenceWeekB
}

// cadenceApplies reports whether a block stored with cadence blockCadence is in
// force on the real date d.
//
// An unrecognised stored value applies EVERY week. That direction is chosen
// deliberately: the failure mode of "applies too often" is a member shown as
// free when they meant alternate weeks, which they can see and correct on their
// own grid; the failure mode of "applies never" is availability that silently
// vanishes from the heatmap with nothing on any screen to explain it.
func cadenceApplies(blockCadence int, d timeutil.CivilDate) bool {
	switch blockCadence {
	case CadenceWeekA, CadenceWeekB:
		return blockCadence == WeekCadenceFor(d)
	case CadenceSkipWeek1, CadenceSkipWeek2, CadenceSkipWeek3, CadenceSkipWeek4, CadenceSkipLastWeek:
		return !inSkippedWeek(blockCadence, d)
	default:
		return true
	}
}

// CadenceLabel names a track by a real date inside it — the Sunday that starts
// the first such week on or after from. The UI shows "week of 16 Aug", never
// "odd weeks", so the member is choosing between two weeks they can point at on
// a calendar instead of decoding a convention.
func CadenceLabel(cadence int, from timeutil.CivilDate) timeutil.CivilDate {
	// Walk back to the Sunday that starts `from`'s own week, then forward a
	// week at a time until the track matches. At most one step is ever needed,
	// but the loop states the rule instead of encoding "the other one is +7".
	sunday := from.AddDays(-int(from.Weekday()))
	for i := 0; i < 2; i++ {
		if WeekCadenceFor(sunday) == cadence {
			return sunday
		}
		sunday = sunday.AddDays(7)
	}
	return sunday
}
