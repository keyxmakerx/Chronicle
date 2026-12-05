package records

import (
	"context"
	"strings"
	"testing"
)

// A recipe's roll may draw from a card deck: draws_from names the deck,
// `none` goes back to dice, an update without it keeps the deck, and the
// recipe's block writes it back so it round-trips.
func TestRecipeKind_DrawsFromADeck(t *testing.T) {
	ctx := context.Background()
	f := newFakeCrafting()
	f.c.Decks = []CraftNamed{{ID: "d-omens", Name: "Omens"}, {ID: "d-runes", Name: "Rune deck"}}
	k := RecipeKind{Svc: f}

	p := k.Plan(ctx, camp, owner, craftRec("recipe", ActionUpdate, "Healing potion", map[string]any{"draws_from": "omens"}))
	if p.Error != "" || !strings.Contains(p.Summary, "draws from Omens + Reason") {
		t.Fatalf("plan = %+v", p)
	}
	if p := k.Plan(ctx, camp, owner, craftRec("recipe", ActionUpdate, "Healing potion", map[string]any{"draws_from": "Tarot"})); !strings.Contains(p.Error, "no deck called \"Tarot\"; the decks are Omens, Rune deck") {
		t.Errorf("an unknown deck: %+v", p)
	}
	if err := k.Apply(ctx, camp, owner, craftRec("recipe", ActionUpdate, "Healing potion", map[string]any{"draws_from": "Rune deck"})); err != nil {
		t.Fatal(err)
	}
	if got := f.saved[len(f.saved)-1].Deck; got != "d-runes" {
		t.Fatalf("saved deck %q", got)
	}

	f.c.Recipes[0].Deck = "d-runes"
	if err := k.Apply(ctx, camp, owner, craftRec("recipe", ActionUpdate, "Healing potion", map[string]any{"goal": 40})); err != nil {
		t.Fatal(err)
	}
	if got := f.saved[len(f.saved)-1].Deck; got != "d-runes" {
		t.Errorf("an update without draws_from dropped the deck: %q", got)
	}
	if err := k.Apply(ctx, camp, owner, craftRec("recipe", ActionUpdate, "Healing potion", map[string]any{"draws_from": "none"})); err != nil {
		t.Fatal(err)
	}
	if got := f.saved[len(f.saved)-1].Deck; got != "" {
		t.Errorf("none kept the deck: %q", got)
	}

	c, _ := f.Read(ctx, camp, owner)
	block := recipeBlock(c, c.Recipes[0])
	if !strings.Contains(block, "draws_from: Rune deck\n") && !strings.Contains(block, "draws_from: \"Rune deck\"\n") {
		t.Fatalf("the block does not write the deck:\n%s", block)
	}
	in, _, err := k.input(c, blockRecord(t, block, ActionUpdate), &c.Recipes[0])
	if err != nil || in.Deck != "d-runes" {
		t.Fatalf("the block read back deck %q, %v", in.Deck, err)
	}

	f.c.Decks = nil
	if p := k.Plan(ctx, camp, owner, craftRec("recipe", ActionUpdate, "Healing potion", map[string]any{"draws_from": "Omens"})); !strings.Contains(p.Error, "has no card decks") {
		t.Errorf("no decks: %+v", p)
	}
}
