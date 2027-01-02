// Package calendar - event_outcome.go is what became of an event: its
// status (planned, happened, moved, called off), the Director's line on
// what happened and the day a moved event was planned for. The calendar
// stores these four words, so the page, the campaign AI and Foundry say the
// same thing. look_back.go lists the events it asks about.
package calendar

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// The four things an event can have become. Planned is every event's
// start and stays until someone answers; once its day has passed, an
// unanswered event reads as happened.
const (
	EventStatusPlanned   = "planned"
	EventStatusHappened  = "happened"
	EventStatusMoved     = "moved"
	EventStatusCalledOff = "called_off"
)

// EventStatuses is the accepted set, in the order the event card offers it.
var EventStatuses = []string{EventStatusPlanned, EventStatusHappened, EventStatusMoved, EventStatusCalledOff}

// IsEventStatus reports whether s is one of EventStatuses.
func IsEventStatus(s string) bool {
	for _, ok := range EventStatuses {
		if s == ok {
			return true
		}
	}
	return false
}

// MaxOutcomeChars caps the line on what happened. It is a line, not the
// event's notes, which keep their own much larger limit.
const MaxOutcomeChars = 1000

// storedStatus is the value written to calendar_events.status: an event
// built without one (an older caller, a test) is planned.
func storedStatus(s string) string {
	if s == "" {
		return EventStatusPlanned
	}
	return s
}

// normalizeOutcome trims the line and turns an empty one into none, so a
// cleared field never stores a blank that reads as an answer.
func normalizeOutcome(p *string) (*string, error) {
	if p == nil {
		return nil, nil
	}
	v := strings.TrimSpace(*p)
	if v == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(v) > MaxOutcomeChars {
		return nil, apperror.NewValidation(fmt.Sprintf("what happened can be up to %d characters", MaxOutcomeChars))
	}
	return &v, nil
}

// movedFrom is the day a moved event was planned for, or nil.
func (e *Event) movedFrom() *DayDate {
	if e.MovedFromYear == nil || e.MovedFromMonth == nil || e.MovedFromDay == nil {
		return nil
	}
	return &DayDate{Year: *e.MovedFromYear, Month: *e.MovedFromMonth, Day: *e.MovedFromDay}
}

func (e *Event) setMovedFrom(d *DayDate) {
	if d == nil {
		e.MovedFromYear, e.MovedFromMonth, e.MovedFromDay = nil, nil, nil
		return
	}
	y, m, day := d.Year, d.Month, d.Day
	e.MovedFromYear, e.MovedFromMonth, e.MovedFromDay = &y, &m, &day
}

// mergeEventStatus applies an update's status and line to evt, whose date
// fields already hold the merged date; was is the date stored before the
// update. The rules:
//
//   - Moved needs the event to land on another day; the first move keeps
//     the day it was planned for, and later moves keep that same first
//     day, so the mark stays where the event was meant to be.
//   - A moved event dated back onto its planned day is planned again.
//   - Any other status clears the planned-for day and keeps the date, so
//     setting a moved event back to Planned leaves it where it now is.
//   - A repeating event answers each date with a skip or move override, so
//     it refuses a status or line sent for the whole series; one made to
//     repeat goes back to planned.
func mergeEventStatus(evt *Event, was DayDate, in UpdateEventInput) error {
	status := storedStatus(in.Status.Val(evt.Status))
	if !IsEventStatus(status) {
		return apperror.NewValidation("status must be planned, happened, moved or called_off")
	}
	outcome, err := normalizeOutcome(in.Outcome.Ptr(evt.Outcome))
	if err != nil {
		return err
	}
	if evt.isRepeating() {
		if s, ok := in.Status.Get(); ok && s != EventStatusPlanned {
			return apperror.NewValidation("a repeating event is answered one date at a time: skip or move that date")
		}
		if v, ok := in.Outcome.Get(); ok && strings.TrimSpace(v) != "" {
			return apperror.NewValidation("a repeating event is answered one date at a time, so it takes no line on what happened")
		}
		evt.Status, evt.Outcome = EventStatusPlanned, outcome
		evt.setMovedFrom(nil)
		return nil
	}
	now := DayDate{Year: evt.Year, Month: evt.Month, Day: evt.Day}
	from := evt.movedFrom()
	if status == EventStatusMoved {
		switch {
		case from == nil && now == was:
			return apperror.NewValidation("a moved event needs the day it moved to")
		case from == nil:
			from = &was
		}
		if *from == now {
			status, from = EventStatusPlanned, nil
		}
	} else {
		from = nil
	}
	evt.Status, evt.Outcome = status, outcome
	evt.setMovedFrom(from)
	return nil
}

// buildEventStatus fills a new event's status from a create input, which
// only a campaign backup sets. It is lenient, as an import is: a status it
// cannot use leaves the event planned rather than refusing it.
func buildEventStatus(evt *Event, in CreateEventInput) error {
	outcome, err := normalizeOutcome(in.Outcome)
	if err != nil {
		return err
	}
	evt.Status, evt.Outcome = EventStatusPlanned, outcome
	evt.setMovedFrom(nil)
	if !IsEventStatus(in.Status) || evt.isRepeating() {
		return nil
	}
	if in.Status == EventStatusMoved {
		day := DayDate{Year: evt.Year, Month: evt.Month, Day: evt.Day}
		if in.MovedFrom == nil || *in.MovedFrom == day {
			return nil
		}
		evt.setMovedFrom(in.MovedFrom)
	}
	evt.Status = in.Status
	return nil
}
