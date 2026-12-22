package decks

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

func bendFx(how string) Effect { return Effect{Kind: EffectBend, How: how} }

// fakeBender is the rolls side. It answers from a script and records what it
// was asked and the context it was asked in.
type fakeBender struct {
	calls []BendRequest
	// fn, when set, answers instead of the default success.
	fn      func(req BendRequest) (*BentRoll, error)
	ctxErr  error
	hadCtx  bool
	nilOut  bool
	panicIt bool
	// landed, when set, is what the roll says about a copy that may have bent
	// it: the bent roll, or nil for a roll no card bent.
	landed  func(rollID, copyID string) *BentRoll
	checked []string
	// stall makes Bend record that it bent the roll, then wait out its context
	// and fail with the deadline, the way a slow write that lands does.
	stall bool
	// bent is set once a stalled Bend has written its bend.
	bent bool
}

func (f *fakeBender) BentBy(ctx context.Context, _, rollID, copyID string) (*BentRoll, bool, error) {
	f.checked = append(f.checked, copyID)
	// A real roll log reads with the context it is given.
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	if f.landed == nil {
		return nil, false, nil
	}
	got := f.landed(rollID, copyID)
	return got, got != nil, nil
}

func (f *fakeBender) Bend(ctx context.Context, _ string, req BendRequest) (*BentRoll, error) {
	f.calls = append(f.calls, req)
	f.ctxErr, f.hadCtx = ctx.Err(), true
	if f.stall {
		f.bent = true
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if f.panicIt {
		panic("rolls exploded")
	}
	if f.nilOut {
		return nil, nil
	}
	if f.fn != nil {
		return f.fn(req)
	}
	return &BentRoll{RollID: req.RollID, How: req.How, Note: req.Card + ": bane turned into an edge", Label: "Might, edge", Formula: "2d10+5", Total: 14,
		Dice: []BentDie{{Sides: 10, Value: 4}, {Sides: 10, Value: 5}}, OldLabel: "Might, bane", OldTotal: 10,
		OldDice: []BentDie{{Sides: 10, Value: 4}, {Sides: 10, Value: 5}}}, nil
}

type bendWorld struct {
	*fixture
	bender *fakeBender
	story  *recStory
	deck   string
}

func newBendWorld(t *testing.T, settings *SettingsInput, opts ...Option) *bendWorld {
	b, st := &fakeBender{}, &recStory{}
	fx := newFixtureWith(t, append([]Option{WithRollBender(b), WithStory(st)}, opts...)...)
	return &bendWorld{fixture: fx, bender: b, story: st, deck: fx.deck("Fate", KindHero, settings)}
}

// fate makes a fate card with that bend and puts its first copy face up in a
// hero's hand.
func (w *bendWorld) fate(name, hero, how string, in ...func(*CreateCardInput)) (card, copyID string) {
	w.t.Helper()
	ci := CreateCardInput{Name: name, Words: name + " words", Effects: EffectList{bendFx(how)}}
	for _, f := range in {
		f(&ci)
	}
	card = w.card(w.deck, ci)
	copyID = w.copiesOf(card)[0]
	w.place(copyID, ZoneHand, hero, true)
	return card, copyID
}

func (w *bendWorld) bend(v Viewer, copyID, roll string, die *int) (*ActionResult, error) {
	return w.svc.Bend(bg, camp, w.deck, copyID, v, BendInput{RollID: roll, Die: die})
}

func (w *bendWorld) logActions() []string {
	var out []string
	for _, l := range w.repo.logs {
		out = append(out, l.Action)
	}
	return out
}

// The decoder reads a bend, and refuses what makes one mean nothing or two things.
func TestBendEffectDecoder(t *testing.T) {
	cases := []struct {
		name, body, wantErr string
	}{
		{"an edge bend", `[{"kind":"bend","how":"edge"}]`, ""},
		{"a reroll bend", `[{"kind":"bend","how":"reroll"}]`, ""},
		{"no how", `[{"kind":"bend"}]`, `"how"`},
		{"an unknown how", `[{"kind":"bend","how":"double"}]`, `"how"`},
		{"how as a number", `[{"kind":"bend","how":2}]`, `"how"`},
		{"a bend with a field", `[{"kind":"bend","how":"edge","field":"surges"}]`, `"field"`},
		{"a bend with an amount", `[{"kind":"bend","how":"edge","by":2}]`, `"by"`},
		{"a bend with a value", `[{"kind":"bend","how":"edge","value":"prone"}]`, `"value"`},
		{"a how on a number", `[{"kind":"number","field":"surges","by":1,"how":"edge"}]`, `"how"`},
		{"a bend then a number", `[{"kind":"bend","how":"edge"},{"kind":"number","field":"surges","by":1}]`, "does one thing"},
		{"a number then a bend", `[{"kind":"number","field":"surges","by":1},{"kind":"bend","how":"edge"}]`, "does one thing"},
		{"two bends", `[{"kind":"bend","how":"edge"},{"kind":"bend","how":"reroll"}]`, "does one thing"},
		{"a bend then a condition", `[{"kind":"bend","how":"reroll"},{"kind":"condition","field":"c","value":"prone"}]`, "does one thing"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var l EffectList
			err := json.Unmarshal([]byte(tc.body), &l)
			if tc.wantErr == "" {
				if err != nil || len(l) != 1 || l[0].Kind != EffectBend {
					t.Fatalf("list %+v err %v", l, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("err = %v, want one saying %s", err, tc.wantErr)
			}
		})
	}
}

// A bend needs no sheet, so it saves where none is wired; mixing it with
// anything is refused even when the list never went through the decoder.
func TestBendSavesWithoutASheetAndNeverMixes(t *testing.T) {
	fx := newFixture(t)
	deck := fx.deck("Fate", KindHero, nil)
	if _, err := fx.svc.CreateCard(bg, camp, deck, fx.dir, CreateCardInput{Name: "Edge", Effects: EffectList{bendFx(BendEdge)}}); err != nil {
		t.Fatalf("a bend with no sheet wired: %v", err)
	}
	got := fx.repo.cards[fx.card(deck, CreateCardInput{Name: "Re", Effects: EffectList{bendFx(BendReroll)}})].Effects
	if len(got) != 1 || got[0] != (Effect{Kind: EffectBend, How: BendReroll}) {
		t.Fatalf("stored = %+v", got)
	}
	w := newEffectsWorld(t)
	mixes := map[string]EffectList{
		"a bend and a number":     {bendFx(BendEdge), num("surges", 1)},
		"a number and a bend":     {num("surges", 1), bendFx(BendEdge)},
		"two bends":               {bendFx(BendEdge), bendFx(BendReroll)},
		"a bend with no how":      {{Kind: EffectBend}},
		"a bend with a wrong how": {{Kind: EffectBend, How: "double"}},
	}
	for name, list := range mixes {
		_, err := w.svc.CreateCard(bg, camp, w.deck, w.dir, CreateCardInput{Name: "Mix " + name, Effects: list})
		if code(err) != http.StatusUnprocessableEntity && code(err) != http.StatusBadRequest {
			t.Errorf("%s: code %d (%v), want a plain refusal", name, code(err), err)
		}
	}
	// An update that swaps a number for a bend replaces the list; one that adds a
	// number to a bend is refused and leaves the card as it was.
	id := w.card(w.deck, CreateCardInput{Name: "Fate", Effects: EffectList{bendFx(BendEdge)}})
	_, err := w.svc.UpdateCard(bg, camp, w.deck, id, w.dir, UpdateCardInput{Effects: patchOf(EffectList{bendFx(BendEdge), num("surges", 1)})})
	if err == nil || !strings.Contains(err.Error(), "does one thing") {
		t.Fatalf("update err = %v", err)
	}
	if got := w.repo.cards[id].Effects; len(got) != 1 || got[0].Kind != EffectBend {
		t.Errorf("a refused update changed the card: %+v", got)
	}
}

// A face-up fate card arrives with its bend as part of its face; a face-down
// one says nothing of it, byte for byte.
func TestAFateCardsBendIsPartOfItsFaceOnly(t *testing.T) {
	w := newBendWorld(t, &SettingsInput{Knows: ptr("nothing"), OthersSee: ptr("face"), Arrives: ptr("up")})
	_, up := w.fate("Up", "h-tam", BendEdge)
	w.choose(w.deck, PlayerInput{UserID: "u-ilse"})
	d, err := w.svc.Get(bg, camp, w.deck, w.tam)
	w.must(err)
	raw, _ := json.Marshal(d)
	if !strings.Contains(string(raw), `"effects":[{"kind":"bend","how":"edge"}]`) || strings.Contains(string(raw), `"field"`) {
		t.Errorf("the holder's face = %s", raw)
	}
	_, err = w.svc.Act(bg, camp, w.deck, up, "show", w.tam, ActInput{})
	w.must(err)
	od, _ := w.svc.Get(bg, camp, w.deck, w.ilse)
	if raw, _ := json.Marshal(od); !strings.Contains(string(raw), `"kind":"bend"`) {
		t.Errorf("an opened card reached another player without its bend: %s", raw)
	}
}

func TestTwoWorldsAFaceDownFateCardSaysNothingOfItsBend(t *testing.T) {
	run := func(t *testing.T, effects EffectList) map[string]string {
		w := newBendWorld(t, &SettingsInput{Knows: ptr("kinds"), OthersSee: ptr("face"), Arrives: ptr("down")})
		c1 := w.card(w.deck, CreateCardInput{Name: "Down", Words: "DOWNWORDS", Effects: effects})
		c2 := w.card(w.deck, CreateCardInput{Name: "Shown", Words: "SHOWNWORDS", Effects: effects})
		w.place(w.copiesOf(c1)[0], ZoneHand, "h-tam", false)
		w.place(w.copiesOf(c2)[0], ZoneHand, "h-ilse", false)
		out := map[string]string{}
		for name, v := range map[string]Viewer{"tam": w.tam, "ilse": w.ilse, "scribe": w.scribe} {
			if d, err := w.svc.Get(bg, camp, w.deck, v); err == nil {
				raw, _ := json.Marshal(d)
				out[name+"/deck"] = strings.ReplaceAll(string(raw), w.deck, "DECK")
			}
			list, err := w.svc.List(bg, camp, v)
			w.must(err)
			raw, _ := json.Marshal(list)
			out[name+"/list"] = strings.ReplaceAll(string(raw), w.deck, "DECK")
		}
		return out
	}
	with, without := run(t, EffectList{bendFx(BendReroll)}), run(t, nil)
	if len(with) == 0 {
		t.Fatal("nothing was compared")
	}
	for k, v := range with {
		if strings.Contains(v, "bend") || strings.Contains(v, "reroll") || strings.Contains(v, "effects") {
			t.Errorf("%s names the bend of a face-down card: %s", k, v)
		}
		if v != without[k] {
			t.Errorf("%s differs when the card is a fate card:\n with:    %s\n without: %s", k, v, without[k])
		}
	}
}

// A fate card is never played by itself: its play is choosing a roll.
func TestAFateCardCannotBePlayedWithoutARoll(t *testing.T) {
	for name, v := range map[string]func(*bendWorld) Viewer{
		"the owner": func(w *bendWorld) Viewer { return w.tam }, "a Director": func(w *bendWorld) Viewer { return w.dir },
	} {
		t.Run(name, func(t *testing.T) {
			w := newBendWorld(t, nil)
			_, cp := w.fate("Fate", "h-tam", BendEdge)
			_, err := w.svc.Act(bg, camp, w.deck, cp, "play", v(w), ActInput{})
			if code(err) != http.StatusConflict || !strings.Contains(err.Error(), "Play this card on a roll") {
				t.Fatalf("err = %v, want 409 saying to play it on a roll", err)
			}
			if w.copy(cp).Zone != ZoneHand || len(w.story.played) != 0 || len(w.repo.logs) != 0 {
				t.Errorf("a refused play moved the card or told the story: zone %s logs %v", w.copy(cp).Zone, w.logActions())
			}
		})
	}
	// Face down, a player is told what any face-down play is told, not that it is a fate card.
	w := newBendWorld(t, nil)
	_, cp := w.fate("Fate", "h-tam", BendEdge)
	w.place(cp, ZoneHand, "h-tam", false)
	_, err := w.svc.Act(bg, camp, w.deck, cp, "play", w.tam, ActInput{})
	if code(err) != http.StatusConflict || !strings.Contains(err.Error(), "turn the card over") {
		t.Fatalf("a face-down play: %v", err)
	}
}

// Playing a fate card on a roll spends it, asks the rolls side with the card's
// own bend, tells the story once and answers with what changed.
func TestBendSpendsTheCardAndAnswersWhatChanged(t *testing.T) {
	cases := []struct {
		name       string
		fate       string
		wantZone   string
		wantHolder string
	}{
		{"default fate is used", "", ZoneUsed, ""},
		{"fate gone", FateGone, ZoneGone, ""},
		{"fate play stays in front of the hero", FatePlay, ZonePlay, "h-tam"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newBendWorld(t, nil)
			_, cp := w.fate("Second wind", "h-tam", BendEdge, func(c *CreateCardInput) { c.Fate = tc.fate })
			res, err := w.bend(w.tam, cp, "roll-1", nil)
			w.must(err)
			if got := w.copy(cp); got.Zone != tc.wantZone || got.HolderEntityID != tc.wantHolder {
				t.Errorf("the card is in %s/%s, want %s/%s", got.Zone, got.HolderEntityID, tc.wantZone, tc.wantHolder)
			}
			if len(w.bender.calls) != 1 {
				t.Fatalf("the rolls side was asked %d times", len(w.bender.calls))
			}
			req := w.bender.calls[0]
			if req.RollID != "roll-1" || req.HeroID != "h-tam" || req.How != BendEdge || req.Card != "Second wind" || req.By.UserID != "u-tam" {
				t.Errorf("asked %+v", req)
			}
			if res.Bend == nil || res.Bend.Total != 14 || res.Bend.Note != "Second wind: bane turned into an edge" || res.CopyID != cp {
				t.Errorf("reply = %+v", res)
			}
			if got := w.logActions(); len(got) != 1 || got[0] != ActPlay {
				t.Errorf("log = %v, want one played line", got)
			}
			if len(w.story.played) != 1 || w.story.played[0].HeroID != "h-tam" || w.story.played[0].CardName != "Second wind" {
				t.Errorf("story = %+v", w.story.played)
			}
			raw, _ := json.Marshal(res)
			if !strings.Contains(string(raw), `"bend":{"rollId":"roll-1","how":"edge"`) {
				t.Errorf("reply JSON = %s", raw)
			}
		})
	}
}

// A card that goes back to the pile has a new id, so the reply names none.
func TestBendFateBackNamesNoCopy(t *testing.T) {
	w := newBendWorld(t, nil)
	_, cp := w.fate("Loop", "h-tam", BendEdge, func(c *CreateCardInput) { c.Fate = FateBack })
	res, err := w.bend(w.tam, cp, "roll-1", nil)
	w.must(err)
	if res.CopyID != "" || w.repo.index(cp) >= 0 && w.copy(cp).Zone != ZonePile {
		t.Errorf("copyId %q, card at %s", res.CopyID, w.copy(cp).Zone)
	}
}

// The reroll needs the die it rolls again; the edge ignores one.
func TestBendRerollNeedsADie(t *testing.T) {
	w := newBendWorld(t, nil)
	_, cp := w.fate("Again", "h-tam", BendReroll)
	for name, die := range map[string]*int{"none": nil, "negative": ptr(-1), "huge": ptr(500)} {
		if _, err := w.bend(w.tam, cp, "roll-1", die); code(err) != http.StatusUnprocessableEntity {
			t.Errorf("%s: code %d (%v), want 422", name, code(err), err)
		}
	}
	if len(w.bender.calls) != 0 || w.copy(cp).Zone != ZoneHand || len(w.repo.logs) != 0 {
		t.Fatal("a refused reroll spent the card or asked the rolls side")
	}
	if _, err := w.bend(w.tam, cp, "roll-1", ptr(1)); err != nil {
		t.Fatal(err)
	}
	if got := w.bender.calls[0]; got.How != BendReroll || got.Die != 1 {
		t.Errorf("asked %+v", got)
	}
	// An edge card ignores a die it was sent.
	_, cp2 := w.fate("Edge", "h-tam", BendEdge)
	if _, err := w.bend(w.tam, cp2, "roll-2", ptr(1)); err != nil {
		t.Fatal(err)
	}
	if got := w.bender.calls[1]; got.How != BendEdge || got.Die != 0 {
		t.Errorf("asked %+v", got)
	}
}

// The roll must be named by something that can be an id.
func TestBendNeedsARoll(t *testing.T) {
	w := newBendWorld(t, nil)
	_, cp := w.fate("Edge", "h-tam", BendEdge)
	for _, id := range []string{"", "has space", strings.Repeat("a", 200), "../x"} {
		if _, err := w.bend(w.tam, cp, id, nil); code(err) != http.StatusUnprocessableEntity {
			t.Errorf("roll %q: code %d (%v), want 422", id, code(err), err)
		}
	}
	if w.copy(cp).Zone != ZoneHand || len(w.bender.calls) != 0 {
		t.Fatal("a refused bend spent the card")
	}
}

// Who may play a fate card on a roll: the claimed owner of the hero whose hand
// holds it, or a Director. Anyone else is told there is no such card.
func TestBendWho(t *testing.T) {
	cases := []struct {
		name string
		v    func(*bendWorld) Viewer
		code int
	}{
		{"the owner", func(w *bendWorld) Viewer { return w.tam }, 0},
		{"a Director", func(w *bendWorld) Viewer { return w.dir }, 0},
		{"the owner of another hero", func(w *bendWorld) Viewer { return w.ilse }, http.StatusNotFound},
		{"a Scribe with no hero", func(w *bendWorld) Viewer { return w.scribe }, http.StatusNotFound},
		{"a former member", func(w *bendWorld) Viewer { return w.former }, http.StatusNotFound},
		{"a visitor", func(w *bendWorld) Viewer { return w.visitor }, http.StatusNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newBendWorld(t, nil)
			_, cp := w.fate("Edge", "h-tam", BendEdge)
			w.choose(w.deck, PlayerInput{UserID: "u-ilse"}) // Ilse may see the deck, not Tam's card
			_, err := w.bend(tc.v(w), cp, "roll-1", nil)
			if code(err) != tc.code {
				t.Fatalf("code %d (%v), want %d", code(err), err, tc.code)
			}
			if tc.code != 0 && (w.copy(cp).Zone != ZoneHand || len(w.bender.calls) != 0 || len(w.repo.logs) != 0) {
				t.Errorf("a refused bend moved the card or asked the rolls side")
			}
		})
	}
	// Another hero's hand that the player does own is the player's to play from;
	// a card in someone else's hand is a stranger's even for a deck's chosen player.
	w := newBendWorld(t, nil)
	_, cp := w.fate("Edge", "h-ilse", BendEdge)
	if _, err := w.bend(w.tam, cp, "roll-1", nil); code(err) != http.StatusNotFound {
		t.Errorf("Tam playing Ilse's card: code %d, want 404", code(err))
	}
}

// What a fate card must be and where, in the order that says nothing of a
// face-down card.
func TestBendRefusals(t *testing.T) {
	cases := []struct {
		name  string
		setup func(w *bendWorld) string
		v     Viewer
		say   string
		code  int
	}{
		{"a card that is not a fate card", func(w *bendWorld) string {
			id := w.card(w.deck, CreateCardInput{Name: "Plain", Words: "w"})
			cp := w.copiesOf(id)[0]
			w.place(cp, ZoneHand, "h-tam", true)
			return cp
		}, Viewer{UserID: "u-tam", MemberRole: 1, VisibilityRole: 1}, "doesn't bend a roll", http.StatusConflict},
		{"a face-down fate card", func(w *bendWorld) string {
			_, cp := w.fate("Edge", "h-tam", BendEdge)
			w.place(cp, ZoneHand, "h-tam", false)
			return cp
		}, Viewer{UserID: "u-tam", MemberRole: 1, VisibilityRole: 1}, "turn the card over", http.StatusConflict},
		{"a face-down plain card says the same", func(w *bendWorld) string {
			id := w.card(w.deck, CreateCardInput{Name: "Plain", Words: "w"})
			cp := w.copiesOf(id)[0]
			w.place(cp, ZoneHand, "h-tam", false)
			return cp
		}, Viewer{UserID: "u-tam", MemberRole: 1, VisibilityRole: 1}, "turn the card over", http.StatusConflict},
		{"a card already used", func(w *bendWorld) string {
			_, cp := w.fate("Edge", "h-tam", BendEdge)
			w.place(cp, ZoneUsed, "", true)
			return cp
		}, Viewer{UserID: "u-dir", MemberRole: 3, VisibilityRole: 3, Director: true}, "not in a hand", http.StatusConflict},
		{"a card on the table", func(w *bendWorld) string {
			_, cp := w.fate("Edge", "h-tam", BendEdge)
			w.place(cp, ZonePlay, "h-tam", true)
			return cp
		}, Viewer{UserID: "u-tam", MemberRole: 1, VisibilityRole: 1}, "not in a hand", http.StatusConflict},
		{"a card that waits for the Director's yes", func(w *bendWorld) string {
			_, cp := w.fate("Edge", "h-tam", BendEdge, func(c *CreateCardInput) { c.AskFirst = true })
			return cp
		}, Viewer{UserID: "u-tam", MemberRole: 1, VisibilityRole: 1}, "Director's yes", http.StatusConflict},
		{"no such copy", func(w *bendWorld) string { return "no-copy" },
			Viewer{UserID: "u-tam", MemberRole: 1, VisibilityRole: 1}, "", http.StatusNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newBendWorld(t, nil)
			cp := tc.setup(w)
			before := len(w.repo.logs)
			_, err := w.bend(tc.v, cp, "roll-1", nil)
			if code(err) != tc.code || !strings.Contains(err.Error(), tc.say) {
				t.Fatalf("code %d (%v), want %d saying %q", code(err), err, tc.code, tc.say)
			}
			if len(w.bender.calls) != 0 || len(w.repo.logs) != before || len(w.story.played) != 0 {
				t.Errorf("a refused bend asked the rolls side, wrote a log line or told the story")
			}
		})
	}
	// A Director may spend a card that waits for a yes: they are the yes.
	w := newBendWorld(t, nil)
	_, cp := w.fate("Edge", "h-tam", BendEdge, func(c *CreateCardInput) { c.AskFirst = true })
	if _, err := w.bend(w.dir, cp, "roll-1", nil); err != nil {
		t.Errorf("a Director's bend of an ask-first card: %v", err)
	}
	// A party hand has no hero to bend for.
	pw := newBendWorld(t, nil)
	party := pw.fixture.deck("Party", KindParty, nil)
	pc := pw.card(party, CreateCardInput{Name: "Shared", Effects: EffectList{bendFx(BendEdge)}})
	pcp := pw.copiesOf(pc)[0]
	pw.place(pcp, ZoneHand, "", true)
	if _, err := pw.svc.Bend(bg, camp, party, pcp, pw.tam, BendInput{RollID: "roll-1"}); code(err) != http.StatusConflict {
		t.Errorf("the party's hand: code %d, want 409", code(err))
	}
}

// Without a roll log wired, a fate card is held and never played.
func TestBendWithoutARollLog(t *testing.T) {
	fx := newFixture(t)
	deck := fx.deck("Fate", KindHero, nil)
	id := fx.card(deck, CreateCardInput{Name: "Edge", Effects: EffectList{bendFx(BendEdge)}})
	cp := fx.copiesOf(id)[0]
	fx.place(cp, ZoneHand, "h-tam", true)
	if _, err := fx.svc.Bend(bg, camp, deck, cp, fx.tam, BendInput{RollID: "r"}); code(err) != http.StatusConflict {
		t.Fatalf("code %d (%v), want 409", code(err), err)
	}
	if fx.copy(cp).Zone != ZoneHand {
		t.Error("the card was spent with no roll log")
	}
}

// When the rolls side refuses or fails, the card is back in the hand face up,
// the player is told the plain sentence, a refusal keeps its status and the
// story hears nothing.
func TestBendFailurePutsTheCardBack(t *testing.T) {
	refusals := map[string]struct {
		err  error
		code int
		say  string
	}{
		"already bent":   {apperror.NewConflict("That roll was already bent."), http.StatusConflict, "already bent"},
		"too old":        {apperror.NewConflict("That roll is too old to bend."), http.StatusConflict, "too old"},
		"no such roll":   {apperror.NewNotFound("roll"), http.StatusNotFound, ""},
		"bad die":        {apperror.NewBadRequest("Pick one of the roll's dice to roll again."), http.StatusBadRequest, "dice"},
		"forbidden":      {apperror.NewForbidden("You can only play a card on your own roll."), http.StatusForbidden, "own roll"},
		"an unknown bug": {errors.New("sql: connection refused"), http.StatusInternalServerError, "could not be bent"},
	}
	fates := map[string]string{"used": FateUsed, "gone": FateGone, "pile": FateBack, "play": FatePlay}
	for rname, rc := range refusals {
		for fname, fate := range fates {
			t.Run(rname+"/"+fname, func(t *testing.T) {
				w := newBendWorld(t, nil)
				card, cp := w.fate("Edge", "h-tam", BendEdge, func(c *CreateCardInput) { c.Fate = fate })
				w.bender.fn = func(BendRequest) (*BentRoll, error) { return nil, rc.err }
				res, err := w.bend(w.tam, cp, "roll-1", nil)
				if res != nil || code(err) != rc.code || !strings.Contains(err.Error(), rc.say) {
					t.Fatalf("res %v code %d (%v), want %d saying %q", res, code(err), err, rc.code, rc.say)
				}
				var ae *apperror.AppError
				if errors.As(err, &ae) && strings.Contains(ae.Message, "sql:") {
					t.Errorf("the raw failure reached the reply: %q", ae.Message)
				}
				held := 0
				for _, c := range w.repo.copies {
					if c.CardID == card && c.Zone == ZoneHand && c.HolderEntityID == "h-tam" && c.FaceUp {
						held++
					}
				}
				if held != 1 {
					t.Errorf("%d copies are back in the hand face up, want 1", held)
				}
				if len(w.story.played) != 0 {
					t.Errorf("the story heard a play that did not land: %+v", w.story.played)
				}
				acts := w.logActions()
				if len(acts) != 2 || acts[0] != ActPlay || acts[1] != ActUndo {
					t.Errorf("log = %v, want played then undone", acts)
				}
			})
		}
	}
}

// A rolls side that panics or answers nothing is a failure like any other.
func TestBendSurvivesABrokenRollLog(t *testing.T) {
	for name, set := range map[string]func(*fakeBender){
		"a panic":   func(b *fakeBender) { b.panicIt = true },
		"no answer": func(b *fakeBender) { b.nilOut = true },
	} {
		t.Run(name, func(t *testing.T) {
			w := newBendWorld(t, nil)
			_, cp := w.fate("Edge", "h-tam", BendEdge)
			set(w.bender)
			if _, err := w.bend(w.tam, cp, "roll-1", nil); code(err) != http.StatusInternalServerError || !strings.Contains(err.Error(), "back in your hand") {
				t.Fatalf("code %d (%v)", code(err), err)
			}
			if w.copy(cp).Zone != ZoneHand || !w.copy(cp).FaceUp || len(w.story.played) != 0 {
				t.Errorf("the card is in %s", w.copy(cp).Zone)
			}
		})
	}
}

// If the card cannot be put back, the player is told so plainly and the log
// says the card was spent.
func TestBendFailureThatCannotPutTheCardBack(t *testing.T) {
	w := newBendWorld(t, nil)
	_, cp := w.fate("Edge", "h-tam", BendEdge)
	w.bender.fn = func(BendRequest) (*BentRoll, error) {
		w.repo.failMoves = true // the restore loses its claim
		return nil, apperror.NewConflict("That roll was already bent.")
	}
	_, err := w.bend(w.tam, cp, "roll-1", nil)
	if code(err) != http.StatusInternalServerError || !strings.Contains(err.Error(), "could not be put back") {
		t.Fatalf("code %d (%v)", code(err), err)
	}
}

// A lost claim on the copy is a 409 that never reaches the rolls side.
func TestBendLostClaim(t *testing.T) {
	w := newBendWorld(t, nil)
	_, cp := w.fate("Edge", "h-tam", BendEdge)
	w.repo.failMoves = true
	if _, err := w.bend(w.tam, cp, "roll-1", nil); code(err) != http.StatusConflict {
		t.Fatalf("code %d (%v), want 409", code(err), err)
	}
	if len(w.bender.calls) != 0 || len(w.story.played) != 0 {
		t.Error("a lost claim bent a roll")
	}
}

// One card is one bend: played twice, the second finds it gone and the rolls
// side is asked once.
func TestBendTheSameCardTwice(t *testing.T) {
	w := newBendWorld(t, nil)
	_, cp := w.fate("Edge", "h-tam", BendEdge)
	w.must2(w.bend(w.tam, cp, "roll-1", nil))
	if _, err := w.bend(w.tam, cp, "roll-1", nil); err == nil || (code(err) != http.StatusNotFound && code(err) != http.StatusConflict) {
		t.Fatalf("second play: %v", err)
	}
	if len(w.bender.calls) != 1 || len(w.story.played) != 1 {
		t.Errorf("asked %d times, story %d", len(w.bender.calls), len(w.story.played))
	}
}

func (fx *fixture) must2(_ *ActionResult, err error) {
	fx.t.Helper()
	fx.must(err)
}

// Two cards on one roll: the rolls side lets one bend it; the other card comes
// back to its hand.
func TestBendTwoCardsOnOneRollOneWins(t *testing.T) {
	w := newBendWorld(t, nil)
	_, first := w.fate("First", "h-tam", BendEdge)
	_, second := w.fate("Second", "h-tam", BendEdge)
	bent := false
	w.bender.fn = func(req BendRequest) (*BentRoll, error) {
		if bent {
			return nil, apperror.NewConflict("That roll was already bent.")
		}
		bent = true
		return &BentRoll{RollID: req.RollID, How: req.How, Note: req.Card + ": bane turned into an edge"}, nil
	}
	w.must2(w.bend(w.tam, first, "roll-1", nil))
	if _, err := w.bend(w.tam, second, "roll-1", nil); code(err) != http.StatusConflict {
		t.Fatalf("second card: %v", err)
	}
	if w.copy(first).Zone != ZoneUsed || w.copy(second).Zone != ZoneHand || !w.copy(second).FaceUp {
		t.Errorf("first in %s, second in %s", w.copy(first).Zone, w.copy(second).Zone)
	}
	if len(w.story.played) != 1 || w.story.played[0].CardName != "First" {
		t.Errorf("story = %+v", w.story.played)
	}
}

// After the card is spent the rolls side is asked on a context of its own, so a
// player closing the tab cannot strand a spent card.
func TestBendRunsOnAContextCutLooseFromTheRequest(t *testing.T) {
	w := newBendWorld(t, nil)
	_, cp := w.fate("Edge", "h-tam", BendEdge)
	ctx, cancel := context.WithCancel(bg)
	cancel()
	if _, err := w.svc.Bend(ctx, camp, w.deck, cp, w.tam, BendInput{RollID: "roll-1"}); err != nil {
		t.Fatal(err)
	}
	if !w.bender.hadCtx || w.bender.ctxErr != nil {
		t.Errorf("the rolls side was called on a cancelled context: %v", w.bender.ctxErr)
	}
}

// A failure that comes after the roll was written must not hand the card back:
// the roll says which copy bent it, and a bend that landed is carried on to the
// story and the reply. A refusal is believed without asking; a failure with no
// bend on the roll puts the card back in the hand.
func TestBendLostReplyAfterTheRollWasBent(t *testing.T) {
	bent := &BentRoll{RollID: "roll-1", Note: "Edge: bane turned into an edge", Label: "Might, edge", Formula: "2d10+5", Total: 14,
		Dice: []BentDie{{Sides: 10, Value: 4}, {Sides: 10, Value: 5}}, OldLabel: "Might, bane", OldTotal: 10}
	for name, fail := range map[string]error{
		"a timeout":   context.DeadlineExceeded,
		"a plain bug": errors.New("sql: connection reset"),
		"a 500":       apperror.NewInternal(errors.New("write failed after commit")),
	} {
		t.Run(name, func(t *testing.T) {
			w := newBendWorld(t, nil)
			_, cp := w.fate("Edge", "h-tam", BendEdge)
			w.bender.fn = func(BendRequest) (*BentRoll, error) { return nil, fail }
			w.bender.landed = func(roll, copyID string) *BentRoll {
				if roll == "roll-1" && copyID == cp {
					return bent
				}
				return nil
			}
			res, err := w.bend(w.tam, cp, "roll-1", nil)
			if err != nil || res == nil || res.Bend == nil {
				t.Fatalf("res %v err %v, want the bend that landed", res, err)
			}
			if res.Bend.How != BendEdge || res.Bend.Label != "Might, edge" || res.Bend.Total != 14 {
				t.Errorf("reply = %+v", res.Bend)
			}
			if w.copy(cp).Zone == ZoneHand {
				t.Error("the card was handed back for a roll that was bent")
			}
			if len(w.story.played) != 1 {
				t.Errorf("the story heard %d plays, want 1", len(w.story.played))
			}
			if acts := w.logActions(); len(acts) != 1 || acts[0] != ActPlay {
				t.Errorf("log = %v, want one play", acts)
			}
			if len(w.bender.calls) == 0 || w.bender.calls[0].CopyID != cp {
				t.Errorf("the roll was not told which copy bent it: %+v", w.bender.calls)
			}
		})
	}

	t.Run("a refusal is not second-guessed", func(t *testing.T) {
		w := newBendWorld(t, nil)
		_, cp := w.fate("Edge", "h-tam", BendEdge)
		w.bender.fn = func(BendRequest) (*BentRoll, error) { return nil, apperror.NewConflict("That roll was already bent.") }
		w.bender.landed = func(string, string) *BentRoll { return bent }
		if _, err := w.bend(w.tam, cp, "roll-1", nil); code(err) != http.StatusConflict {
			t.Fatalf("code %d (%v)", code(err), err)
		}
		if len(w.bender.checked) != 0 || w.copy(cp).Zone != ZoneHand {
			t.Errorf("checked %v, card in %s", w.bender.checked, w.copy(cp).Zone)
		}
	})

	t.Run("a bend by another card does not count", func(t *testing.T) {
		w := newBendWorld(t, nil)
		_, cp := w.fate("Edge", "h-tam", BendEdge)
		w.bender.fn = func(BendRequest) (*BentRoll, error) { return nil, errors.New("sql: gone") }
		w.bender.landed = func(_, copyID string) *BentRoll {
			if copyID == "someone-else" {
				return bent
			}
			return nil
		}
		if _, err := w.bend(w.tam, cp, "roll-1", nil); code(err) != http.StatusInternalServerError || !strings.Contains(err.Error(), "back in your hand") {
			t.Fatalf("code %d (%v)", code(err), err)
		}
		if w.copy(cp).Zone != ZoneHand || len(w.story.played) != 0 {
			t.Errorf("card in %s", w.copy(cp).Zone)
		}
	})
}

// A card dealt back from the pile keeps the hand open or closed as it was.
func TestBendUndoneFromThePileKeepsTheHandOpen(t *testing.T) {
	w := newBendWorld(t, nil)
	_, cp := w.fate("Edge", "h-tam", BendEdge, func(c *CreateCardInput) { c.Fate = FateBack })
	w.repo.copies[w.repo.index(cp)].Open = true
	w.bender.fn = func(BendRequest) (*BentRoll, error) { return nil, apperror.NewConflict("That roll was already bent.") }
	if _, err := w.bend(w.tam, cp, "roll-1", nil); code(err) != http.StatusConflict {
		t.Fatalf("code %d (%v)", code(err), err)
	}
	found := false
	for _, c := range w.repo.copies {
		if c.Zone == ZoneHand && c.HolderEntityID == "h-tam" {
			found = true
			if !c.Open {
				t.Error("the card dealt back lost its open mark")
			}
		}
	}
	if !found {
		t.Error("the card was not dealt back")
	}
}

// The Table's offer lists only the viewer's own face-up fate cards that a play
// on a roll could use; nobody learns of another hand or of a face-down card.
func TestFateHandListsOnlyTheViewersOwnFaceUpFateCards(t *testing.T) {
	w := newBendWorld(t, nil)
	_, edge := w.fate("Steady hand", "h-tam", BendEdge)
	_, again := w.fate("Grit", "h-tam", BendReroll)
	_, down := w.fate("Hidden", "h-tam", BendEdge)
	w.place(down, ZoneHand, "h-tam", false)
	w.fate("Not tam's", "h-ilse", BendEdge)
	_, ask := w.fate("Needs a yes", "h-tam", BendEdge, func(c *CreateCardInput) { c.AskFirst = true })
	w.card(w.deck, CreateCardInput{Name: "Plain", Words: "w"})

	got, err := w.svc.FateHand(bg, camp, w.tam)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]FateCard{}
	for _, c := range got {
		names[c.Name] = c
	}
	if len(got) != 2 || names["Steady hand"].CopyID != edge || names["Steady hand"].How != BendEdge ||
		names["Grit"].CopyID != again || names["Grit"].How != BendReroll || names["Grit"].HeroID != "h-tam" || names["Grit"].DeckID != w.deck {
		t.Fatalf("list = %+v", got)
	}
	if _, listed := names["Needs a yes"]; listed {
		t.Errorf("a card %s that waits for a Director's yes was offered to its player", ask)
	}
	if got, err := w.svc.FateHand(bg, camp, w.dir); err != nil || len(got) != 0 {
		t.Errorf("a Director who holds no hero was given %+v (%v)", got, err)
	}
	if got, err := w.svc.FateHand(bg, camp, w.visitor); code(err) != http.StatusNotFound || len(got) != 0 {
		t.Errorf("a stranger was given %+v (%v), want a 404", got, err)
	}
}

// The deadline that fails the ask must not fail the check that follows it or the
// restore: a bend that landed just before the deadline is found and kept, and a
// roll that was not bent gets its card back.
func TestBendFollowUpsDoNotShareTheDeadThatFailedTheAsk(t *testing.T) {
	old := effectsBudget
	effectsBudget = 50 * time.Millisecond
	t.Cleanup(func() { effectsBudget = old })

	t.Run("the bend landed", func(t *testing.T) {
		w := newBendWorld(t, nil)
		_, cp := w.fate("Edge", "h-tam", BendEdge)
		w.bender.stall = true
		w.bender.landed = func(roll, copyID string) *BentRoll {
			if w.bender.bent && roll == "roll-1" && copyID == cp {
				return &BentRoll{RollID: "roll-1", Label: "Might, edge", Total: 14}
			}
			return nil
		}
		res, err := w.bend(w.tam, cp, "roll-1", nil)
		if err != nil || res == nil || res.Bend == nil || res.Bend.Total != 14 {
			t.Fatalf("res %v err %v, want the bend that landed to be found on a context of its own", res, err)
		}
		if w.copy(cp).Zone == ZoneHand {
			t.Error("the card was handed back for a roll that was bent")
		}
	})

	t.Run("nothing landed, so the card goes back", func(t *testing.T) {
		w := newBendWorld(t, nil)
		_, cp := w.fate("Edge", "h-tam", BendEdge)
		w.bender.stall = true
		_, err := w.bend(w.tam, cp, "roll-1", nil)
		if err == nil || w.copy(cp).Zone != ZoneHand {
			t.Fatalf("err %v, card in %s: the restore must run on a context of its own", err, w.copy(cp).Zone)
		}
		if strings.Contains(err.Error(), "Tell your Director") {
			t.Errorf("the card is back, so the Director need not be told: %v", err)
		}
	})
}
