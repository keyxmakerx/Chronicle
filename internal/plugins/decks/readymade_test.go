package decks

import "testing"

// Every ready-made deck's look, kinds and cards pass the same checks as a deck
// and cards made by hand, so taking one can never be refused halfway.
func TestReadyDecksPassTheirOwnChecks(t *testing.T) {
	for _, r := range ReadyDecks() {
		d := Deck{ID: "d", CampaignID: "c", Kind: KindParty}
		cards, _, err := fromReady("c", r.Key, &d)
		if err != nil {
			t.Fatalf("%s: %v", r.Key, err)
		}
		if len(cards) != r.Count() || len(cards) > MaxCardsPerDeck {
			t.Fatalf("%s: %d cards", r.Key, len(cards))
		}
		if _, err := checkKinds(d.Look.Kinds); err != nil {
			t.Errorf("%s: kinds refused: %v", r.Key, err)
		}
		if _, err := applyLook(defaultLook(), ptr2(r.look.LookInput())); err != nil {
			t.Errorf("%s: look refused: %v", r.Key, err)
		}
		seen, signs := map[string]bool{}, map[string]string{}
		for _, c := range cards {
			if seen[nameKey(c.Name)] {
				t.Errorf("%s: two cards named %q", r.Key, c.Name)
			}
			seen[nameKey(c.Name)] = true
			if _, ok := kindOf(d.Look, c.KindKey); !ok {
				t.Errorf("%s: %q has kind %q the look does not list", r.Key, c.Name, c.KindKey)
			}
			if c.Sign != "" && signs[c.Sign] != "" {
				t.Errorf("%s: %q and %q wear the same rune", r.Key, c.Name, signs[c.Sign])
			}
			signs[c.Sign] = c.Name
		}
	}
	// The Common Arcana is the Engraved set: every card wears its own rune.
	d := Deck{ID: "d", CampaignID: "c", Kind: KindParty}
	cards, _, _ := fromReady("c", "common-arcana", &d)
	for _, c := range cards {
		if c.Sign == "" {
			t.Errorf("common-arcana: %q has no rune", c.Name)
		}
	}
	if _, _, err := fromReady("c", "no-such-deck", &Deck{}); err == nil {
		t.Error("an unknown ready-made deck is refused")
	}
}
