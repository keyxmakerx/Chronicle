package decks

import (
	"net/http"
	"testing"
)

// reads says whether a viewer's hand view holds the named card's face
// anywhere: in their own hand, another's, or among what everyone sees.
func (fx *fixture) reads(v Viewer, name string) bool {
	fx.t.Helper()
	hv, err := fx.svc.Hand(bg, camp, v)
	fx.must(err)
	for _, s := range hv.Mine {
		for _, c := range s.Hand {
			if c.Copy.Face != nil && c.Copy.Face.Name == name {
				return true
			}
		}
	}
	for _, td := range hv.Table {
		for _, c := range td.Cards {
			if c.Face.Name == name {
				return true
			}
		}
	}
	for _, o := range hv.Others {
		for _, f := range o.Faces {
			if f.Name == name {
				return true
			}
		}
	}
	return false
}

// A card's picture opens exactly when its face does, for every member: dealt
// face down, turned over for everyone by the Director, and taken back. The deck
// here keeps faces from the others, and Ilse and the scribe can't open it.
func TestARevealOpensFaceAndPictureTogetherUntilTakenBack(t *testing.T) {
	for _, others := range []string{"face", "back", "nothing"} {
		t.Run(others, func(t *testing.T) {
			fx := newFixture(t)
			deck := fx.deck("Omens", KindEvent, &SettingsInput{Arrives: ptr("down"), OthersSee: ptr(others)})
			c := fx.card(deck, CreateCardInput{Name: "Secretcard", Picture: "pic-a"})
			_, err := fx.svc.DealCard(bg, camp, deck, fx.dir, DealCardInput{CardID: c, To: "hand", HeroID: "h-tam"})
			fx.must(err)
			id := fx.copiesOf(c)[0]
			check := func(when string, tam, rest bool) {
				t.Helper()
				for _, w := range []struct {
					name string
					v    Viewer
					want bool
				}{{"Tam", fx.tam, tam}, {"Ilse", fx.ilse, rest}, {"the scribe", fx.scribe, rest}} {
					if face, pic := fx.reads(w.v, "Secretcard"), fx.seen(w.v, "pic-a"); face != w.want || pic != w.want {
						t.Errorf("%s, %s: face %v, picture %v, want both %v", when, w.name, face, pic, w.want)
					}
				}
			}
			check("face down", false, false)
			if _, err := fx.svc.Act(bg, camp, deck, id, "reveal", fx.tam, ActInput{}); code(err) != http.StatusForbidden {
				t.Errorf("a player turned a card over for everyone: %v", err)
			}
			check("after the player's refused try", false, false)
			_, err = fx.svc.Act(bg, camp, deck, id, "reveal", fx.dir, ActInput{})
			fx.must(err)
			check("turned over for everyone", true, true)
			if _, err := fx.svc.Act(bg, camp, deck, id, "reveal", fx.dir, ActInput{}); code(err) != http.StatusConflict {
				t.Errorf("turned over twice: %v", err)
			}
			_, err = fx.svc.Act(bg, camp, deck, id, "take-back", fx.dir, ActInput{})
			fx.must(err)
			check("taken back", false, false)
			if got := fx.copy(fx.copiesOf(c)[0]); got.Everyone || got.Open || got.FaceUp {
				t.Errorf("the copy in the pile still carries its reveal: %+v", got)
			}
		})
	}
}

// Gathering a deck ends a reveal too, and the asks that were waiting on it.
func TestGatherEndsRevealsAndAsks(t *testing.T) {
	fx := newFixture(t)
	deck := fx.deck("Omens", KindEvent, nil)
	a := fx.card(deck, CreateCardInput{Name: "A", Picture: "pic-a"})
	fx.card(deck, CreateCardInput{Name: "B"})
	_, err := fx.svc.DealCard(bg, camp, deck, fx.dir, DealCardInput{CardID: a, To: "hand", HeroID: "h-tam"})
	fx.must(err)
	_, err = fx.svc.Act(bg, camp, deck, fx.copiesOf(a)[0], "reveal", fx.dir, ActInput{})
	fx.must(err)
	_, err = fx.svc.AskToDraw(bg, camp, deck, fx.dir, AskDrawInput{HeroID: "h-tam"})
	fx.must(err)
	_, err = fx.svc.Gather(bg, camp, deck, fx.dir)
	fx.must(err)
	if fx.reads(fx.ilse, "A") || fx.seen(fx.ilse, "pic-a") || fx.seen(fx.tam, "pic-a") {
		t.Error("a gathered card is still readable")
	}
	if got, _ := fx.svc.AskedDraws(bg, camp, fx.tam); len(got) != 0 {
		t.Errorf("an ask outlived the gather: %+v", got)
	}
}

// A chosen card that left the pile before the player drew falls back to chance
// rather than refusing them, and "to me" puts a chosen card in the Director's
// own spot, where no player reads it.
func TestAChosenCardThatIsGoneAndTakingACard(t *testing.T) {
	fx := newFixture(t)
	deck := fx.deck("Omens", KindEvent, nil)
	a := fx.card(deck, CreateCardInput{Name: "A", Picture: "pic-a"})
	b := fx.card(deck, CreateCardInput{Name: "B"})
	_, err := fx.svc.AskToDraw(bg, camp, deck, fx.dir, AskDrawInput{HeroID: "h-tam", CardID: a})
	fx.must(err)
	_, err = fx.svc.DealCard(bg, camp, deck, fx.dir, DealCardInput{CardID: a, To: "me"})
	fx.must(err)
	if c := fx.copy(fx.copiesOf(a)[0]); c.Zone != ZoneShown {
		t.Fatalf("taken to %s", c.Zone)
	}
	if fx.seen(fx.tam, "pic-a") {
		t.Error("a card the Director took shows its picture to a player")
	}
	if _, err := fx.svc.DealCard(bg, camp, deck, fx.tam, DealCardInput{CardID: b, To: "me"}); err == nil {
		t.Error("a player took a card by name")
	}
	res, err := fx.svc.Draw(bg, camp, deck, fx.tam, DrawInput{HeroID: "h-tam"})
	fx.must(err)
	if got := fx.copy(res.CopyIDs[0]).CardID; got != b {
		t.Errorf("drew %s, want the one left", got)
	}
}

// The chooser shows a whole deck face up, so only a Director reaches it.
func TestChooserIsTheDirectorsAlone(t *testing.T) {
	r := newWorkshopRig(t, true)
	deck := r.fx.deck("Omens", KindEvent, nil)
	r.fx.choose(deck, PlayerInput{UserID: "u-tam"})
	r.fx.card(deck, CreateCardInput{Name: "Secretcard"})
	path := decksBase + "/" + deck + "/chooser"
	if rec := r.get(path, "u-dir"); rec.Code != http.StatusOK {
		t.Errorf("the Director: %d", rec.Code)
	}
	for _, u := range []string{"u-tam", "u-ilse", "u-scribe"} {
		if rec := r.get(path, u); rec.Code != http.StatusNotFound && rec.Code != http.StatusForbidden {
			t.Errorf("%s: %d", u, rec.Code)
		}
	}
}
