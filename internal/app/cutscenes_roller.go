package app

// cutscenes_roller.go lets a cut scene moment ask a player for a Draw Steel
// test. The server makes the roll the way the Table's power roll line does:
// the game system's dice plus the hero's own number for the characteristic,
// as a public Table roll by that player for their hero, so it lands in the
// roll log like any roll. No edge or bane, and never a number from a browser.

import (
	"context"
	"fmt"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/cutscenes"
	"github.com/keyxmakerx/chronicle/internal/plugins/rolls"
)

// cutsceneRoller implements cutscenes.Roller. rolls and power are bound once
// the roll log is built, which is after the cut scenes service; while the
// roll log is degraded they stay nil and a roll is refused in words.
type cutsceneRoller struct {
	rolls rollTable
	power rollFirstStats
}

func (r *cutsceneRoller) RollTest(ctx context.Context, campaignID string, v cutscenes.Viewer, test, label string) (cutscenes.Rolled, error) {
	if r == nil || r.rolls == nil || r.power == nil {
		return cutscenes.Rolled{}, apperror.NewConflict("Rolling isn't available in this campaign right now.")
	}
	// The viewer's own first hero, never a Director's view of someone else's.
	line, err := r.power.PowerRollOn(ctx, campaignID, v.UserID, "", false)
	if err != nil {
		return cutscenes.Rolled{}, apperror.NewInternal(fmt.Errorf("cut scene roll: reading the hero: %w", err))
	}
	if !line.Declared || line.HeroID == "" {
		return cutscenes.Rolled{}, apperror.NewConflict("You have no hero to roll for in this campaign.")
	}
	var stat *rolls.PowerStat
	for i := range line.Characteristics {
		if line.Characteristics[i].Key == test {
			stat = &line.Characteristics[i]
		}
	}
	if stat == nil || stat.Value == nil {
		name := test
		if stat != nil {
			name = stat.Label
		}
		return cutscenes.Rolled{}, apperror.NewConflict(fmt.Sprintf("Your hero's page has no %s number, so this test can't be rolled.", name))
	}
	formula, ok := rolls.CheckFormula(withBonus(line.Dice, *stat.Value))
	if !ok {
		return cutscenes.Rolled{}, apperror.NewInternal(fmt.Errorf("cut scene roll: the power roll's dice %q can't be rolled", line.Dice))
	}
	made, err := r.rolls.Table(ctx, campaignID, rolls.Viewer{UserID: v.UserID, Name: v.Name, Director: v.Director},
		rolls.TableInput{Formula: formula, Label: label, Mode: rolls.ModePublic, CharacterID: line.HeroID})
	if err != nil {
		return cutscenes.Rolled{}, err
	}
	if made == nil || made.Total == nil {
		return cutscenes.Rolled{}, apperror.NewInternal(fmt.Errorf("cut scene roll: the roll log gave no total"))
	}
	nat := 0
	for _, d := range made.Dice {
		nat += d.Value
	}
	return cutscenes.Rolled{Total: *made.Total, Natural: nat}, nil
}
