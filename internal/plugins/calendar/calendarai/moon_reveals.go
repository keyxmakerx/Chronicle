package calendarai

import (
	"context"
	"fmt"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/calendar"
)

// maxRevealsListed keeps a moon's line in the calendar answer readable; the
// moon block's export lists every one.
const maxRevealsListed = 40

var moonRevealKeys = map[string]bool{
	"year": true, "month": true, "day": true,
	"end_year": true, "end_month": true, "end_day": true,
	"event": true, "remove": true,
}

// revealKey identifies a reveal by what it shows, so a block can name one to
// remove or skip one the moon already has without knowing its stored id.
func revealKey(cal *calendar.Calendar, r calendar.MoonReveal) string {
	switch r.Kind {
	case calendar.RevealEvent:
		if r.EventID != nil {
			return "event:" + *r.EventID
		}
	case calendar.RevealDays:
		if r.Start != nil {
			end := *r.Start
			if r.End != nil {
				end = *r.End
			}
			return fmt.Sprintf("days:%d-%d-%d..%d-%d-%d", r.Start.Year, r.Start.Month, r.Start.Day, end.Year, end.Month, end.Day)
		}
	}
	return ""
}

// revealText says a reveal in the words the calendar writes dates in. An
// event the reader cannot name (removed, or hidden from this role) is said
// so rather than guessed.
func revealText(cal *calendar.Calendar, r calendar.MoonReveal, eventNames map[string]string) string {
	if r.Kind == calendar.RevealEvent && r.EventID != nil {
		if n := eventNames[*r.EventID]; n != "" {
			return "during " + quote(n) + ", each time"
		}
		return "during an event that is no longer on the calendar"
	}
	if r.Start == nil {
		return ""
	}
	s := dateText(cal, calDate{r.Start.Year, r.Start.Month, r.Start.Day})
	if r.End != nil && *r.End != *r.Start {
		s += " to " + dateText(cal, calDate{r.End.Year, r.End.Month, r.End.Day})
	}
	return s
}

// eventNameIndex maps event ids to names for the events the Actor may read.
func eventNameIndex(ctx context.Context, svc CalendarAPI, campaignID string, cal *calendar.Calendar, a Actor) map[string]string {
	out := map[string]string{}
	if svc == nil || cal.ID == "" {
		return out
	}
	evs, err := svc.ListEventsForCalendar(ctx, campaignID, cal.ID, a.Role)
	if err != nil {
		return out
	}
	for _, e := range evs {
		out[e.ID] = e.Name
	}
	return out
}

// moonRevealsLine is a hidden moon's reveals in words, for a Director's
// read. Empty when there are none. A player's copy holds resolved ranges
// only and is never passed here, so no event or future day is told.
func moonRevealsLine(cal *calendar.Calendar, m *calendar.Moon, eventNames map[string]string) string {
	if len(m.Reveals) == 0 {
		return ""
	}
	shown, more := m.Reveals, 0
	if len(shown) > maxRevealsListed {
		more = len(shown) - maxRevealsListed
		shown = shown[:maxRevealsListed]
	}
	parts := make([]string, 0, len(shown))
	for _, r := range shown {
		if t := revealText(cal, r, eventNames); t != "" {
			parts = append(parts, t)
		}
	}
	line := "shown to players " + strings.Join(parts, "; ")
	if more > 0 {
		line += fmt.Sprintf(" (%d more not listed)", more)
	}
	return line
}

// parsedReveal is one reveal item read from a block: what it shows, and
// whether the block asks to take it away.
type parsedReveal struct {
	rev    calendar.MoonReveal
	remove bool
}

// readRevealItems reads a `reveals:` list: days written as the calendar
// writes dates, or an event by name, resolved to its id here. A name that
// matches no event, or more than one, is a plain error. The calendar
// service checks every reveal again when it is written.
func readRevealItems(ctx context.Context, svc CalendarAPI, campaignID string, a Actor, cal *calendar.Calendar, raw any) ([]parsedReveal, error) {
	items, _ := raw.([]any)
	if items == nil {
		return nil, apperror.NewBadRequest("reveals is a list of `{year, month, day}` (with `end_year`, `end_month`, `end_day` for a range) or `{event: name}`; add `remove: true` to take one away")
	}
	var names map[string]string // event names, loaded when first needed
	seen := map[string]bool{}
	var out []parsedReveal
	for i, it := range items {
		fields, ok := it.(map[string]any)
		if !ok {
			return nil, badRequestf("reveal %d needs keys such as year, month, day or event", i+1)
		}
		rr := Record{Fields: lowerMap(fields)}
		for key := range rr.Fields {
			if !moonRevealKeys[key] {
				return nil, badRequestf("reveal %d: %q is not a reveal key", i+1, key)
			}
		}
		var rev calendar.MoonReveal
		hasDay := rr.Has("year") || rr.Has("month") || rr.Has("day") || rr.Has("end_year") || rr.Has("end_month") || rr.Has("end_day")
		switch {
		case rr.Has("event") && hasDay:
			return nil, badRequestf("reveal %d: give either days or an event, not both", i+1)
		case rr.Has("event"):
			if cal.ID == "" {
				return nil, badRequestf("reveal %d: events of the calendar this import makes don't exist yet; reveal by days, or add the event first and reveal it in a later import", i+1)
			}
			want := rr.Str("event")
			if want == "" {
				return nil, badRequestf("reveal %d: name the event", i+1)
			}
			if names == nil {
				names = eventNameIndex(ctx, svc, campaignID, cal, a)
			}
			var ids []string
			for id, n := range names {
				if sameName(n, want) {
					ids = append(ids, id)
				}
			}
			switch len(ids) {
			case 0:
				return nil, badRequestf("reveal %d: no event called %s on %s", i+1, quote(want), cal.Name)
			case 1:
				id := ids[0]
				rev = calendar.MoonReveal{Kind: calendar.RevealEvent, EventID: &id}
			default:
				return nil, badRequestf("reveal %d: more than one event is called %s; rename one so the name is unique", i+1, quote(want))
			}
		case hasDay:
			y, m, d, _, err := readDate(cal, rr, "")
			if err != nil {
				return nil, badRequestf("reveal %d: %s", i+1, planError(err))
			}
			if !rr.Has("year") || !rr.Has("month") || !rr.Has("day") {
				return nil, badRequestf("reveal %d needs a year, month and day", i+1)
			}
			start := calendar.DayDate{Year: y, Month: m, Day: d}
			end := start
			if rr.Has("end_year") || rr.Has("end_month") || rr.Has("end_day") {
				ey, em, ed, _, err := readDate(cal, rr, "end_")
				if err != nil {
					return nil, badRequestf("reveal %d: %s", i+1, planError(err))
				}
				end = calendar.DayDate{Year: ey, Month: em, Day: ed}
			}
			if cal.AbsoluteDay(end.Year, end.Month, end.Day) < cal.AbsoluteDay(start.Year, start.Month, start.Day) {
				return nil, badRequestf("reveal %d: a reveal cannot end before it starts", i+1)
			}
			rev = calendar.MoonReveal{Kind: calendar.RevealDays, Start: &start, End: &end}
		default:
			return nil, badRequestf("reveal %d needs days (year, month, day) or an event", i+1)
		}
		key := revealKey(cal, rev)
		if seen[key] {
			return nil, badRequestf("reveal %d is listed twice", i+1)
		}
		seen[key] = true
		rm, _ := rr.Bool("remove")
		out = append(out, parsedReveal{rev: rev, remove: rm})
	}
	return out, nil
}

// planReveals reads a moon block's `reveals:` into the reveals to add and
// the stored ids to remove, so a bad row fails at review, not after other
// rows have applied.
func (k MoonKind) planReveals(ctx context.Context, campaignID string, a Actor, p *moonPlan, raw any) (string, error) {
	if k.Reveals == nil {
		return "", apperror.NewBadRequest("moon reveals aren't available on this server")
	}
	parsed, err := readRevealItems(ctx, k.Cal, campaignID, a, p.cal, raw)
	if err != nil {
		return "", err
	}
	cal, name := p.cal, p.moon.Name
	have := map[string]int{} // key -> stored id
	for _, r := range p.moon.Reveals {
		if key := revealKey(cal, r); key != "" {
			have[key] = r.ID
		}
	}
	adding, removing := 0, 0
	for _, pr := range parsed {
		key := revealKey(cal, pr.rev)
		id, there := have[key]
		switch {
		case pr.remove && there:
			// One already gone is what the block asked for.
			p.revealDels = append(p.revealDels, id)
			removing++
		case !pr.remove && !there:
			p.revealAdds = append(p.revealAdds, pr.rev)
			adding++
		}
	}
	if after := len(p.moon.Reveals) + adding - removing; after > calendar.MaxMoonReveals {
		return "", badRequestf("%s would have %d reveals; a moon keeps at most %d", name, after, calendar.MaxMoonReveals)
	}
	var did []string
	if adding > 0 {
		did = append(did, "adds "+plural(adding, "reveal", "reveals")+" for "+name)
	}
	if removing > 0 {
		did = append(did, "removes "+plural(removing, "reveal", "reveals")+" from "+name)
	}
	if len(did) == 0 {
		did = append(did, "keeps "+name+"'s reveals as they are")
	}
	if !p.moon.HiddenFromPlayers && adding > 0 {
		did[len(did)-1] += " (not hidden from players, so they show once it is)"
	}
	return strings.Join(did, "; "), nil
}

// applyReveals removes and then adds the planned reveals through the
// calendar service, which checks them again.
func (k MoonKind) applyReveals(ctx context.Context, campaignID string, a Actor, p moonPlan) error {
	v := a.Viewer()
	for _, id := range p.revealDels {
		if _, err := k.Reveals.RemoveMoonReveal(ctx, p.cal.ID, campaignID, p.moon.ID, id, v); err != nil && apperror.SafeCode(err) != 404 {
			return err
		}
	}
	for _, r := range p.revealAdds {
		if _, err := k.Reveals.AddMoonReveal(ctx, p.cal.ID, campaignID, p.moon.ID, r, v); err != nil {
			return err
		}
	}
	return nil
}

// exportReveals writes a moon's reveals as the block's own `reveals:` list.
func exportReveals(cal *calendar.Calendar, m calendar.Moon, eventNames map[string]string) string {
	var b strings.Builder
	for _, r := range m.Reveals {
		switch {
		case r.Kind == calendar.RevealEvent && r.EventID != nil:
			if n := eventNames[*r.EventID]; n != "" {
				fmt.Fprintf(&b, "  - {event: %s}\n", quote(n))
			}
		case r.Start != nil:
			end := *r.Start
			if r.End != nil {
				end = *r.End
			}
			fmt.Fprintf(&b, "  - {year: %d, month: %d, day: %d, end_year: %d, end_month: %d, end_day: %d}\n",
				r.Start.Year, r.Start.Month, r.Start.Day, end.Year, end.Month, end.Day)
		}
	}
	if b.Len() == 0 {
		return ""
	}
	return "reveals:\n" + b.String()
}
