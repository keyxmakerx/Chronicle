// Package calendar - day_moves.go is what the rest of Chronicle can hear when
// a campaign's day moves on: the moons that changed on the way and the event
// rolls whose nights came. The calendar only reports; a listener decides what
// follows (the Homebrew Workshop's rules).
package calendar

import (
	"context"
	"fmt"
	"slices"

	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// MoonChange is a moon entering a state. State is one of MoonStates and Word
// the Director's own word for it.
type MoonChange struct {
	Moon  string
	State string
	Word  string
	// Day is the day it happened, counted from the calendar's start.
	Day int
}

// RollCame is an event's roll whose night has come, with the result's name.
type RollCame struct {
	Event  string
	Result string
	// Day is the night it came up, counted from the calendar's start.
	Day int
}

// DayStory is what came up on one calendar while the day moved from one date
// to another, in order. The same day can be told again, after the calendar was
// moved back.
type DayStory struct {
	CalendarID string
	Moons      []MoonChange
	Rolls      []RollCame
}

// Empty reports whether nothing came up.
func (d DayStory) Empty() bool { return len(d.Moons) == 0 && len(d.Rolls) == 0 }

// DayMoveListener hears the campaign's main calendar move. Calls are made
// while a request is being answered, so a listener does its work elsewhere.
type DayMoveListener interface {
	// DayMoved says the current day went forward from one date to another;
	// Story tells what came up in between.
	DayMoved(campaignID, calendarID string, from, to DayDate)
	// DayChanged says something about today changed without the day moving: a
	// moon set by hand, or a night's result settled.
	DayChanged(campaignID string, story DayStory)
}

// DayStoryTeller works out what came up in a move.
type DayStoryTeller interface {
	// Story is what came up after from, up to and including to.
	Story(ctx context.Context, campaignID, calendarID string, from, to DayDate) (DayStory, error)
	// RollingEvents lists, for the Director, the named results each event
	// with a roll can have.
	RollingEvents(ctx context.Context, calendarID, campaignID string) ([]RollingEvent, error)
}

// RollingEvent is an event with a roll and the results it can have.
type RollingEvent struct {
	Event   string
	Results []string
}

// SetDayMoveListener wires the listener; nil tells nobody. Reached by a type
// assertion like the other optional setters.
func (s *calendarService) SetDayMoveListener(l DayMoveListener) { s.dayMoves = l }

// tellDayMoved reports a forward move of the main calendar's day. A calendar
// on real time is left out: its day moves by itself, with no write to hear.
func (s *calendarService) tellDayMoved(cal *Calendar, campaignID string, from DayDate) {
	to := calToday(cal)
	if s.dayMoves == nil || cal.TracksRealTime || !from.before(to) {
		return
	}
	s.dayMoves.DayMoved(campaignID, cal.ID, from, to)
}

// tellToday reports a change to today itself, for the main calendar only.
func (s *calendarService) tellToday(ctx context.Context, calendarID, campaignID string, story DayStory) {
	if s.dayMoves == nil || story.Empty() {
		return
	}
	if main, err := s.primaryCalendarID(ctx, campaignID); err != nil || main != calendarID {
		return
	}
	story.CalendarID = calendarID
	s.dayMoves.DayChanged(campaignID, story)
}

// namedState is the moon's state on a day in the words of a moon set by hand,
// "" while it is between them (gibbous, or not set yet).
func (m *Moon) namedState(abs int) string {
	if m.Manual() {
		return m.StateOn(abs)
	}
	if m.CycleDays <= 0 {
		return ""
	}
	switch m.MoonPhaseName(abs) {
	case "New Moon":
		return MoonDark
	case "Full Moon":
		return MoonFull
	case "First Quarter", "Last Quarter":
		return MoonHalf
	case "Waxing Crescent", "Waning Crescent":
		return MoonCrescent
	}
	return ""
}

// changesBetween are the states the moon enters after day from, up to and
// including day to, in order.
func (m *Moon) changesBetween(from, to int) []MoonChange {
	var out []MoonChange
	prev := m.namedState(from)
	for abs := from + 1; abs <= to; abs++ {
		now := m.namedState(abs)
		if now == prev {
			continue
		}
		prev = now
		if now == "" {
			continue
		}
		out = append(out, m.change(now, abs))
	}
	return out
}

func (m *Moon) change(state string, day int) MoonChange {
	return MoonChange{Moon: m.Name, State: state, Word: m.StateWord(state), Day: day}
}

// Story: see DayStoryTeller. It reads as the Director, since a rule is the
// Director's and may follow a moon or an event players don't know of.
func (s *calendarService) Story(ctx context.Context, campaignID, calendarID string, from, to DayDate) (DayStory, error) {
	out := DayStory{CalendarID: calendarID}
	v := permissions.SystemViewer(permissions.RoleOwner)
	cal, err := s.calendarInCampaignForViewer(ctx, calendarID, campaignID, v)
	if err != nil {
		return out, err
	}
	if err := s.loadCalendarGeometry(ctx, cal); err != nil {
		return out, err
	}
	// A jump of many years is told by its last year: a rule runs once for the
	// whole move, so older days would only repeat it.
	if y := (DayDate{Year: to.Year - 1, Month: to.Month, Day: to.Day}); from.before(y) {
		from = y
	}
	first, last := cal.absDayIndex(from.Year, from.Month, from.Day), cal.absDayIndex(to.Year, to.Month, to.Day)
	if last <= first {
		return out, nil
	}
	if err := s.loadMoons(ctx, cal); err != nil {
		return out, fmt.Errorf("load moons: %w", err)
	}
	for i := range cal.Moons {
		out.Moons = append(out.Moons, cal.Moons[i].changesBetween(first, last)...)
	}
	if s.rollRepo == nil {
		return out, nil
	}
	for y, m := from.Year, from.Month; y < to.Year || (y == to.Year && m <= to.Month); {
		rolls, err := s.monthRollsCame(ctx, cal, campaignID, y, m, from, to, v)
		if err != nil {
			return out, err
		}
		out.Rolls = append(out.Rolls, rolls...)
		if m++; m > len(cal.Months) {
			y, m = y+1, 1
		}
	}
	// Months come event by event. None is left out: the one rule a night
	// matters to may be about the rarest event of a long move.
	slices.SortStableFunc(out.Rolls, func(a, b RollCame) int { return a.Day - b.Day })
	return out, nil
}

// monthRollsCame are one month's event rolls whose night is after from and no
// later than to. Reading the month also rolls a night that rolls on the day.
func (s *calendarService) monthRollsCame(ctx context.Context, cal *Calendar, campaignID string, year, month int, from, to DayDate, v permissions.Viewer) ([]RollCame, error) {
	nights, err := s.ListMonthRolls(ctx, cal.ID, campaignID, year, month, v)
	if err != nil || len(nights) == 0 {
		return nil, err
	}
	events, err := s.ListEventsForMonth(ctx, cal.ID, campaignID, year, month, v)
	if err != nil {
		return nil, err
	}
	var out []RollCame
	for _, e := range events {
		for _, n := range nights[e.ID] {
			if d := (DayDate{Year: n.Year, Month: n.Month, Day: n.Day}); from.before(d) && !to.before(d) {
				out = append(out, RollCame{Event: e.Name, Result: n.Result, Day: cal.absDayIndex(d.Year, d.Month, d.Day)})
			}
		}
	}
	return out, nil
}

// RollingEvents: see DayStoryTeller.
func (s *calendarService) RollingEvents(ctx context.Context, calendarID, campaignID string) ([]RollingEvent, error) {
	if s.rollRepo == nil {
		return nil, nil
	}
	list, _, err := s.ListEventIndexForViewer(ctx, calendarID, campaignID, "", permissions.SystemViewer(permissions.RoleOwner))
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(list))
	for _, e := range list {
		ids = append(ids, e.ID)
	}
	cfgs, err := s.rollRepo.ConfigsFor(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list rolls: %w", err)
	}
	var out []RollingEvent
	for _, e := range list {
		cfg := cfgs[e.ID]
		if cfg == nil {
			continue
		}
		r := RollingEvent{Event: e.Name}
		for _, b := range cfg.Results {
			r.Results = append(r.Results, b.Name)
		}
		if cfg.Source == RollSourceTable && s.rollTables != nil {
			if t, err := s.rollTables.RollTable(ctx, campaignID, cfg.TableID); err == nil && t != nil {
				for _, en := range t.Entries {
					r.Results = append(r.Results, en.Name)
				}
			}
		}
		out = append(out, r)
	}
	return out, nil
}

// rollSettledToday reports a night the Director rolled or chose today, when it
// had no result before; a reroll of a night that already had one is a change
// of mind, not a second night.
func (s *calendarService) rollSettledToday(ctx context.Context, t *rollTarget, campaignID string, cfg *RollConfig, n RollNight) {
	if nv, ok := cfg.view(n, true); ok {
		s.tellToday(ctx, t.cal.ID, campaignID, DayStory{Rolls: []RollCame{{Event: t.evt.Name, Result: nv.Result, Day: t.cal.CurrentDayIndex()}}})
	}
}
