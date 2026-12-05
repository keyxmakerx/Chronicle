package app

// decks_roll_bend.go is how a fate card reaches the roll log. Decks owns the
// narrow RollBender interface; this adapter implements it over the rolls
// service, which decides the result, so decks never imports another plugin and
// a card never decides a number. The roll log is built after the deck service,
// so it is bound once it exists; until then (or while the rolls plugin is
// degraded) a card cannot be played on a roll and says so.

import (
	"context"
	"sync"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/decks"
	"github.com/keyxmakerx/chronicle/internal/plugins/rolls"
	"github.com/keyxmakerx/chronicle/internal/systems"
)

// decksRollBender implements decks.RollBender over the rolls service.
type decksRollBender struct {
	mu  sync.RWMutex
	svc rolls.Service
}

var _ decks.RollBender = (*decksRollBender)(nil)

// bind sets the roll log the cards bend.
func (b *decksRollBender) bind(svc rolls.Service) {
	b.mu.Lock()
	b.svc = svc
	b.mu.Unlock()
}

func (b *decksRollBender) Bend(ctx context.Context, campaignID string, req decks.BendRequest) (*decks.BentRoll, error) {
	b.mu.RLock()
	svc := b.svc
	b.mu.RUnlock()
	if svc == nil {
		return nil, apperror.NewConflict("The roll log isn't available right now, so a card can't be played on a roll.")
	}
	got, err := svc.Bend(ctx, campaignID, rolls.Viewer{UserID: req.By.UserID, Director: req.By.Director},
		rolls.BendInput{RollID: req.RollID, CopyID: req.CopyID, HeroID: req.HeroID, Card: req.Card, How: req.How, Die: req.Die})
	if err != nil {
		return nil, err
	}
	return &decks.BentRoll{RollID: got.RollID, How: got.How, Note: got.Note, Formula: got.Formula, Label: got.Label, Total: got.Total,
		Dice: bentDice(got.Dice), OldLabel: got.OldLabel, OldTotal: got.OldTotal, OldDice: bentDice(got.OldDice)}, nil
}

func (b *decksRollBender) BentBy(ctx context.Context, campaignID, rollID, copyID string) (*decks.BentRoll, bool, error) {
	b.mu.RLock()
	svc := b.svc
	b.mu.RUnlock()
	if svc == nil {
		return nil, false, nil
	}
	got, ok, err := svc.BentBy(ctx, campaignID, rollID, copyID)
	if err != nil || !ok {
		return nil, false, err
	}
	return &decks.BentRoll{RollID: got.RollID, Note: got.Note, Formula: got.Formula, Label: got.Label, Total: got.Total,
		Dice: bentDice(got.Dice), OldLabel: got.OldLabel, OldTotal: got.OldTotal, OldDice: bentDice(got.OldDice)}, true, nil
}

func bentDice(in []rolls.Die) []decks.BentDie {
	out := make([]decks.BentDie, 0, len(in))
	for _, d := range in {
		out = append(out, decks.BentDie{Sides: d.Sides, Value: d.Value, Crit: d.Crit})
	}
	return out
}

// rollsPowerRulesAdapter tells the roll log the game system's power roll, so a
// bend knows which rolls are one. It reads the same declaration the Table's
// power roll line does.
type rollsPowerRulesAdapter struct {
	sys interface {
		EnabledSystem(ctx context.Context, campaignID string) systems.System
	}
}

var _ rolls.PowerRulesSource = (*rollsPowerRulesAdapter)(nil)

func (a *rollsPowerRulesAdapter) PowerRules(ctx context.Context, campaignID string) (rolls.PowerRules, bool) {
	if a.sys == nil {
		return rolls.PowerRules{}, false
	}
	s := a.sys.EnabledSystem(ctx, campaignID)
	if s == nil || s.Info() == nil {
		return rolls.PowerRules{}, false
	}
	rules, ok := s.Info().PowerRoll()
	if !ok {
		return rolls.PowerRules{}, false
	}
	out := rolls.PowerRules{Dice: rules.Dice, Edge: rules.Edge, Bane: rules.Bane, Characteristics: make([]string, 0, len(rules.Characteristics))}
	for _, c := range rules.Characteristics {
		out.Characteristics = append(out.Characteristics, c.Label)
	}
	return out, true
}
