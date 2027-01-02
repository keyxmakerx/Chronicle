package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/decks"
	"github.com/keyxmakerx/chronicle/internal/plugins/syncapi"
)

// fakeSyncDecks overrides the four reads and moves the sync adapter uses; any
// other call panics on the nil embedded interface.
type fakeSyncDecks struct {
	decks.Service
	viewer decks.Viewer
	hand   *decks.HandView
	act    decks.ActInput
	// asked is the one member with an ask to draw.
	asked string
	ask   decks.AskDrawInput
}

func (f *fakeSyncDecks) Hand(_ context.Context, _ string, v decks.Viewer) (*decks.HandView, error) {
	f.viewer = v
	return f.hand, nil
}

func (f *fakeSyncDecks) AskedDraws(_ context.Context, _ string, v decks.Viewer) ([]decks.AskedDraw, error) {
	if v.UserID != f.asked {
		return []decks.AskedDraw{}, nil
	}
	return []decks.AskedDraw{{DeckID: "d1", DeckName: "Fate", HeroID: "h1", Key: "k1"}}, nil
}

func (f *fakeSyncDecks) AskToDraw(_ context.Context, _, _ string, v decks.Viewer, in decks.AskDrawInput) (decks.DeckView, error) {
	f.viewer, f.ask = v, in
	return decks.DirectorDeck{}, nil
}

func (f *fakeSyncDecks) Screen(_ context.Context, _ string, v decks.Viewer) (*decks.ScreenView, error) {
	f.viewer = v
	return &decks.ScreenView{
		Shown:  []decks.ScreenDeck{{ID: "d1", Name: "Omens", Kind: "event", Pile: 9, Drawn: []decks.ScreenShown{{CopyID: "c1", Face: decks.Face{Name: "The Tide"}}}}},
		Rest:   []decks.ScreenDeck{{ID: "d2", Name: "Fate", Kind: "hero", Pile: 4}},
		Heroes: []decks.ScreenHero{{Hero: decks.Hero{ID: "h1", Name: "Mira", OwnerUserID: "jo"}, Player: true}},
		Total:  2,
	}, nil
}

func (f *fakeSyncDecks) Draw(_ context.Context, _, _ string, v decks.Viewer, _ decks.DrawInput) (*decks.ActionResult, error) {
	f.viewer = v
	return &decks.ActionResult{CopyIDs: []string{"c2"}}, nil
}

func (f *fakeSyncDecks) Act(_ context.Context, _, _, _, _ string, v decks.Viewer, in decks.ActInput) (*decks.ActionResult, error) {
	f.viewer, f.act = v, in
	return &decks.ActionResult{CopyID: "c3"}, nil
}

func alwaysOn() func(context.Context, string) bool {
	return func(context.Context, string) bool { return true }
}

func TestSyncDecksAdapter_OffIsNotFound(t *testing.T) {
	a := &syncDecksAdapter{}
	if _, err := a.Hand(context.Background(), "c", syncapi.BoardViewer{}); apperror.SafeCode(err) != 404 {
		t.Fatalf("unattached adapter: %v", err)
	}
	a.attach(&fakeSyncDecks{}, func(context.Context, string) bool { return false })
	if _, err := a.Act(context.Background(), "c", syncapi.BoardViewer{Director: true}, syncapi.DeckMove{Verb: "deal"}); apperror.SafeCode(err) != 404 {
		t.Fatalf("switched off: %v", err)
	}
}

func TestSyncDecksAdapter_HandShape(t *testing.T) {
	pile := 7
	f := &fakeSyncDecks{hand: &decks.HandView{
		Mine: []decks.HandSpot{{HeroID: "h1", Name: "Mira", Acts: true, Hand: []decks.HandCard{
			{DeckID: "d1", DeckName: "Fate", Copy: decks.PlayerCopy{ID: "c1", DeckID: "d1"}},
			{DeckID: "d1", DeckName: "Fate", Copy: decks.PlayerCopy{ID: "c2", DeckID: "d1", FaceUp: true, Face: &decks.Face{Name: "Second Wind", Words: "Regain 5 Stamina."}}},
		}}},
		Draws: []decks.HandDraw{{DeckID: "d1", DeckName: "Fate", Pile: &pile, CanDraw: true, Heroes: []decks.Hero{{ID: "h1", Name: "Mira", OwnerUserID: "jo"}}}},
	}}
	a := &syncDecksAdapter{}
	a.attach(f, alwaysOn())
	out, err := a.Hand(context.Background(), "c", syncapi.BoardViewer{UserID: "jo", MemberRole: 1, VisibilityRole: 1})
	if err != nil {
		t.Fatal(err)
	}
	if f.viewer.UserID != "jo" || f.viewer.Director {
		t.Errorf("ran as %+v", f.viewer)
	}
	b, _ := json.Marshal(out)
	s := string(b)
	for _, want := range []string{`"decks":{"d1":{"name":"Fate"`, `"mine":[{"heroId":"h1"`, `"party":[]`, `"table":[]`, `"others":[]`, `"canDraw":true`, `"Second Wind"`} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %s in %s", want, s)
		}
	}
	// A face-down copy is its id, deck and two flags, nothing more; no owner id travels either.
	if !strings.Contains(s, `{"deckId":"d1","copy":{"id":"c1","deckId":"d1","faceUp":false,"waiting":false}}`) {
		t.Errorf("face-down copy carries more than it should: %s", s)
	}
	if strings.Contains(s, "jo") || strings.Contains(s, "OwnerUserID") || strings.Contains(s, "ownerUserId") {
		t.Errorf("an owner id leaked: %s", s)
	}
}

func TestSyncDecksAdapter_ScreenIsDirectorsOnly(t *testing.T) {
	a := &syncDecksAdapter{}
	a.attach(&fakeSyncDecks{}, alwaysOn())
	if _, err := a.Screen(context.Background(), "c", syncapi.BoardViewer{UserID: "jo"}); apperror.SafeCode(err) != 404 {
		t.Fatalf("player read the screen: %v", err)
	}
	out, err := a.Screen(context.Background(), "c", syncapi.BoardViewer{UserID: "gm", Director: true})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(out)
	s := string(b)
	for _, want := range []string{`"id":"d1"`, `"picked":true`, `"picked":false`, `"The Tide"`, `"heroes":[{"id":"h1","name":"Mira","player":true}]`, `"total":2`} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %s in %s", want, s)
		}
	}
}

func TestSyncDecksAdapter_MovesAnswerCopyIDs(t *testing.T) {
	f := &fakeSyncDecks{}
	a := &syncDecksAdapter{}
	a.attach(f, alwaysOn())
	out, err := a.Act(context.Background(), "c", syncapi.BoardViewer{UserID: "gm", Director: true}, syncapi.DeckMove{DeckID: "d1", CopyID: "c3", Verb: "deal", To: "hand", HeroID: "h1"})
	if err != nil {
		t.Fatal(err)
	}
	if f.act.To != "hand" || f.act.HeroID != "h1" || !f.viewer.Director {
		t.Errorf("act = %+v as %+v", f.act, f.viewer)
	}
	if b, _ := json.Marshal(out); string(b) != `{"copyIds":["c3"]}` {
		t.Errorf("act answer = %s", b)
	}
	out, err = a.Draw(context.Background(), "c", "d1", syncapi.BoardViewer{UserID: "jo"}, syncapi.DeckDraw{HeroID: "h1"})
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := json.Marshal(out); string(b) != `{"copyIds":["c2"]}` {
		t.Errorf("draw answer = %s", b)
	}
}

// The module draws Chronicle's own card, so each deck's look travels with its
// name on both reads, with kinds as a list even when the deck has none.
func TestSyncDecksAdapter_LookTravels(t *testing.T) {
	look := decks.Look{Shape: "tall", Border: "brass", Lettering: "carved", Back: decks.Back{Pattern: "stars", Colour: "moss", Sign: "aether"},
		Kinds: []decks.KindDef{{Key: "ember", Name: "Ember", Colour: "rose", Sign: "ember"}}}
	f := &fakeSyncDecks{hand: &decks.HandView{Mine: []decks.HandSpot{{HeroID: "h1", Name: "Mira", Hand: []decks.HandCard{
		{DeckID: "d1", DeckName: "Fate", Look: look, Discard: true, Copy: decks.PlayerCopy{ID: "c1", DeckID: "d1"}},
	}}}}}
	a := &syncDecksAdapter{}
	a.attach(f, alwaysOn())
	out, err := a.Hand(context.Background(), "c", syncapi.BoardViewer{UserID: "jo"})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(out)
	for _, want := range []string{`"look":{"shape":"tall","border":"brass"`, `"back":{"pattern":"stars","colour":"moss"`, `"sign":"ember"`, `"discard":true`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("hand: missing %s in %s", want, b)
		}
	}
	sv, err := a.Screen(context.Background(), "c", syncapi.BoardViewer{UserID: "gm", Director: true})
	if err != nil {
		t.Fatal(err)
	}
	b, _ = json.Marshal(sv)
	if !strings.Contains(string(b), `"look":{"shape":"","border":""`) || !strings.Contains(string(b), `"kinds":[]}`) {
		t.Errorf("screen: a deck with an empty look should still send one with kinds []: %s", b)
	}
}

// A Director's ask to draw reaches the asked member's hand read, and only
// theirs, so the module can pop up the draw; the draw itself is the usual one.
func TestSyncDecksAdapter_AsksTravelToTheAskedMemberOnly(t *testing.T) {
	f := &fakeSyncDecks{hand: &decks.HandView{}, asked: "jo"}
	a := &syncDecksAdapter{}
	a.attach(f, alwaysOn())
	for _, tc := range []struct{ user, want string }{
		{"jo", `"asks":[{"deckId":"d1","deckName":"Fate","heroId":"h1","offer":0,"key":"k1","cards":[]}]`},
		{"sam", `"asks":[]`},
	} {
		out, err := a.Hand(context.Background(), "c", syncapi.BoardViewer{UserID: tc.user})
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(out)
		if !strings.Contains(string(b), tc.want) {
			t.Errorf("%s: want %s in %s", tc.user, tc.want, b)
		}
	}
}

// The GM's ask from Foundry reaches the decks service as the GM, with the
// hero and the chosen card; the screen always carries the ask lists.
func TestSyncDecksAdapter_AskAndScreenLists(t *testing.T) {
	f := &fakeSyncDecks{}
	a := &syncDecksAdapter{}
	a.attach(f, alwaysOn())
	if _, err := a.Ask(context.Background(), "c", "d1", syncapi.BoardViewer{UserID: "gm", Director: true}, "h1", "k1", 0); err != nil {
		t.Fatal(err)
	}
	if f.viewer.UserID != "gm" || !f.viewer.Director || f.ask.HeroID != "h1" || f.ask.CardID != "k1" {
		t.Errorf("the ask reached the service as %+v with %+v", f.viewer, f.ask)
	}
	sv, err := a.Screen(context.Background(), "c", syncapi.BoardViewer{UserID: "gm", Director: true})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(sv)
	if !strings.Contains(string(b), `"askable":[],"asked":[]`) {
		t.Errorf("screen decks lack the ask lists: %s", b)
	}
}
