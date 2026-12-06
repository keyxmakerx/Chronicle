// Package calendar - wizard_hidden_moon.go is the Generate step's optional
// hidden moon: a moon kept from players plus the days and the event that
// show it to them. The moon (hidden_from_players) and the event ride in the
// generated calendar itself, in the Chronicle export shape every import
// already reads; only the reveals have no place there, so the browser posts
// a small plan beside it that names the moon and the event. The plan is as
// untrusted as the rest of the posted calendar: it is checked against the
// calendar it came with before Review, again when the calendar is created,
// and only then written through the moon reveal service.
package calendar

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

const (
	// maxHiddenMoonPlanSize bounds the posted plan; a real one is under 1 KB.
	maxHiddenMoonPlanSize = 16 * 1024
	// maxPlanRevealDays bounds the day ranges one plan may carry. The
	// generator makes three; this leaves room without letting a forged
	// plan fill a moon's reveal allowance.
	maxPlanRevealDays = 12
)

// ImportRevealDays is one range of days a plan shows its moon, both ends
// inclusive.
type ImportRevealDays struct {
	Start DayDate `json:"start"`
	End   DayDate `json:"end"`
}

// ImportMoonReveals is when one hidden moon of an import is shown to
// players: on the listed days, and on every day of the named event. Moon and
// event are named, not numbered, because neither has an id until the
// calendar is created.
type ImportMoonReveals struct {
	Moon  string             `json:"moon"`
	Days  []ImportRevealDays `json:"days,omitempty"`
	Event string             `json:"event,omitempty"`
}

// parseHiddenMoonPlan reads the Generate step's plan field. A blank field
// is no plan; anything else must be exactly one plan with no unknown keys.
func parseHiddenMoonPlan(raw string) ([]ImportMoonReveals, error) {
	if raw == "" {
		return nil, nil
	}
	if len(raw) > maxHiddenMoonPlanSize {
		return nil, apperror.NewBadRequest("the hidden moon's reveal plan is too large")
	}
	var plan ImportMoonReveals
	dec := json.NewDecoder(bytes.NewReader([]byte(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&plan); err != nil {
		return nil, apperror.NewBadRequest("the hidden moon's reveal plan couldn't be read")
	}
	return []ImportMoonReveals{plan}, nil
}

// importGeometry is the calendar an import describes, with only the fields
// the day checks read, so a plan's dates are judged against the structure
// being created and not a stored one.
func importGeometry(ir *ImportResult) *Calendar {
	cal := &Calendar{
		LeapYearEvery:  ir.Settings.LeapYearEvery,
		LeapYearOffset: ir.Settings.LeapYearOffset,
		Months:         make([]Month, len(ir.Months)),
	}
	for i, m := range ir.Months {
		cal.Months[i] = Month{Name: m.Name, Days: m.Days, SortOrder: m.SortOrder, IsIntercalary: m.IsIntercalary, LeapYearDays: m.LeapYearDays}
	}
	return cal
}

// validateMoonRevealPlans checks every plan against the import it came
// with: the moon is one hidden moon of it, the days exist and run forward,
// the event is one event of it, and the counts stay inside what the service
// accepts, so a plan that passes here cannot be refused for its content
// once the calendar exists.
func validateMoonRevealPlans(ir *ImportResult) error {
	if len(ir.MoonReveals) == 0 {
		return nil
	}
	if len(ir.MoonReveals) > len(ir.Moons) {
		return apperror.NewBadRequest("the reveal plan names more moons than the calendar has")
	}
	geo := importGeometry(ir)
	seen := map[string]bool{}
	for _, p := range ir.MoonReveals {
		if seen[p.Moon] {
			return apperror.NewBadRequest(fmt.Sprintf("the reveal plan names %q twice", p.Moon))
		}
		seen[p.Moon] = true
		hidden := 0
		for _, m := range ir.Moons {
			if m.Name == p.Moon && m.HiddenFromPlayers {
				hidden++
			}
		}
		if hidden != 1 {
			return apperror.NewBadRequest(fmt.Sprintf("%q is not one hidden moon of this calendar, so it can't have reveals", p.Moon))
		}
		if len(p.Days) == 0 && p.Event == "" {
			return apperror.NewBadRequest(fmt.Sprintf("the reveal plan for %q shows it on no days", p.Moon))
		}
		if len(p.Days) > maxPlanRevealDays {
			return apperror.NewBadRequest(fmt.Sprintf("a moon's reveal plan holds at most %d day ranges", maxPlanRevealDays))
		}
		for i, d := range p.Days {
			if _, err := normalizeMoonReveal(geo, MoonReveal{Kind: RevealDays, Start: &d.Start, End: &d.End}); err != nil {
				return apperror.NewBadRequest(fmt.Sprintf("day range %d of %q's reveals: %s", i+1, p.Moon, apperror.UserMessage(err, "not valid")))
			}
		}
		if p.Event == "" {
			continue
		}
		events := 0
		for _, e := range ir.Events {
			if e.Name != p.Event {
				continue
			}
			events++
			if err := checkMoonMarkDate(geo, DayDate{Year: e.Year, Month: e.Month, Day: e.Day}); err != nil {
				return apperror.NewBadRequest(fmt.Sprintf("the event %q is on a day this calendar doesn't have", p.Event))
			}
		}
		if events != 1 {
			return apperror.NewBadRequest(fmt.Sprintf("%q is not one event of this calendar, so it can't show %q", p.Event, p.Moon))
		}
	}
	return nil
}

// errMoonRevealsNotAdded says the calendar was saved but a reveal was not.
var errMoonRevealsNotAdded = errors.New("calendar saved, moon reveals not added")

// applyMoonRevealPlans writes the plans of a just-created calendar through
// the moon reveal service. By now the moons and events have ids and the
// plans were validated, so a failure here is a storage or availability
// fault: the calendar is complete and stays, and the caller tells the owner
// the reveals are missing.
func applyMoonRevealPlans(ctx context.Context, svc CalendarService, campaignID string, cal *Calendar, plans []ImportMoonReveals, v permissions.Viewer) error {
	if len(plans) == 0 {
		return nil
	}
	rs, ok := svc.(MoonRevealService)
	if !ok {
		return fmt.Errorf("%w: reveals unavailable", errMoonRevealsNotAdded)
	}
	var eventIDs map[string][]string
	for _, p := range plans {
		moonID, found := 0, 0
		for _, m := range cal.Moons {
			if m.Name == p.Moon && m.HiddenFromPlayers {
				moonID = m.ID
				found++
			}
		}
		if found != 1 {
			return fmt.Errorf("%w: moon %q not found", errMoonRevealsNotAdded, p.Moon)
		}
		var reveals []MoonReveal
		for _, d := range p.Days {
			start, end := d.Start, d.End
			reveals = append(reveals, MoonReveal{Kind: RevealDays, Start: &start, End: &end})
		}
		if p.Event != "" {
			if eventIDs == nil {
				evs, err := svc.ListEventsForCalendar(ctx, campaignID, cal.ID, int(campaigns.RoleOwner))
				if err != nil {
					return fmt.Errorf("%w: %v", errMoonRevealsNotAdded, err)
				}
				eventIDs = map[string][]string{}
				for _, e := range evs {
					eventIDs[e.Name] = append(eventIDs[e.Name], e.ID)
				}
			}
			ids := eventIDs[p.Event]
			if len(ids) != 1 {
				return fmt.Errorf("%w: event %q was not created", errMoonRevealsNotAdded, p.Event)
			}
			id := ids[0]
			reveals = append(reveals, MoonReveal{Kind: RevealEvent, EventID: &id})
		}
		for _, r := range reveals {
			if _, err := rs.AddMoonReveal(ctx, cal.ID, campaignID, moonID, r, v); err != nil {
				return fmt.Errorf("%w: %v", errMoonRevealsNotAdded, err)
			}
		}
	}
	return nil
}
