package decks

import (
	"encoding/json"
	"strconv"
	"strings"
)

// deckRow is a deck as the Decks page lists it: who it is for, in words, and
// the hover card's content.
type deckRow struct {
	Deck DirectorDeck
	For  string
	// Peek is the hover card's content as JSON for Chronicle.hovercard.
	Peek string
}

// deckRows names each deck's hero and players from the roster. A hero or
// player the roster does not hold (a page since deleted) is not named.
func deckRows(campaignID string, ds []DirectorDeck, ro Roster) []deckRow {
	heroes := map[string]string{}
	for _, h := range ro.Heroes {
		heroes[h.ID] = h.Name
	}
	people := map[string]string{}
	for _, m := range ro.Members {
		people[m.UserID] = m.Name
	}
	out := make([]deckRow, 0, len(ds))
	for _, d := range ds {
		r := deckRow{Deck: d, For: forShort(d, heroes)}
		r.Peek = deckPeek(campaignID, d, r.For, people)
		out = append(out, r)
	}
	return out
}

// forShort says who a deck is for in a few words, for the deck's box.
func forShort(d DirectorDeck, heroes map[string]string) string {
	switch d.Kind {
	case KindHero:
		if n := heroes[d.HolderEntityID]; n != "" {
			return "For " + n
		}
		return "A hero's deck"
	case KindParty:
		return "For the party"
	}
	return "Events"
}

func zoneTotal(n ZoneCounts) int { return n.Pile + n.Shown + n.Hand + n.Play + n.Used + n.Gone }

// whereWords says where a deck's cards are, leaving out the empty places.
func whereWords(n ZoneCounts) string {
	parts := []string{strconv.Itoa(n.Pile) + " in the pile"}
	for _, z := range []struct {
		n    int
		what string
	}{{n.Shown, " shown"}, {n.Hand, " in hands"}, {n.Play, " in play"}, {n.Used, " used"}, {n.Gone, " out of the game"}} {
		if z.n > 0 {
			parts = append(parts, strconv.Itoa(z.n)+z.what)
		}
	}
	return strings.Join(parts, " · ")
}

// drawerWords says who draws from a deck: the Directors, or the chosen
// players with any draws they have left.
func drawerWords(d DirectorDeck, people map[string]string) string {
	if d.Settings.Draws != "players" || len(d.Players) == 0 {
		return "Only Directors"
	}
	var names []string
	for _, p := range d.Players {
		n := people[p.UserID]
		if n == "" {
			continue
		}
		if p.DrawsLeft != nil {
			n += " (" + strconv.Itoa(*p.DrawsLeft) + " left)"
		}
		names = append(names, n)
	}
	if len(names) == 0 {
		return "Only Directors"
	}
	return "Directors, " + strings.Join(names, ", ")
}

// deckPeek is the hover card for a deck's box: who it is for, how many cards
// and where they are, who draws, and the rules a Director most often checks.
func deckPeek(campaignID string, d DirectorDeck, forWho string, people map[string]string) string {
	s := d.Settings
	var rules []string
	for _, w := range []string{say(aiFateWords, s.Fate), say(arrivesWords, s.Arrives), say(emptyWords, s.Empty)} {
		if w != "" {
			rules = append(rules, strings.ToUpper(w[:1])+w[1:]+".")
		}
	}
	text := strings.Join(rules, " ")
	// The Director's own line on what the deck is for comes before the rules.
	if d.Description != "" {
		text = strings.TrimSpace(sentence(d.Description) + " " + text)
	}
	var facts [][2]string
	if strings.HasPrefix(forWho, "For ") {
		facts = append(facts, [2]string{"For", strings.TrimPrefix(forWho, "For ")})
	}
	facts = append(facts,
		[2]string{"Cards", strconv.Itoa(zoneTotal(d.Counts))},
		[2]string{"Where", whereWords(d.Counts)},
		[2]string{"Who draws", drawerWords(d, people)},
	)
	content := map[string]any{
		"kind":  kindWords(d.Kind),
		"title": d.Name,
		"facts": facts,
		"text":  text,
		"link":  map[string]string{"href": "/campaigns/" + campaignID + "/decks/workshop/" + d.ID, "label": "Open the deck"},
	}
	b, err := json.Marshal(content)
	if err != nil {
		return ""
	}
	return string(b)
}

// sentence ends a line with a full stop when it has no closing mark.
func sentence(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || strings.ContainsAny(s[len(s)-1:], ".!?") {
		return s
	}
	return s + "."
}
