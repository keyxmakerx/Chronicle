package calendar

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// MoonRevealService is the Director's control of when a hidden moon is shown
// to players. Reads need no method of their own: a calendar's moons carry
// their reveals, resolved to day ranges up to today for a player
// (finishCalendarForViewer).
type MoonRevealService interface {
	// AddMoonReveal adds a reveal to a moon and returns the moon as the
	// Director now sees it.
	AddMoonReveal(ctx context.Context, calendarID, campaignID string, moonID int, reveal MoonReveal, v permissions.Viewer) (*Moon, error)
	// RemoveMoonReveal removes one reveal of a moon.
	RemoveMoonReveal(ctx context.Context, calendarID, campaignID string, moonID, revealID int, v permissions.Viewer) (*Moon, error)
}

// SetMoonRevealRepository wires the moon reveal store. Without it no moon has
// reveals, so a hidden moon stays hidden, and the writes above refuse.
func (s *calendarService) SetMoonRevealRepository(r MoonRevealRepository) { s.revealRepo = r }

// attachMoonReveals reads the reveals onto cal's moons and indexes their day
// ranges. An event reveal has no days until resolveMoonReveals runs, which
// needs more of the calendar than every caller has loaded.
func (s *calendarService) attachMoonReveals(ctx context.Context, cal *Calendar) error {
	if s.revealRepo != nil && len(cal.Moons) > 0 {
		reveals, err := s.revealRepo.RevealsFor(ctx, cal.ID)
		if err != nil {
			return err
		}
		for i := range cal.Moons {
			cal.Moons[i].Reveals = reveals[cal.Moons[i].ID]
		}
	}
	cal.indexMoonReveals(nil)
	return nil
}

// resolveMoonReveals works out the days of every event reveal, with the
// calendar's own occurrence expander, so a repeating or rule-driven event
// reveals on exactly the days the calendar shows it. It resolves through the
// calendar's current date: later days are never needed to say what is shown
// now, and a player is never sent them. cal must carry Months, Weekdays and
// every moon unfiltered; Seasons are loaded here when missing.
func (s *calendarService) resolveMoonReveals(ctx context.Context, cal *Calendar) error {
	var ids []string
	seen := map[string]bool{}
	for i := range cal.Moons {
		for _, r := range cal.Moons[i].Reveals {
			if r.Kind == RevealEvent && r.EventID != nil && !seen[*r.EventID] {
				seen[*r.EventID] = true
				ids = append(ids, *r.EventID)
			}
		}
	}
	if len(ids) == 0 || s.eventRepo == nil || !cal.hasCurrentDate() {
		return nil
	}
	events, err := s.eventRepo.GetEventsByIDs(ctx, cal.ID, ids)
	if err != nil {
		return fmt.Errorf("get reveal events: %w", err)
	}
	var anchorIDs []string
	for i := range events {
		if events[i].usesRule() {
			anchorIDs = append(anchorIDs, events[i].RecurrenceRule.anchorIDs()...)
		}
	}
	if cal.Seasons == nil && len(anchorIDs)+len(events) > 0 {
		if cal.Seasons, err = s.calRepo.GetSeasons(ctx, cal.ID); err != nil {
			return fmt.Errorf("load seasons: %w", err)
		}
	}
	anchors := map[string]*Event{}
	if len(anchorIDs) > 0 {
		stored, err := s.eventRepo.GetEventsByIDs(ctx, cal.ID, anchorIDs)
		if err != nil {
			return fmt.Errorf("get anchor events: %w", err)
		}
		for i := range stored {
			anchors[stored[i].ID] = &stored[i]
		}
	}
	overrides, err := s.eventRepo.ListOverridesForEvents(ctx, append(append([]string{}, ids...), anchorIDs...))
	if err != nil {
		return fmt.Errorf("list occurrence overrides: %w", err)
	}
	x := newExpander(cal, anchors, overrides)
	today := cal.currentDate()
	byEvent := make(map[string][]revealSpan, len(events))
	for i := range events {
		spans, truncated := eventRevealSpans(x, &events[i], today)
		if truncated {
			slog.Warn("calendar: an event reveal's days were cut short by the scan bound",
				slog.String("calendar_id", cal.ID), slog.String("event_id", events[i].ID))
		}
		byEvent[events[i].ID] = spans
	}
	cal.indexMoonReveals(byEvent)
	return nil
}

// AddMoonReveal: see MoonRevealService. An event reveal must name an event
// of this calendar.
func (s *calendarService) AddMoonReveal(ctx context.Context, calendarID, campaignID string, moonID int, reveal MoonReveal, v permissions.Viewer) (*Moon, error) {
	cal, m, err := s.revealTarget(ctx, calendarID, campaignID, moonID, v)
	if err != nil {
		return nil, err
	}
	reveal, err = normalizeMoonReveal(cal, reveal)
	if err != nil {
		return nil, err
	}
	if len(m.Reveals) >= maxMoonReveals {
		return nil, apperror.NewValidation(fmt.Sprintf("a moon keeps at most %d reveals; remove old ones first", maxMoonReveals))
	}
	if reveal.Kind == RevealEvent {
		found, err := s.eventRepo.GetEventsByIDs(ctx, cal.ID, []string{*reveal.EventID})
		if err != nil {
			return nil, err
		}
		if len(found) == 0 {
			return nil, apperror.NewValidation("that event is not on this calendar")
		}
	}
	_, ok, err := s.revealRepo.AddReveal(ctx, calendarID, moonID, reveal)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, apperror.NewNotFound("moon not found in calendar")
	}
	return s.reloadRevealMoon(ctx, calendarID, campaignID, moonID, v)
}

// RemoveMoonReveal: see MoonRevealService.
func (s *calendarService) RemoveMoonReveal(ctx context.Context, calendarID, campaignID string, moonID, revealID int, v permissions.Viewer) (*Moon, error) {
	if _, _, err := s.revealTarget(ctx, calendarID, campaignID, moonID, v); err != nil {
		return nil, err
	}
	found, err := s.revealRepo.DeleteReveal(ctx, calendarID, moonID, revealID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, apperror.NewNotFound("no such reveal on that moon")
	}
	return s.reloadRevealMoon(ctx, calendarID, campaignID, moonID, v)
}

// revealTarget is moonTarget for the reveal store.
func (s *calendarService) revealTarget(ctx context.Context, calendarID, campaignID string, moonID int, v permissions.Viewer) (*Calendar, *Moon, error) {
	if s.revealRepo == nil {
		return nil, nil, apperror.NewInternalMessage("moon reveals are not available", nil)
	}
	return s.directorMoon(ctx, calendarID, campaignID, moonID, v)
}

func (s *calendarService) reloadRevealMoon(ctx context.Context, calendarID, campaignID string, moonID int, v permissions.Viewer) (*Moon, error) {
	_, m, err := s.revealTarget(ctx, calendarID, campaignID, moonID, v)
	return m, err
}
