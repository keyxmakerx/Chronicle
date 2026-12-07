package calendarai

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/calendar"
)

// MoonKind sets a moon of the main calendar by hand (Umbra): how it moves,
// the words for its states, and its marks. A moon's name, cycle and colour
// stay in the calendar block.
type MoonKind struct {
	Cal   CalendarAPI
	Marks calendar.MoonMarkService
	// Reveals adds and removes the days a hidden moon is shown to players;
	// without it a block's `reveals` is refused.
	Reveals calendar.MoonRevealService
}

func (MoonKind) Name() string  { return "moon" }
func (MoonKind) Label() string { return "Moon set by hand" }
func (MoonKind) Doc() string {
	return "A moon of the main calendar that the Director sets by hand instead of following its cycle (owner or co-DM only), matched by `name`; the moon itself comes from the calendar block. Use `action: update` with any of `moves` (`by_hand` or `cycle`), `words` (your word for each state, replacing every word: `full`, `half`, `crescent`, `dark`, `vanished`; one left out reads as the state's own name) and `marks`. A mark sets the moon's `state` from its `year`, `month`, `day` until the next mark; `players_see: true` lets players see that change, and `remove: true` removes the mark on that day. A moon that moves by cycle keeps its marks for when it is set by hand again. A real-world calendar's moon cannot be set by hand.\n\n" +
		"`reveals` are the days players are shown a moon that is hidden from them (`hidden: true` in the calendar block), for any moon, set by hand or not. Each is a list item: a day `{year, month, day}` or a range with `end_year`, `end_month`, `end_day` (both ends included), or `{event: <the event's name>}` for every day that event lasts, each time it happens. The event must already exist, and its name must be unique. `remove: true` takes away the reveal with exactly those days or that event. A reveal already there is kept, and a moon holds at most 200.\n\n" +
		"```\n---\nkind: moon\naction: update\nname: Umbra\nreveals:\n  - {year: 100, month: Firstfrost, day: 20, end_year: 100, end_month: Firstfrost, end_day: 22}\n  - {event: \"Umbra turns to blood\"}\n  - {year: 99, month: Ashfall, day: 3, remove: true}\n---\n```\n\n" +
		"```\n---\nkind: moon\naction: update\nname: Umbra\nmoves: by_hand\nwords: {vanished: Gone below}\nmarks:\n  - {year: 1043, month: Ashfall, day: 3, state: full}\n  - {year: 1043, month: Ashfall, day: 9, state: vanished, players_see: true}\n  - {year: 1043, month: Ashfall, day: 21, remove: true}\n---\n```"
}

// readMoves reads a `moves:` value: how a moon is drawn, by its cycle or by
// the Director's marks. Both the moon block and the calendar block's moons
// take it.
func readMoves(raw string) (string, error) {
	switch strings.ReplaceAll(strings.ToLower(strings.TrimSpace(raw)), " ", "_") {
	case "by_hand", "hand", "manual":
		return calendar.MoonManual, nil
	case "cycle", "by_cycle":
		return calendar.MoonCycle, nil
	}
	return "", apperror.NewBadRequest("moves is `by_hand` or `cycle`")
}

var moonMarkKeys = map[string]bool{"year": true, "month": true, "day": true, "state": true, "players_see": true, "remove": true}

type moonPlan struct {
	cal    *calendar.Calendar
	moon   *calendar.Moon
	mode   string            // "" keeps it
	names  map[string]string // with nameOn, replaces every word
	nameOn bool
	puts   []calendar.MoonMark
	dels   []calendar.DayDate
	// revealAdds and revealDels are the reveals to add and the stored ids to
	// remove.
	revealAdds []calendar.MoonReveal
	revealDels []int
}

func (k MoonKind) plan(ctx context.Context, campaignID string, a Actor, r Record) (moonPlan, string, error) {
	var p moonPlan
	if !a.CanAuthorDmOnly() {
		return p, "", apperror.NewBadRequest("only the owner or a co-DM can set a moon by hand")
	}
	if k.Marks == nil && k.Reveals == nil {
		return p, "", apperror.NewBadRequest("moons set by hand aren't available on this server")
	}
	if k.Marks == nil && (r.Has("moves") || r.Has("words") || r.Has("marks")) {
		return p, "", apperror.NewBadRequest("moons set by hand aren't available on this server, so `moves`, `words` and `marks` can't be used")
	}
	if r.Action != ActionUpdate {
		return p, "", apperror.NewBadRequest("a moon block only takes action: update; add the moon itself in the calendar block")
	}
	cal, err := defaultCalendar(ctx, k.Cal, campaignID, a)
	if err != nil {
		return p, "", err
	}
	for i := range cal.Moons {
		if sameName(cal.Moons[i].Name, r.Name) {
			p.moon = &cal.Moons[i]
		}
	}
	if p.moon == nil {
		if cal.ID == "" {
			return p, "", badRequestf("no moon called %s on the calendar this import makes; add it to that calendar block's moons", quote(r.Name))
		}
		return p, "", badRequestf("no moon called %s on %s", quote(r.Name), cal.Name)
	}
	p.cal = cal
	name := p.moon.Name
	var did []string

	if r.Has("moves") {
		if p.mode, err = readMoves(r.Str("moves")); err != nil {
			return p, "", err
		}
		if p.mode == calendar.MoonManual && cal.IsRealLife() {
			return p, "", badRequestf("%s follows the real Moon and cannot be set by hand", name)
		}
		if p.mode != p.moon.PhaseMode {
			did = append(did, map[string]string{calendar.MoonManual: "sets " + name + " by hand", calendar.MoonCycle: "has " + name + " follow its cycle"}[p.mode])
		}
	}
	if r.Has("words") {
		raw, ok := r.Fields["words"].(map[string]any)
		if !ok && r.Fields["words"] != nil {
			return p, "", apperror.NewBadRequest("words is a state and its word, like `{vanished: Gone below}`")
		}
		p.nameOn, p.names = true, map[string]string{}
		for st, w := range lowerMap(raw) {
			if !calendar.ValidMoonState(st) {
				return p, "", badRequestf("words: %q is not a state; use full, half, crescent, dark or vanished", st)
			}
			word := strings.TrimSpace(fmt.Sprint(w))
			if w == nil {
				word = ""
			}
			if utf8.RuneCountInString(word) > calendar.MaxMoonStateWord {
				return p, "", badRequestf("words: a state's word is at most %d characters", calendar.MaxMoonStateWord)
			}
			p.names[st] = word
		}
		did = append(did, "words for "+name+"'s states")
	}

	if r.Has("marks") {
		mode := p.mode
		if mode == "" {
			mode = p.moon.PhaseMode
		}
		if mode != calendar.MoonManual {
			return p, "", badRequestf("%s follows its cycle; add `moves: by_hand` to give it marks", name)
		}
		items, _ := r.Fields["marks"].([]any)
		if items == nil {
			return p, "", apperror.NewBadRequest("marks is a list of `{year, month, day, state}`")
		}
		seen := map[calendar.DayDate]bool{}
		for i, it := range items {
			raw, ok := it.(map[string]any)
			if !ok {
				return p, "", badRequestf("mark %d needs keys such as year, month, day and state", i+1)
			}
			mr := Record{Fields: lowerMap(raw)}
			for key := range mr.Fields {
				if !moonMarkKeys[key] {
					return p, "", badRequestf("mark %d: %q is not a mark key", i+1, key)
				}
			}
			y, m, d, ok, err := readDate(cal, mr, "")
			if err != nil {
				return p, "", badRequestf("mark %d: %s", i+1, planError(err))
			}
			if !ok {
				return p, "", badRequestf("mark %d needs a year, month and day", i+1)
			}
			dd := calendar.DayDate{Year: y, Month: m, Day: d}
			if seen[dd] {
				return p, "", badRequestf("mark %d: %s is listed twice", i+1, dateLabel(cal, y, m, d))
			}
			seen[dd] = true
			if rm, _ := mr.Bool("remove"); rm {
				p.dels = append(p.dels, dd)
				continue
			}
			st := strings.ToLower(mr.Str("state"))
			if !calendar.ValidMoonState(st) {
				return p, "", badRequestf("mark %d: state is full, half, crescent, dark or vanished", i+1)
			}
			shown, _ := mr.Bool("players_see")
			p.puts = append(p.puts, calendar.MoonMark{Year: y, Month: m, Day: d, State: st, Shown: shown})
		}
		if n := len(p.puts); n > 0 {
			did = append(did, "sets "+plural(n, "mark", "marks"))
		}
		if n := len(p.dels); n > 0 {
			did = append(did, "removes "+plural(n, "mark", "marks"))
		}
	}
	if r.Has("reveals") {
		d, err := k.planReveals(ctx, campaignID, a, &p, r.Fields["reveals"])
		if err != nil {
			return p, "", err
		}
		did = append(did, d)
	}
	if len(did) == 0 {
		return p, "", apperror.NewBadRequest("say what to change: moves, words, marks or reveals")
	}
	return p, strings.Join(did, "; "), nil
}

func (k MoonKind) Plan(ctx context.Context, campaignID string, a Actor, r Record) Plan {
	_, summary, err := k.plan(ctx, campaignID, a, r)
	if err != nil {
		return Plan{Error: planError(err)}
	}
	return Plan{Summary: summary}
}

func (k MoonKind) Apply(ctx context.Context, campaignID string, a Actor, r Record) error {
	p, _, err := k.plan(ctx, campaignID, a, r)
	if err != nil {
		return err
	}
	v := a.Viewer()
	if p.mode != "" || p.nameOn {
		mode, names := p.mode, p.moon.StateNames
		if mode == "" {
			mode = p.moon.PhaseMode
		}
		if p.nameOn {
			names = p.names
		}
		if _, err := k.Marks.SetMoonMode(ctx, p.cal.ID, campaignID, p.moon.ID, mode, names, v); err != nil {
			return err
		}
	}
	for _, d := range p.dels {
		// A mark already gone is what the block asked for.
		if _, err := k.Marks.DeleteMoonMark(ctx, p.cal.ID, campaignID, p.moon.ID, d, v); err != nil && apperror.SafeCode(err) != http.StatusNotFound {
			return err
		}
	}
	for _, mk := range p.puts {
		if _, err := k.Marks.SetMoonMark(ctx, p.cal.ID, campaignID, p.moon.ID, mk, v); err != nil {
			return err
		}
	}
	if len(p.revealAdds) > 0 || len(p.revealDels) > 0 {
		return k.applyReveals(ctx, campaignID, a, p)
	}
	return nil
}

// Export lists the main calendar's moons set by hand, with every mark, so
// an AI can carry them on.
func (k MoonKind) Export(ctx context.Context, campaignID string, a Actor) (string, error) {
	if !a.CanAuthorDmOnly() || (k.Marks == nil && k.Reveals == nil) {
		return "", nil
	}
	cal, err := k.Cal.GetDefaultCalendarForViewer(ctx, campaignID, a.Viewer())
	if err != nil || cal == nil {
		return "", nil
	}
	var b strings.Builder
	var eventNames map[string]string
	for _, m := range cal.Moons {
		byHand := m.Manual() && k.Marks != nil
		var reveals string
		if k.Reveals != nil && len(m.Reveals) > 0 {
			if eventNames == nil {
				eventNames = eventNameIndex(ctx, k.Cal, campaignID, cal, a)
			}
			reveals = exportReveals(cal, m, eventNames)
		}
		if !byHand && reveals == "" {
			continue
		}
		b.WriteString("---\nkind: moon\nname: " + quote(m.Name) + "\n")
		if byHand {
			b.WriteString("moves: by_hand\n")
		}
		if byHand && len(m.StateNames) > 0 {
			states := make([]string, 0, len(m.StateNames))
			for st := range m.StateNames {
				states = append(states, st)
			}
			sort.Strings(states)
			b.WriteString("words:\n")
			for _, st := range states {
				b.WriteString("  " + st + ": " + quote(m.StateNames[st]) + "\n")
			}
		}
		if byHand && len(m.Marks) > 0 {
			b.WriteString("marks:\n")
			for _, mk := range m.Marks {
				fmt.Fprintf(&b, "  - {year: %d, month: %d, day: %d, state: %s, players_see: %t}\n", mk.Year, mk.Month, mk.Day, mk.State, mk.Shown)
			}
		}
		b.WriteString(reveals)
		b.WriteString("---\n\n")
	}
	return b.String(), nil
}
