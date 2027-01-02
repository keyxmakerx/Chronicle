package decks

import (
	"net/http"
	"testing"
)

// peekWorld is a card lying face down in Tam's hand, from a deck that lets
// players peek.
func peekWorld(t *testing.T, peek bool) (fx *fixture, deck, card, id string) {
	t.Helper()
	fx = newFixture(t)
	deck = fx.deck("Omens", KindEvent, &SettingsInput{Arrives: ptr("down"), OthersSee: ptr("face"), Peek: &peek})
	card = fx.card(deck, CreateCardInput{Name: "The Bell", Picture: "pic-bell"})
	_, err := fx.svc.DealCard(bg, camp, deck, fx.dir, DealCardInput{CardID: card, To: "hand", HeroID: "h-tam"})
	fx.must(err)
	return fx, deck, card, fx.copiesOf(card)[0]
}

func offeredPeek(t *testing.T, fx *fixture, v Viewer) bool {
	t.Helper()
	hv, err := fx.svc.Hand(bg, camp, v)
	fx.must(err)
	return len(hv.Mine) > 0 && len(hv.Mine[0].Hand) > 0 && hv.Mine[0].Hand[0].Peek
}

func TestPeekIsOffUntilADirectorTurnsItOnAndNeverInOneRoom(t *testing.T) {
	if s := defaultSettings(KindEvent); s.Peek || s.ShowAll {
		t.Fatal("a new deck lets players peek, or their Show reach everyone")
	}
	fx, deck, _, id := peekWorld(t, false)
	if offeredPeek(t, fx, fx.tam) {
		t.Error("a deck that does not allow it offers a peek")
	}
	_, err := fx.svc.Peek(bg, camp, deck, id, fx.tam)
	if got := code(err); got != http.StatusForbidden {
		t.Errorf("a peek the deck does not allow answered %d", got)
	}

	fx, deck, _, id = peekWorld(t, true)
	if !offeredPeek(t, fx, fx.tam) {
		t.Error("a deck that allows it offers no peek")
	}
	if err := fx.svc.SetSameRoom(bg, camp, fx.tam, true); err == nil {
		t.Error("a player said where everyone plays")
	}
	fx.must(fx.svc.SetSameRoom(bg, camp, fx.dir, true))
	if offeredPeek(t, fx, fx.tam) {
		t.Error("a peek is offered while everyone is in one room")
	}
	if _, err := fx.svc.Peek(bg, camp, deck, id, fx.tam); code(err) != http.StatusForbidden {
		t.Errorf("a peek in one room answered %v", err)
	}
	if fx.copy(id).PeekedAt != nil {
		t.Error("a refused peek was noted as one")
	}
}

// A peek shows the holder the face and nobody else anything: the card stays
// face down, and its picture opens to the holder from the look and closes when
// the look no longer counts.
func TestPeekIsTheHoldersAloneAndTheDirectorKnows(t *testing.T) {
	fx, deck, card, id := peekWorld(t, true)
	if fx.seen(fx.tam, "pic-bell") {
		t.Fatal("the picture is open before anyone looked")
	}
	for _, other := range []Viewer{fx.ilse, fx.scribe, fx.dir} {
		if _, err := fx.svc.Peek(bg, camp, deck, id, other); code(err) != http.StatusNotFound {
			t.Errorf("%s peeked at Tam's card: %v", other.UserID, err)
		}
	}
	got, err := fx.svc.Peek(bg, camp, deck, id, fx.tam)
	fx.must(err)
	if got.Copy.Face == nil || got.Copy.Face.Name != "The Bell" || !got.Peeked || got.CanPlay || got.CanShow {
		t.Fatalf("peek: %+v", got)
	}
	if fx.copy(id).FaceUp || fx.reads(fx.tam, "The Bell") || fx.reads(fx.ilse, "The Bell") {
		t.Error("a peek turned the card over")
	}
	if !fx.seen(fx.tam, "pic-bell") || fx.seen(fx.ilse, "pic-bell") {
		t.Error("the picture must open to the one who looked, and nobody else")
	}
	sv, err := fx.svc.Screen(bg, camp, fx.dir)
	fx.must(err)
	if len(sv.Out) != 1 || sv.Out[0].Cards[0].Status != sv.Out[0].Hero.Name+" peeked and left it face down" || !sv.Peeks {
		t.Errorf("the Director is told %+v", sv.Out)
	}

	fx.must(fx.svc.SetSameRoom(bg, camp, fx.dir, true))
	if fx.seen(fx.tam, "pic-bell") {
		t.Error("the picture stays open when peeking is no longer offered")
	}
	fx.must(fx.svc.SetSameRoom(bg, camp, fx.dir, false))
	_, err = fx.svc.Act(bg, camp, deck, id, verbTakeBack, fx.dir, ActInput{})
	fx.must(err)
	_, err = fx.svc.DealCard(bg, camp, deck, fx.dir, DealCardInput{CardID: card, To: "hand", HeroID: "h-tam"})
	fx.must(err)
	if fx.seen(fx.tam, "pic-bell") || fx.copy(fx.copiesOf(card)[0]).PeekedAt != nil {
		t.Error("an old look opens the card when it is dealt again")
	}
}

func TestThePartysHandIsNotPeekedAt(t *testing.T) {
	fx := newFixture(t)
	yes := true
	party := fx.deck("Party", KindParty, &SettingsInput{Peek: &yes})
	c := fx.copiesOf(fx.card(party, CreateCardInput{Name: "P"}))[0]
	fx.place(c, ZoneHand, "", false)
	if _, err := fx.svc.Peek(bg, camp, party, c, fx.tam); code(err) != http.StatusNotFound {
		t.Errorf("a card of the party's hand was peeked at: %v", err)
	}
}

// A player's Show reaches every member only where the deck says so.
func TestShowReachesEveryoneOnlyWhereTheDeckSaysSo(t *testing.T) {
	for _, all := range []bool{false, true} {
		fx := newFixture(t)
		deck := fx.deck("Omens", KindEvent, &SettingsInput{Arrives: ptr("up"), OthersSee: ptr("nothing"), ShowAll: &all})
		card := fx.card(deck, CreateCardInput{Name: "The Bell", Picture: "pic-bell"})
		_, err := fx.svc.DealCard(bg, camp, deck, fx.dir, DealCardInput{CardID: card, To: "hand", HeroID: "h-tam"})
		fx.must(err)
		id := fx.copiesOf(card)[0]
		opened, err := fx.svc.Open(bg, camp, deck, id, fx.tam)
		fx.must(err)
		if opened.CanShow != all {
			t.Errorf("showAll %v: Show is offered: %v", all, opened.CanShow)
		}
		_, err = fx.svc.Act(bg, camp, deck, id, verbShow, fx.tam, ActInput{})
		if (err == nil) != all {
			t.Errorf("showAll %v: show answered %v", all, err)
		}
		// Ilse cannot list the deck at all.
		if fx.reads(fx.ilse, "The Bell") != all || fx.seen(fx.ilse, "pic-bell") != all {
			t.Errorf("showAll %v: the face or its picture reached Ilse wrongly", all)
		}
		if all {
			if _, err := fx.svc.Act(bg, camp, deck, id, verbShow, fx.tam, ActInput{}); err == nil {
				t.Error("a second Show was taken")
			}
		}
	}
}

func TestAIMaySetPeekShowEveryoneSlipAndSameRoom(t *testing.T) {
	r := newAIRig(t)
	WithScreen(r.fx.screen)(r.fx.svc.(*service))
	p := r.deck.Plan(bg, camp, aiDirector, aiRec("deck", "create", "Omens", map[string]any{"for": "events", "peek": "yes", "show_everyone": true, "slip": "yes", "same_room": "yes"}))
	if p.Error != "" {
		t.Fatal(p.Error)
	}
	if err := r.deck.Apply(bg, camp, aiDirector, aiRec("deck", "create", "Omens", map[string]any{"for": "events", "peek": "yes", "show_everyone": true, "slip": "yes", "same_room": "yes"})); err != nil {
		t.Fatal(err)
	}
	for _, d := range r.fx.repo.decks {
		if !d.Settings.Peek || !d.Settings.ShowAll || !d.Settings.Slip {
			t.Errorf("settings %+v", d.Settings)
		}
	}
	sv, err := r.fx.svc.Screen(bg, camp, r.fx.dir)
	r.fx.must(err)
	if !sv.SameRoom {
		t.Error("same_room was not written")
	}
	off := aiRec("deck", "update", "Omens", map[string]any{"same_room": "no"})
	if p := r.deck.Plan(bg, camp, aiDirector, off); p.Error != "" {
		t.Fatal(p.Error)
	}
	if err := r.deck.Apply(bg, camp, aiDirector, off); err != nil {
		t.Fatal(err)
	}
	if sv, _ = r.fx.svc.Screen(bg, camp, r.fx.dir); sv.SameRoom {
		t.Error("same_room: no was not written")
	}
}
