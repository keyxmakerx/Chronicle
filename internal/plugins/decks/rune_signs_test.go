package decks

import (
	"strings"
	"testing"
)

// Every rune has a drawing and a name, no two runes share a drawing, and the
// sixteen drawn here are not also kind signs, so a key can't mean two shapes.
func TestRunesAreDrawnNamedAndDistinct(t *testing.T) {
	if len(runeValues) != 20 {
		t.Fatalf("%d runes, want the Engraved set's 20", len(runeValues))
	}
	drawn := map[string]string{}
	for _, r := range runeValues {
		d, ok := signPath(r)
		if !ok || d == "" {
			t.Errorf("rune %q has no drawing", r)
		}
		if other, dup := drawn[d]; dup {
			t.Errorf("runes %q and %q share a drawing", r, other)
		}
		drawn[d] = r
		if runeNames[r] == "" {
			t.Errorf("rune %q has no name", r)
		}
	}
	for k := range runeSignPath {
		if _, both := kindSignPath[k]; both {
			t.Errorf("%q is drawn twice, as a kind sign and a rune", k)
		}
	}
	if len(runeNames) != len(runeValues) || len(runeSignPath) != 16 {
		t.Errorf("tables out of step: %d names, %d drawn here", len(runeNames), len(runeSignPath))
	}
}

// A card's rune is one of the runes or empty; anything else is refused.
func TestCheckCardRune(t *testing.T) {
	d := Deck{Look: defaultLook()}
	for _, tc := range []struct {
		sign string
		ok   bool
	}{{"", true}, {"flare", true}, {"ember", true}, {"return", true}, {"round", false}, {"Flare", false}, {"<svg>", false}} {
		c := Card{Name: "A card", Copies: 1, Sign: tc.sign}
		err := checkCard(d, &c)
		if (err == nil) != tc.ok {
			t.Errorf("sign %q: err = %v, want ok %v", tc.sign, err, tc.ok)
		}
	}
}

// A card keeps its rune through an edit that does not name one, takes a new
// one, and goes back to its kind's sign with "".
func TestUpdateCardRune(t *testing.T) {
	fx := newFixture(t)
	deck := fx.deck("Omens", KindEvent, nil)
	id := fx.card(deck, CreateCardInput{Name: "Flare", Sign: "flare"})
	stored := func() string { return fx.repo.cards[id].Sign }
	if stored() != "flare" {
		t.Fatalf("made with %q", stored())
	}
	_, err := fx.svc.UpdateCard(bg, camp, deck, id, fx.dir, UpdateCardInput{Words: patchOf("Attention.")})
	fx.must(err)
	if stored() != "flare" {
		t.Errorf("an edit without a rune changed it to %q", stored())
	}
	_, err = fx.svc.UpdateCard(bg, camp, deck, id, fx.dir, UpdateCardInput{Sign: patchOf("knot")})
	fx.must(err)
	if stored() != "knot" {
		t.Errorf("after choosing knot: %q", stored())
	}
	if _, err := fx.svc.UpdateCard(bg, camp, deck, id, fx.dir, UpdateCardInput{Sign: patchOf("nope")}); err == nil || !strings.Contains(err.Error(), "rune") {
		t.Errorf("an unknown rune: err = %v", err)
	}
	_, err = fx.svc.UpdateCard(bg, camp, deck, id, fx.dir, UpdateCardInput{Sign: patchOf("")})
	fx.must(err)
	if stored() != "" {
		t.Errorf("back to the kind's sign: %q", stored())
	}
}

// A face-up card with a rune draws the rune, large, in its window; one without
// draws its kind's sign as before.
func TestCardWindowDrawsTheRune(t *testing.T) {
	l := proofLook(nil)
	f := proofFace("k-violet", "1", false)
	plain := renderToString(t, CardView(l, FaceUp(f, ""), CardOpts{Size: SizeHand}))
	if strings.Contains(plain, "dk-rune") {
		t.Error("a card without a rune drew one")
	}
	f.Sign = "knot"
	out := renderToString(t, CardView(l, FaceUp(f, ""), CardOpts{Size: SizeHand}))
	if !strings.Contains(out, `class="dk-sg dk-rune"`) || !strings.Contains(out, runeSignPath["knot"]) {
		t.Error("a card with the knot rune does not draw it")
	}
}
