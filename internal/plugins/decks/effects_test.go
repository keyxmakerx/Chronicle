package decks

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/patch"
)

// storedEffects reads a card's effects as the deck stores them, which is a
// bend only.
func (w *effectsWorld) storedEffects(card string) []Effect { return w.repo.cards[card].Effects }

// ruleEffects reads a card's number and condition effects from its rule.
func (w *effectsWorld) ruleEffects(card string) []Effect { return w.rules.rules[card].Effects }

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
			if len(w.repo.cards) != 0 || len(w.rules.rules) != 0 {
				t.Errorf("a refused card or rule was stored")
			}
		})
	}
}

// Without a Workshop no sheet effect can be saved, and a card with none, or a
// fate card's bend, saves as ever.
func TestEffectsNeedTheWorkshop(t *testing.T) {
	fx := newFixture(t)
	deck := fx.deck("D", KindHero, nil)
	if _, err := fx.svc.CreateCard(bg, camp, deck, fx.dir, CreateCardInput{Name: "A", Effects: EffectList{num("surges", 1)}}); err == nil {
		t.Fatal("an effect was saved with no sheet to check it against")
	}
	if _, err := fx.svc.CreateCard(bg, camp, deck, fx.dir, CreateCardInput{Name: "B"}); err != nil {
		t.Fatalf("a card with no effects must still save: %v", err)
	}
	if _, err := fx.svc.CreateCard(bg, camp, deck, fx.dir, CreateCardInput{Name: "C", Effects: EffectList{{Kind: EffectBend, How: BendEdge}}}); err != nil {
		t.Fatalf("a fate card needs no Workshop: %v", err)
	}
}

// A number or a condition is saved in the card's rule, never with the card; a
// bend stays with the card and never reaches the rules.
func TestEffectsAreSavedAsRulesAndABendStaysWithTheCard(t *testing.T) {
	w := newEffectsWorld(t)
	sheet := w.card(w.deck, CreateCardInput{Name: "Surge", Effects: EffectList{num("surges", 2), cond("conditions_json", "prone")}})
	if got := w.storedEffects(sheet); len(got) != 0 {
		t.Errorf("a sheet effect was stored with the card: %+v", got)
	}
	r := w.rules.rules[sheet]
	if len(r.Effects) != 2 || r.Card != "Surge" || r.Deck != "Boons" || r.Effects[0].Label != "Surges" {
		t.Fatalf("rule = %+v", r)
	}
	fate := w.card(w.deck, CreateCardInput{Name: "Fate", Effects: EffectList{{Kind: EffectBend, How: BendReroll}}})
	if got := w.storedEffects(fate); len(got) != 1 || got[0].Kind != EffectBend {
		t.Errorf("a bend must be stored with the card: %+v", got)
	}
	if _, ok := w.rules.rules[fate]; ok || w.rules.sets != 1 {
		t.Errorf("a bend reached the rules: %+v, sets %d", w.rules.rules, w.rules.sets)
	}
}

// The Director's card, and a face that is shown, read the effects back from the
// rule; a face-down copy carries none.
func TestEffectsAreReadBackFromTheRule(t *testing.T) {
	w := newEffectsWorld(t)
	card, copyID := w.cardInHand("A", "h-tam", num("surges", 2))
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
	// Tam sees his face-up card's effects.
	pd := mustGet(t, w.fixture, w.deck, w.tam).(PlayerDeck)
	var face *Face
	for _, h := range pd.Hands {
		for _, c := range h.Hand {
			if c.ID == copyID {
				face = c.Face
			}
		}
	}
	if face == nil || len(face.Effects) != 1 || face.Effects[0].By != 2 {
		t.Fatalf("face = %+v", face)
	}
	// Turned face down, the same copy carries nothing of it.
	w.place(copyID, ZoneHand, "h-tam", false)
	raw, _ := json.Marshal(mustGet(t, w.fixture, w.deck, w.tam))
	if strings.Contains(string(raw), "Surges") || strings.Contains(string(raw), `"effects"`) {
		t.Errorf("a face-down copy leaks its effects: %s", raw)
	}
	_ = card
}

// A rule store that cannot be read leaves the deck opening, with no effects shown.
func TestADownWorkshopDoesNotStopADeckOpening(t *testing.T) {
	w := newEffectsWorld(t)
	w.card(w.deck, CreateCardInput{Name: "A", Effects: EffectList{num("surges", 2)}})
	w.rules.readErr = errRulesDown
	view, err := w.svc.Get(bg, camp, w.deck, w.dir)
	w.must(err)
	if got := view.(DirectorDeck).Cards[0].Effects; len(got) != 0 {
		t.Errorf("effects = %+v", got)
	}
}

// The Workshop's refusal reaches the Director as its own sentence, and nothing
// is stored; a card that then fails to store takes its rule back.
func TestTheWorkshopsRefusalStopsTheSave(t *testing.T) {
	w := newEffectsWorld(t)
	w.rules.setErr = errInvalid("the Workshop will not have it")
	_, err := w.svc.CreateCard(bg, camp, w.deck, w.dir, CreateCardInput{Name: "A", Effects: EffectList{num("surges", 2)}})
	if code(err) != http.StatusUnprocessableEntity && code(err) != http.StatusBadRequest || !strings.Contains(err.Error(), "will not have it") {
		t.Fatalf("err = %v", err)
	}
	if len(w.repo.cards) != 0 {
		t.Error("a card was stored although its rule was refused")
	}
	// A duplicate name fails at the store, after the rule was saved.
	w.card(w.deck, CreateCardInput{Name: "Twin"})
	_, err = w.svc.CreateCard(bg, camp, w.deck, w.dir, CreateCardInput{Name: "Twin", Effects: EffectList{num("surges", 2)}})
	if err == nil {
		t.Fatal("a second card of the same name was stored")
	}
	if len(w.rules.rules) != 0 || w.rules.forgets != 1 {
		t.Errorf("the rule of a card that was not stored is left: %+v (forgets %d)", w.rules.rules, w.rules.forgets)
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
			before := w.rules.sets
			_, err := w.svc.UpdateCard(bg, camp, w.deck, card, w.dir, tc.in)
			w.must(err)
			if got := len(w.ruleEffects(card)); got != tc.want {
				t.Errorf("effects = %d, want %d", got, tc.want)
			}
			if !tc.in.Effects.Present() && w.rules.sets != before {
				t.Errorf("an edit that does not carry effects rewrote the rule")
			}
		})
	}
	t.Run("a bad list is refused and the old one stays", func(t *testing.T) {
		w, card := setup(t)
		_, err := w.svc.UpdateCard(bg, camp, w.deck, card, w.dir, UpdateCardInput{Effects: patchOf(EffectList{num("doom", 1)})})
		if err == nil || !strings.Contains(err.Error(), `"doom"`) {
			t.Fatalf("err = %v", err)
		}
		if got := w.ruleEffects(card); len(got) != 1 || got[0].Field != "surges" {
			t.Errorf("effects = %+v", got)
		}
	})
	t.Run("a words edit is not stopped by a field the sheet lost", func(t *testing.T) {
		w, card := setup(t)
		w.rules.fields = w.rules.fields[:1] // surges is gone from the sheet
		_, err := w.svc.UpdateCard(bg, camp, w.deck, card, w.dir, UpdateCardInput{Words: patchOf("new")})
		w.must(err)
	})
	t.Run("a bend replaces a number: the rule goes and the bend is stored", func(t *testing.T) {
		w, card := setup(t)
		_, err := w.svc.UpdateCard(bg, camp, w.deck, card, w.dir, UpdateCardInput{Effects: patchOf(EffectList{{Kind: EffectBend, How: BendEdge}})})
		w.must(err)
		if len(w.ruleEffects(card)) != 0 || len(w.storedEffects(card)) != 1 {
			t.Errorf("rule %+v stored %+v", w.ruleEffects(card), w.storedEffects(card))
		}
	})
	t.Run("a card that fails to store puts its rule back", func(t *testing.T) {
		w, card := setup(t)
		w.card(w.deck, CreateCardInput{Name: "Taken"})
		_, err := w.svc.UpdateCard(bg, camp, w.deck, card, w.dir, UpdateCardInput{Name: patchOf("Taken"), Effects: patchOf(EffectList{num("stamina_current", 4)})})
		if err == nil {
			t.Fatal("a duplicate name was accepted")
		}
		if got := w.ruleEffects(card); len(got) != 1 || got[0].Field != "surges" {
			t.Errorf("the rule was left changed: %+v", got)
		}
	})
}

// A rename reaches the rule's labels without the card's effects being saved
// again; deleting a card or a deck removes its rules.
func TestRulesFollowTheirCards(t *testing.T) {
	t.Run("a card rename refreshes its rule", func(t *testing.T) {
		w := newEffectsWorld(t)
		card := w.card(w.deck, CreateCardInput{Name: "Old", Effects: EffectList{num("surges", 2)}})
		sets := w.rules.sets
		_, err := w.svc.UpdateCard(bg, camp, w.deck, card, w.dir, UpdateCardInput{Name: patchOf("New")})
		w.must(err)
		if r := w.rules.rules[card]; r.Card != "New" || len(r.Effects) != 1 || w.rules.sets != sets {
			t.Errorf("rule = %+v sets %d", r, w.rules.sets)
		}
	})
	t.Run("a deck rename refreshes every card's rule", func(t *testing.T) {
		w := newEffectsWorld(t)
		a := w.card(w.deck, CreateCardInput{Name: "A", Effects: EffectList{num("surges", 2)}})
		b := w.card(w.deck, CreateCardInput{Name: "B", Effects: EffectList{num("surges", 3)}})
		d := mustGet(t, w.fixture, w.deck, w.dir).(DirectorDeck)
		_, err := w.svc.Update(bg, camp, w.deck, w.dir, UpdateDeckInput{Name: patchOf("Renamed"), Version: patchOf(d.Version)})
		w.must(err)
		if w.rules.rules[a].Deck != "Renamed" || w.rules.rules[b].Deck != "Renamed" {
			t.Errorf("rules = %+v", w.rules.rules)
		}
	})
	t.Run("deleting a card removes its rule", func(t *testing.T) {
		w := newEffectsWorld(t)
		card := w.card(w.deck, CreateCardInput{Name: "A", Effects: EffectList{num("surges", 2)}})
		_, err := w.svc.DeleteCard(bg, camp, w.deck, card, w.dir)
		w.must(err)
		if len(w.rules.rules) != 0 {
			t.Errorf("rules = %+v", w.rules.rules)
		}
	})
	t.Run("deleting a deck removes its cards' rules", func(t *testing.T) {
		w := newEffectsWorld(t)
		w.card(w.deck, CreateCardInput{Name: "A", Effects: EffectList{num("surges", 2)}})
		w.card(w.deck, CreateCardInput{Name: "B", Effects: EffectList{num("surges", 3)}})
		w.must(w.svc.Delete(bg, camp, w.deck, w.dir))
		if len(w.rules.rules) != 0 {
			t.Errorf("rules = %+v", w.rules.rules)
		}
	})
}

// Keeping a card in another deck gives the new card its own rule, and a copy of
// a deck does too; a card that joins one of the same name keeps that card's.
func TestKeepAndDeckCopyCarryTheRule(t *testing.T) {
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
	got := w.ruleEffects(kept.ID)
	if len(got) != 2 || got[0].Field != "surges" || got[1].Value != "prone" || w.rules.rules[kept.ID].Deck != "Elsewhere" {
		t.Errorf("kept card rule = %+v", w.rules.rules[kept.ID])
	}
	dup, _, err := w.from(CreateFromInput{Name: "Copy", Kind: KindHero, DeckID: w.deck})
	w.must(err)
	n := 0
	for _, c := range w.repo.cards {
		if c.DeckID == dup.ID {
			n++
			if len(w.ruleEffects(c.ID)) != 2 {
				t.Errorf("a copied deck's card has rule effects %+v", w.ruleEffects(c.ID))
			}
		}
	}
	if n == 0 {
		t.Fatal("no cards were copied")
	}
}

// A keep has committed by the time its rule is copied, so a request that was
// cancelled meanwhile (a closed tab) must not leave the kept card without it.
func TestKeepCopiesTheRuleEvenIfTheRequestWasCancelled(t *testing.T) {
	w := newEffectsWorld(t)
	_, copyID := w.cardInHand("A", "h-tam", num("surges", 2))
	target := w.fixture.deck("Elsewhere", KindHero, nil)
	ctx, cancel := context.WithCancel(bg)
	cancel()
	_, err := w.svc.Act(ctx, camp, w.deck, copyID, "keep", w.dir, ActInput{TargetDeckID: target})
	w.must(err)
	for _, c := range w.repo.cards {
		if c.DeckID == target {
			if got := w.ruleEffects(c.ID); len(got) != 1 {
				t.Fatalf("kept card rule = %+v, want the copy of its rule", got)
			}
			return
		}
	}
	t.Fatal("no card was kept")
}

// A copied card the Workshop refuses is still copied, and the report says so.
func TestACopyTheWorkshopRefusesIsReported(t *testing.T) {
	w := newEffectsWorld(t)
	w.card(w.deck, CreateCardInput{Name: "A", Effects: EffectList{num("surges", 2)}})
	w.rules.setErr = errRulesDown
	_, rep, err := w.from(CreateFromInput{Name: "Copy", Kind: KindHero, DeckID: w.deck})
	w.must(err)
	found := false
	for _, n := range rep.Notes {
		found = found || strings.Contains(n, "without what it does")
	}
	if !found {
		t.Errorf("notes = %v", rep.Notes)
	}
}

// What the editor may offer is the Director's, and carries the recipe the
// effects are saved in once there is one.
func TestEffectFieldsOfferTheSheetAndTheRecipe(t *testing.T) {
	w := newEffectsWorld(t)
	v, err := w.svc.EffectFields(bg, camp, w.dir)
	w.must(err)
	if !v.Available || len(v.Fields) != 3 || v.RuleRecipe != "" {
		t.Errorf("view = %+v", v)
	}
	w.rules.recipe = "rec-1"
	if v, _ = w.svc.EffectFields(bg, camp, w.dir); v.RuleRecipe != "rec-1" {
		t.Errorf("view = %+v", v)
	}
	if _, err := w.svc.EffectFields(bg, camp, w.tam); code(err) != http.StatusForbidden && code(err) != http.StatusNotFound {
		t.Errorf("a player read the sheet's fields: %v", err)
	}
	if v, _ := newFixture(t).svc.EffectFields(bg, camp, w.dir); v.Available {
		t.Error("effects are offered with no Workshop")
	}
	_ = context.Background
}

// Playing a card changes no sheet from here: effects are the Workshop's now,
// run by the card.played rule, so the deck's reply carries no effect.
func TestPlayingACardAppliesNothingItself(t *testing.T) {
	w := newEffectsWorld(t)
	_, copyID := w.cardInHand("A", "h-tam", num("surges", 2))
	res, err := w.play(w.tam, copyID)
	w.must(err)
	if z := w.copy(copyID).Zone; z != ZoneUsed {
		t.Errorf("copy is in %s, want used", z)
	}
	raw, _ := json.Marshal(res)
	if strings.Contains(string(raw), `"effect"`) {
		t.Errorf("the reply carries an effect: %s", raw)
	}
}
