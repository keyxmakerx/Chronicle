package crafting

import (
	"context"
	"testing"
)

// An AI recipe sets its deck only when it says one, keeps a stored deck when
// it says nothing, and is held to the campaign's own decks as the editor is.
func TestSaveAIRecipe_RollDeck(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newTestService()
	s.projects.Decks = &fakeDrawer{decks: []Named{{ID: "d1", Name: "Fate deck"}}}
	deck, other, dice := "d1", "elsewhere", ""

	in := AIRecipe{Name: "Draw", Goal: 10, RollDeck: &other}
	if _, err := s.SaveAIRecipe(ctx, "c", director, in, true); code(err) != 422 {
		t.Fatalf("another campaign's deck: %v, want a 422", err)
	}
	in.RollDeck = &deck
	r, err := s.SaveAIRecipe(ctx, "c", director, in, false)
	if err != nil || r.RollDeck != "d1" {
		t.Fatalf("made with a deck: %+v, %v", r, err)
	}
	kept, err := s.SaveAIRecipe(ctx, "c", director, AIRecipe{ID: r.ID, Name: "Draw", Goal: 20}, false)
	if err != nil || kept.RollDeck != "d1" || kept.Goal != 20 {
		t.Fatalf("an edit saying nothing of the deck: %+v, %v", kept, err)
	}
	back, err := s.SaveAIRecipe(ctx, "c", director, AIRecipe{ID: r.ID, Name: "Draw", Goal: 20, RollDeck: &dice}, false)
	if err != nil || back.RollDeck != "" {
		t.Fatalf("back to dice: %+v, %v", back, err)
	}
}
