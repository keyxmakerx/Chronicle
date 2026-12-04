package decks

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/changesource"
	"github.com/keyxmakerx/chronicle/internal/patch"
)

// storedEffects reads a card's effects as stored.
func (w *effectsWorld) storedEffects(card string) []Effect { return w.repo.cards[card].Effects }

// A card's effects are checked against the character sheet when it is saved.
func TestEffectsAreCheckedAgainstTheSheetOnSave(t *testing.T) {
	cases := []struct {
		name    string
		effects EffectList
		wantErr string // "" when it must save
	}{
		{"a number", EffectList{num("stamina_current", 5)}, ""},
		{"a negative number", EffectList{num("surges", -2)}, ""},
		{"a condition", EffectList{cond("conditions_json", "prone")}, ""},
		{"four effects", EffectList{num("stamina_current", 1), num("surges", 1), cond("conditions_json", "prone"), cond("conditions_json", "dazed")}, ""},
		{"none", nil, ""},
		{"an unknown field is named", EffectList{num("doom", 1)}, `"doom"`},
		{"a field of another sheet is named", EffectList{cond("not_a_field", "prone")}, `"not_a_field"`},
		{"a number on a conditions field", EffectList{num("conditions_json", 1)}, "not a number"},
		{"a condition on a counter", EffectList{cond("stamina_current", "prone")}, "not a list of conditions"},
		{"a condition the field does not allow", EffectList{cond("conditions_json", "flying")}, `"flying"`},
		{"an amount of zero", EffectList{num("surges", 0)}, "not 0"},
		{"an amount past 999", EffectList{num("surges", 1000)}, "999"},
		{"the same number twice", EffectList{num("surges", 1), num("surges", 2)}, "repeats"},
		{"the same condition twice", EffectList{cond("conditions_json", "prone"), cond("conditions_json", "prone")}, "repeats"},
		{"five effects", EffectList{num("surges", 1), num("stamina_current", 1), cond("conditions_json", "prone"), cond("conditions_json", "dazed"), cond("conditions_json", "bleeding")}, "at most 4"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newEffectsWorld(t)
			_, err := w.svc.CreateCard(bg, camp, w.deck, w.dir, CreateCardInput{Name: "A", Effects: tc.effects})
			if tc.wantErr == "" {
				w.must(err)
				return
			}
			if code(err) != http.StatusUnprocessableEntity && code(err) != http.StatusBadRequest {
				t.Fatalf("code = %d (%v), want a plain refusal", code(err), err)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("refusal %q does not say %q", err, tc.wantErr)
			}
			if len(w.repo.cards) != 0 {
				t.Errorf("a refused card was stored")
			}
		})
	}
}

// Without a sheet no effect can be saved, and a card with none saves as ever.
func TestEffectsNeedASheet(t *testing.T) {
	fx := newFixture(t)
	deck := fx.deck("D", KindHero, nil)
	if _, err := fx.svc.CreateCard(bg, camp, deck, fx.dir, CreateCardInput{Name: "A", Effects: EffectList{num("surges", 1)}}); err == nil {
		t.Fatal("an effect was saved with no sheet to check it against")
	}
	if _, err := fx.svc.CreateCard(bg, camp, deck, fx.dir, CreateCardInput{Name: "B"}); err != nil {
		t.Fatalf("a card with no effects must still save: %v", err)
	}
}

// The saved effect names the field as the sheet does and the Director's card
// carries the list.
func TestSavedEffectsCarryTheSheetsLabelAndReachTheDirector(t *testing.T) {
	w := newEffectsWorld(t)
	w.card(w.deck, CreateCardInput{Name: "A", Effects: EffectList{{Kind: EffectNumber, Field: "surges", By: 2, Label: "client's idea"}}})
	view := mustGet(t, w.fixture, w.deck, w.dir).(DirectorDeck)
	got := view.Cards[0].Effects
	if len(got) != 1 || got[0].Label != "Surges" || got[0].By != 2 || got[0].Field != "surges" {
		t.Fatalf("director card effects = %+v", got)
	}
	w.card(w.deck, CreateCardInput{Name: "Plain"})
	for _, c := range mustGet(t, w.fixture, w.deck, w.dir).(DirectorDeck).Cards {
		if c.Name == "Plain" && (c.Effects == nil || len(c.Effects) != 0) {
			t.Errorf("a card with no effects must carry an empty list, got %#v", c.Effects)
		}
	}
}

// The request decoder refuses what it cannot read, naming the part.
func TestEffectListDecoder(t *testing.T) {
	cases := []struct {
		name, body, wantErr string
	}{
		{"null", `null`, ""},
		{"empty", `[]`, ""},
		{"a number", `[{"kind":"number","field":"surges","by":-3}]`, ""},
		{"a condition", `[{"kind":"condition","field":"conditions_json","value":"prone"}]`, ""},
		{"not a list", `{"kind":"number"}`, "must be a list"},
		{"unknown kind", `[{"kind":"heal","field":"x","by":1}]`, `"kind"`},
		{"unknown key", `[{"kind":"number","field":"x","by":1,"crit":true}]`, `"crit"`},
		{"no field", `[{"kind":"number","by":1}]`, `"field"`},
		{"by on a condition", `[{"kind":"condition","field":"x","value":"prone","by":2}]`, `"by"`},
		{"value on a number", `[{"kind":"number","field":"x","by":2,"value":"prone"}]`, `"value"`},
		{"a fraction", `[{"kind":"number","field":"x","by":1.5}]`, `"by"`},
		{"past 999", `[{"kind":"number","field":"x","by":1000}]`, `"by"`},
		{"past -999", `[{"kind":"number","field":"x","by":-1000}]`, `"by"`},
		{"text for by", `[{"kind":"number","field":"x","by":"2"}]`, `"by"`},
		{"five", `[{"kind":"number","field":"a","by":1},{"kind":"number","field":"b","by":1},{"kind":"number","field":"c","by":1},{"kind":"number","field":"d","by":1},{"kind":"number","field":"e","by":1}]`, "at most 4"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var l EffectList
			err := json.Unmarshal([]byte(tc.body), &l)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("err = %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("err = %v, want one saying %s", err, tc.wantErr)
			}
		})
	}
}

// An update is partial: absent keeps the effects, [] and null clear them, a list
// replaces them, and an edit that does not carry them never re-checks them.
func TestUpdatingACardsEffectsIsPartial(t *testing.T) {
	setup := func(t *testing.T) (*effectsWorld, string) {
		w := newEffectsWorld(t)
		return w, w.card(w.deck, CreateCardInput{Name: "A", Words: "old", Effects: EffectList{num("surges", 2)}})
	}
	cases := []struct {
		name string
		in   UpdateCardInput
		want int // effects left
	}{
		{"absent keeps", UpdateCardInput{Words: patchOf("new")}, 1},
		{"empty list clears", UpdateCardInput{Effects: patchOf(EffectList{})}, 0},
		{"null clears", UpdateCardInput{Effects: patch.Null[EffectList]()}, 0},
		{"a list replaces", UpdateCardInput{Effects: patchOf(EffectList{num("stamina_current", 4), cond("conditions_json", "dazed")})}, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, card := setup(t)
			_, err := w.svc.UpdateCard(bg, camp, w.deck, card, w.dir, tc.in)
			w.must(err)
			if got := len(w.storedEffects(card)); got != tc.want {
				t.Errorf("effects = %d, want %d", got, tc.want)
			}
		})
	}
	t.Run("a bad list is refused and the old one stays", func(t *testing.T) {
		w, card := setup(t)
		_, err := w.svc.UpdateCard(bg, camp, w.deck, card, w.dir, UpdateCardInput{Effects: patchOf(EffectList{num("doom", 1)})})
		if err == nil || !strings.Contains(err.Error(), `"doom"`) {
			t.Fatalf("err = %v", err)
		}
		if got := w.storedEffects(card); len(got) != 1 || got[0].Field != "surges" {
			t.Errorf("effects = %+v", got)
		}
	})
	t.Run("a words edit is not stopped by a field the sheet lost", func(t *testing.T) {
		w, card := setup(t)
		w.sheet.fields = w.sheet.fields[:1] // surges is gone from the sheet
		_, err := w.svc.UpdateCard(bg, camp, w.deck, card, w.dir, UpdateCardInput{Words: patchOf("new")})
		w.must(err)
	})
}

// Keeping a card in another deck carries its effects over, and a copy of a
// deck does too.
func TestKeepAndDeckCopyCarryEffects(t *testing.T) {
	w := newEffectsWorld(t)
	_, copyID := w.cardInHand("A", "h-tam", num("surges", 2), cond("conditions_json", "prone"))
	target := w.fixture.deck("Elsewhere", KindHero, nil)
	_, err := w.svc.Act(bg, camp, w.deck, copyID, "keep", w.dir, ActInput{TargetDeckID: target})
	w.must(err)
	var kept Card
	for _, c := range w.repo.cards {
		if c.DeckID == target {
			kept = c
		}
	}
	if len(kept.Effects) != 2 || kept.Effects[0].Field != "surges" || kept.Effects[1].Value != "prone" {
		t.Errorf("kept card effects = %+v", kept.Effects)
	}
	dup, _, err := w.from(CreateFromInput{Name: "Copy", Kind: KindHero, DeckID: w.deck})
	w.must(err)
	for _, c := range w.repo.cards {
		if c.DeckID == dup.ID && len(c.Effects) != 2 {
			t.Errorf("a copied deck's card has effects %+v", c.Effects)
		}
	}
}

// ---- playing -----------------------------------------------------------------

// Playing a card from a hero's hand puts its effects on that hero and says what
// they did; the copy still ends where its fate sends it.
func TestPlayingACardAppliesItsEffects(t *testing.T) {
	cases := []struct {
		name   string
		by     func(w *effectsWorld) Viewer
		hero   string
		prep   func(w *effectsWorld)
		assert func(t *testing.T, w *effectsWorld, res *ActionResult)
	}{
		{"the owner plays", func(w *effectsWorld) Viewer { return w.tam }, "h-tam", func(w *effectsWorld) { w.sheet.nums["h-tam"] = map[string]int{"stamina_current": 15} },
			func(t *testing.T, w *effectsWorld, res *ActionResult) {
				if res.Effect == nil || res.Effect.ID == "" || res.Effect.Failed != "" || len(res.Effect.Lines) != 3 {
					t.Fatalf("effect = %+v", res.Effect)
				}
				l := res.Effect.Lines[0]
				if l.Field != "stamina_current" || l.Label != "Current Stamina" || *l.From != 15 || *l.To != 18 {
					t.Errorf("clamped line = %+v, want 15 to 18", l)
				}
				if c := res.Effect.Lines[2]; c.Condition != "prone" || c.Already || c.From != nil {
					t.Errorf("condition line = %+v", c)
				}
				if w.sheet.nums["h-tam"]["surges"] != 2 || len(w.sheet.conds["h-tam"]) != 1 {
					t.Errorf("sheet = %v %v", w.sheet.nums, w.sheet.conds)
				}
				if len(w.plays.plays) != 1 || w.plays.plays[0].HeroID != "h-tam" || w.plays.plays[0].PlayedBy != "u-tam" ||
					w.plays.plays[0].LeftZone != ZoneUsed || w.plays.plays[0].CardName != "A" {
					t.Errorf("recorded = %+v", w.plays.plays)
				}
			}},
		{"a Director plays for the hero", func(w *effectsWorld) Viewer { return w.dir }, "h-tam", nil,
			func(t *testing.T, w *effectsWorld, res *ActionResult) {
				if res.Effect == nil || w.sheet.nums["h-tam"]["surges"] != 2 || w.plays.plays[0].PlayedBy != "u-dir" {
					t.Errorf("effect = %+v plays = %+v", res.Effect, w.plays.plays)
				}
			}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newEffectsWorld(t)
			_, copyID := w.cardInHand("A", tc.hero, num("stamina_current", 9), num("surges", 2), cond("conditions_json", "prone"))
			if tc.prep != nil {
				tc.prep(w)
			}
			res, err := w.play(tc.by(w), copyID)
			w.must(err)
			if z := w.copy(copyID).Zone; z != ZoneUsed {
				t.Errorf("copy is in %s, want used", z)
			}
			tc.assert(t, w, res)
		})
	}
}

// A play with no hero, or with no effects, applies nothing and says nothing.
func TestPlaysThatApplyNothing(t *testing.T) {
	t.Run("the party's hand has no hero", func(t *testing.T) {
		w := newEffectsWorld(t)
		party := w.fixture.deck("Fortune", KindParty, &SettingsInput{Arrives: ptr("up")})
		card := w.card(party, CreateCardInput{Name: "P", Effects: EffectList{num("surges", 2)}})
		cp := w.copiesOf(card)[0]
		w.place(cp, ZoneHand, "", true)
		res, err := w.svc.Act(bg, camp, party, cp, "play", w.tam, ActInput{})
		w.must(err)
		if res.Effect != nil || w.sheet.applied != 0 || len(w.plays.plays) != 0 {
			t.Errorf("effect %+v, applied %d, plays %d: the party has no hero to change", res.Effect, w.sheet.applied, len(w.plays.plays))
		}
	})
	t.Run("a card with no effects", func(t *testing.T) {
		w := newEffectsWorld(t)
		_, cp := w.cardInHand("A", "h-tam")
		res, err := w.play(w.tam, cp)
		w.must(err)
		raw, _ := json.Marshal(res)
		if res.Effect != nil || strings.Contains(string(raw), `"effect"`) || w.sheet.applied != 0 {
			t.Errorf("reply %s", raw)
		}
	})
	t.Run("no sheet wired", func(t *testing.T) {
		fx := newFixture(t)
		deck := fx.deck("D", KindHero, nil)
		card := fx.card(deck, CreateCardInput{Name: "A"})
		fx.repo.cards[card] = withEffects(fx.repo.cards[card], num("surges", 2))
		cp := fx.copiesOf(card)[0]
		fx.place(cp, ZoneHand, "h-tam", true)
		res, err := fx.svc.Act(bg, camp, deck, cp, "play", fx.tam, ActInput{})
		fx.must(err)
		if res.Effect != nil {
			t.Errorf("effect = %+v with no sheet", res.Effect)
		}
	})
}

func withEffects(c Card, e ...Effect) Card { c.Effects = e; return c }

// A failed apply never fails the move: the card is played, the reply says so in
// a plain sentence, and nothing is recorded.
func TestAFailedApplyLeavesTheCardPlayed(t *testing.T) {
	cases := []struct {
		name string
		boom func(w *effectsWorld)
	}{
		{"the sheet refuses", func(w *effectsWorld) { w.sheet.applyErr = errTest("no such hero") }},
		{"the sheet panics", func(w *effectsWorld) { w.sheet.panicApply = true }},
		{"the record fails", func(w *effectsWorld) { w.plays.failRecord = true }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newEffectsWorld(t)
			_, cp := w.cardInHand("A", "h-tam", num("surges", 2))
			tc.boom(w)
			res, err := w.play(w.tam, cp)
			w.must(err)
			if z := w.copy(cp).Zone; z != ZoneUsed {
				t.Errorf("copy is in %s: the move must stand", z)
			}
			if res.Effect == nil || res.Effect.Failed == "" || res.Effect.ID != "" || len(res.Effect.Lines) != 0 {
				t.Fatalf("effect = %+v", res.Effect)
			}
			if !strings.HasPrefix(res.Effect.Failed, "The card was played") {
				t.Errorf("failed sentence = %q", res.Effect.Failed)
			}
			if len(w.plays.plays) != 0 {
				t.Errorf("a failed apply recorded %+v", w.plays.plays)
			}
			if w.sheet.nums["h-tam"]["surges"] != 0 {
				t.Errorf("the sheet kept a change the record could not undo: %v", w.sheet.nums)
			}
		})
	}
}

type errTest string

func (e errTest) Error() string { return string(e) }

// An ask-first card applies nothing when asked, and applies once when a
// Director says yes.
func TestAskFirstAppliesOnTheDirectorsYes(t *testing.T) {
	w := newEffectsWorld(t)
	card := w.card(w.deck, CreateCardInput{Name: "A", AskFirst: true, Effects: EffectList{num("surges", 2)}})
	cp := w.copiesOf(card)[0]
	w.place(cp, ZoneHand, "h-tam", true)
	res, err := w.play(w.tam, cp)
	w.must(err)
	if res.Effect != nil || w.sheet.applied != 0 {
		t.Fatalf("an ask applied effects: %+v", res.Effect)
	}
	res, err = w.svc.Act(bg, camp, w.deck, cp, "approve", w.dir, ActInput{})
	w.must(err)
	if res.Effect == nil || len(res.Effect.Lines) != 1 || w.sheet.nums["h-tam"]["surges"] != 2 {
		t.Errorf("after the Yes: effect %+v sheet %v", res.Effect, w.sheet.nums)
	}
	if w.plays.plays[0].PlayedBy != "u-dir" {
		t.Errorf("the Yes is the Director's play, got %q", w.plays.plays[0].PlayedBy)
	}
	// A turn-down applies nothing.
	card2 := w.card(w.deck, CreateCardInput{Name: "B", AskFirst: true, Effects: EffectList{num("surges", 2)}})
	cp2 := w.copiesOf(card2)[0]
	w.place(cp2, ZoneHand, "h-tam", true)
	_, err = w.play(w.tam, cp2)
	w.must(err)
	_, err = w.svc.Act(bg, camp, w.deck, cp2, "turn-down", w.dir, ActInput{})
	w.must(err)
	if w.sheet.applied != 1 {
		t.Errorf("a turn-down applied effects (%d applies)", w.sheet.applied)
	}
}

// The sheet work after a committed move does not die with the request: it runs
// on a context that keeps the request's values, drops its cancellation, has its
// own deadline, and says the write is the player's own card play.
func TestEffectsRunOnAContextOfTheirOwn(t *testing.T) {
	w := newEffectsWorld(t)
	_, cp := w.cardInHand("A", "h-tam", num("surges", 2))
	ctx, cancel := context.WithCancel(bg)
	cancel()
	res, err := w.svc.Act(ctx, camp, w.deck, cp, "play", w.tam, ActInput{})
	w.must(err)
	if res.Effect == nil || res.Effect.Failed != "" || w.sheet.nums["h-tam"]["surges"] != 2 {
		t.Fatalf("a cancelled request lost the effects: %+v", res.Effect)
	}
	if w.sheet.applyCtxErr != nil {
		t.Error("the apply ran on the cancelled request's context")
	}
	if _, ok := w.sheet.applyCtx.Deadline(); !ok {
		t.Error("the apply has no deadline of its own")
	}
	src, ok := changesource.From(w.sheet.applyCtx)
	if !ok || src.Kind != changesource.KindWeb || src.UserID != "u-tam" || src.Label != "card: A" {
		t.Errorf("change source = %+v, %v", src, ok)
	}

	// The undo runs the same way, even when the request is already cancelled.
	if _, err := w.svc.UndoEffect(ctx, camp, res.Effect.ID, w.tam); err != nil {
		t.Fatal(err)
	}
	if w.sheet.undoCtxErr != nil || w.sheet.nums["h-tam"]["surges"] != 0 {
		t.Errorf("undo ctx err %v, surges %d", w.sheet.undoCtxErr, w.sheet.nums["h-tam"]["surges"])
	}
	if src, _ := changesource.From(w.sheet.undoCtx); src.UserID != "u-tam" || src.Label != "card: A" {
		t.Errorf("undo change source = %+v", src)
	}
	if dl, _ := w.sheet.applyCtx.Deadline(); time.Until(dl) > effectsBudget {
		t.Errorf("deadline %v is longer than the budget", time.Until(dl))
	}
}

// A refusal's own plain sentence reaches the Director; anything else is the
// general one.
func TestAFailedApplySaysWhy(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"the sheet's sentence", apperror.NewConflict("The hero's page is in the Trash"), "in the Trash"},
		{"an unknown failure", errTest("sql: connection refused"), "Change it by hand"},
		{"a server error's detail stays hidden", apperror.NewInternal(errTest("secret dsn")), "Change it by hand"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newEffectsWorld(t)
			_, cp := w.cardInHand("A", "h-tam", num("surges", 2))
			w.sheet.applyErr = tc.err
			res, err := w.play(w.tam, cp)
			w.must(err)
			if res.Effect == nil || !strings.Contains(res.Effect.Failed, tc.want) || strings.Contains(res.Effect.Failed, "secret") {
				t.Errorf("effect = %+v, want a failure saying %q", res.Effect, tc.want)
			}
		})
	}
}

// A Director's Yes answered through Asks returns the apply's own reply, a
// failure included, however long the Director took.
func TestTheDirectorsYesReturnsTheAppliesOwnReply(t *testing.T) {
	setup := func(t *testing.T) (*effectsWorld, string) {
		asks := &recAsks{waiting: map[string]bool{}}
		w := newEffectsWorld(t, WithAsks(asks))
		asks.svc = w.svc
		card := w.card(w.deck, CreateCardInput{Name: "A", AskFirst: true, Effects: EffectList{num("surges", 2)}})
		cp := w.copiesOf(card)[0]
		w.place(cp, ZoneHand, "h-tam", true)
		if _, err := w.play(w.tam, cp); err != nil {
			t.Fatal(err)
		}
		return w, cp
	}
	t.Run("applied", func(t *testing.T) {
		w, cp := setup(t)
		res, err := w.svc.Act(bg, camp, w.deck, cp, "approve", w.dir, ActInput{})
		w.must(err)
		if res.Effect == nil || res.Effect.ID == "" || len(res.Effect.Lines) != 1 {
			t.Fatalf("effect = %+v", res.Effect)
		}
	})
	t.Run("failed", func(t *testing.T) {
		w, cp := setup(t)
		w.sheet.applyErr = apperror.NewConflict("The hero's page is in the Trash")
		res, err := w.svc.Act(bg, camp, w.deck, cp, "approve", w.dir, ActInput{})
		w.must(err)
		if res.Effect == nil || !strings.Contains(res.Effect.Failed, "in the Trash") {
			t.Fatalf("the failure did not reach the Director's reply: %+v", res.Effect)
		}
	})
}
