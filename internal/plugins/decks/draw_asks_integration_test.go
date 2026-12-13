package decks

// Asks to draw on the real database: one open ask per deck and player, an
// asked draw uses the ask up in its own transaction, and a take-back racing
// the draw leaves exactly one winner. Skips without CHRONICLE_TEST_DB_DSN.

import (
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
)

func TestIntegration_DrawAsks(t *testing.T) {
	fx := newDBFixture(t)
	d := fx.deck(t, "Omens")
	fx.card(t, d, "A", 5)
	ask := func() DrawAsk {
		a := DrawAsk{ID: uuid.NewString(), CampaignID: fx.campaign, DeckID: d.ID, UserID: fx.tam, HeroID: fx.hero, AskedBy: fx.owner}
		if err := fx.repo.PutAsk(fx.ctx, a); err != nil {
			t.Fatal(err)
		}
		return a
	}
	first := ask()
	second := ask()
	list, err := fx.repo.ListAsks(fx.ctx, fx.campaign, d.ID)
	if err != nil || len(list) != 1 || list[0].ID != second.ID || list[0].HeroID != fx.hero {
		t.Fatalf("asking again replaces the ask: %+v %v", list, err)
	}
	mine, err := fx.repo.AsksForUser(fx.ctx, fx.campaign, fx.tam)
	if err != nil || len(mine) != 1 {
		t.Fatalf("the player's asks: %+v %v", mine, err)
	}
	all, err := fx.repo.CampaignAsks(fx.ctx, fx.campaign)
	if err != nil || len(all) != 1 {
		t.Fatalf("the campaign's asks: %+v %v", all, err)
	}

	// A draw on the replaced ask's id is refused and moves nothing.
	plan := drawPlan(fx, d, Place{Zone: ZoneHand, HolderEntityID: fx.hero})
	plan.AskID, plan.DealtBy = first.ID, fx.tam
	if _, err := fx.draw1(plan); !errors.Is(err, errAskGone) {
		t.Fatalf("a draw on a replaced ask: %v", err)
	}
	if z := fx.zones(t, d); z.Pile != 5 {
		t.Fatalf("a refused asked draw moved a card: %+v", z)
	}

	// The take-back races the draw: exactly one wins.
	var wg sync.WaitGroup
	var drawErr error
	var gone bool
	start := make(chan struct{})
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		p := drawPlan(fx, d, Place{Zone: ZoneHand, HolderEntityID: fx.hero})
		p.AskID, p.DealtBy = second.ID, fx.tam
		_, drawErr = fx.draw1(p)
	}()
	go func() {
		defer wg.Done()
		<-start
		gone, _ = fx.repo.DeleteAsk(fx.ctx, fx.campaign, d.ID, fx.tam)
	}()
	close(start)
	wg.Wait()
	drew := drawErr == nil
	if drew == gone {
		t.Fatalf("draw err %v, take-back %v: exactly one must win", drawErr, gone)
	}
	if drew != (fx.zones(t, d).Pile == 4) {
		t.Errorf("the pile does not match who won: %+v", fx.zones(t, d))
	}
	if left, _ := fx.repo.ListAsks(fx.ctx, fx.campaign, d.ID); len(left) != 0 {
		t.Errorf("the ask is still open: %+v", left)
	}

	// The description is stored and read back, and deleting the deck takes its asks.
	d.Description = "What the omens say"
	d.Version = 1
	if ok, err := fx.repo.UpdateDeck(fx.ctx, d, 1, PickChange{}); err != nil || !ok {
		t.Fatalf("update: %v %v", ok, err)
	}
	got, _, _ := fx.repo.GetDeck(fx.ctx, fx.campaign, d.ID)
	if got.Description != "What the omens say" {
		t.Errorf("description %q", got.Description)
	}
	ask()
	if err := fx.repo.DeleteDeck(fx.ctx, fx.campaign, d.ID); err != nil {
		t.Fatal(err)
	}
	if left, _ := fx.repo.CampaignAsks(fx.ctx, fx.campaign); len(left) != 0 {
		t.Errorf("a deleted deck's asks remain: %+v", left)
	}
}
