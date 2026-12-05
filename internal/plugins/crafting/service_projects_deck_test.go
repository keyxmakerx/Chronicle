package crafting

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// fakeDrawer is the campaign's decks as crafting sees them: a list to pick
// from and a pile of cards drawn in order.
type fakeDrawer struct {
	decks []Named
	cards []DrawnCard
	err   error
	drew  int
	// settled is each Settle, as "copy kept" or "copy back".
	settled []string
}

func (f *fakeDrawer) Settle(_ context.Context, _ string, _ Viewer, c *DrawnCard, kept bool) {
	f.settled = append(f.settled, c.Name+map[bool]string{true: " kept", false: " back"}[kept])
}

func (f *fakeDrawer) Decks(context.Context, string) ([]Named, error) { return f.decks, nil }

func (f *fakeDrawer) Draw(_ context.Context, _ string, _ Viewer, deckID string) (*DrawnCard, error) {
	if f.err != nil {
		return nil, f.err
	}
	f.drew++
	c := f.cards[0]
	f.cards = f.cards[1:]
	return &c, nil
}

// deckFx is the healing potion set to draw from the deck "d1".
func deckFx(cards ...DrawnCard) (*projectFx, *fakeDrawer) {
	fx := newProjectFx()
	dr := &fakeDrawer{decks: []Named{{ID: "d1", Name: "Fate deck"}}, cards: cards}
	fx.s.projects.Decks = dr
	rec := fx.repo.recipes["heal"]
	rec.RollDeck = "d1"
	fx.repo.recipes["heal"] = rec
	return fx, dr
}

func TestRollProject_DeckDrawsACardInPlaceOfTheDice(t *testing.T) {
	fx, dr := deckFx(DrawnCard{Name: "Ace of Embers", Kind: "Embers", Corner: "7"})
	pv := fx.start(t)
	fx.ready(pv.ID, 1)
	fx.dice = []int{9, 9}
	res, err := fx.roll(t, pv.ID, WorkSteady)
	if err != nil {
		t.Fatal(err)
	}
	// 7 on the card and 2 Reason; the dice are never touched.
	if res.Total != 9 || len(res.Dice) != 0 || res.Sides != 0 || len(fx.dice) != 2 || dr.drew != 1 {
		t.Fatalf("roll = %+v, dice left %v, draws %d", res, fx.dice, dr.drew)
	}
	if c := res.Card; c == nil || c.Name != "Ace of Embers" || c.Kind != "Embers" || c.Number != 7 {
		t.Fatalf("card = %+v", res.Card)
	}
	if got := termTexts(res); !strings.HasPrefix(got, "Card drawn: Ace of Embers | Reason, from Mira’s sheet") {
		t.Fatalf("terms = %q", got)
	}
	if res.Project.RollsReady != 0 || res.Project.Points != 9 || !res.Project.Draws {
		t.Fatalf("project = %+v", res.Project)
	}
}

func TestRollProject_DeckEdgeAndBaneStillApply(t *testing.T) {
	fx, _ := deckFx(DrawnCard{Name: "Nine", Corner: "9"})
	pv := fx.start(t)
	fx.ready(pv.ID, 1)
	res, err := fx.roll(t, pv.ID, WorkClean)
	if err != nil {
		t.Fatal(err)
	}
	// 9 on the card, 2 Reason, 2 for the edge.
	if res.Total != 13 {
		t.Fatalf("total = %d, want 13", res.Total)
	}
}

func TestRollProject_DeckCardWithNoNumberCountsZero(t *testing.T) {
	fx, _ := deckFx(DrawnCard{Name: "The Hermit", Kind: "Majors", Corner: "King"})
	pv := fx.start(t)
	fx.ready(pv.ID, 1)
	res, err := fx.roll(t, pv.ID, WorkSteady)
	if err != nil {
		t.Fatal(err)
	}
	if res.Total != 2 || res.Card == nil || res.Card.Number != 0 {
		t.Fatalf("roll = %+v card %+v", res, res.Card)
	}
	if !strings.Contains(strings.Join(res.Notes, " "), "has no number, so it counted 0") {
		t.Fatalf("notes = %q", res.Notes)
	}
}

func TestRollProject_DeckRefusalsKeepTheReadyRoll(t *testing.T) {
	tests := []struct {
		name  string
		setup func(fx *projectFx, dr *fakeDrawer)
		want  string
	}{
		{"empty deck that stops", func(_ *projectFx, dr *fakeDrawer) { dr.err = apperror.NewConflict("Nothing left in this deck.") }, "Nothing left in this deck."},
		{"no drawer wired", func(fx *projectFx, _ *fakeDrawer) { fx.s.projects.Decks = nil }, "card decks"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx, dr := deckFx(DrawnCard{Name: "x", Corner: "1"})
			pv := fx.start(t)
			fx.ready(pv.ID, 1)
			tt.setup(fx, dr)
			fx.dice = []int{5, 5}
			_, err := fx.roll(t, pv.ID, WorkSteady)
			if code(err) != 409 || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want a 409 saying %q", err, tt.want)
			}
			if p := fx.store.projects[pv.ID]; p.RollsReady != 1 || p.Points != 0 || p.Version != 1 {
				t.Fatalf("project after refusal = %+v", p)
			}
			if fx.store.rolls != 0 || len(fx.dice) != 2 {
				t.Fatalf("a refused roll was recorded or fell back to dice: rolls %d, dice left %v", fx.store.rolls, fx.dice)
			}
		})
	}
}

func TestRollProject_DeckDrawFailureThatIsNotPlainIsInternal(t *testing.T) {
	fx, dr := deckFx()
	pv := fx.start(t)
	fx.ready(pv.ID, 1)
	dr.err = context.DeadlineExceeded
	if _, err := fx.roll(t, pv.ID, WorkSteady); code(err) != 500 {
		t.Fatalf("err = %v, want a 500", err)
	}
}

func TestRollProject_DiceRecipeNeverTouchesTheDrawer(t *testing.T) {
	fx, dr := deckFx(DrawnCard{Name: "x", Corner: "1"})
	rec := fx.repo.recipes["heal"]
	rec.RollDeck = ""
	fx.repo.recipes["heal"] = rec
	pv := fx.start(t)
	fx.ready(pv.ID, 1)
	fx.dice = []int{3, 4}
	res, err := fx.roll(t, pv.ID, WorkSteady)
	if err != nil || dr.drew != 0 || res.Card != nil || len(res.Dice) != 2 {
		t.Fatalf("res %+v err %v draws %d", res, err, dr.drew)
	}
}

func TestRecipeDeck_SavedOnlyForADeckOfTheCampaign(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newTestService()
	in := RecipeInput{Name: "Draw", Goal: 10, RollDeck: "d1"}
	if _, err := s.CreateRecipe(ctx, "c", director, in); code(err) != 409 || !strings.Contains(err.Error(), "card decks") {
		t.Fatalf("no drawer: %v, want a 409", err)
	}
	s.projects.Decks = &fakeDrawer{decks: []Named{{ID: "d1", Name: "Fate deck"}}}
	in.RollDeck = "elsewhere"
	if _, err := s.CreateRecipe(ctx, "c", director, in); code(err) != 422 || !strings.Contains(err.Error(), "deck of this campaign") {
		t.Fatalf("unknown deck: %v, want a 422", err)
	}
	in.RollDeck = "d1"
	r, err := s.CreateRecipe(ctx, "c", director, in)
	if err != nil || r.RollDeck != "d1" {
		t.Fatalf("known deck: %+v, %v", r, err)
	}
	// Back to dice is always allowed, even with no drawer.
	s.projects.Decks = nil
	in.RollDeck, in.Version = "", r.Version
	back, err := s.UpdateRecipe(ctx, "c", r.ID, director, in)
	if err != nil || back.RollDeck != "" {
		t.Fatalf("back to dice: %+v, %v", back, err)
	}
}

func TestRecipeDeck_AKeptDeckStillSaves(t *testing.T) {
	// A deck deleted since the recipe was saved must not block an unrelated edit.
	ctx := context.Background()
	s, repo, _ := newTestService()
	s.projects.Decks = &fakeDrawer{}
	repo.recipes["r1"] = Recipe{ID: "r1", Name: "Draw", Goal: 10, RollDeck: "gone", Version: 1}
	repo.order = []string{"r1"}
	got, err := s.UpdateRecipe(ctx, "c", "r1", director, RecipeInput{Name: "Draw", Goal: 20, RollDeck: "gone", Version: 1})
	if err != nil || got.RollDeck != "gone" || got.Goal != 20 {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestPlayerViewsSayDrawsFromADeckAndNeverNameIt(t *testing.T) {
	fx, _ := deckFx(DrawnCard{Name: "Secret card", Corner: "1"})
	fx.repo.recipes["heal"] = withDeckID(fx.repo.recipes["heal"], "deck-id-1234")
	ctx := context.Background()
	pv := fx.start(t)
	block, err := fx.s.Character(ctx, "c", "mira", player)
	if err != nil {
		t.Fatal(err)
	}
	book, err := fx.s.Book(ctx, "c", player)
	if err != nil {
		t.Fatal(err)
	}
	for name, v := range map[string]any{"block": block, "book": book} {
		raw, _ := json.Marshal(v)
		if strings.Contains(string(raw), "deck-id-1234") || strings.Contains(string(raw), "rollDeck") {
			t.Fatalf("%s leaks the deck: %s", name, raw)
		}
		if !strings.Contains(string(raw), "draws from a deck + Reason") {
			t.Fatalf("%s doesn't say it draws from a deck: %s", name, raw)
		}
	}
	if !strings.HasPrefix(pv.Roll, "draws from a deck") {
		t.Fatalf("started project roll = %q", pv.Roll)
	}
}

func withDeckID(r Recipe, id string) Recipe { r.RollDeck = id; return r }

func TestCatalog_ListsTheCampaignsDecksForTheDirector(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newTestService()
	got, err := s.Catalog(ctx, "c", director)
	if err != nil || got.Decks == nil || len(got.Decks) != 0 {
		t.Fatalf("no drawer: %+v, %v", got, err)
	}
	s.projects.Decks = &fakeDrawer{decks: []Named{{ID: "d1", Name: "Fate deck"}}}
	got, err = s.Catalog(ctx, "c", director)
	if err != nil || len(got.Decks) != 1 || got.Decks[0].ID != "d1" {
		t.Fatalf("catalog decks = %+v, %v", got.Decks, err)
	}
}

// A card is used up only by a roll that was stored: a roll that loses its
// save race puts the card back in the pile, so a refused roll costs nothing.
func TestRollProject_DeckCardSettlesWithTheSave(t *testing.T) {
	fx, dr := deckFx(DrawnCard{Name: "Ace", Corner: "3"}, DrawnCard{Name: "Two", Corner: "2"})
	pv := fx.start(t)
	fx.ready(pv.ID, 2)
	fx.store.stale = 1
	if _, err := fx.roll(t, pv.ID, WorkSteady); code(err) != http.StatusConflict {
		t.Fatalf("lost race err = %v, want 409", err)
	}
	if len(dr.settled) != 1 || dr.settled[0] != "Ace back" {
		t.Fatalf("after a lost save settled %v, want the card put back", dr.settled)
	}
	res, err := fx.roll(t, pv.ID, WorkSteady)
	if err != nil {
		t.Fatal(err)
	}
	if res.Card == nil || len(dr.settled) != 2 || dr.settled[1] != "Two kept" {
		t.Fatalf("after a stored roll settled %v", dr.settled)
	}
}
