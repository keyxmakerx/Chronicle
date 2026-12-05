package decks

import (
	"strconv"

	"github.com/google/uuid"
)

// A ready-made deck starts with its look, its kinds and its cards already
// written, so a Director can play it at once and change anything later. Its
// look is not one of the starting styles: those are a fixed, signed table.

// ReadyDeck is one deck a Director can start from.
type ReadyDeck struct {
	Key, Name string
	// Line says what the deck is, in words, for the picker.
	Line  string
	look  DeckStyle
	kinds []KindDef
	cards []readyCard
}

// readyCard is one card of a ready-made deck; sign is the rune it wears.
type readyCard struct{ name, kind, sign, words string }

// Look is the ready-made deck's look with its kinds, as a new deck wears it.
func (r ReadyDeck) Look() Look {
	l := r.look.Look()
	l.Kinds = append([]KindDef(nil), r.kinds...)
	return l
}

// Count is how many cards the deck starts with.
func (r ReadyDeck) Count() int { return len(r.cards) }

// readyDecks are the ready-made decks, in the order the picker shows them.
var readyDecks = []ReadyDeck{{
	Key: "common-arcana", Name: "The Common Arcana",
	Line: "Twenty runes in four families, for omens, readings and turns of fate",
	look: DeckStyle{Border: "brass", Shape: "tall", Window: "round", Lettering: "carved", Corner: "number", Marker: "gem", Finish: "sheen",
		Pattern: "stars", Colour: "moss", Sign: "aether", Turn: "slow"},
	kinds: []KindDef{
		{Key: "ember", Name: "Ember", Colour: "rose", Sign: "ember"},
		{Key: "tide", Name: "Tide", Colour: "teal", Sign: "tide"},
		{Key: "stone", Name: "Stone", Colour: "moss", Sign: "stone"},
		{Key: "aether", Name: "Aether", Colour: "violet", Sign: "aether"},
	},
	cards: []readyCard{
		{"Kindle", "ember", "ember", "Beginnings. A small beginning with room to grow."},
		{"Flare", "ember", "flare", "Attention. A moment when something quiet becomes visible."},
		{"Temper", "ember", "temper", "Refinement. Pressure brings the useful parts into focus."},
		{"Split", "ember", "split", "Divergence. One motion takes two possible directions."},
		{"Cinder", "ember", "cinder", "Residue. Something of the first impulse remains."},
		{"Ripple", "tide", "tide", "Influence. A small motion reaches beyond its source."},
		{"Drift", "tide", "drift", "Movement. A change of course without a hard turn."},
		{"Gather", "tide", "gather", "Confluence. Separate currents meet and keep moving."},
		{"Ebb", "tide", "ebb", "Release. Space opens as a force recedes."},
		{"Deep", "tide", "deep", "Depth. The surface gives way to another layer."},
		{"Root", "stone", "stone", "Grounding. A point of contact holds through change."},
		{"Brace", "stone", "brace", "Support. Two forms share a weight."},
		{"Shelter", "stone", "shelter", "Protection. A boundary makes room for something to last."},
		{"Keystone", "stone", "keystone", "Dependence. One piece carries more than its own weight."},
		{"Summit", "stone", "summit", "Resolve. An effort comes to a point."},
		{"Thread", "aether", "aether", "Continuity. A fine connection can be followed."},
		{"Knot", "aether", "knot", "Entanglement. Several paths hold each other in place."},
		{"Mirror", "aether", "mirror", "Reflection. One form makes another easier to see."},
		{"Oath", "aether", "oath", "Commitment. An intention gains weight through connection."},
		{"Return", "aether", "return", "Renewal. A repeated path arrives differently."},
	},
}}

// ReadyDecks returns the ready-made decks in picker order. The slice is a copy.
func ReadyDecks() []ReadyDeck { return append([]ReadyDeck(nil), readyDecks...) }

func readyByKey(key string) (ReadyDeck, bool) {
	for _, r := range readyDecks {
		if r.Key == key {
			return r, true
		}
	}
	return ReadyDeck{}, false
}

// fromReady fills the new deck with a ready-made deck's look, kinds and cards,
// one copy each, numbered in order in the corner. Every card goes through the
// same check as one made by hand.
func fromReady(campaignID, key string, d *Deck) ([]Card, FromReport, error) {
	var rep FromReport
	r, ok := readyByKey(key)
	if !ok {
		return nil, rep, errNotFound("ready-made deck")
	}
	d.Settings = defaultSettings(d.Kind)
	d.Look = r.Look()
	cards := make([]Card, 0, len(r.cards))
	for i, rc := range r.cards {
		c := Card{ID: uuid.NewString(), DeckID: d.ID, CampaignID: campaignID, Name: rc.name, KindKey: rc.kind, Sign: rc.sign, Words: rc.words, Copies: 1, Corner: strconv.Itoa(i + 1)}
		if err := checkCard(*d, &c); err != nil {
			return nil, rep, apperrorInternal(err)
		}
		cards = append(cards, c)
	}
	return cards, rep, nil
}
