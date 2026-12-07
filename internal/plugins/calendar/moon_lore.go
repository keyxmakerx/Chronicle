// Package calendar - moon_lore.go answers the entity page's question "which
// moons is this page the lore of, and what do they look like tonight?". A
// moon's lore page is the one link between a moon and an entity; this is the
// read from the entity's side, so the page can show a chip without the
// entities plugin ever touching a calendar table.
package calendar

import (
	"context"
	"fmt"

	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// EntityMoonRef is a moon as seen from its lore page: enough to draw a chip
// ("Luna, Waxing Gibbous tonight") and link into that calendar, with the
// phase already worked out so the caller needs no calendar maths.
type EntityMoonRef struct {
	MoonID       int    `json:"moon_id"`
	MoonName     string `json:"moon_name"`
	CalendarID   string `json:"calendar_id"`
	CalendarName string `json:"calendar_name"`
	// PhaseName is the moon's named phase on the calendar's current date.
	PhaseName string `json:"phase_name"`
}

// MoonsForEntity lists the moons in campaignID whose lore page is entityID,
// across every calendar v may open. A moon hidden from players is left out
// for anyone who does not skip the per-user layer, the same rule
// finishCalendarForViewer applies, so a chip can never name a moon the
// calendar itself would not show that viewer. A hand-set moon is read from
// its marks (a player's copy keeps only the marks they were shown), and one
// with no state a player may know yet is left out too, as the calendar grid
// and the sky leave it out: its name alone would give it away. A hidden moon
// players see only on revealed days is named only on those days.
//
// It does not judge whether v may see the entity: the entity page that asks
// has already shown it to them.
func (s *calendarService) MoonsForEntity(ctx context.Context, campaignID, entityID string, v permissions.Viewer) ([]EntityMoonRef, error) {
	cals, err := s.ListCalendars(ctx, campaignID, v)
	if err != nil {
		return nil, err
	}
	var out []EntityMoonRef
	for i := range cals {
		cal := &cals[i]
		moons, err := s.calRepo.GetMoons(ctx, cal.ID)
		if err != nil {
			return nil, fmt.Errorf("load moons: %w", err)
		}
		var mine []Moon
		for _, m := range moons {
			if m.LoreEntityID != nil && *m.LoreEntityID == entityID {
				mine = append(mine, m)
			}
		}
		if len(mine) == 0 {
			continue
		}
		// Months and weekdays are only needed to turn today's date into the
		// day counter moon phases read, so they are loaded only for a
		// calendar that has a moon to name. Marks are attached before the
		// viewer filter, which is what trims them to the shown ones.
		if err := s.loadCalendarGeometry(ctx, cal); err != nil {
			return nil, err
		}
		// Every moon is attached, not just the lore ones: an event reveal
		// resolves through rules that may read any moon of the calendar.
		cal.Moons = moons
		if err := s.attachMoonMarks(ctx, cal); err != nil {
			return nil, fmt.Errorf("load moon marks: %w", err)
		}
		if err := s.attachMoonReveals(ctx, cal); err != nil {
			return nil, fmt.Errorf("load moon reveals: %w", err)
		}
		if err := s.resolveMoonReveals(ctx, cal); err != nil {
			return nil, fmt.Errorf("resolve moon reveals: %w", err)
		}
		mine = mine[:0]
		for _, m := range cal.Moons {
			if m.LoreEntityID != nil && *m.LoreEntityID == entityID {
				mine = append(mine, m)
			}
		}
		cal.Moons = mine
		day := cal.CurrentDayIndex()
		for _, m := range filterMoonsForViewer(cal, cal.Moons, v) {
			if !v.SkipsPerUserRules() && m.Manual() && m.StateOn(day) == "" {
				continue
			}
			if !cal.MoonNamedOn(&m, day) {
				continue
			}
			out = append(out, EntityMoonRef{
				MoonID:       m.ID,
				MoonName:     m.Name,
				CalendarID:   cal.ID,
				CalendarName: cal.Name,
				PhaseName:    m.MoonPhaseName(day),
			})
		}
	}
	return out, nil
}
