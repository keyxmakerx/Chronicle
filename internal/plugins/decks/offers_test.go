package decks

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// offerWorld is an event deck of five different cards, one wearing a hidden
// test, with Tam asked to pick.
func offerWorld(t *testing.T) (*fixture, string) {
	t.Helper()
	fx := newFixture(t)
	deck := fx.deck("Omens", KindEvent, nil)
	for _, n := range []string{"One", "Two", "Three", "Four", "Five"} {
		fx.card(deck, CreateCardInput{Name: n, Words: "words of " + n, Picture: "pic-" + strings.ToLower(n)})
	}
	return fx, deck
}

func askOf(t *testing.T, fx *fixture, deck, user string) DrawAsk {
	t.Helper()
	for _, a := range fx.repo.asks {
		if a.DeckID == deck && a.UserID == user {
			return a
		}
	}
	t.Fatal("no open ask")
	return DrawAsk{}
}

func TestAnOfferIsThreeDifferentCardsAndThePlayerKeepsOne(t *testing.T) {
	fx, deck := offerWorld(t)
	_, err := fx.svc.AskToDraw(bg, camp, deck, fx.dir, AskDrawInput{HeroID: "h-tam", Offer: OfferSize})
	fx.must(err)
	ask := askOf(t, fx, deck, "u-tam")
	if len(ask.Offer) != 3 || ask.Offer[0] == ask.Offer[1] || ask.Offer[1] == ask.Offer[2] || ask.Offer[0] == ask.Offer[2] {
		t.Fatalf("offer %v", ask.Offer)
	}
	if pileOf(fx, deck) != 5 {
		t.Fatal("an offer took cards out of the pile")
	}
	dv, err := fx.svc.DrawView(bg, camp, deck, fx.tam)
	fx.must(err)
	again, err := fx.svc.DrawView(bg, camp, deck, fx.tam)
	fx.must(err)
	if len(dv.Offer) != 3 || dv.AskKey != ask.ID {
		t.Fatalf("the player's view: %+v", dv)
	}
	for i := range dv.Offer {
		if dv.Offer[i].Face.Name != again.Offer[i].Face.Name {
			t.Error("looking again changed the offer")
		}
	}
	// Anyone else sees no offer and no picture of it.
	if _, err := fx.svc.DrawView(bg, camp, deck, fx.ilse); err == nil {
		t.Error("Ilse opened Tam's offer")
	}
	pic := dv.Offer[1].Face.Picture
	if !fx.seen(fx.tam, pic) || fx.seen(fx.ilse, pic) {
		t.Error("an offered card's picture must open to the asked player only")
	}
	if _, err := fx.svc.Draw(bg, camp, deck, fx.tam, DrawInput{HeroID: "h-tam", Pick: 4, AskKey: ask.ID}); err == nil {
		t.Error("a pick outside the offer was taken")
	}
	if _, err := fx.svc.Draw(bg, camp, deck, fx.tam, DrawInput{HeroID: "h-tam", Pick: 2, AskKey: "old"}); err == nil {
		t.Error("a pick from a replaced offer was taken")
	}
	res, err := fx.svc.Draw(bg, camp, deck, fx.tam, DrawInput{HeroID: "h-tam", Pick: 2, AskKey: ask.ID})
	fx.must(err)
	if got := fx.cardOf(res.CopyIDs[0]); got != dv.Offer[1].Face.Name {
		t.Errorf("picked %s, got %s", dv.Offer[1].Face.Name, got)
	}
	if c := fx.copy(res.CopyIDs[0]); !c.FaceUp || c.HolderEntityID != "h-tam" {
		t.Errorf("the picked card: %+v", c)
	}
	if pileOf(fx, deck) != 4 || len(fx.repo.asks) != 0 {
		t.Error("the other two did not stay in the pile, or the ask is still open")
	}
}

func TestAnOfferNeverHoldsAHiddenTestOrTheLastCard(t *testing.T) {
	fx, deck := offerWorld(t)
	var last string
	for id, c := range fx.repo.cards {
		switch c.Name {
		case "One":
			c.When = []WhenTest{{Kind: "say"}}
			fx.repo.cards[id] = c
		case "Two":
			last = id
		}
	}
	fx.must(fx.nudge(deck, patchOf(""), patchOf(last)))
	for i := 0; i < 20; i++ {
		_, err := fx.svc.AskToDraw(bg, camp, deck, fx.dir, AskDrawInput{HeroID: "h-tam", Offer: OfferSize})
		fx.must(err)
		for _, id := range askOf(t, fx, deck, "u-tam").Offer {
			if n := fx.repo.cards[id].Name; n == "One" || n == "Two" {
				t.Fatalf("offered %s", n)
			}
		}
	}
}

func TestOfferRefusals(t *testing.T) {
	fx, deck := offerWorld(t)
	var one string
	for id, c := range fx.repo.cards {
		if c.Name == "One" {
			one = id
		}
	}
	if _, err := fx.svc.AskToDraw(bg, camp, deck, fx.dir, AskDrawInput{HeroID: "h-tam", Offer: 2}); err == nil {
		t.Error("an offer of two was taken")
	}
	if _, err := fx.svc.AskToDraw(bg, camp, deck, fx.dir, AskDrawInput{HeroID: "h-tam", Offer: 3, CardID: one}); err == nil {
		t.Error("an offer and a chosen card together were taken")
	}
	thin := fx.deck("Thin", KindEvent, nil)
	fx.card(thin, CreateCardInput{Name: "Only", Copies: ptr(5)})
	if _, err := fx.svc.AskToDraw(bg, camp, thin, fx.dir, AskDrawInput{HeroID: "h-tam", Offer: 3}); err == nil {
		t.Error("five copies of one card made an offer")
	}
	// A card that left the pile since the ask can't be picked, and the ask stays.
	_, err := fx.svc.AskToDraw(bg, camp, deck, fx.dir, AskDrawInput{HeroID: "h-tam", Offer: 3})
	fx.must(err)
	ask := askOf(t, fx, deck, "u-tam")
	_, err = fx.svc.DealCard(bg, camp, deck, fx.dir, DealCardInput{CardID: ask.Offer[0], To: "table"})
	fx.must(err)
	dv, err := fx.svc.DrawView(bg, camp, deck, fx.tam)
	fx.must(err)
	if !dv.Offer[0].Gone || dv.Offer[1].Gone {
		t.Errorf("gone marks: %+v", dv.Offer)
	}
	if _, err := fx.svc.Draw(bg, camp, deck, fx.tam, DrawInput{HeroID: "h-tam", Pick: 1, AskKey: ask.ID}); err == nil {
		t.Error("a card that left was picked")
	}
	askOf(t, fx, deck, "u-tam")
}

// A screen that knows nothing of offers answers with a plain draw; it gets one
// of the offered cards.
func TestAPlainDrawOnAnOfferTakesAnOfferedCard(t *testing.T) {
	fx, deck := offerWorld(t)
	_, err := fx.svc.AskToDraw(bg, camp, deck, fx.dir, AskDrawInput{HeroID: "h-tam", Offer: 3})
	fx.must(err)
	ask := askOf(t, fx, deck, "u-tam")
	res, err := fx.svc.Draw(bg, camp, deck, fx.tam, DrawInput{HeroID: "h-tam"})
	fx.must(err)
	if got := fx.copy(res.CopyIDs[0]).CardID; got != ask.Offer[0] && got != ask.Offer[1] && got != ask.Offer[2] {
		t.Error("a plain draw took a card that was not offered")
	}
}

func TestSlipMovesTheCardFaceDownAndOnlyWhereTheDeckAllows(t *testing.T) {
	fx := newFixture(t)
	deck := fx.deck("Omens", KindEvent, nil)
	c := fx.card(deck, CreateCardInput{Name: "A"})
	_, err := fx.svc.DealCard(bg, camp, deck, fx.dir, DealCardInput{CardID: c, To: "hand", HeroID: "h-tam"})
	fx.must(err)
	id := fx.copiesOf(c)[0]
	slip := func(v Viewer, hero string) error {
		_, err := fx.svc.Act(bg, camp, deck, id, "slip", v, ActInput{HeroID: hero})
		return err
	}
	if slip(fx.tam, "h-ilse") == nil {
		t.Fatal("slipped from a deck that does not allow it")
	}
	if o, err := fx.svc.Open(bg, camp, deck, id, fx.tam); err != nil || len(o.SlipTo) != 0 {
		t.Errorf("a deck that does not allow it offers %+v %v", o, err)
	}
	d, _, _ := fx.repo.GetDeck(bg, camp, deck)
	_, err = fx.svc.Update(bg, camp, deck, fx.dir, UpdateDeckInput{Version: patchOf(d.Version), Settings: patchOf(SettingsInput{Slip: ptr(true)})})
	fx.must(err)
	o, err := fx.svc.Open(bg, camp, deck, id, fx.tam)
	fx.must(err)
	if len(o.SlipTo) == 0 {
		t.Fatal("no one to slip it to")
	}
	for _, h := range o.SlipTo {
		if h.ID == "h-tam" {
			t.Error("offers to slip it to its own holder")
		}
	}
	for _, bad := range []string{"", "h-tam", "h-nobody"} {
		if slip(fx.tam, bad) == nil {
			t.Errorf("slipped to %q", bad)
		}
	}
	if slip(fx.ilse, "h-ilse") == nil {
		t.Error("Ilse took Tam's card")
	}
	rings := len(fx.cap.rings)
	fx.must(slip(fx.tam, "h-ilse"))
	got := fx.copy(id)
	if got.HolderEntityID != "h-ilse" || got.FaceUp || got.Open {
		t.Errorf("slipped card: %+v", got)
	}
	for _, b := range fx.cap.rings[rings:] {
		if strings.Contains(b.Message, `"A"`) || strings.Contains(b.Message, ": A") {
			t.Errorf("the bell names the card: %q", b.Message)
		}
	}
	if len(fx.cap.rings) == rings {
		t.Error("nobody was told")
	}
	// A hero's own deck stays with its hero.
	own := fx.deck("Own", KindHero, &SettingsInput{Slip: ptr(true)})
	oc := fx.card(own, CreateCardInput{Name: "O"})
	fx.place(fx.copiesOf(oc)[0], ZoneHand, "h-tam", true)
	if _, err := fx.svc.Act(bg, camp, own, fx.copiesOf(oc)[0], "slip", fx.tam, ActInput{HeroID: "h-ilse"}); err == nil {
		t.Error("slipped a card out of a hero's own deck")
	}
}

// A card's story tells a player only what they could have seen of this copy.
func TestStoryKeepsSecretHolds(t *testing.T) {
	fx := newFixture(t)
	deck := fx.deck("Omens", KindEvent, &SettingsInput{Arrives: ptr("down"), Fate: ptr(FatePlay), OthersSee: ptr("nothing")})
	fx.choose(deck, PlayerInput{UserID: "u-tam"}, PlayerInput{UserID: "u-ilse"})
	c := fx.card(deck, CreateCardInput{Name: "A"})
	_, err := fx.svc.DealCard(bg, camp, deck, fx.dir, DealCardInput{CardID: c, To: "hand", HeroID: "h-tam"})
	fx.must(err)
	id := fx.copiesOf(c)[0]
	_, err = fx.svc.Act(bg, camp, deck, id, "turn", fx.tam, ActInput{})
	fx.must(err)
	o, err := fx.svc.Open(bg, camp, deck, id, fx.tam)
	fx.must(err)
	if len(o.Story) != 1 || !strings.HasPrefix(o.Story[0].Text, "Dealt to ") {
		t.Fatalf("the holder's story: %+v", o.Story)
	}
	d, _, _ := fx.repo.GetDeck(bg, camp, deck)
	r := fx.svc.(*service).newRequest(bg, camp, fx.ilse)
	lines, err := r.story(d, fx.copy(id))
	fx.must(err)
	if len(lines) != 0 {
		t.Errorf("Ilse reads of Tam's secret card: %+v", lines)
	}
}

func TestOfferRoute(t *testing.T) {
	r := newWorkshopRig(t, true)
	fx := r.fx
	deck := fx.deck("Omens", KindEvent, nil)
	for _, n := range []string{"One", "Two", "Three", "Four"} {
		fx.card(deck, CreateCardInput{Name: n})
	}
	base := "/campaigns/" + camp + "/decks/"
	_, err := fx.svc.AskToDraw(bg, camp, deck, fx.dir, AskDrawInput{HeroID: "h-tam", Offer: 3})
	fx.must(err)
	rec := r.get(base+deck+"/draw-view", "u-tam")
	var got drawViewJSON
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil || len(got.Offer) != 3 || got.AskKey == "" {
		t.Fatalf("draw-view: %d %.300s", rec.Code, rec.Body.String())
	}
	for id, c := range fx.repo.cards {
		if c.DeckID == deck && strings.Contains(rec.Body.String(), id) {
			t.Error("the offer sends a card id")
		}
	}
	if other := r.get(base+deck+"/draw-view", "u-ilse"); other.Code != http.StatusNotFound {
		t.Errorf("Ilse's draw-view: %d", other.Code)
	}
}

// The kinds a player's copy of the look names follow the faces they are sent:
// an offer brings its own cards' kinds, to that player alone, and no others.
func TestAnOfferBringsOnlyItsOwnKinds(t *testing.T) {
	fx := newFixture(t)
	kinds := []KindDef{{Key: "k1", Name: "First", Colour: "rose"}, {Key: "k2", Name: "Second", Colour: "teal"}, {Key: "k3", Name: "Third", Colour: "rose"}}
	deck := fx.deck("Omens", KindEvent, nil)
	d := fx.repo.decks[deck]
	d.Look.Kinds = kinds
	fx.repo.decks[deck] = d
	first := fx.card(deck, CreateCardInput{Name: "One", KindKey: "k1"})
	second := fx.card(deck, CreateCardInput{Name: "Two", KindKey: "k2"})
	fx.card(deck, CreateCardInput{Name: "Three", KindKey: "k3"})
	fx.repo.asks = append(fx.repo.asks, DrawAsk{ID: "ask-1", CampaignID: camp, DeckID: deck, UserID: "u-tam", HeroID: "h-tam", Offer: []string{first, second}})

	got, err := fx.svc.Get(bg, camp, deck, fx.tam)
	fx.must(err)
	if k := got.(PlayerDeck).Look.Kinds; len(k) != 2 || k[0].Key != "k1" || k[1].Key != "k2" {
		t.Errorf("the player asked knows %+v", k)
	}
	if got, err := fx.svc.Get(bg, camp, deck, fx.ilse); err == nil && len(got.(PlayerDeck).Look.Kinds) > 0 {
		t.Errorf("another player knows %+v", got.(PlayerDeck).Look.Kinds)
	}
	dv, err := fx.svc.DrawView(bg, camp, deck, fx.tam)
	fx.must(err)
	if len(dv.Look.Kinds) != 2 {
		t.Errorf("the draw view names %+v", dv.Look.Kinds)
	}
}
