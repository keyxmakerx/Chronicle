package decks

import (
	"context"
	"errors"
	"sort"
	"testing"
	"time"
)

// fakeSheet is a character sheet that keeps numbers and conditions per hero and
// clamps the way a play block does, so the service tests exercise what decks
// asks of a sheet; the real clamping is tested in the entities package.
type fakeSheet struct {
	fields []PlayField
	nums   map[string]map[string]int
	conds  map[string][]string
	// applyErr and undoErr fail the next call; panicApply panics in Apply.
	applyErr, undoErr error
	panicApply        bool
	applied           int
	undone            int
	// applyCtx and undoCtx are what the last Apply and Undo were called with.
	applyCtx, undoCtx context.Context
	// applyCtxErr and undoCtxErr are the contexts' errors at the moment of the
	// call; the context is cancelled once the call returns.
	applyCtxErr, undoCtxErr error
}

func newFakeSheet() *fakeSheet {
	zero, ten, eighteen := 0.0, 10.0, 18.0
	return &fakeSheet{
		fields: []PlayField{
			{Key: "stamina_current", Label: "Current Stamina", Kind: "counter", Max: &eighteen},
			{Key: "surges", Label: "Surges", Kind: "resource", Min: &zero, Max: &ten},
			{Key: "conditions_json", Label: "Conditions", Kind: "conditions", Options: []string{"prone", "dazed", "bleeding"}},
		},
		nums:  map[string]map[string]int{},
		conds: map[string][]string{},
	}
}

func (f *fakeSheet) PlayFields(context.Context, string) ([]PlayField, error) { return f.fields, nil }

func (f *fakeSheet) field(key string) (PlayField, bool) {
	for _, p := range f.fields {
		if p.Key == key {
			return p, true
		}
	}
	return PlayField{}, false
}

func clampTo(n int, lo, hi *float64, by int) int {
	if by > 0 && hi != nil && float64(n) > *hi {
		n = int(*hi)
	}
	if by < 0 && lo != nil && float64(n) < *lo {
		n = int(*lo)
	}
	return n
}

func (f *fakeSheet) Apply(ctx context.Context, _, hero string, effects []Effect) ([]Applied, error) {
	f.applyCtx, f.applyCtxErr = ctx, ctx.Err()
	if f.panicApply {
		panic("sheet exploded")
	}
	if f.applyErr != nil {
		err := f.applyErr
		f.applyErr = nil
		return nil, err
	}
	if f.nums[hero] == nil {
		f.nums[hero] = map[string]int{}
	}
	var out []Applied
	for _, e := range effects {
		p, ok := f.field(e.Field)
		if !ok {
			return nil, errors.New("no such field")
		}
		switch e.Kind {
		case EffectNumber:
			cur := f.nums[hero][e.Field]
			n := clampTo(cur+e.By, p.Min, p.Max, e.By)
			f.nums[hero][e.Field] = n
			out = append(out, Applied{Kind: EffectNumber, Field: e.Field, Label: p.Label, From: float64(cur), To: float64(n)})
		case EffectCondition:
			a := Applied{Kind: EffectCondition, Field: e.Field, Label: p.Label, Condition: e.Value}
			for _, c := range f.conds[hero] {
				if c == e.Value {
					a.Already = true
				}
			}
			if !a.Already {
				f.conds[hero] = append(f.conds[hero], e.Value)
			}
			out = append(out, a)
		}
	}
	f.applied++
	return out, nil
}

func (f *fakeSheet) Undo(ctx context.Context, _, hero string, applied []Applied) ([]Applied, error) {
	f.undoCtx, f.undoCtxErr = ctx, ctx.Err()
	if f.undoErr != nil {
		err := f.undoErr
		f.undoErr = nil
		return nil, err
	}
	var out []Applied
	for i := len(applied) - 1; i >= 0; i-- {
		a := applied[i]
		p, _ := f.field(a.Field)
		switch a.Kind {
		case EffectNumber:
			if a.To == a.From {
				continue
			}
			cur := f.nums[hero][a.Field]
			by := -int(a.To - a.From)
			n := clampTo(cur+by, p.Min, p.Max, by)
			f.nums[hero][a.Field] = n
			out = append(out, Applied{Kind: EffectNumber, Field: a.Field, Label: a.Label, From: float64(cur), To: float64(n)})
		case EffectCondition:
			if a.Already {
				continue
			}
			var kept []string
			for _, c := range f.conds[hero] {
				if c != a.Condition {
					kept = append(kept, c)
				}
			}
			f.conds[hero] = kept
			out = append(out, Applied{Kind: EffectCondition, Field: a.Field, Label: a.Label, Condition: a.Condition})
		}
	}
	f.undone++
	return out, nil
}

// memEffectPlays keeps plays in memory with the same claim rule as the SQL.
type memEffectPlays struct {
	plays []EffectPlay
	// failRecord makes the next Record fail.
	failRecord bool
}

func (m *memEffectPlays) Record(_ context.Context, p EffectPlay) error {
	if m.failRecord {
		m.failRecord = false
		return errors.New("disk full")
	}
	if p.CreatedAt.IsZero() {
		p.CreatedAt = time.Now()
	}
	m.plays = append(m.plays, p)
	return nil
}

func (m *memEffectPlays) Get(_ context.Context, campaignID, id string) (EffectPlay, bool, error) {
	for _, p := range m.plays {
		if p.ID == id && p.CampaignID == campaignID {
			return p, true, nil
		}
	}
	return EffectPlay{}, false, nil
}

func (m *memEffectPlays) Claim(_ context.Context, campaignID, id, userID string) (bool, error) {
	for i, p := range m.plays {
		if p.ID == id && p.CampaignID == campaignID && p.UndoneAt == nil {
			now := time.Now()
			m.plays[i].UndoneAt, m.plays[i].UndoneBy = &now, userID
			return true, nil
		}
	}
	return false, nil
}

func (m *memEffectPlays) Release(_ context.Context, campaignID, id string) error {
	for i, p := range m.plays {
		if p.ID == id && p.CampaignID == campaignID {
			m.plays[i].UndoneAt, m.plays[i].UndoneBy = nil, ""
		}
	}
	return nil
}

func (m *memEffectPlays) List(_ context.Context, campaignID, heroID string, within time.Duration) ([]EffectPlay, error) {
	var out []EffectPlay
	for _, p := range m.plays {
		if p.CampaignID == campaignID && p.HeroID == heroID && p.UndoneAt == nil && time.Since(p.CreatedAt) <= within {
			out = append(out, p)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (m *memEffectPlays) ForCopy(_ context.Context, campaignID, copyID string, within time.Duration) (EffectPlay, bool, error) {
	for i := len(m.plays) - 1; i >= 0; i-- {
		p := m.plays[i]
		if p.CampaignID == campaignID && p.CopyID == copyID && time.Since(p.CreatedAt) <= within {
			return p, true, nil
		}
	}
	return EffectPlay{}, false, nil
}

// effectsWorld is a fixture with a sheet and a record of plays wired in.
type effectsWorld struct {
	*fixture
	sheet *fakeSheet
	plays *memEffectPlays
	deck  string
}

func newEffectsWorld(t *testing.T, opts ...Option) *effectsWorld {
	sheet, plays := newFakeSheet(), &memEffectPlays{}
	fx := newFixtureWith(t, append([]Option{WithHeroSheet(sheet), WithEffectPlays(plays)}, opts...)...)
	return &effectsWorld{fixture: fx, sheet: sheet, plays: plays, deck: fx.deck("Boons", KindHero, nil)}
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
