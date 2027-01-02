package records

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// The encounters lookup adds up each creature's EV, from its page or, where no
// page gives one, from the monster Foundry would place, so an AI planning a
// fight sees what it costs. It only adds: the
// party's budget and the difficulty come from the game system's published
// formulas, which run in the system's own panel in the encounter builder,
// never here, so the answer says so instead of guessing them.

// evFieldKey and orgFieldKey are the creature fields a game system's preset
// declares for a creature's encounter value and its organization (Draw
// Steel's words, the same EV Foundry reports for its monsters). A campaign
// whose categories declare no EV field gets no EV lines at all.
const (
	evFieldKey  = "ev"
	orgFieldKey = "organization"
	// minionOrg is the organization whose EV is for a set of minionSet
	// creatures, not for each; multiplying it by the count would overstate
	// the fight. A part set costs a whole one, as in the builder's panel.
	minionOrg = "minion"
	minionSet = 4
)

// evNote is the one line under the heading that says what the EV lines are.
const evNote = "EV lines add up each creature's EV, times how many there are: the EV on its page, or Foundry's when no page gives one. Minions are priced in sets of four. They are not the party's budget or the fight's difficulty: the encounter builder's game-system panel works those out from the published formulas. A creature with no EV in either place is named, never guessed.\n\n"

// evReader reads EV off the creature pages and Foundry's list, once per
// lookup.
type evReader struct {
	foundry FoundryMonsterReport
	pages   map[string]*entities.Entity
	// cut is true when the page walk stopped early, so a page not found
	// may simply not have been read.
	cut bool
}

// encounterEV is the reader for this lookup, or nil when the campaign
// declares no EV field (a system without one) or pages can't be read.
func (run *lookupRun) encounterEV() *evReader {
	if run.l.Pages == nil {
		return nil
	}
	types, err := run.l.Pages.GetEntityTypes(run.ctx, run.campaignID)
	if err != nil || !anyTypeHasField(types, evFieldKey) {
		return nil
	}
	pages, err := run.visiblePages()
	if err != nil {
		return nil
	}
	report, _ := run.foundryReport()
	r := &evReader{foundry: report, pages: make(map[string]*entities.Entity, len(pages)), cut: run.pagesCut}
	for i := range pages {
		r.pages[pages[i].ID] = &pages[i]
	}
	return r
}

func anyTypeHasField(types []entities.EntityType, key string) bool {
	for _, t := range types {
		for _, f := range t.Fields {
			if f.Key == key {
				return true
			}
		}
	}
	return false
}

// evOf reads a page's stored EV; ok is false when it holds no positive
// number. A director may write EV by hand, so a number typed as text counts.
func evOf(fields map[string]any) (float64, bool) {
	var n float64
	switch v := fields[evFieldKey].(type) {
	case float64:
		n = v
	case int:
		n = float64(v)
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			return 0, false
		}
		n = f
	default:
		return 0, false
	}
	return n, n > 0
}

func isMinion(organization string) bool {
	return strings.EqualFold(strings.TrimSpace(organization), minionOrg)
}

// fromFoundry is the EV of the monster Foundry would place for a creature no
// page prices: the one its page is matched to, or for a creature with no page
// the one by its name.
func (r *evReader) fromFoundry(c EncounterCreature, p *entities.Entity) (ev float64, organization string, ok bool) {
	var m *FoundryMonster
	if p != nil {
		m = r.foundry.MatchedTo(p.ID)
	} else {
		m = r.foundry.Find(c.Name)
	}
	if m == nil {
		return 0, "", false
	}
	ev, ok = evOf(map[string]any{evFieldKey: m.EV})
	organization = m.Organization
	if organization == "" && p != nil {
		organization, _ = p.FieldsData[orgFieldKey].(string)
	}
	return ev, organization, ok
}

// line is one creature list's EV as answer lines: the sum, then what is not
// in it and why. label names the list ("" for the base creatures).
func (r *evReader) line(label string, cs []EncounterCreature) string {
	var parts, noPage, noEV, unread []string
	var sum float64
	add := func(c EncounterCreature, ev float64, organization, from string) {
		if isMinion(organization) {
			sets := (c.Count + minionSet - 1) / minionSet
			word := "sets"
			if sets == 1 {
				word = "set"
			}
			sum += ev * float64(sets)
			parts = append(parts, fmt.Sprintf("%d × %s, minions: %d %s of %d at EV %s%s", c.Count, c.Name, sets, word, minionSet, fmtEV(ev), from))
			return
		}
		sum += ev * float64(c.Count)
		parts = append(parts, fmt.Sprintf("%d × %s at EV %s%s", c.Count, c.Name, fmtEV(ev), from))
	}
	for _, c := range cs {
		var p *entities.Entity
		if c.EntityID != "" {
			if p = r.pages[c.EntityID]; p == nil {
				unread = append(unread, quote(c.Name))
				continue
			}
			if ev, ok := evOf(p.FieldsData); ok {
				org, _ := p.FieldsData[orgFieldKey].(string)
				add(c, ev, org, "")
				continue
			}
		}
		if ev, org, ok := r.fromFoundry(c, p); ok {
			add(c, ev, org, " in Foundry")
			continue
		}
		if p == nil {
			noPage = append(noPage, quote(c.Name))
		} else {
			noEV = append(noEV, quote(c.Name))
		}
	}
	var b strings.Builder
	head := "EV"
	if label != "" {
		head = "EV of " + quote(label)
	}
	if len(parts) > 0 {
		fmt.Fprintf(&b, "%s, added up: %s (%s).\n", head, fmtEV(sum), strings.Join(parts, "; "))
	} else {
		fmt.Fprintf(&b, "%s: no creature here has a known EV.\n", head)
	}
	if len(noPage) > 0 {
		b.WriteString("Not counted, no page and no EV from Foundry: " + strings.Join(noPage, ", ") + ".\n")
	}
	if len(noEV) > 0 {
		b.WriteString("Not counted, no EV on the page or from Foundry (the encounter builder may price these from the published formula): " + strings.Join(noEV, ", ") + ".\n")
	}
	if len(unread) > 0 {
		why := "the page could not be read"
		if r.cut {
			why = "the page was past the pages read"
		}
		b.WriteString("Not counted, " + why + ": " + strings.Join(unread, ", ") + ".\n")
	}
	return b.String()
}

// fmtEV writes a whole EV without a decimal point.
func fmtEV(n float64) string { return strconv.FormatFloat(n, 'f', -1, 64) }
