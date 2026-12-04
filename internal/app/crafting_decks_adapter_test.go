package app

import (
	"context"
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
		Look:   decks.Look{Kinds: []decks.KindDef{{Key: "ember", Name: "Embers"}}},
		Cards:  []decks.DirectorCard{{ID: "k1", Name: "Other"}, {ID: "k2", Name: "Ace", KindKey: "ember", Corner: "7"}},
		Copies: []decks.DirectorCopy{{ID: "copy1", CardID: "k2"}},
	}}
	a := &craftingDeckAdapter{svc: svc}
	got, err := a.Draw(context.Background(), "c", crafting.Viewer{UserID: "player"}, "d1")
	if err != nil {
		t.Fatal(err)
	}
	if *got != (crafting.DrawnCard{Name: "Ace", Kind: "Embers", Corner: "7"}) {
		t.Fatalf("card = %+v", got)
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
