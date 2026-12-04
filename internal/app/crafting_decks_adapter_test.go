package app

import (
	"context"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/crafting"
	"github.com/keyxmakerx/chronicle/internal/plugins/decks"
)

// fakeDeckSvc answers only what the adapter calls; any other method panics
// on the nil embedded interface, which would show the adapter reaching for
// more than it should.
type fakeDeckSvc struct {
	decks.Service
	deck   decks.DirectorDeck
	err    error
	asked  decks.Viewer
	drawIn decks.DrawInput
	// spent is each Act the adapter made, as "deck/copy verb"; spendErr is
	// what a spend answers.
	spent    []string
	spendBy  decks.Viewer
	spendErr error
}

func (f *fakeDeckSvc) Act(_ context.Context, _, deckID, copyID, verb string, v decks.Viewer, _ decks.ActInput) (*decks.ActionResult, error) {
	f.spent = append(f.spent, deckID+"/"+copyID+" "+verb)
	f.spendBy = v
	return nil, f.spendErr
}

func (f *fakeDeckSvc) List(context.Context, string, decks.Viewer) (decks.DeckListView, error) {
	return decks.DirectorList{Decks: []decks.DirectorDeck{{ID: "d1", Name: "Fate deck"}}}, nil
}

func (f *fakeDeckSvc) Draw(_ context.Context, _, _ string, v decks.Viewer, in decks.DrawInput) (*decks.ActionResult, error) {
	f.asked, f.drawIn = v, in
	if f.err != nil {
		return nil, f.err
	}
	return &decks.ActionResult{CopyIDs: []string{"copy1"}, Deck: f.deck}, nil
}

func TestCraftingDeckAdapter_DrawsAsTheDirectorAndReadsTheCard(t *testing.T) {
	svc := &fakeDeckSvc{deck: decks.DirectorDeck{
		Name:   "Fate deck",
		Look:   decks.Look{Kinds: []decks.KindDef{{Key: "ember", Name: "Embers"}}},
		Cards:  []decks.DirectorCard{{ID: "k1", Name: "Other"}, {ID: "k2", Name: "Ace", KindKey: "ember", Corner: "7"}},
		Copies: []decks.DirectorCopy{{ID: "copy1", CardID: "k2"}},
	}}
	a := &craftingDeckAdapter{svc: svc}
	got, err := a.Draw(context.Background(), "c", crafting.Viewer{UserID: "player"}, "d1")
	if err != nil {
		t.Fatal(err)
	}
	face := got.Face
	got.Face = ""
	if *got != (crafting.DrawnCard{Name: "Ace", Kind: "Embers", Corner: "7", Deck: "Fate deck", DeckID: "d1", CopyID: "copy1"}) {
		t.Fatalf("card = %+v", got)
	}
	// The block turns the deck's own card over: a face-down card with the
	// face in its template, and no picture address to fetch.
	for _, want := range []string{`class="dk-project-draw"`, `data-state="down"`, `class="dk-face-tpl"`, `Ace`} {
		if !strings.Contains(face, want) {
			t.Fatalf("face lacks %q: %s", want, face)
		}
	}
	if strings.Contains(face, "Fate deck") {
		t.Fatalf("face names the deck to the player: %s", face)
	}
	if strings.Contains(face, "/media/") {
		t.Fatalf("face carries a picture address: %s", face)
	}
	if !svc.asked.Director || svc.drawIn.Count != 1 || svc.drawIn.HeroID != "" {
		t.Fatalf("draw was %+v as %+v, want one card as the Director", svc.drawIn, svc.asked)
	}
	list, err := a.Decks(context.Background(), "c")
	if err != nil || len(list) != 1 || list[0].ID != "d1" {
		t.Fatalf("decks = %+v, %v", list, err)
	}
}

func TestCraftingDeckAdapter_Refusals(t *testing.T) {
	off := func(context.Context, string) bool { return false }
	tests := []struct {
		name string
		a    *craftingDeckAdapter
		want int
	}{
		{"add-on off", &craftingDeckAdapter{svc: &fakeDeckSvc{}, enabled: off}, 409},
		{"deck gone", &craftingDeckAdapter{svc: &fakeDeckSvc{err: apperror.NewNotFound("deck not found")}}, 409},
		{"empty deck that stops", &craftingDeckAdapter{svc: &fakeDeckSvc{err: apperror.NewConflict("Nothing left in this deck.")}}, 409},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := tt.a.Draw(context.Background(), "c", crafting.Viewer{}, "d1"); apperror.SafeCode(err) != tt.want {
				t.Fatalf("err = %v, want %d", err, tt.want)
			}
		})
	}
	if list, err := (&craftingDeckAdapter{svc: &fakeDeckSvc{}, enabled: off}).Decks(context.Background(), "c"); err != nil || len(list) != 0 {
		t.Fatalf("decks while off = %+v, %v", list, err)
	}
}

// The draw itself uses up nothing: Settle afterwards spends the copy by the
// deck's fate when the roll was stored, or puts it back when it wasn't,
// always as the Director.
func TestCraftingDeckAdapter_SettlesTheDrawnCopy(t *testing.T) {
	deck := decks.DirectorDeck{
		Name:   "Fate deck",
		Cards:  []decks.DirectorCard{{ID: "k1", Name: "Ace", Corner: "7"}},
		Copies: []decks.DirectorCopy{{ID: "copy1", CardID: "k1"}},
	}
	ctx := context.Background()
	svc := &fakeDeckSvc{deck: deck}
	a := &craftingDeckAdapter{svc: svc}
	got, err := a.Draw(ctx, "c", crafting.Viewer{UserID: "player"}, "d1")
	if err != nil {
		t.Fatal(err)
	}
	if len(svc.spent) != 0 || got.DeckID != "d1" || got.CopyID != "copy1" {
		t.Fatalf("draw acted %v, card %+v", svc.spent, got)
	}
	a.Settle(ctx, "c", crafting.Viewer{UserID: "player"}, got, true)
	a.Settle(ctx, "c", crafting.Viewer{UserID: "player"}, got, false)
	if len(svc.spent) != 2 || svc.spent[0] != "d1/copy1 spend" || svc.spent[1] != "d1/copy1 put-back" || !svc.spendBy.Director {
		t.Fatalf("settled %v by %+v", svc.spent, svc.spendBy)
	}
	// A failed settle is only logged; nothing to return.
	svc.spendErr = apperror.NewConflict("that card is not in the shown spot")
	a.Settle(ctx, "c", crafting.Viewer{}, got, true)
	// Switched off, or no copy, it does nothing.
	off := &craftingDeckAdapter{svc: svc, enabled: func(context.Context, string) bool { return false }}
	off.Settle(ctx, "c", crafting.Viewer{}, got, true)
	a.Settle(ctx, "c", crafting.Viewer{}, &crafting.DrawnCard{}, true)
	if len(svc.spent) != 3 {
		t.Fatalf("settled %v, want only the one failed spend more", svc.spent)
	}
}

// A draw that is refused stores nothing, so there is nothing to put away.
func TestCraftingDeckAdapter_NoFateWhenTheDrawIsRefused(t *testing.T) {
	svc := &fakeDeckSvc{err: apperror.NewConflict("Nothing left in this deck.")}
	if _, err := (&craftingDeckAdapter{svc: svc}).Draw(context.Background(), "c", crafting.Viewer{}, "d1"); err == nil {
		t.Fatal("want a refusal")
	}
	if len(svc.spent) != 0 {
		t.Fatalf("spent %v after a refused draw", svc.spent)
	}
}
