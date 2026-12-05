package decks

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
)

// The fightDeal setting is a whole number from 0 to 5, 0 by default, kept when
// a save names something else, and never trusted from a stored row.
func TestFightDealSetting(t *testing.T) {
	for _, kind := range []string{KindHero, KindParty, KindEvent} {
		if got := defaultSettings(kind).FightDeal; got != 0 {
			t.Errorf("%s deals %d by default, want 0", kind, got)
		}
	}
	cases := []struct {
		name    string
		in      SettingsInput
		want    int
		wantErr string
	}{
		{"absent keeps", SettingsInput{Draws: ptr("players")}, 2, ""},
		{"zero clears", SettingsInput{FightDeal: ptr(0)}, 0, ""},
		{"three", SettingsInput{FightDeal: ptr(3)}, 3, ""},
		{"five is the most", SettingsInput{FightDeal: ptr(5)}, 5, ""},
		{"six is refused", SettingsInput{FightDeal: ptr(6)}, 0, "fightDeal must be a whole number from 0 to 5"},
		{"below zero is refused", SettingsInput{FightDeal: ptr(-1)}, 0, "fightDeal must be a whole number from 0 to 5"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cur := defaultSettings(KindHero)
			cur.FightDeal = 2
			got, err := applySettings(cur, &tc.in)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil || got.FightDeal != tc.want {
				t.Fatalf("got %d, %v, want %d", got.FightDeal, err, tc.want)
			}
		})
	}
	reads := map[string]int{
		`{"fightDeal":4}`:     4,
		`{"fightDeal":99}`:    0,
		`{"fightDeal":-3}`:    0,
		`{"draws":"players"}`: 0,
		`{"fightDeal":"x"}`:   0,
		`not json`:            0,
	}
	for raw, want := range reads {
		if got := readSettings(KindHero, raw).FightDeal; got != want {
			t.Errorf("readSettings(%s).FightDeal = %d, want %d", raw, got, want)
		}
	}
	raw, _ := json.Marshal(Settings{FightDeal: 3})
	if !strings.Contains(string(raw), `"fightDeal":3`) {
		t.Errorf("stored text = %s", raw)
	}
	// Through the service: a bad value refuses the whole create and update.
	fx := newFixture(t)
	if _, err := fx.svc.Create(bg, camp, fx.dir, CreateDeckInput{Name: "X", Kind: KindHero, Settings: &SettingsInput{FightDeal: ptr(6)}}); code(err) != http.StatusUnprocessableEntity {
		t.Errorf("create with 6: code %d (%v)", code(err), err)
	}
	id := fx.deck("Fate", KindHero, &SettingsInput{FightDeal: ptr(2)})
	d := fx.repo.decks[id]
	if _, err := fx.svc.Update(bg, camp, id, fx.dir, UpdateDeckInput{Version: patchOf(d.Version), Settings: patchOf(SettingsInput{Notice: ptr("quiet")})}); err != nil {
		t.Fatal(err)
	}
	if got := fx.repo.decks[id].Settings.FightDeal; got != 2 {
		t.Errorf("a save of another setting left fightDeal at %d, want 2", got)
	}
}

// fightWorld is a campaign with a story and a bell, for the fight deal.
type fightWorld struct {
	*fixture
	story *recStory
}

func newFightWorld(t *testing.T) *fightWorld {
	st := &recStory{}
	return &fightWorld{fixture: newFixtureWith(t, WithStory(st)), story: st}
}

// fateDeck makes a deck of n one-copy cards that deals `deal` to each hero.
func (w *fightWorld) fateDeck(name, kind, holder string, deal, n int, in *SettingsInput) string {
	w.t.Helper()
	if in == nil {
		in = &SettingsInput{}
	}
	in.FightDeal = ptr(deal)
	v, err := w.svc.Create(bg, camp, w.dir, CreateDeckInput{Name: name, Kind: kind, HolderEntityID: holder, Settings: in})
	w.must(err)
	id := v.(DirectorDeck).ID
	for i := 0; i < n; i++ {
		w.card(id, CreateCardInput{Name: name + " " + string(rune('A'+i)), Words: "w"})
	}
	return id
}

func (w *fightWorld) held(deck, hero string) int {
	n := 0
	for _, c := range w.repo.copies {
		if c.DeckID == deck && c.Zone == ZoneHand && c.HolderEntityID == hero {
			n++
		}
	}
	return n
}

func (w *fightWorld) shown(deck string) int { return w.repo.ZoneCountsFor(deck).Shown }

// A hero deck with a holder deals to its holder only, and only when the holder
// is in the fight; party and event decks deal to each hero in it.
func TestDealForFightWhoGetsWhat(t *testing.T) {
	w := newFightWorld(t)
	tams := w.fateDeck("Tam's fate", KindHero, "h-tam", 2, 6, nil)
	party := w.fateDeck("Party fate", KindParty, "", 1, 6, nil)
	event := w.fateDeck("Event fate", KindEvent, "", 1, 6, nil)
	shared := w.fateDeck("Shared hero deck", KindHero, "", 2, 8, nil)
	off := w.fateDeck("Off", KindHero, "", 0, 6, nil)

	n, err := w.svc.DealForFight(bg, camp, []string{"h-tam", "h-ilse"}, w.dir)
	w.must(err)
	want := map[string]map[string]int{
		tams:   {"h-tam": 2, "h-ilse": 0},
		party:  {"h-tam": 1, "h-ilse": 1},
		event:  {"h-tam": 1, "h-ilse": 1},
		shared: {"h-tam": 2, "h-ilse": 2},
		off:    {"h-tam": 0, "h-ilse": 0},
	}
	for deck, heroes := range want {
		for hero, count := range heroes {
			if got := w.held(deck, hero); got != count {
				t.Errorf("deck %s: %s holds %d, want %d", w.repo.decks[deck].Name, hero, got, count)
			}
		}
	}
	if n != 2+2+2+4 {
		t.Errorf("dealt %d, want 10", n)
	}
	for _, id := range []string{tams, party, event, shared, off} {
		if w.shown(id) != 0 {
			t.Errorf("%s left cards in the shown spot", w.repo.decks[id].Name)
		}
	}

	// A holder who is not in this fight is dealt nothing, and neither is a hero
	// that is not named.
	w2 := newFightWorld(t)
	tams2 := w2.fateDeck("Tam's fate", KindHero, "h-tam", 2, 6, nil)
	party2 := w2.fateDeck("Party fate", KindParty, "", 1, 6, nil)
	_, err = w2.svc.DealForFight(bg, camp, []string{"h-ilse"}, w2.dir)
	w2.must(err)
	if w2.held(tams2, "h-tam") != 0 || w2.held(tams2, "h-ilse") != 0 || w2.held(party2, "h-tam") != 0 || w2.held(party2, "h-ilse") != 1 {
		t.Errorf("a fight without Tam dealt to him or to the wrong deck")
	}
}

// The deal tops a hand up to fightDeal, so a hero already holding some is
// given the rest, one holding enough is given none, and a second call does
// nothing.
func TestDealForFightTopsUp(t *testing.T) {
	w := newFightWorld(t)
	deck := w.fateDeck("Fate", KindParty, "", 3, 10, nil)
	first := w.repo.cardsOf(deck)[0]
	w.place(w.copiesOf(first)[0], ZoneHand, "h-tam", true)
	n, err := w.svc.DealForFight(bg, camp, []string{"h-tam", "h-ilse"}, w.dir)
	w.must(err)
	if w.held(deck, "h-tam") != 3 || w.held(deck, "h-ilse") != 3 || n != 5 {
		t.Errorf("tam %d ilse %d dealt %d, want 3, 3, 5", w.held(deck, "h-tam"), w.held(deck, "h-ilse"), n)
	}
	n, err = w.svc.DealForFight(bg, camp, []string{"h-tam", "h-ilse"}, w.dir)
	w.must(err)
	if n != 0 || w.held(deck, "h-tam") != 3 {
		t.Errorf("a second deal dealt %d", n)
	}
	// A played card is no longer in the hand, so the next fight refills it.
	for _, c := range w.repo.copies {
		if c.DeckID == deck && c.Zone == ZoneHand && c.HolderEntityID == "h-tam" {
			w.place(c.ID, ZoneUsed, "", true)
			break
		}
	}
	n, _ = w.svc.DealForFight(bg, camp, []string{"h-tam"}, w.dir)
	if n != 1 || w.held(deck, "h-tam") != 3 {
		t.Errorf("a refill dealt %d, tam holds %d", n, w.held(deck, "h-tam"))
	}
}

// A deck that runs out stops quietly for the heroes it cannot reach, and the
// other decks are dealt as usual.
func TestDealForFightRunsOutQuietly(t *testing.T) {
	w := newFightWorld(t)
	thin := w.fateDeck("Thin", KindParty, "", 2, 3, nil)
	plenty := w.fateDeck("Plenty", KindEvent, "", 1, 6, nil)
	n, err := w.svc.DealForFight(bg, camp, []string{"h-tam", "h-ilse"}, w.dir)
	w.must(err)
	if got := w.held(thin, "h-tam") + w.held(thin, "h-ilse"); got != 3 {
		t.Errorf("the thin deck dealt %d of its 3 cards", got)
	}
	if w.held(plenty, "h-tam") != 1 || w.held(plenty, "h-ilse") != 1 || n != 5 {
		t.Errorf("the other deck was not dealt: dealt %d", n)
	}
	// An empty deck deals nothing and says nothing.
	w2 := newFightWorld(t)
	w2.fateDeck("Empty", KindParty, "", 2, 0, nil)
	if n, err := w2.svc.DealForFight(bg, camp, []string{"h-tam"}, w2.dir); err != nil || n != 0 {
		t.Errorf("an empty deck: dealt %d, %v", n, err)
	}
	// The deck's own empty rule holds: with reshuffle, the used pile comes back.
	w3 := newFightWorld(t)
	deck := w3.fateDeck("Loop", KindParty, "", 2, 2, &SettingsInput{Empty: ptr("reshuffle")})
	for _, c := range w3.repo.copies {
		w3.place(c.ID, ZoneUsed, "", true)
	}
	if n, err := w3.svc.DealForFight(bg, camp, []string{"h-tam"}, w3.dir); err != nil || n != 2 || w3.held(deck, "h-tam") != 2 {
		t.Errorf("a reshuffling deck: dealt %d, %v", n, err)
	}
	// Without it a used pile stays used.
	w4 := newFightWorld(t)
	stop := w4.fateDeck("Stop", KindParty, "", 2, 2, nil)
	for _, c := range w4.repo.copies {
		w4.place(c.ID, ZoneUsed, "", true)
	}
	if n, _ := w4.svc.DealForFight(bg, camp, []string{"h-tam"}, w4.dir); n != 0 || w4.held(stop, "h-tam") != 0 {
		t.Errorf("a deck that stops dealt %d", n)
	}
}

// The ordinary guards hold: a full shown spot stops the deck, a hero page that
// is gone costs one card's trip and nobody else's, a hero deck's cards arrive
// face down and the party's face up, and each card tells the story once.
func TestDealForFightKeepsTheGuards(t *testing.T) {
	w := newFightWorld(t)
	deck := w.fateDeck("Hero fate", KindHero, "", 2, 6, nil)
	party := w.fateDeck("Party fate", KindParty, "", 1, 6, nil)
	n, err := w.svc.DealForFight(bg, camp, []string{"h-tam"}, w.dir)
	w.must(err)
	if n != 3 {
		t.Fatalf("dealt %d, want 3", n)
	}
	for _, c := range w.repo.copies {
		switch {
		case c.DeckID == deck && c.Zone == ZoneHand && c.FaceUp:
			t.Errorf("a hero deck's card arrived face up")
		case c.DeckID == party && c.Zone == ZoneHand && !c.FaceUp:
			t.Errorf("a party deck's card arrived face down")
		}
	}
	if len(w.story.drawn) != 3 {
		t.Fatalf("card.drawn fired %d times, want once per card (3)", len(w.story.drawn))
	}
	for _, e := range w.story.drawn {
		if e.HeroID != "h-tam" || e.By.UserID != "u-dir" {
			t.Errorf("event %+v", e)
		}
	}
	if len(w.cap.rings) == 0 {
		t.Error("the player was not told on the bell")
	}
	if w.shown(deck) != 0 || w.shown(party) != 0 {
		t.Error("cards were left in the shown spot")
	}

	// A hero page that is not in the campaign is skipped, its card goes back.
	g := newFightWorld(t)
	gp := g.fateDeck("Party fate", KindParty, "", 1, 3, nil)
	n, err = g.svc.DealForFight(bg, camp, []string{"h-gone", "h-tam"}, g.dir)
	g.must(err)
	if n != 1 || g.held(gp, "h-tam") != 1 || g.shown(gp) != 0 {
		t.Errorf("dealt %d, tam holds %d, shown %d", n, g.held(gp, "h-tam"), g.shown(gp))
	}

	// A full shown spot never blocks the deal: cards go straight to the hand
	// and none is left in the shown spot.
	s := newFightWorld(t)
	sd := s.fateDeck("Party fate", KindParty, "", 1, 8, nil)
	if _, err := s.svc.Draw(bg, camp, sd, s.dir, DrawInput{Count: 5}); err != nil {
		t.Fatal(err)
	}
	if n, err := s.svc.DealForFight(bg, camp, []string{"h-tam"}, s.dir); err != nil || n != 1 {
		t.Errorf("a full shown spot: dealt %d, %v", n, err)
	}
	if s.held(sd, "h-tam") != 1 || s.shown(sd) != 5 {
		t.Errorf("tam holds %d, shown %d, want 1 and the same 5", s.held(sd, "h-tam"), s.shown(sd))
	}
}

// Only a Director deals for a fight; junk and repeated hero ids are ignored.
func TestDealForFightWho(t *testing.T) {
	w := newFightWorld(t)
	deck := w.fateDeck("Fate", KindParty, "", 1, 6, nil)
	for name, v := range map[string]Viewer{"a player": w.tam, "a visitor": w.visitor} {
		if _, err := w.svc.DealForFight(bg, camp, []string{"h-tam"}, v); code(err) != http.StatusForbidden {
			t.Errorf("%s: code %d, want 403", name, code(err))
		}
	}
	if w.held(deck, "h-tam") != 0 {
		t.Fatal("a refused deal dealt")
	}
	n, err := w.svc.DealForFight(bg, camp, []string{"", "../x", "h-tam", "h-tam"}, w.dir)
	w.must(err)
	if n != 1 || w.held(deck, "h-tam") != 1 {
		t.Errorf("dealt %d, tam holds %d", n, w.held(deck, "h-tam"))
	}
	if n, err := w.svc.DealForFight(bg, camp, nil, w.dir); err != nil || n != 0 {
		t.Errorf("no heroes: dealt %d, %v", n, err)
	}
}

// Two fights starting at once deal each hand once.
func TestDealForFightAtTheSameMoment(t *testing.T) {
	w := newFightWorld(t)
	deck := w.fateDeck("Fate", KindParty, "", 3, 12, nil)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = w.svc.DealForFight(bg, camp, []string{"h-tam", "h-ilse"}, w.dir)
		}()
	}
	wg.Wait()
	if w.held(deck, "h-tam") != 3 || w.held(deck, "h-ilse") != 3 {
		t.Errorf("tam %d ilse %d, want 3 each", w.held(deck, "h-tam"), w.held(deck, "h-ilse"))
	}
}
