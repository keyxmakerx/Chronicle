package decks

import (
	"context"
	"strings"
	"testing"
)

// A fate card opened from the hand says what it bends and has no Play button,
// only the quiet line that points at the Table; any other card keeps its Play.
func TestOpenedFateCardHasNoPlayButton(t *testing.T) {
	render := func(f Face, canPlay bool) string {
		c := &OpenedCard{DeckID: "d1", DeckName: "Fate", InHand: true, CanPlay: canPlay, Copy: PlayerCopy{ID: "c1", DeckID: "d1", FaceUp: true, Face: &f}}
		var b strings.Builder
		if err := HandOpened(openedPage{CampaignID: "camp", Card: c}).Render(context.Background(), &b); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	edge := render(Face{Name: "Steady hand", Effects: []Effect{{Kind: EffectBend, How: BendEdge}}}, true)
	// The note is a quiet word that opens the Table, not text that goes nowhere.
	for _, want := range []string{`<button type="button" class="dkh-word" data-dkh-fatenote data-dkh-totable>Play this on a roll from the Table</button>`, "Bends a roll: turns a bane into an edge."} {
		if !strings.Contains(edge, want) {
			t.Errorf("an edge card lacks %q", want)
		}
	}
	if strings.Contains(edge, `data-dkh-act="play"`) || strings.Contains(edge, "Play it") {
		t.Error("a fate card still offers a Play button")
	}
	if !strings.Contains(edge, "Keep it") {
		t.Error("the close control went with the Play button")
	}
	if got := render(Face{Name: "Grit", Effects: []Effect{{Kind: EffectBend, How: BendReroll}}}, true); !strings.Contains(got, "rolls one die again and keeps the better.") {
		t.Error("a reroll card does not say what it bends")
	}
	// Someone who cannot play the card is told nothing about playing it.
	if got := render(Face{Name: "Steady hand", Effects: []Effect{{Kind: EffectBend, How: BendEdge}}}, false); strings.Contains(got, "Play this on a roll") {
		t.Error("a viewer who cannot play it is told to play it")
	}
	plain := render(Face{Name: "Second wind", Effects: []Effect{{Kind: EffectNumber, Field: "stamina", By: 5}}}, true)
	if !strings.Contains(plain, `data-dkh-act="play"`) || strings.Contains(plain, "Play this on a roll") || strings.Contains(plain, "Bends a roll") {
		t.Error("a card that is not a fate card changed")
	}
}
