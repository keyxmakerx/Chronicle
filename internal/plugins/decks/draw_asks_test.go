package decks

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// askWorld is a hero deck for Tam that players may not draw from on their
// own, with a few cards.
func askWorld(t *testing.T) (*fixture, string) {
	t.Helper()
	fx := newFixture(t)
	v, err := fx.svc.Create(bg, camp, fx.dir, CreateDeckInput{Name: "Tam Says", Kind: KindHero, HolderEntityID: "h-tam"})
	fx.must(err)
	deck := v.(DirectorDeck).ID
	for _, n := range []string{"One", "Two", "Three"} {
		fx.card(deck, CreateCardInput{Name: n})
	}
	return fx, deck
}

func pileOf(fx *fixture, deck string) int {
	n := 0
	for _, c := range fx.repo.copies {
		if c.DeckID == deck && c.Zone == ZonePile {
			n++
		}
	}
	return n
}

// A Director asks; only the asked player is told and may draw one card into
// their hero's hand, spending no draw; the ask is then gone.
func TestAnAskLetsThatPlayerDrawOneCard(t *testing.T) {
	fx, deck := askWorld(t)
	if _, err := fx.svc.Draw(bg, camp, deck, fx.tam, DrawInput{HeroID: "h-tam"}); err == nil {
		t.Fatal("Tam drew from a deck with no draws before being asked")
	}
	if _, err := fx.svc.AskToDraw(bg, camp, deck, fx.tam, AskDrawInput{}); err == nil {
		t.Fatal("a player asked someone to draw")
	}
	v, err := fx.svc.AskToDraw(bg, camp, deck, fx.dir, AskDrawInput{})
	fx.must(err)
	if asks := v.(DirectorDeck).Asks; len(asks) != 1 || asks[0].UserID != "u-tam" || asks[0].HeroID != "h-tam" {
		t.Fatalf("the Director's deck shows asks %+v", asks)
	}
	if n := len(fx.cap.rings); n == 0 || fx.cap.rings[n-1].Kind != BellInvited || len(fx.cap.rings[n-1].Users) != 1 || fx.cap.rings[n-1].Users[0] != "u-tam" ||
		!strings.Contains(fx.cap.rings[n-1].Message, "asks you to draw from Tam Says") {
		t.Errorf("the bell: %+v", fx.cap.rings)
	}
	if n := len(fx.cap.told); n == 0 || len(fx.cap.told[n-1].Users) != 1 || fx.cap.told[n-1].Users[0] != "u-tam" || fx.cap.told[n-1].Members {
		t.Errorf("who was told: %+v", fx.cap.told)
	}
	tamAsks, err := fx.svc.AskedDraws(bg, camp, fx.tam)
	fx.must(err)
	if len(tamAsks) != 1 || tamAsks[0].DeckID != deck || tamAsks[0].HeroID != "h-tam" || tamAsks[0].DeckName != "Tam Says" {
		t.Fatalf("Tam's asks: %+v", tamAsks)
	}
	for _, other := range []Viewer{fx.ilse, fx.scribe, fx.dir} {
		if got, _ := fx.svc.AskedDraws(bg, camp, other); len(got) != 0 {
			t.Errorf("%s sees asks %+v", other.UserID, got)
		}
	}
	if _, err := fx.svc.Draw(bg, camp, deck, fx.tam, DrawInput{HeroID: "h-tam", Count: 2}); err == nil {
		t.Error("an ask let Tam draw two")
	}
	if _, err := fx.svc.Draw(bg, camp, deck, fx.ilse, DrawInput{HeroID: "h-ilse"}); err == nil {
		t.Error("Ilse drew on Tam's ask")
	}
	before := pileOf(fx, deck)
	res, err := fx.svc.Draw(bg, camp, deck, fx.tam, DrawInput{HeroID: "h-tam"})
	fx.must(err)
	if len(res.CopyIDs) != 1 || pileOf(fx, deck) != before-1 {
		t.Fatalf("the asked draw: %+v, pile %d to %d", res, before, pileOf(fx, deck))
	}
	if c := fx.copy(res.CopyIDs[0]); c.Zone != ZoneHand || c.HolderEntityID != "h-tam" {
		t.Errorf("the card went to %+v", c)
	}
	if got, _ := fx.svc.AskedDraws(bg, camp, fx.tam); len(got) != 0 {
		t.Errorf("the ask is still open after the draw: %+v", got)
	}
	if _, err := fx.svc.Draw(bg, camp, deck, fx.tam, DrawInput{HeroID: "h-tam"}); err == nil {
		t.Error("one ask gave Tam a second draw")
	}
}

// An ask spends none of a player's draws, and the Director's "comes up next"
// card is the one the asked player pulls.
func TestAnAskedDrawSpendsNothingAndObeysComesUpNext(t *testing.T) {
	fx, deck := askWorld(t)
	_, err := fx.svc.Update(bg, camp, deck, fx.dir, UpdateDeckInput{Version: patchOf(1), Settings: patchOf(SettingsInput{Draws: ptr("players")})})
	fx.must(err)
	fx.choose(deck, PlayerInput{UserID: "u-tam", DrawsLeft: ptr(1)})
	var three string
	for _, c := range fx.repo.cards {
		if c.DeckID == deck && c.Name == "Three" {
			three = c.ID
		}
	}
	d, _, _ := fx.repo.GetDeck(bg, camp, deck)
	_, err = fx.svc.Update(bg, camp, deck, fx.dir, UpdateDeckInput{Version: patchOf(d.Version), NextCardID: patchOf(three)})
	fx.must(err)
	_, err = fx.svc.AskToDraw(bg, camp, deck, fx.dir, AskDrawInput{})
	fx.must(err)
	res, err := fx.svc.Draw(bg, camp, deck, fx.tam, DrawInput{HeroID: "h-tam"})
	fx.must(err)
	if c := fx.copy(res.CopyIDs[0]); c.CardID != three {
		t.Errorf("the asked draw pulled %s, not the comes-up-next card", c.CardID)
	}
	d, _, _ = fx.repo.GetDeck(bg, camp, deck)
	for _, p := range d.Players {
		if p.UserID == "u-tam" && (p.DrawsLeft == nil || *p.DrawsLeft != 1) {
			t.Errorf("the asked draw spent one of Tam's draws: %v", p.DrawsLeft)
		}
	}
}

// Taking an ask back closes it; asking a hero nobody plays, or naming no hero
// on a party deck, is refused.
func TestTakingAnAskBackAndAsksThatCannotBe(t *testing.T) {
	fx, deck := askWorld(t)
	_, err := fx.svc.AskToDraw(bg, camp, deck, fx.dir, AskDrawInput{})
	fx.must(err)
	if _, err := fx.svc.TakeBackAsk(bg, camp, deck, fx.tam, "u-tam"); err == nil {
		t.Error("a player took back an ask")
	}
	v, err := fx.svc.TakeBackAsk(bg, camp, deck, fx.dir, "u-tam")
	fx.must(err)
	if len(v.(DirectorDeck).Asks) != 0 {
		t.Errorf("asks after taking back: %+v", v.(DirectorDeck).Asks)
	}
	if _, err := fx.svc.Draw(bg, camp, deck, fx.tam, DrawInput{HeroID: "h-tam"}); err == nil {
		t.Error("Tam drew after the ask was taken back")
	}
	if _, err := fx.svc.TakeBackAsk(bg, camp, deck, fx.dir, "u-tam"); code(err) != http.StatusConflict {
		t.Errorf("taking back twice: %v", err)
	}

	if _, err := fx.svc.AskToDraw(bg, camp, deck, fx.dir, AskDrawInput{HeroID: "h-ilse"}); code(err) != http.StatusUnprocessableEntity {
		t.Errorf("an ask for another hero on Tam's deck: %v", err)
	}

	party := fx.deck("Events", KindParty, nil)
	if _, err := fx.svc.AskToDraw(bg, camp, party, fx.dir, AskDrawInput{}); code(err) != http.StatusUnprocessableEntity {
		t.Errorf("an ask with no hero on a party deck: %v", err)
	}
	if _, err := fx.svc.AskToDraw(bg, camp, party, fx.dir, AskDrawInput{HeroID: "h-npc"}); code(err) != http.StatusConflict {
		t.Errorf("an ask for a hero nobody plays: %v", err)
	}
	_, err = fx.svc.AskToDraw(bg, camp, party, fx.dir, AskDrawInput{HeroID: "h-ilse"})
	fx.must(err)
	if got, _ := fx.svc.AskedDraws(bg, camp, fx.ilse); len(got) != 1 || got[0].HeroID != "h-ilse" {
		t.Errorf("Ilse's asks on the party deck: %+v", got)
	}
}

// A deck's description is one plain line, capped, and the deck list's hover
// card leads with it.
func TestADecksDescription(t *testing.T) {
	fx, deck := askWorld(t)
	if _, err := fx.svc.Update(bg, camp, deck, fx.dir, UpdateDeckInput{Version: patchOf(1), Description: patchOf(strings.Repeat("x", MaxDescriptionChars+1))}); code(err) != http.StatusUnprocessableEntity {
		t.Errorf("an over-long description: %v", err)
	}
	v, err := fx.svc.Update(bg, camp, deck, fx.dir, UpdateDeckInput{Version: patchOf(1), Description: patchOf("  What Tam blurts out  ")})
	fx.must(err)
	dd := v.(DirectorDeck)
	if dd.Description != "What Tam blurts out" {
		t.Fatalf("description %q", dd.Description)
	}
	var peek struct{ Text string }
	fx.must(json.Unmarshal([]byte(deckPeek(camp, dd, "For Tam", nil)), &peek))
	if !strings.HasPrefix(peek.Text, "What Tam blurts out. ") {
		t.Errorf("the hover card's text: %q", peek.Text)
	}
}

// Through the routes: only a Director asks; the asked player's fresh list and
// draw view carry the ask, nobody else's do; the deck page and the DM Screen
// show it with Take it back.
func TestAskToDrawRoutes(t *testing.T) {
	r := newWorkshopRig(t, true)
	fx := r.fx
	v, err := fx.svc.Create(bg, camp, fx.dir, CreateDeckInput{Name: "Tam Says", Kind: KindHero, HolderEntityID: "h-tam"})
	fx.must(err)
	deck := v.(DirectorDeck).ID
	fx.card(deck, CreateCardInput{Name: "SECRET-CARD"})
	base := "/campaigns/camp-1/decks/"
	if rec := r.get(base+"workshop/"+deck+"/table", "u-dir"); !strings.Contains(rec.Body.String(), `data-act="ask-draw"`) || !strings.Contains(rec.Body.String(), "to draw</button>") {
		t.Errorf("the deck page offers no ask: %.400s", rec.Body.String())
	}
	if rec := r.post(base+deck+"/ask", "u-tam"); rec.Code == http.StatusOK {
		t.Fatalf("a player asked: %d", rec.Code)
	}
	if rec := r.post(base+deck+"/ask", "u-dir"); rec.Code != http.StatusOK {
		t.Fatalf("the Director's ask: %d %.300s", rec.Code, rec.Body.String())
	}
	fresh := r.get(base+"hand/fresh", "u-tam").Body.String()
	if !strings.Contains(fresh, `"asks":[{"deckId":"`+deck+`","deckName":"Tam Says","heroId":"h-tam","key":"`) {
		t.Errorf("Tam's fresh list: %s", fresh)
	}
	if other := r.get(base+"hand/fresh", "u-ilse").Body.String(); !strings.Contains(other, `"asks":[]`) || strings.Contains(other, deck) {
		t.Errorf("Ilse's fresh list: %s", other)
	}
	view := r.get(base+deck+"/draw-view", "u-tam").Body.String()
	if !strings.Contains(view, `"asked":{"title":"Your GM asks you to draw","sub":"Tam Says · one card, for Tam"}`) || !strings.Contains(view, `"canDraw":true`) {
		t.Errorf("Tam's draw view: %s", view)
	}
	if strings.Contains(view, "SECRET-CARD") || strings.Contains(fresh, "SECRET-CARD") {
		t.Error("the ask sent a card's name to the player")
	}
	if rec := r.get(base+deck+"/draw-view", "u-ilse"); rec.Code == http.StatusOK {
		t.Errorf("Ilse opened the asked deck: %d", rec.Code)
	}
	table := r.get(base+"workshop/"+deck+"/table", "u-dir").Body.String()
	if !strings.Contains(table, "is asked to draw one card.") || !strings.Contains(table, `data-act="take-back-ask" data-user="u-tam"`) {
		t.Errorf("the deck page after asking: %.600s", table)
	}
	if screen := r.get(base+"screen", "u-dir").Body.String(); !strings.Contains(screen, "is asked to draw one card.") || !strings.Contains(screen, `data-dkd-takeback="u-tam"`) {
		t.Errorf("the DM Screen after asking lacks the ask line")
	}
}
