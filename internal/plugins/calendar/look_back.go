// Package calendar - look_back.go lists the events the Director is asked
// about after their day passes: only those whose bell is rung
// (Event.AskAfter). They wait quietly until answered, or, when the calendar
// asks at a game night's end, until a night is marked played. Nothing here
// changes what an unanswered event means: it reads as happened.
package calendar

import (
	"context"
	"fmt"
	"log/slog"
	"sort"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// PassedEvent is one event waiting to be looked back on: a one-off event
// still planned whose last day is behind today, or one date of a repeating
// event. Year/Month/Day is the event's start (for a repeating event, the
// date in question).
type PassedEvent struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Visibility string `json:"visibility"`
	Year       int    `json:"year"`
	Month      int    `json:"month"`
	Day        int    `json:"day"`
	EndYear    *int   `json:"end_year,omitempty"`
	EndMonth   *int   `json:"end_month,omitempty"`
	EndDay     *int   `json:"end_day,omitempty"`
	// Repeating marks one date of a repeating event, answered with a skip
	// or move override rather than the event's own status.
	Repeating bool    `json:"repeating"`
	Outcome   *string `json:"outcome,omitempty"`
}

// LookBack is what waits: the events in [From, To). Done writes To as the
// day looked back up to, and Undo writes From again. Truncated says more
// passed than the list holds, which the sheet tells the Director in words.
type LookBack struct {
	Events    []PassedEvent `json:"events"`
	From      *DayDate      `json:"from,omitempty"`
	To        *DayDate      `json:"to,omitempty"`
	Truncated bool          `json:"truncated"`
}

// The list's bounds: after a jump of years it holds the latest stretch only,
// and says so, rather than reading every month in between.
const (
	maxPassedMonths = 24
	maxPassedEvents = 60
)

func dayOf(y, m, d *int) *DayDate {
	if y == nil || m == nil || d == nil {
		return nil
	}
	return &DayDate{Year: *y, Month: *m, Day: *d}
}

func (c *Calendar) today() DayDate {
	return DayDate{Year: c.CurrentYear, Month: c.CurrentMonth, Day: c.CurrentDay}
}

// lookedBack is the day the Director has looked back up to, or nil.
func (c *Calendar) lookedBack() *DayDate {
	return dayOf(c.LookedBackYear, c.LookedBackMonth, c.LookedBackDay)
}

// keepLookedBack starts the count from the day today first moves forward,
// and takes it back along with a step back in time, so a day played again
// can be asked about again. was is today before the change; caughtUp says
// nothing waited before it, and the count then starts from there, so a bell
// rung later never brings up dates that went by while it was silent.
func (c *Calendar) keepLookedBack(was DayDate, caughtUp bool) {
	now := c.today()
	// A calendar being restored has no day until its first save.
	if c.UsesRealTime() || was.Month < 1 || was.Day < 1 {
		return
	}
	// A night that ended after today now is has not been played yet.
	if night := c.nightEnd(); night != nil && now.before(*night) {
		c.LookBackToYear, c.LookBackToMonth, c.LookBackToDay = &now.Year, &now.Month, &now.Day
	}
	mark := c.lookedBack()
	switch {
	case was.before(now) && (mark == nil || caughtUp):
		mark = &was
	case mark != nil && now.before(*mark):
		mark = &now
	default:
		return
	}
	c.LookedBackYear, c.LookedBackMonth, c.LookedBackDay = &mark.Year, &mark.Month, &mark.Day
}

// nightEnd is today as it stood when a night was last marked played, or nil.
func (c *Calendar) nightEnd() *DayDate {
	return dayOf(c.LookBackToYear, c.LookBackToMonth, c.LookBackToDay)
}

// nothingWaits reports whether no rung event stands unanswered between the
// day looked back up to and today, whether or not its night has ended; with
// asking off nothing ever waits. When it cannot tell it says no, which only keeps the count.
func (s *calendarService) nothingWaits(ctx context.Context, cal *Calendar, today DayDate) bool {
	mark := cal.lookedBack()
	if !cal.AskWhenDayPasses || cal.UsesRealTime() || mark == nil || !mark.before(today) {
		return true
	}
	rung, err := s.eventRepo.HasOpenBells(ctx, cal.ID)
	if err == nil && rung {
		c := *cal
		var got *LookBack
		if got, err = s.listPassed(ctx, &c, *mark, today, permissions.SystemViewer(permissions.RoleOwner)); err == nil {
			return len(got.Events) == 0 && !got.Truncated
		}
	}
	if err != nil {
		slog.Warn("calendar: events waiting not read, so the count is kept", slog.String("calendar_id", cal.ID), slog.Any("error", err))
		return false
	}
	return true
}

// lookBackSpan is the stretch of days waiting to be looked back on; ok is
// false when nothing can be.
func (c *Calendar) lookBackSpan() (from, to DayDate, ok bool) {
	mark := c.lookedBack()
	if !c.AskWhenDayPasses || c.UsesRealTime() || mark == nil {
		return from, to, false
	}
	to = c.today()
	if c.AskAtNightEnd {
		night := c.nightEnd()
		if night == nil {
			return from, to, false
		}
		if night.before(to) {
			to = *night
		}
	}
	return *mark, to, mark.before(to)
}

// ListLookBack lists the rung events waiting to be answered, as v can see
// them. A one-off event waits once its last day has passed and only while it
// is still planned; a repeating event's dates wait one by one, skipped dates
// left out.
func (s *calendarService) ListLookBack(ctx context.Context, calendarID, campaignID string, v permissions.Viewer) (*LookBack, error) {
	cal, err := s.calendarInCampaignForViewer(ctx, calendarID, campaignID, v)
	if err != nil {
		return nil, err
	}
	out := &LookBack{Events: []PassedEvent{}}
	from, to, ok := cal.lookBackSpan()
	if !ok {
		return out, nil
	}
	// Most calendars have no bell rung, and then no month is read.
	if rung, err := s.eventRepo.HasOpenBells(ctx, calendarID); err != nil {
		return nil, fmt.Errorf("look for rung events: %w", err)
	} else if !rung {
		return out, nil
	}
	return s.listPassed(ctx, cal, from, to, v)
}

// listPassed lists the rung events in [from, to) still unanswered.
func (s *calendarService) listPassed(ctx context.Context, cal *Calendar, from, to DayDate, v permissions.Viewer) (*LookBack, error) {
	out := &LookBack{Events: []PassedEvent{}}
	if err := s.loadCalendarGeometry(ctx, cal); err != nil {
		return nil, err
	}
	n := len(cal.Months)
	if n == 0 {
		return out, nil
	}
	out.From, out.To = &from, &to
	// Months are walked newest first, so the bound drops the oldest.
	seen := map[string]bool{}
	y, m := to.Year, min(to.Month, n)
	for i := 0; y > from.Year || (y == from.Year && m >= from.Month); i++ {
		if i == maxPassedMonths {
			out.Truncated = true
			break
		}
		evs, err := s.ListEventsForMonth(ctx, cal.ID, cal.CampaignID, y, m, v)
		if err != nil {
			return nil, err
		}
		for j := range evs {
			if evs[j].AskAfter {
				out.Events = appendPassed(out.Events, &evs[j], from, to, seen)
			}
		}
		if m--; m < 1 {
			y, m = y-1, n
		}
	}
	sort.SliceStable(out.Events, func(i, j int) bool {
		a, b := out.Events[i], out.Events[j]
		if a.Year != b.Year || a.Month != b.Month || a.Day != b.Day {
			return dateLess(a.Year, a.Month, a.Day, b.Year, b.Month, b.Day)
		}
		return a.Name < b.Name
	})
	if over := len(out.Events) - maxPassedEvents; over > 0 {
		out.Events, out.Truncated = out.Events[over:], true
	}
	return out, nil
}

// appendPassed adds e's passed dates in [from, to) to list, once each.
func appendPassed(list []PassedEvent, e *Event, from, to DayDate, seen map[string]bool) []PassedEvent {
	in := func(d DayDate) bool { return !d.before(from) && d.before(to) }
	if e.isRepeating() || len(e.Occurrences) > 0 {
		for _, o := range e.Occurrences {
			d := DayDate{Year: o.Year, Month: o.Month, Day: o.Day}
			key := fmt.Sprintf("%s|%d-%d-%d", e.ID, d.Year, d.Month, d.Day)
			if o.Skipped || !in(d) || seen[key] {
				continue
			}
			seen[key] = true
			list = append(list, PassedEvent{ID: e.ID, Name: e.Name, Visibility: e.Visibility,
				Year: d.Year, Month: d.Month, Day: d.Day, Repeating: true})
		}
		return list
	}
	if storedStatus(e.Status) != EventStatusPlanned || seen[e.ID] {
		return list
	}
	last := DayDate{Year: e.Year, Month: e.Month, Day: e.Day}
	if e.EndYear != nil && e.EndMonth != nil && e.EndDay != nil {
		last = DayDate{Year: *e.EndYear, Month: *e.EndMonth, Day: *e.EndDay}
	}
	if !in(last) {
		return list
	}
	seen[e.ID] = true
	return append(list, PassedEvent{ID: e.ID, Name: e.Name, Visibility: e.Visibility,
		Year: e.Year, Month: e.Month, Day: e.Day, EndYear: e.EndYear, EndMonth: e.EndMonth, EndDay: e.EndDay,
		Outcome: e.Outcome})
}

// validCalendarDay reports whether d is a day cal has. cal must carry its
// months.
func validCalendarDay(cal *Calendar, d DayDate) bool {
	if d.Month < 1 || d.Month > len(cal.Months) {
		return false
	}
	return d.Day >= 1 && d.Day <= cal.MonthDays(d.Month-1, d.Year)
}

// SetLookedBack records that the Director has answered, or passed over,
// every rung event before day.
func (s *calendarService) SetLookedBack(ctx context.Context, calendarID, campaignID string, day DayDate) error {
	cal, err := s.calendarInCampaign(ctx, calendarID, campaignID)
	if err != nil {
		return err
	}
	if err := s.loadCalendarGeometry(ctx, cal); err != nil {
		return err
	}
	if !validCalendarDay(cal, day) {
		return apperror.NewValidation("that is not a day of this calendar")
	}
	if cal.today().before(day) {
		return apperror.NewValidation("you can only look back on days that have passed")
	}
	return s.calRepo.SetLookedBack(ctx, calendarID, day)
}

// SetLookBackSettings saves whether rung events ask, and when. Owner only at
// the route, like the rest of Calendar settings.
func (s *calendarService) SetLookBackSettings(ctx context.Context, calendarID, campaignID string, ask, atNightEnd bool) error {
	if _, err := s.calendarInCampaign(ctx, calendarID, campaignID); err != nil {
		return err
	}
	return s.publishAfter(s.calRepo.SetLookBackSettings(ctx, calendarID, ask, atNightEnd), PubStructureUpdated, campaignID, calendarID)
}

// NightPlayed lets the calendars that ask at a night's end ask about
// everything up to their today.
func (s *calendarService) NightPlayed(ctx context.Context, campaignID string) error {
	return s.calRepo.MarkNightEnd(ctx, campaignID)
}
