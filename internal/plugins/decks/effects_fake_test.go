package decks

import (
	"context"
	"errors"
	"sort"
	"testing"
)

// fakeRules stands in for the Homebrew rules a card's number and condition
// effects are saved as: it keeps them by card id, with the names the rule
// carries, and reads them back, so the service tests exercise what decks asks
// of the seam. The Workshop's own checks and the recipe are tested in
// internal/app.
type fakeRules struct {
	fields []PlayField
	// rules is each card's effects as saved, names its labels.
	rules map[string]fakeRule
	// setErr fails the next SetEffects; readErr fails every Effects.
	setErr, readErr error
	sets, forgets   int
	refreshes       [][]string
	recipe          string
}

type fakeRule struct {
	Deck, Card string
	Effects    []Effect
}

func newFakeRules() *fakeRules {
	return &fakeRules{
		fields: []PlayField{
			{Key: "stamina_current", Label: "Current Stamina", Kind: "counter"},
			{Key: "surges", Label: "Surges", Kind: "resource"},
			{Key: "conditions_json", Label: "Conditions", Kind: "conditions", Options: []string{"prone", "dazed", "bleeding"}},
		},
		rules: map[string]fakeRule{},
	}
}

func (f *fakeRules) PlayFields(context.Context, string) ([]PlayField, error) { return f.fields, nil }

func (f *fakeRules) Effects(_ context.Context, _ string, ids []string) (map[string][]Effect, error) {
	if f.readErr != nil {
		return nil, f.readErr
	}
	out := map[string][]Effect{}
	for _, id := range ids {
		if r, ok := f.rules[id]; ok && len(r.Effects) > 0 {
			out[id] = append([]Effect{}, r.Effects...)
		}
	}
	return out, nil
}

func (f *fakeRules) SetEffects(ctx context.Context, _ string, _ Viewer, d Deck, c Card, effects []Effect) error {
	f.sets++
	// The Workshop writes with the context it is given.
	if err := ctx.Err(); err != nil {
		return err
	}
	if f.setErr != nil {
		err := f.setErr
		f.setErr = nil
		return err
	}
	if len(effects) == 0 {
		delete(f.rules, c.ID)
		return nil
	}
	f.rules[c.ID] = fakeRule{Deck: d.Name, Card: c.Name, Effects: append([]Effect{}, effects...)}
	return nil
}

func (f *fakeRules) Refresh(_ context.Context, _ string, d Deck, cards []Card) error {
	var ids []string
	for _, c := range cards {
		ids = append(ids, c.ID)
		if r, ok := f.rules[c.ID]; ok {
			r.Deck, r.Card = d.Name, c.Name
			f.rules[c.ID] = r
		}
	}
	sort.Strings(ids)
	f.refreshes = append(f.refreshes, ids)
	return nil
}

func (f *fakeRules) Forget(_ context.Context, _ string, ids []string) error {
	f.forgets++
	for _, id := range ids {
		delete(f.rules, id)
	}
	return nil
}

func (f *fakeRules) RecipeID(context.Context, string) (string, bool, error) {
	return f.recipe, f.recipe != "", nil
}

var errRulesDown = errors.New("the Workshop is down")

// effectsWorld is a fixture with the card rules wired in.
type effectsWorld struct {
	*fixture
	rules *fakeRules
	deck  string
}

func newEffectsWorld(t *testing.T, opts ...Option) *effectsWorld {
	rules := newFakeRules()
	fx := newFixtureWith(t, append([]Option{WithCardRules(rules)}, opts...)...)
	return &effectsWorld{fixture: fx, rules: rules, deck: fx.deck("Boons", KindHero, nil)}
}

func num(field string, by int) Effect { return Effect{Kind: EffectNumber, Field: field, By: by} }
func cond(field, value string) Effect {
	return Effect{Kind: EffectCondition, Field: field, Value: value}
}

// cardInHand makes a card with these effects and puts its one copy face up in
// a hero's hand; it returns the card id and the copy id.
func (w *effectsWorld) cardInHand(name, hero string, effects ...Effect) (card, copyID string) {
	w.t.Helper()
	card = w.card(w.deck, CreateCardInput{Name: name, Words: name + " words", Effects: EffectList(effects)})
	copyID = w.copiesOf(card)[0]
	w.place(copyID, ZoneHand, hero, true)
	return card, copyID
}

func (w *effectsWorld) play(v Viewer, copyID string) (*ActionResult, error) {
	return w.svc.Act(bg, camp, w.deck, copyID, "play", v, ActInput{})
}
