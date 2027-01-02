// Package calendar - moon_reveals.go is the days a hidden moon is shown to
// players. "Hidden from players" stays the master switch; a reveal lifts it
// for a range of days or for as long as an event lasts. This file holds the
// reveal, the pure rules (is the moon shown on a day, what a reveal must
// look like, what a player's copy of a moon carries) and the event
// resolution that needs no storage. Storage is moon_reveal_repository.go,
// the Director's writes and loading are moon_reveals_service.go.
package calendar

import (
	"fmt"
	"sort"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// How a reveal picks its days.
const (
	// RevealDays shows the moon from Start to End, both inclusive.
	RevealDays = "days"
	// RevealEvent shows the moon on every day an event spans, on every
	// occurrence if it repeats.
	RevealEvent = "event"
)

// MaxMoonReveals is maxMoonReveals for callers that check a plan before the
// service does, such as the AI's review.
const MaxMoonReveals = maxMoonReveals

const (
	// maxMoonReveals bounds one moon's reveals: a festival a year for the
	// length of a campaign stays far under it.
	maxMoonReveals = 200
	// maxPlayerRevealRanges bounds the ranges a player's copy carries, so a
	// weekly event revealed for decades cannot grow the calendar read
	// without end. The most recent are kept.
	maxPlayerRevealRanges = 2000
)

// MoonReveal is one lifting of a hidden moon. The Director's copy holds it as
// stored; a player's copy holds only resolved day ranges (see
// Calendar.moonForPlayer), because the event behind a reveal may be one
// players are not allowed to know of.
type MoonReveal struct {
	ID   int    `json:"id,omitempty"`
	Kind string `json:"kind"`
	// Start and End are a days reveal's range; End empty means the single
	// day Start. Nil for an event reveal.
	Start *DayDate `json:"start,omitempty"`
	End   *DayDate `json:"end,omitempty"`
	// EventID names the event of an event reveal. Never sent to players.
	EventID *string `json:"event_id,omitempty"`
}

// revealSpan is a run of days a moon is shown, with the counters the rules
// compare and the dates a player's copy is built from. A moon's spans are
// kept sorted and merged.
type revealSpan struct {
	from, to DayDate
	a, b     int
}

// revealedOn reports whether any reveal covers the day abs. It reads the
// spans Calendar.indexMoonReveals built, so a moon never indexed has none.
func (m *Moon) revealedOn(abs int) bool {
	i := sort.Search(len(m.revealSpans), func(i int) bool { return m.revealSpans[i].b >= abs })
	return i < len(m.revealSpans) && m.revealSpans[i].a <= abs
}

// MoonShownToPlayersOn reports whether players are shown moon m on the day
// abs: always when it is not hidden, otherwise only on a revealed day. It
// judges the moon as stored, so the Director's copy answers it too.
func (c *Calendar) MoonShownToPlayersOn(m *Moon, abs int) bool {
	return !m.HiddenFromPlayers || m.revealedOn(abs)
}

// MoonNamedOn reports whether a reader of this calendar may be told of moon
// m on the day abs. Anyone who sees a hidden moon only on its revealed days
// holds a copy marked RevealedOnly (a player's); every other copy is the
// whole moon, so this is the one check each place that names moons day by
// day makes.
func (c *Calendar) MoonNamedOn(m *Moon, abs int) bool {
	return !m.RevealedOnly || m.revealedOn(abs)
}

// MoonNamedToday is MoonNamedOn for the calendar's current date.
func (c *Calendar) MoonNamedToday(m *Moon) bool {
	return c.MoonNamedOn(m, c.CurrentDayIndex())
}

// hasCurrentDate reports whether the calendar has a current date a reveal
// can be judged against.
func (c *Calendar) hasCurrentDate() bool {
	return c.CurrentMonth >= 1 && c.CurrentMonth <= len(c.Months) && c.CurrentDay >= 1
}

func (c *Calendar) currentDate() DayDate {
	return DayDate{Year: c.CurrentYear, Month: c.CurrentMonth, Day: c.CurrentDay}
}

// indexMoonReveals gives every moon its spans from its reveals: a days reveal
// from its own dates, an event reveal from the days resolved for its event
// (events, by event id). A reveal on a day the calendar no longer has is
// dropped rather than misplaced, as a mark is. cal must carry its Months.
func (c *Calendar) indexMoonReveals(events map[string][]revealSpan) {
	for i := range c.Moons {
		m := &c.Moons[i]
		var spans []revealSpan
		for _, r := range m.Reveals {
			switch r.Kind {
			case RevealDays:
				if sp, ok := c.daysSpan(r); ok {
					spans = append(spans, sp)
				}
			case RevealEvent:
				if r.EventID != nil {
					spans = append(spans, events[*r.EventID]...)
				}
			}
		}
		m.revealSpans = mergeSpans(spans)
	}
}

// IndexMoonReveals builds each moon's day ranges from its days reveals, for a
// caller that holds a calendar it assembled itself. The service has already
// done it for every calendar it returns; an event reveal has no days here.
func (c *Calendar) IndexMoonReveals() { c.indexMoonReveals(nil) }

// daysSpan is a days reveal as a span; false when it has no valid range.
func (c *Calendar) daysSpan(r MoonReveal) (revealSpan, bool) {
	if r.Start == nil {
		return revealSpan{}, false
	}
	end := *r.Start
	if r.End != nil {
		end = *r.End
	}
	if checkMoonMarkDate(c, *r.Start) != nil || checkMoonMarkDate(c, end) != nil {
		return revealSpan{}, false
	}
	sp := revealSpan{from: *r.Start, to: end, a: c.absDayIndex(r.Start.Year, r.Start.Month, r.Start.Day), b: c.absDayIndex(end.Year, end.Month, end.Day)}
	return sp, sp.b >= sp.a
}

// mergeSpans sorts spans and joins any that overlap or touch, so a moon's
// ranges are few and a lookup can bisect them.
func mergeSpans(in []revealSpan) []revealSpan {
	if len(in) == 0 {
		return nil
	}
	sort.SliceStable(in, func(i, j int) bool { return in[i].a < in[j].a })
	out := []revealSpan{in[0]}
	for _, sp := range in[1:] {
		last := &out[len(out)-1]
		if sp.a > last.b+1 {
			out = append(out, sp)
			continue
		}
		if sp.b > last.b {
			last.b, last.to = sp.b, sp.to
		}
	}
	return out
}

// spansMeetBy reports whether shown and days share a day no later than today.
func spansMeetBy(shown, days []revealSpan, today int) bool {
	for _, d := range days {
		for _, sp := range shown {
			if max(sp.a, d.a) <= min(sp.b, d.b, today) {
				return true
			}
		}
	}
	return false
}

// eventRevealSpans is the days event e shows its moons on, for every
// occurrence that has begun by today: each occurrence's start through the
// event's own length. Skipped occurrences give nothing, and a called-off
// event never happens. truncated says the expander's bound cut the scan
// short, so days long past may be missing; a missing day is a day not shown,
// never one shown by mistake.
func eventRevealSpans(x *expander, e *Event, today DayDate) (spans []revealSpan, truncated bool) {
	if e.Status == EventStatusCalledOff {
		return nil, false
	}
	cal := x.cal
	from := DayDate{Year: e.Year, Month: e.Month, Day: e.Day}
	for _, o := range x.overrides[e.ID] {
		if t, ok := o.target(); ok && t.before(from) {
			from = t
		}
	}
	occ, truncated := x.latestOccurrences(e, from, today)
	length := 0
	if e.IsMultiDay() {
		length = cal.absDayIndex(*e.EndYear, *e.EndMonth, *e.EndDay) - cal.absDayIndex(e.Year, e.Month, e.Day)
	}
	for _, o := range occ {
		if o.Skipped {
			continue
		}
		start := DayDate{Year: o.Year, Month: o.Month, Day: o.Day}
		end := start
		if length > 0 {
			if d, ok := shiftDate(cal, start, length); ok {
				end = d
			}
		}
		spans = append(spans, revealSpan{from: start, to: end,
			a: cal.absDayIndex(start.Year, start.Month, start.Day), b: cal.absDayIndex(end.Year, end.Month, end.Day)})
	}
	return spans, truncated
}

// revealScans is how many of the expander's scans, each some years long, an
// event's reveals reach back over.
const revealScans = 4

// latestOccurrences returns e's occurrences in [from, to], reading back from
// to. One scan from an old event's start would stop at the bound years before
// today, and the days that matter most are the latest. truncated says the
// scans did not reach from.
func (x *expander) latestOccurrences(e *Event, from, to DayDate) ([]Occurrence, bool) {
	// A counted rule counts from its start in one long walk of its own, so
	// reading it back in parts would only repeat that walk.
	if e.usesRule() && (e.RecurrenceRule.every() > 1 || e.RecurrenceMaxOccurrences != nil) {
		return x.occurrences(e, from, to, 0)
	}
	var out []Occurrence
	truncated := false
	for range revealScans {
		start, ok := shiftDate(x.cal, to, 1-x.capDays)
		if !ok || start.before(from) {
			start = from
		}
		occ, cut := x.occurrences(e, start, to, 0)
		out, truncated = append(occ, out...), truncated || cut
		if !from.before(start) {
			return out, truncated
		}
		if to, ok = shiftDate(x.cal, start, -1); !ok {
			return out, true
		}
	}
	return out, true
}

// moonForPlayer is what a player is told of moon m, false when nothing: a
// moon that is not hidden goes whole but without reveals; a hidden moon
// goes only if a reveal has begun by the calendar's current date, marked
// RevealedOnly, with its reveals replaced by the concrete day ranges up to
// today. Event ids and names never reach a player: the event may be one
// they cannot see, and a range already says all they need. A day after
// today is never sent, so a player cannot read ahead to a reveal still to
// come.
func (c *Calendar) moonForPlayer(m Moon) (Moon, bool) {
	// A player's manual moon holds the last state they were shown.
	m.Marks = shownMarksOnly(m.Marks)
	if !m.HiddenFromPlayers {
		m.Reveals, m.revealSpans, m.RevealedOnly = nil, nil, false
		return m, true
	}
	if !c.hasCurrentDate() {
		return Moon{}, false
	}
	today, todayAbs := c.currentDate(), c.CurrentDayIndex()
	var kept []revealSpan
	for _, sp := range m.revealSpans {
		if sp.a > todayAbs {
			break
		}
		if sp.b > todayAbs {
			sp.to, sp.b = today, todayAbs
		}
		kept = append(kept, sp)
	}
	if len(kept) == 0 {
		return Moon{}, false
	}
	if len(kept) > maxPlayerRevealRanges {
		kept = kept[len(kept)-maxPlayerRevealRanges:]
	}
	reveals := make([]MoonReveal, len(kept))
	for i, sp := range kept {
		from, to := sp.from, sp.to
		reveals[i] = MoonReveal{Kind: RevealDays, Start: &from, End: &to}
	}
	m.Reveals, m.revealSpans, m.RevealedOnly = reveals, kept, true
	return m, true
}

// normalizeMoonReveal checks a reveal a Director sends and returns what is
// stored: a known kind, days the calendar has, an end no earlier than the
// start, and for an event the id alone. Whether the event is on this
// calendar is the service's check, as it needs the store.
func normalizeMoonReveal(cal *Calendar, r MoonReveal) (MoonReveal, error) {
	switch r.Kind {
	case RevealDays:
		if r.Start == nil {
			return MoonReveal{}, apperror.NewValidation("a days reveal needs a start day")
		}
		start := *r.Start
		end := start
		if r.End != nil {
			end = *r.End
		}
		if err := checkMoonMarkDate(cal, start); err != nil {
			return MoonReveal{}, err
		}
		if err := checkMoonMarkDate(cal, end); err != nil {
			return MoonReveal{}, err
		}
		if cal.absDayIndex(end.Year, end.Month, end.Day) < cal.absDayIndex(start.Year, start.Month, start.Day) {
			return MoonReveal{}, apperror.NewValidation("a reveal cannot end before it starts")
		}
		return MoonReveal{Kind: RevealDays, Start: &start, End: &end}, nil
	case RevealEvent:
		if r.EventID == nil || *r.EventID == "" {
			return MoonReveal{}, apperror.NewValidation("an event reveal needs an event")
		}
		id := *r.EventID
		return MoonReveal{Kind: RevealEvent, EventID: &id}, nil
	}
	return MoonReveal{}, apperror.NewValidation(fmt.Sprintf("a reveal is by %q or %q", RevealDays, RevealEvent))
}
