package entities

// page_fit.go writes the "How it fits in" block: a page's ties read as plain
// sentences, "Ruled by Tidewright Council and marked on the Lantern Coast map.
// Two quests lead here: The Empty Ships and Relight Gull Rock." Nothing is
// stored, so it is never out of date.

import (
	"context"
	"github.com/keyxmakerx/chronicle/internal/nightlink"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/timeutil"
)

// BlockFitsIn is the block's type key in saved layouts: never rename.
const BlockFitsIn = "fits_in"

// fitPart is a run of the sentence, a link when it has an address. Page marks a
// link to a page, which has a hover card. Date is set when Text is a date, for
// the browser to write the reader's own way.
type fitPart struct {
	Text, Href string
	Page       bool
	Date       string
	Form       timeutil.DateForm
}

// fitKind is what the page is, for the words about the last night.
type fitKind int

const (
	fitThing fitKind = iota
	fitPlace
	fitPerson
	// fitHero is a player's own character, who is there every night.
	fitHero
)

func fitKindOf(e *Entity, et *EntityType) fitKind {
	if isHeroType(et) {
		return fitHero
	}
	if et != nil && et.PresetCategory != nil && (*et.PresetCategory == "character" || *et.PresetCategory == "creature") {
		return fitPerson
	}
	switch strings.TrimSuffix(e.TypeSlug, "s") {
	case SlugPlayerCharacter:
		return fitHero
	case "character", "npc", "person", "figure", "investigator", "creature":
		return fitPerson
	case "location", "place", "shop", "planet", "region", "settlement", "town", "building", "dungeon":
		return fitPlace
	}
	return fitThing
}

func isHeroType(et *EntityType) bool {
	return et != nil && ((et.PresetCategory != nil && *et.PresetCategory == PresetCategoryPlayerCharacter) || et.Slug == SlugPlayerCharacter)
}

// fitShown is how many names one part of the sentence gives before it counts
// the rest.
const fitShown = 3

// fitEndings are the words a link's name can end on and be followed by a name:
// "ruled by", "member of".
var fitEndings = map[string]bool{
	"by": true, "of": true, "to": true, "in": true, "with": true, "from": true, "at": true, "on": true,
	"for": true, "under": true, "near": true, "beside": true, "behind": true, "inside": true, "within": true,
	"against": true, "between": true, "over": true, "beneath": true, "into": true,
}

// fitPlurals end in s and are not verbs: "enemies with".
var fitPlurals = map[string]bool{
	"enemies": true, "allies": true, "friends": true, "rivals": true, "parents": true, "siblings": true,
	"members": true, "partners": true, "cousins": true, "spouses": true, "lovers": true, "always": true,
}

// fitWords are links whose stored name reads badly in a sentence.
var fitWords = map[string]string{"in inventory of": "carried by", "has item": "carries"}

// fitShape is how a link's name can be used.
type fitShape int

const (
	fitAfter fitShape = iota // on its own after the sentence: "Rival: Captain Hale."
	fitTail                  // without a subject: "ruled by …"
	fitVerb                  // after the page's name: "Captain Hale works for …"
)

func shapeOf(label string) fitShape {
	words := strings.Fields(label)
	if len(words) == 0 {
		return fitAfter
	}
	first, last := words[0], words[len(words)-1]
	verb := len(first) > 3 && strings.HasSuffix(first, "s") && !strings.HasSuffix(first, "ss") && !fitPlurals[first]
	switch {
	case first == "has" && !fitEndings[last]:
		return fitAfter
	case verb && (len(words) == 1 || fitEndings[last]), first == "is" && fitEndings[last], first == "has":
		return fitVerb
	case fitEndings[last]:
		return fitTail
	}
	return fitAfter
}

// fitGroup is every page tied by one link name.
type fitGroup struct {
	label string
	names []fitPart
}

func groupPages(base string, pages []TiedPage) []fitGroup {
	var out []fitGroup
	at := map[string]int{}
	for _, p := range pages {
		label := strings.ToLower(strings.Join(strings.Fields(p.Label), " "))
		if better, ok := fitWords[label]; ok {
			label = better
		} else {
			label = lowerWords(p.Label)
		}
		// A shop's shelves are drawn by its own block.
		if label == "sells" {
			continue
		}
		i, ok := at[label]
		if !ok {
			i = len(out)
			at[label] = i
			out = append(out, fitGroup{label: label})
		}
		out[i].names = append(out[i].names, fitPart{Text: p.Name, Href: base + "/entities/" + p.ID, Page: true})
	}
	return out
}

// joinNames is "A", "A and B", or "A, B, C and 2 more".
func joinNames(names []fitPart) []fitPart {
	extra := 0
	if len(names) > fitShown+1 {
		names, extra = names[:fitShown], len(names)-fitShown
	}
	var out []fitPart
	for i, n := range names {
		switch {
		case i == 0:
		case i == len(names)-1 && extra == 0:
			out = append(out, fitPart{Text: " and "})
		default:
			out = append(out, fitPart{Text: ", "})
		}
		out = append(out, n)
	}
	if extra > 0 {
		out = append(out, fitPart{Text: " and " + strconv.Itoa(extra) + " more"})
	}
	return out
}

// joinClauses strings clauses into one sentence, with a full stop.
func joinClauses(clauses [][]fitPart) []fitPart {
	var out []fitPart
	for i, cl := range clauses {
		switch {
		case i == 0:
		case i == len(clauses)-1:
			out = append(out, fitPart{Text: " and "})
		default:
			out = append(out, fitPart{Text: ", "})
		}
		out = append(out, cl...)
	}
	return append(out, fitPart{Text: ". "})
}

// mapWords is how a map is named after "marked on": "the Lantern Coast map".
func mapWords(name string) string {
	bare := name
	if len(name) > 4 && strings.EqualFold(name[:4], "the ") {
		bare = name[4:]
	}
	if strings.Contains(strings.ToLower(bare), "map") {
		return bare
	}
	return bare + " map"
}

var fitCounts = []string{"", "One", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine"}

// fitSentences writes a page's ties, leaving out what there is nothing to say
// about. Nil means there is nothing to say at all.
func fitSentences(base, name string, kind fitKind, t pageTies, now time.Time) []fitPart {
	var tails, verbs [][]fitPart
	var after []fitPart
	for _, g := range groupPages(base, t.Pages) {
		clause := append([]fitPart{{Text: g.label + " "}}, joinNames(g.names)...)
		switch shapeOf(g.label) {
		case fitTail:
			tails = append(tails, clause)
		case fitVerb:
			verbs = append(verbs, clause)
		default:
			label := g.label
			if label == "has member" {
				label = "members"
			}
			after = append(after, fitPart{Text: labelCase(label) + ": "})
			after = append(after, joinNames(g.names)...)
			after = append(after, fitPart{Text: ". "})
		}
	}
	if len(t.Maps) > 0 {
		names := make([]fitPart, len(t.Maps))
		for i, m := range t.Maps {
			names[i] = fitPart{Text: mapWords(m.Name), Href: base + "/maps/" + m.ID}
		}
		tails = append(tails, append([]fitPart{{Text: "marked on the "}}, joinNames(names)...))
	}

	var out []fitPart
	if len(tails) > 0 {
		tails[0][0].Text = upperFirst(tails[0][0].Text)
		out = append(out, joinClauses(tails)...)
	}
	if len(verbs) > 0 {
		verbs[0][0].Text = name + " " + verbs[0][0].Text
		out = append(out, joinClauses(verbs)...)
	}
	if n := len(t.Quests); n > 0 {
		names := make([]fitPart, n)
		for i, q := range t.Quests {
			names[i] = fitPart{Text: q.Name, Href: base + "/entities/" + q.ID, Page: true}
		}
		count := strconv.Itoa(n)
		if n < len(fitCounts) {
			count = fitCounts[n]
		}
		lead := count + " quests lead here: "
		if n == 1 {
			lead = "One quest leads here: "
		}
		out = append(out, fitPart{Text: lead})
		out = append(out, joinNames(names)...)
		out = append(out, fitPart{Text: ". "})
	}
	if t.Last != nil && kind != fitHero {
		if day, form := nightDay(t.Last.Date, timeutil.DateDayLong, now); day != "" {
			href := nightlink.Href(strings.TrimPrefix(base, "/campaigns/"), t.Last.ID, t.Last.Date, false)
			out = append(out, fitPart{Text: lastWords(kind, t.Last.Away)}, fitPart{Text: day, Href: href, Date: t.Last.Date, Form: form},
				fitPart{Text: ", the night of "}, fitPart{Text: t.Last.Name, Href: href}, fitPart{Text: ". "})
		}
	}
	out = append(out, after...)
	if len(out) == 0 {
		return nil
	}
	out[len(out)-1].Text = strings.TrimRight(out[len(out)-1].Text, " ")
	return out
}

func lastWords(kind fitKind, away bool) string {
	switch {
	case kind == fitPlace && away:
		return "The party was last here on "
	case kind == fitPlace:
		return "You were last here on "
	case kind == fitPerson && away:
		return "The party last met them on "
	case kind == fitPerson:
		return "You last met on "
	}
	return "It last came up on "
}

// splitDmOnly parts the ties a player can see too from those only the DM team
// can, so an owner is never left thinking players read what they don't.
func splitDmOnly(t pageTies) (open, hidden pageTies) {
	open.Last, open.Next = t.Last, t.Next
	for _, p := range t.Pages {
		if p.DmOnly {
			hidden.Pages = append(hidden.Pages, p)
		} else {
			open.Pages = append(open.Pages, p)
		}
	}
	for _, q := range t.Quests {
		if q.DmOnly {
			hidden.Quests = append(hidden.Quests, q)
		} else {
			open.Quests = append(open.Quests, q)
		}
	}
	for _, m := range t.Maps {
		if m.DmOnly {
			hidden.Maps = append(hidden.Maps, m)
		} else {
			open.Maps = append(open.Maps, m)
		}
	}
	return open, hidden
}

// FitsInBlock draws the block for whoever is reading. With nothing to say it
// draws nothing, except a line for the people who could tie the page.
func (h *Handler) FitsInBlock(rc BlockRenderContext) templ.Component {
	if rc.CC == nil || rc.CC.Campaign == nil || rc.Entity == nil {
		return templ.NopComponent
	}
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		cc := asPlayerReader(rc.CC, viewedAsPlayer(ctx, rc.CC))
		now := time.Now()
		base := "/campaigns/" + cc.Campaign.ID
		kind := fitKindOf(rc.Entity, rc.EntityType)
		open, hidden := splitDmOnly(h.tiesOf(ctx, cc, rc.Entity.ID, rc.UserID, now))
		return blockFitsIn(
			fitSentences(base, rc.Entity.Name, kind, open, now),
			fitSentences(base, rc.Entity.Name, kind, hidden, now),
			cc.MemberRole >= campaigns.RoleScribe,
		).Render(ctx, w)
	})
}

// fitWordsOf writes a sentence. It is Go and not a template because a
// template puts a space after every run, and a name is followed by a comma.
func fitWordsOf(parts []fitPart) templ.Component {
	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		var b strings.Builder
		for _, p := range parts {
			if p.Href == "" {
				b.WriteString(templ.EscapeString(p.Text))
				continue
			}
			href, words := templ.EscapeString(string(templ.URL(p.Href))), templ.EscapeString(p.Text)
			if p.Date != "" {
				words = `<time datetime="` + templ.EscapeString(p.Date) + `" data-date="` + string(p.Form) + `">` + words + `</time>`
			}
			b.WriteString(`<a href="` + href + `"`)
			if p.Page {
				b.WriteString(` data-entity-preview="` + href + `/preview"`)
			}
			b.WriteString(`>` + words + `</a>`)
		}
		_, err := io.WriteString(w, b.String())
		return err
	})
}
