package decks

import (
	"context"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
)

// newAIRigWithRules is newAIRig over a service whose cards may carry
// effects, with the Homebrew rules they are saved as faked.
func newAIRigWithRules(t *testing.T) (*aiRig, *fakeRules) {
	t.Helper()
	rules := newFakeRules()
	fx := newFixture(t)
	newFactsFixture(t, fx, newFakeFacts())
	// The facts fixture builds its own service; this one adds the rules.
	fx.svc = NewService(fx.repo, fx.heroes, fx.members, WithNotifier(fx.cap), WithBell(fx.cap), WithPictures(fx.pics),
		WithRandom(func(int) int { return 0 }), WithFacts(newFakeFacts()), WithMoments(memMoments{repo: fx.repo}), WithCardRules(rules))
	rig := &aiRig{t: t, fx: fx, on: true}
	rig.ai = NewAI(fx.svc, aiPages{"tam": {"h-tam", "Tam"}}, func(context.Context, string) bool { return rig.on })
	kinds := rig.ai.Kinds()
	rig.deck, rig.card = kinds[0], kinds[1]
	return rig, rules
}

// A card block's effects are checked against the sheet at review, saved as
// the editor saves them, read back by the lookup with the fields they may
// name, and cleared by an empty list.
func TestAICardEffects(t *testing.T) {
	r, rules := newAIRigWithRules(t)
	r.applyDeck(aiRec("deck", "create", "Boons", map[string]any{"for": "hero", "hero": "Tam"}))

	plan := func(fields map[string]any) aiplug.Plan {
		fields["deck"] = "Boons"
		return r.card.Plan(bg, camp, aiDirector, aiRec("card", "create", "Second Wind", fields))
	}
	refusals := []struct {
		name   string
		fields map[string]any
		err    string
	}{
		{"a field the sheet has no play block for", map[string]any{"effects": []any{yaml{"kind": "number", "field": "gold", "by": 2}}}, `"gold" is not a field of the character sheet`},
		{"a condition the field does not allow", map[string]any{"effects": []any{yaml{"kind": "condition", "field": "conditions_json", "value": "on fire"}}}, `"on fire" is not one of the conditions`},
		{"an unknown key, by name", map[string]any{"effects": []any{yaml{"kind": "number", "field": "surges", "by": 1, "dice": "d6"}}}, `unknown key "dice"`},
		{"a bend beside another effect", map[string]any{"effects": []any{yaml{"kind": "bend", "how": "edge"}, yaml{"kind": "number", "field": "surges", "by": 1}}}, "a fate card does one thing"},
		{"a move of 0", map[string]any{"effects": []any{yaml{"kind": "number", "field": "surges", "by": 0}}}, "not 0"},
	}
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			if p := plan(tt.fields); !strings.Contains(p.Error, tt.err) {
				t.Errorf("plan error = %q, want %q", p.Error, tt.err)
			}
		})
	}

	p := plan(map[string]any{"effects": []any{yaml{"kind": "number", "field": "stamina_current", "by": 5}, yaml{"kind": "condition", "field": "conditions_json", "value": "dazed"}}})
	want := "when played: Current Stamina (stamina_current) +5, puts dazed on Conditions (conditions_json)"
	if p.Error != "" || !strings.Contains(p.Summary, want) {
		t.Fatalf("plan = %+v, want %q", p, want)
	}
	r.applyCard(aiRec("card", "create", "Second Wind", map[string]any{"deck": "Boons",
		"effects": []any{yaml{"kind": "number", "field": "stamina_current", "by": 5}, yaml{"kind": "condition", "field": "conditions_json", "value": "dazed"}}}))
	c := r.cardOf("Boons", "Second Wind")
	if len(c.Effects) != 2 || c.Effects[0].By != 5 || c.Effects[1].Value != "dazed" || rules.sets != 1 {
		t.Fatalf("effects = %+v, rule saves = %d", c.Effects, rules.sets)
	}

	_, text, err := r.ai.Lookup().Answer(bg, camp, aiDirector, aiplug.Record{Fields: map[string]any{"deck": "Boons"}})
	r.fx.must(err)
	for _, w := range []string{"When played: Current Stamina (stamina_current) +5, puts dazed on Conditions (conditions_json).",
		"### Fields a card's effects may change", "- `conditions_json` (Conditions, conditions): prone, dazed, bleeding"} {
		if !strings.Contains(text, w) {
			t.Errorf("lookup lacks %q:\n%s", w, text)
		}
	}

	// A fate card: one bend, stored with the card.
	r.applyCard(aiRec("card", "update", "Second Wind", map[string]any{"deck": "Boons", "effects": yaml{"kind": "bend", "how": "reroll"}}))
	if c = r.cardOf("Boons", "Second Wind"); len(c.Effects) != 1 || c.Effects[0].How != "reroll" {
		t.Fatalf("after the bend: %+v", c.Effects)
	}
	// A words-only update keeps the effects; an empty list clears them.
	r.applyCard(aiRec("card", "update", "Second Wind", map[string]any{"deck": "Boons", "words": "Breathe."}))
	if c = r.cardOf("Boons", "Second Wind"); len(c.Effects) != 1 {
		t.Errorf("a words-only update dropped the effects: %+v", c.Effects)
	}
	up := r.card.Plan(bg, camp, aiDirector, aiRec("card", "update", "Second Wind", map[string]any{"deck": "Boons", "effects": []any{}}))
	if !strings.Contains(up.Summary, "no effects") {
		t.Errorf("clearing summary = %q", up.Summary)
	}
	r.applyCard(aiRec("card", "update", "Second Wind", map[string]any{"deck": "Boons", "effects": []any{}}))
	if c = r.cardOf("Boons", "Second Wind"); len(c.Effects) != 0 {
		t.Errorf("an empty list left %+v", c.Effects)
	}
}

// fight_deal is a deck rule the AI may set and read, in the service's range.
func TestAIDeckFightDeal(t *testing.T) {
	r := newAIRig(t)
	p := r.deck.Plan(bg, camp, aiDirector, aiRec("deck", "create", "Omens", map[string]any{"for": "events", "fight_deal": 2}))
	if p.Error != "" || !strings.Contains(p.Summary, "fight_deal 2") {
		t.Fatalf("plan = %+v", p)
	}
	for _, bad := range []any{6, -1, "two"} {
		if p := r.deck.Plan(bg, camp, aiDirector, aiRec("deck", "create", "Omens", map[string]any{"for": "events", "fight_deal": bad})); p.Error == "" {
			t.Errorf("fight_deal %v was taken", bad)
		}
	}
	r.applyDeck(aiRec("deck", "create", "Omens", map[string]any{"for": "events", "fightDeal": 2}))
	if d := r.director("Omens"); d.Settings.FightDeal != 2 {
		t.Fatalf("fight deal = %d", d.Settings.FightDeal)
	}
	r.applyDeck(aiRec("deck", "update", "Omens", map[string]any{"fight_deal": 0}))
	if d := r.director("Omens"); d.Settings.FightDeal != 0 {
		t.Fatalf("fight deal after 0 = %d", d.Settings.FightDeal)
	}
	r.applyDeck(aiRec("deck", "update", "Omens", map[string]any{"fight_deal": 3}))
	_, text, err := r.ai.Lookup().Answer(bg, camp, aiDirector, aiplug.Record{Fields: map[string]any{"deck": "Omens"}})
	r.fx.must(err)
	if !strings.Contains(text, "each hero holds 3 cards from it when a fight starts (fight_deal 3)") {
		t.Errorf("lookup lacks the fight deal:\n%s", text)
	}
}
