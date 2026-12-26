package systems

import (
	"fmt"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// RulesBlock is the one place a game system states the numbers of its core
// roll, so no host code or widget keeps its own copy of them. It is generic:
// Chronicle reads dice, tiers, a natural-total crit, edge and bane and a list
// of characteristics, and carries no game's numbers itself. A system with no
// block falls back to its crafting block, then to the host's defaults.
type RulesBlock struct {
	Roll *RollRules `json:"roll,omitempty"`
	// Characteristics are the sheet fields a roll may add, in the order the
	// system lists them.
	Characteristics []CraftingStat `json:"characteristics,omitempty"`
	// Pair is the roll of a game whose two dice mean different things.
	Pair *PairRoll `json:"pair,omitempty"`
}

// RollRules is the system's core roll.
type RollRules struct {
	// Dice is the roll, written NdS ("2d10").
	Dice string `json:"dice,omitempty"`
	// Tiers are the outcome bands of the total, lowest first. Tier 1 has no
	// min, the last tier no max, and each band starts where the last ended.
	Tiers []RollTier `json:"tiers,omitempty"`
	// Crit is the natural total that is a critical hit. Nil means none.
	Crit *RollCrit `json:"crit,omitempty"`
	// Edge and Bane are what one edge and one bane add to the total.
	Edge int `json:"edge,omitempty"`
	Bane int `json:"bane,omitempty"`
	// DoubleShiftsTier says two edges (or two banes) add nothing but move the
	// outcome one tier instead.
	DoubleShiftsTier bool `json:"double_shifts_tier,omitempty"`
}

// RollTier is one band of the total. Min and Max are pointers so an absent
// bound (the open end of the lowest and highest band) stays different from 0.
type RollTier struct {
	Tier int  `json:"tier"`
	Min  *int `json:"min,omitempty"`
	Max  *int `json:"max,omitempty"`
}

// RollCrit is a critical hit: the dice's own total, before modifiers, at or
// above NaturalMin. Tier, when set, is the tier such a total always lands on.
type RollCrit struct {
	NaturalMin int `json:"natural_min"`
	Tier       int `json:"tier,omitempty"`
}

// Limits on a rules block, so a manifest cannot make the host or a widget do
// much work with it.
const (
	maxRollTiers = 6
	maxRollBound = 999
)

// RulesBlock returns a copy of the system's rules block, or nil when it
// declares none.
func (m *SystemManifest) RulesBlock() *RulesBlock {
	if m == nil || m.Rules == nil {
		return nil
	}
	out := RulesBlock{Characteristics: append([]CraftingStat(nil), m.Rules.Characteristics...), Pair: m.Rules.Pair.copied()}
	if r := m.Rules.Roll; r != nil {
		c := *r
		c.Tiers = make([]RollTier, len(r.Tiers))
		for i, t := range r.Tiers {
			c.Tiers[i] = RollTier{Tier: t.Tier, Min: copyInt(t.Min), Max: copyInt(t.Max)}
		}
		if r.Crit != nil {
			k := *r.Crit
			c.Crit = &k
		}
		out.Roll = &c
	}
	return &out
}

func copyInt(p *int) *int {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

// tierBreaks are the highest total of every tier but the last, which is the
// shape CraftingRules.Tiers has. It is nil unless the roll has exactly three
// tiers, the only shape a crafting block can say.
func (r *RollRules) tierBreaks() []int {
	if r == nil || len(r.Tiers) != 3 || r.Tiers[0].Max == nil || r.Tiers[1].Max == nil {
		return nil
	}
	return []int{*r.Tiers[0].Max, *r.Tiers[1].Max}
}

// fillCrafting gives a crafting block what it leaves out from the rules block,
// so a system states the roll once. What the crafting block says wins, so a
// package written before the rules block keeps its numbers.
func (m *SystemManifest) fillCrafting(r *CraftingRules) {
	if m == nil || m.Rules == nil {
		return
	}
	if len(r.Characteristics) == 0 {
		r.Characteristics = append([]CraftingStat(nil), m.Rules.Characteristics...)
	}
	roll := m.Rules.Roll
	if roll == nil {
		return
	}
	if r.Dice == "" {
		r.Dice = roll.Dice
	}
	if len(r.Tiers) == 0 {
		r.Tiers = roll.tierBreaks()
	}
	// Zero edge and bane together is "not said": a roll that adds nothing
	// for either is not a roll with edges.
	if r.Edge == 0 && r.Bane == 0 {
		r.Edge, r.Bane = roll.Edge, roll.Bane
	}
}

// validateRules rejects a rules block the host or a widget could not use.
func validateRules(b *RulesBlock) error {
	if b == nil {
		return nil
	}
	if len(b.Characteristics) > maxCraftingStats {
		return fmt.Errorf("too many characteristics (%d, max %d)", len(b.Characteristics), maxCraftingStats)
	}
	seen := map[string]bool{}
	for i, s := range b.Characteristics {
		if !slugPattern.MatchString(s.Key) {
			return fmt.Errorf("characteristic %d: key %q must contain only lowercase letters, numbers, hyphens, and underscores", i, s.Key)
		}
		if seen[s.Key] {
			return fmt.Errorf("characteristic %d: key %q is listed twice", i, s.Key)
		}
		seen[s.Key] = true
		if err := checkCraftingLabel(s.Label); err != nil || s.Label == "" {
			return fmt.Errorf("characteristic %q: label must be up to %d plain words", s.Key, maxCraftingLabel)
		}
	}
	if err := validatePair(b.Pair); err != nil {
		return fmt.Errorf("pair: %w", err)
	}
	if b.Roll == nil {
		return nil
	}
	if err := validateRoll(b.Roll); err != nil {
		return fmt.Errorf("roll: %w", err)
	}
	return nil
}

func validateRoll(r *RollRules) error {
	count, size := 0, 0
	if r.Dice != "" {
		var ok bool
		if count, size, ok = ParseDice(r.Dice); !ok {
			return fmt.Errorf("dice %q must be one to four d4, d6, d8, d10, d12 or d20, written like 2d10", r.Dice)
		}
	}
	if r.Edge < 0 || r.Edge > maxCraftingBonus || r.Bane > 0 || r.Bane < -maxCraftingBonus {
		return fmt.Errorf("edge must be 0 to %d and bane 0 to -%d", maxCraftingBonus, maxCraftingBonus)
	}
	if err := validateRollTiers(r.Tiers); err != nil {
		return fmt.Errorf("tiers: %w", err)
	}
	if r.DoubleShiftsTier && len(r.Tiers) == 0 {
		return fmt.Errorf("double_shifts_tier needs tiers to shift")
	}
	if c := r.Crit; c != nil {
		if count == 0 {
			return fmt.Errorf("crit needs dice to take a natural total of")
		}
		if c.NaturalMin < count || c.NaturalMin > count*size {
			return fmt.Errorf("crit natural_min must be within the dice's own totals, %d to %d", count, count*size)
		}
		if c.Tier != 0 && (c.Tier < 1 || c.Tier > len(r.Tiers)) {
			return fmt.Errorf("crit tier %d is not one of the roll's %d tiers", c.Tier, len(r.Tiers))
		}
	}
	return nil
}

// validateRollTiers checks the bands are numbered 1.., the lowest has no min,
// the highest no max, and each starts right after the one below.
func validateRollTiers(ts []RollTier) error {
	if len(ts) == 0 {
		return nil
	}
	if len(ts) < 2 || len(ts) > maxRollTiers {
		return fmt.Errorf("must be 2 to %d bands", maxRollTiers)
	}
	for i, t := range ts {
		if t.Tier != i+1 {
			return fmt.Errorf("band %d must be numbered tier %d", i+1, i+1)
		}
		for _, v := range []*int{t.Min, t.Max} {
			if v != nil && (*v < -maxRollBound || *v > maxRollBound) {
				return fmt.Errorf("tier %d: bounds must be within %d", t.Tier, maxRollBound)
			}
		}
		if i == 0 && t.Min != nil {
			return fmt.Errorf("the lowest tier has no min")
		}
		if i == len(ts)-1 {
			if t.Max != nil {
				return fmt.Errorf("the highest tier has no max")
			}
		} else if t.Max == nil {
			return fmt.Errorf("tier %d needs a max", t.Tier)
		}
		if i > 0 {
			if t.Min == nil || ts[i-1].Max == nil || *t.Min != *ts[i-1].Max+1 {
				return fmt.Errorf("tier %d must start right after tier %d ends", t.Tier, t.Tier-1)
			}
		}
		if t.Min != nil && t.Max != nil && *t.Min > *t.Max {
			return fmt.Errorf("tier %d: min is above max", t.Tier)
		}
	}
	return nil
}

// RulesBlockAPI serves the system's rules block to its widgets, so they read
// the numbers from the package instead of repeating them. An empty object
// means the system declares none and a widget keeps what it does without.
// GET /campaigns/:id/systems/:mod/rules-block
func (h *SystemHandler) RulesBlockAPI(c *echo.Context) error {
	mod := h.resolveSystem(c)
	if mod == nil {
		return apperror.NewNotFound("system not found")
	}
	c.Response().Header().Set("Cache-Control", "private, max-age=300")
	if b := mod.Info().RulesBlock(); b != nil {
		return c.JSON(http.StatusOK, b)
	}
	return c.JSON(http.StatusOK, map[string]any{})
}
