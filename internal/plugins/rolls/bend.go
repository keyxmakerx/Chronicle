package rolls

// bend.go is a fate card bending a power roll. The server owns every number:
// a card names how to bend and which roll, and this file works out the new
// dice, total, label and formula from the roll as stored, the way the Table's
// own power roll arithmetic (static/js/power_roll.js, plan) would have built
// them. A bend is one conditional update, so a roll is bent once.

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/systems"
)

// powerPlain is the label of a power roll made with no characteristic, as the
// Table names it.
const powerPlain = "Power roll"

// netWords are the words a net edge or bane adds to a power roll's label.
var netWords = map[int]string{-2: "double bane", -1: "bane", 1: "edge", 2: "double edge"}

// powerLabel is "<name>" or "<name>, <edge or bane>"; the same shape
// power_roll.js reads.
var powerLabel = regexp.MustCompile(`^(.+?)(?:, (double )?(edge|bane))?$`)

func conflictMsg(msg string) error { return apperror.NewConflict(msg) }

// SetPowerRules gives the service the game system's power roll. Without it
// nothing can be bent. It is set once while the app is wired.
func (s *service) SetPowerRules(p PowerRulesSource) { s.power = p }

// SetHeroPower gives the service the hero's characteristics, which a bend
// checks a roll's bonus against. Without it nothing can be bent.
func (s *service) SetHeroPower(h HeroPowerSource) { s.hero = h }

// sheetRefusal is the one sentence for a roll whose bonus the hero's sheet
// does not account for, or that cannot be checked against it.
const sheetRefusal = "This roll doesn't match the hero's sheet, so a card can't bend it."

// matchesSheet says whether the roll's bonus, less what its edge or bane added,
// is the hero's own number for the characteristic the label names. The Table
// builds a roll that way, so any other bonus was typed in by the roller and a
// card must not stretch it. A roller's hero, a missing number or a read that
// fails all leave the roll unbent.
func (s *service) matchesSheet(ctx context.Context, campaignID string, r Roll, p powerRead, rules PowerRules, canSeeGM bool) error {
	if s.hero == nil || p.base == powerPlain {
		return conflictMsg(sheetRefusal)
	}
	line, err := s.hero.PowerRollOn(ctx, campaignID, r.RollerID, r.CharacterID, canSeeGM)
	if err != nil {
		return apperror.NewInternalMessage("The hero's sheet could not be read, so the roll could not be bent. Try again.", err)
	}
	if !line.Declared || line.HeroID != r.CharacterID {
		return conflictMsg(sheetRefusal)
	}
	for _, c := range line.Characteristics {
		if c.Label == p.base && c.Value != nil {
			if r.Modifier-netBonus(rules, p.net) == *c.Value {
				return nil
			}
			break
		}
	}
	return conflictMsg(sheetRefusal)
}

// BentBy gives back a roll as it stands when the deck copy named is the one
// that bent it; false for a roll that is unbent or was bent by another copy.
// A deck whose bend reply was lost reads it to tell a bend that landed from
// one that never happened.
func (s *service) BentBy(ctx context.Context, campaignID, rollID, copyID string) (*Bent, bool, error) {
	if copyID == "" {
		return nil, false, nil
	}
	r, found, err := s.repo.Get(ctx, campaignID, rollID)
	if err != nil {
		return nil, false, err
	}
	if !found || r.BentAt == nil || r.BentByCopy != copyID {
		return nil, false, nil
	}
	out := &Bent{RollID: r.ID, Note: r.Bent, Formula: r.Formula, Label: r.Label, Total: r.Total, Dice: r.Dice, OldLabel: r.Label, OldTotal: r.Total, OldDice: r.Dice}
	if r.BentBefore != nil {
		out.OldLabel, out.OldTotal, out.OldDice = r.BentBefore.Label, r.BentBefore.Total, r.BentBefore.Dice
	}
	return out, true, nil
}

// powerRead is a stored roll read as a power roll.
type powerRead struct {
	base string
	net  int
}

// readPower says whether r is a power roll of these rules and reads its name
// and net edge. It is strict on purpose: the dice, the label and the formula
// must all be what the Table's roller builds, because a bend rewrites them and
// must not guess at a roll made some other way.
func readPower(r Roll, rules PowerRules) (powerRead, bool) {
	count, size, ok := systems.ParseDice(rules.Dice)
	if !ok || len(r.Dice) != count {
		return powerRead{}, false
	}
	sum := 0
	for _, d := range r.Dice {
		if d.Sides != size {
			return powerRead{}, false
		}
		sum += d.Value
	}
	m := powerLabel.FindStringSubmatch(r.Label)
	if m == nil {
		return powerRead{}, false
	}
	known := m[1] == powerPlain
	for _, c := range rules.Characteristics {
		known = known || c == m[1]
	}
	if !known {
		return powerRead{}, false
	}
	net := 0
	if m[3] != "" {
		net = 1
		if m[2] != "" {
			net = 2
		}
		if m[3] == "bane" {
			net = -net
		}
	}
	if r.Total != sum+r.Modifier || r.Formula != powerFormula(rules.Dice, r.Modifier) {
		return powerRead{}, false
	}
	return powerRead{base: m[1], net: net}, true
}

// powerFormula is the formula power_roll.js plan builds: the dice and the
// whole bonus.
func powerFormula(dice string, mod int) string {
	switch {
	case mod > 0:
		return dice + "+" + strconv.Itoa(mod)
	case mod < 0:
		return dice + "-" + strconv.Itoa(-mod)
	}
	return dice
}

// netBonus is what a net edge or bane adds into the bonus: one edge or bane is
// the system's number, two or more only move the tier and add nothing.
func netBonus(rules PowerRules, net int) int {
	switch net {
	case 1:
		return rules.Edge
	case -1:
		return rules.Bane
	}
	return 0
}

func powerName(base string, net int) string {
	if net == 0 {
		return base
	}
	return base + ", " + netWords[net]
}

func sumDice(dice []Die) int {
	n := 0
	for _, d := range dice {
		n += d.Value
	}
	return n
}

// Bend bends one power roll with a fate card, once. v must be the roll's own
// roller or a Director; the roll must have been made for the hero named, as a
// Table roll, in the last BendWindow, not blind and not already bent. Every
// refusal is a plain sentence and changes nothing.
func (s *service) Bend(ctx context.Context, campaignID string, v Viewer, in BendInput) (*Bent, error) {
	if v.UserID == "" {
		return nil, apperror.NewForbidden("sign in to play a card on a roll")
	}
	if in.How != BendEdge && in.How != BendReroll {
		return nil, errInvalid("A card bends a roll by turning a bane into an edge or by rolling a die again.")
	}
	r, found, err := s.repo.Get(ctx, campaignID, strings.TrimSpace(in.RollID))
	if err != nil {
		return nil, err
	}
	// A roll the viewer cannot see is a missing one, so a card cannot be used
	// to learn that a hidden roll exists.
	if !found || !visible(r, v) {
		return nil, apperror.NewNotFound("roll")
	}
	if s.power == nil {
		return nil, conflictMsg("This game has no power roll for a card to bend.")
	}
	rules, ok := s.power.PowerRules(ctx, campaignID)
	if !ok {
		return nil, conflictMsg("This game has no power roll for a card to bend.")
	}
	if r.Mode == ModeBlind {
		return nil, conflictMsg("A blind roll can't be bent.")
	}
	// Only a roll the server made at the Table has dice a bend may trust; a
	// roll Foundry reported, or another plugin logged, is never bent.
	if r.Origin != OriginChronicle || r.Source != SourceTable {
		return nil, conflictMsg("Only a power roll made at the Table can be bent.")
	}
	p, ok := readPower(r, rules)
	if !ok {
		return nil, conflictMsg("That isn't a power roll, so a card can't bend it.")
	}
	if r.CharacterID == "" || r.CharacterID != in.HeroID {
		return nil, conflictMsg("That roll wasn't made for this hero.")
	}
	if !v.Director && r.RollerID != v.UserID {
		return nil, apperror.NewForbidden("You can only play a card on your own roll.")
	}
	if r.BentAt != nil {
		return nil, conflictMsg("That roll was already bent.")
	}
	now := s.now().UTC()
	if now.Sub(r.CreatedAt) > BendWindow {
		return nil, conflictMsg("That roll is too old to bend.")
	}
	// The roller as the Table saw them: a Director bending a player's roll
	// reads the sheet as that player would, never wider.
	rollerIsDirector := v.Director && r.RollerID == v.UserID
	if err := s.matchesSheet(ctx, campaignID, r, p, rules, rollerIsDirector); err != nil {
		return nil, err
	}

	card := clip(in.Card, 60)
	if card == "" {
		card = "A fate card"
	}
	before := bentBefore{Dice: append([]Die(nil), r.Dice...), Modifier: r.Modifier, Total: r.Total, Label: r.Label, Formula: r.Formula}
	a := amendment{Dice: append([]Die(nil), r.Dice...), Modifier: r.Modifier, Total: r.Total, Formula: r.Formula, Label: r.Label, Before: before, At: now, ByCopy: in.CopyID}

	switch in.How {
	case BendEdge:
		if p.net >= 0 {
			return nil, conflictMsg("That roll has no bane to turn into an edge.")
		}
		next := p.net + 2
		if next > 2 {
			next = 2
		}
		// The bonus is rebuilt as plan would: the player's own number, plus
		// whatever the new net adds.
		value := r.Modifier - netBonus(rules, p.net)
		a.Modifier = value + netBonus(rules, next)
		a.Formula = powerFormula(rules.Dice, a.Modifier)
		a.Label = powerName(p.base, next)
		a.Total = sumDice(a.Dice) + a.Modifier
		if p.net == -1 {
			a.Note = card + ": bane turned into an edge"
		} else {
			a.Note = card + ": double bane taken away"
		}
	case BendReroll:
		if in.Die < 0 || in.Die >= len(a.Dice) {
			return nil, errInvalid("Pick one of the roll's dice to roll again.")
		}
		old := a.Dice[in.Die]
		fresh := s.roll(old.Sides)
		if fresh > old.Value {
			a.Dice[in.Die].Value = fresh
		}
		critRules := s.critRules(ctx, campaignID)
		markCrits(critRules, a.Dice, runGroups(a.Dice), bentRollTags(critRules, r.Dice))
		a.Total = sumDice(a.Dice) + a.Modifier
		if fresh > old.Value {
			a.Note = fmt.Sprintf("%s: rerolled a %d, got %d", card, old.Value, fresh)
		} else {
			a.Note = fmt.Sprintf("%s: rerolled a %d, got %d, kept the %d", card, old.Value, fresh, old.Value)
		}
	}
	a.Note = clip(a.Note, 160)

	won, err := s.repo.Bend(ctx, campaignID, r.ID, a)
	if err != nil {
		return nil, err
	}
	if !won {
		return nil, conflictMsg("That roll was already bent.")
	}
	// Every viewer is sent the roll again, as it now stands, in the shape a
	// new roll arrives in and to the audience its mode allows.
	bent := r
	bent.Dice, bent.Modifier, bent.Total, bent.Formula, bent.Label, bent.Bent, bent.BentAt = a.Dice, a.Modifier, a.Total, a.Formula, a.Label, a.Note, &now
	s.publish(bent, rollerIsDirector)
	return &Bent{RollID: r.ID, How: in.How, Note: a.Note, Formula: a.Formula, Label: a.Label, Total: a.Total, Dice: a.Dice,
		OldLabel: r.Label, OldTotal: r.Total, OldDice: before.Dice}, nil
}
