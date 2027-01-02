package calendar

import (
	"context"
	"fmt"
	"strings"
)

// A festival is part of a calendar's structure, and the calendar page draws
// events, not structure. So a calendar made with festivals gets each one as a
// yearly event as well: it shows on its day, can be opened, edited, tied to a
// page or deleted like any other. The festival rows stay, so an export still
// carries them.

// festivalKindSlugs are the event kinds a festival takes, first match wins;
// a campaign with neither leaves the event without a kind.
var festivalKindSlugs = []string{"festival", "holiday"}

// festivalDate is the month and day f falls on, false when it names neither a
// day of this calendar nor a festival month right after another month.
func festivalDate(f FestivalInput, months []MonthInput) (int, int, bool) {
	month, day := 0, 1
	if f.Day != nil {
		day = *f.Day
	}
	switch {
	case f.Month != nil && f.Day != nil:
		month = *f.Month
	case f.AfterMonth != nil && *f.AfterMonth >= 1 && *f.AfterMonth < len(months) && months[*f.AfterMonth].IsIntercalary:
		month = *f.AfterMonth + 1
	}
	if month < 1 || month > len(months) || day < 1 || day > months[month-1].Days+months[month-1].LeapYearDays {
		return 0, 0, false
	}
	return month, day, true
}

// applyImportedFestivals puts ir's festivals on the calendar as yearly
// events, starting in year. They are for everyone and known ahead, unlike
// other imported events: players already read the festival list as part of
// the calendar. One the import also carries as an event of the same name on
// the same day is left to that event, so a re-import never doubles it.
func (s *calendarService) applyImportedFestivals(ctx context.Context, calendarID, campaignID string, year int, ir *ImportResult) error {
	if len(ir.Festivals) == 0 {
		return nil
	}
	key := func(name string, month, day int) string {
		return fmt.Sprintf("%s|%d|%d", strings.ToLower(strings.TrimSpace(name)), month, day)
	}
	have := make(map[string]bool, len(ir.Events))
	for _, e := range ir.Events {
		have[key(e.Name, e.Month, e.Day)] = true
	}
	kinds, err := s.kindRepo.List(ctx, campaignID)
	if err != nil {
		return fmt.Errorf("list event kinds: %w", err)
	}
	var kindID *int
	for _, slug := range festivalKindSlugs {
		for i := range kinds {
			if kindID == nil && kinds[i].Slug == slug {
				kindID = &kinds[i].ID
			}
		}
	}
	yearly, ahead := RecurrenceYearly, AnnouncedAhead
	for _, f := range ir.Festivals {
		month, day, ok := festivalDate(f, ir.Months)
		if !ok {
			ir.Warnings = append(ir.Warnings, fmt.Sprintf("festival %q has no day on this calendar, so it was not put on it", f.Name))
			continue
		}
		if k := key(f.Name, month, day); have[k] {
			continue
		} else {
			have[k] = true
		}
		evt, err := buildValidatedEvent(calendarID, CreateEventInput{
			Name: f.Name, Description: publicDescription(f.Description),
			Year: year, Month: month, Day: day, AllDay: true,
			IsRecurring: true, RecurrenceType: &yearly,
			Visibility: "everyone", Announced: &ahead, KindID: kindID,
			Color: f.Color, Icon: f.Icon,
		})
		if err != nil {
			ir.Warnings = append(ir.Warnings, fmt.Sprintf("festival %q was not put on the calendar: %v", f.Name, err))
			continue
		}
		if err := s.eventRepo.CreateEvent(ctx, evt); err != nil {
			return fmt.Errorf("create festival event %q: %w", f.Name, err)
		}
	}
	return nil
}
