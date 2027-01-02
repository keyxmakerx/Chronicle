package systems

import (
	"fmt"
	"regexp"
)

// DMScreenDef is a system's contribution to the DM Screen. Chronicle can't
// know what "health" means in each game, so the package names the sheet
// fields to show and the reference category its conditions live in.
type DMScreenDef struct {
	// Party lists the meters shown under each hero, in order.
	Party []DMScreenMeter `json:"party,omitempty"`

	// HeroSubtitle names the sheet field shown under a hero's name when it
	// is folded open (a class).
	HeroSubtitle string `json:"hero_subtitle,omitempty"`

	// HeroConditions names the sheet field listing the conditions a hero
	// has right now: a JSON list of names or {"name": …} objects, or a
	// comma-separated string.
	HeroConditions string `json:"hero_conditions,omitempty"`

	// Conditions points at the reference entries the rules tab lists.
	Conditions *DMScreenConditions `json:"conditions,omitempty"`

	// Fight is how the Fight tab runs this game's rounds; nil keeps the
	// typed-initiative list every system gets.
	Fight *FightDef `json:"fight,omitempty"`

	// Respite is what one rest does to every hero, for the party card's
	// "Take a respite"; nil leaves the control out.
	Respite *RespiteDef `json:"respite,omitempty"`

	// Award names the sheet number a won fight or challenge adds one to, for
	// the Fight tab's "Award a victory"; nil leaves the control out.
	Award *AwardDef `json:"award,omitempty"`

	// Ready is what a sheet needs before it can be played (manifest_ready.go).
	Ready *ReadyDef `json:"ready,omitempty"`
}

// RespiteDef is one rest for the whole party: each refill sets a number back
// to its maximum and the bank moves one number into another (Victories into
// XP). Days is how far the calendar moves with it, 0 for not at all.
type RespiteDef struct {
	Refill []RespiteRefill `json:"refill,omitempty"`
	Bank   *RespiteBank    `json:"bank,omitempty"`
	Days   int             `json:"days,omitempty"`
}

// RespiteRefill sets Current back to Max.
type RespiteRefill struct {
	Label   string `json:"label"`
	Current string `json:"current"`
	Max     string `json:"max"`
}

// RespiteBank adds From to Into and sets From to 0.
type RespiteBank struct {
	From      string `json:"from"`
	FromLabel string `json:"from_label"`
	Into      string `json:"into"`
	IntoLabel string `json:"into_label"`
}

// AwardDef is the number one win adds to every hero who took part.
type AwardDef struct {
	Field string `json:"field"`
	Label string `json:"label"`
}

// Ways a fight takes turns.
const (
	// FightTurnsSides: the two sides take turns, one hero or creature group
	// at a time, and each is marked when it has acted (Draw Steel).
	FightTurnsSides = "sides"
)

// Where a fight pool starts and how it grows. The names are rules
// Chronicle knows how to work out; the package picks among them.
const (
	// PoolStartHeroes starts the pool at the number of heroes.
	PoolStartHeroes = "heroes"
	// PoolStartAverage starts it at the heroes' average of a sheet field,
	// rounded down (Draw Steel's Malice: the average Victories).
	PoolStartAverage = "average"
	// PoolGrowHeroesPlusRound adds the number of heroes plus the round
	// number at the start of every round, the first included.
	PoolGrowHeroesPlusRound = "heroes_plus_round"
)

// FightDef is a system's rules for the Fight tab. Chronicle can't know what
// a game's rounds look like, so the package says how turns go, which pools
// the two sides spend and which creature pages share one Stamina box.
type FightDef struct {
	// Turns is how the round goes: FightTurnsSides, or empty for initiative.
	Turns string `json:"turns,omitempty"`
	// DirectorPool is the Director's resource (Malice); PartyPool the
	// heroes' shared one (hero tokens).
	DirectorPool *FightPool `json:"director_pool,omitempty"`
	PartyPool    *FightPool `json:"party_pool,omitempty"`
	// CreatureStamina names the creature field that fills a box's full
	// number when the fight starts.
	CreatureStamina string `json:"creature_stamina,omitempty"`
	// Organization names the creature field read for Squads, Villains and
	// TwoTurns.
	Organization string `json:"organization,omitempty"`
	// Squads are the organizations whose copies share one Stamina box.
	Squads []string `json:"squads,omitempty"`
	// Villains are the organizations that get VillainActions to mark used.
	Villains       []string `json:"villains,omitempty"`
	VillainActions int      `json:"villain_actions,omitempty"`
	// TwoTurns are the organizations that take two turns a round, never one
	// straight after the other.
	TwoTurns []string `json:"two_turns,omitempty"`
}

// FightPool is one side's resource in a fight.
type FightPool struct {
	Label string `json:"label"`
	// Start is PoolStartHeroes, PoolStartAverage or empty for 0; StartField
	// is the hero field PoolStartAverage averages.
	Start      string `json:"start,omitempty"`
	StartField string `json:"start_field,omitempty"`
	// Grow is PoolGrowHeroesPlusRound or empty for no growth.
	Grow string `json:"grow,omitempty"`
	// Max is the most the pool can hold, 0 for no limit.
	Max int `json:"max,omitempty"`
	// Lasts keeps the pool from one fight to the next for the whole campaign.
	// Only the Director's pool may; Start is then its very first number.
	Lasts bool `json:"lasts,omitempty"`
}

const (
	maxFightOrgs           = 12
	maxFightVillainActions = 9
	maxFightPool           = 999
	maxFightLabel          = 40
)

// DMScreenMeter is one number (or current/max pair) read from a hero's
// character-sheet fields.
type DMScreenMeter struct {
	// Label is the fixed text shown before the value ("Stamina").
	Label string `json:"label,omitempty"`

	// LabelField names a sheet field whose value is the label instead, for
	// numbers whose name depends on the hero (a class's heroic resource).
	LabelField string `json:"label_field,omitempty"`

	// Current is the sheet field holding the value. Required.
	Current string `json:"current"`

	// Max is the sheet field holding the maximum; when set, the meter draws
	// as a bar.
	Max string `json:"max,omitempty"`

	// WarnBelow marks the bar as low when current/max drops under this
	// fraction (0.5 for Draw Steel's winded). Zero disables the warning.
	WarnBelow float64 `json:"warn_below,omitempty"`

	// CountsUp says Current is marks filled in (0 is unhurt, Max is the last
	// one), so WarnBelow is measured on what is left.
	CountsUp bool `json:"counts_up,omitempty"`
}

// DMScreenConditions selects conditions from one of the system's reference
// categories, optionally narrowed to entries whose property equals a value.
// Also names entries of the same category to list as well, by slug: states a
// table looks up as often as a condition (Draw Steel's Winded and Dying) that
// the system files under another property value.
type DMScreenConditions struct {
	Category string   `json:"category"`
	Property string   `json:"property,omitempty"`
	Value    string   `json:"value,omitempty"`
	Also     []string `json:"also,omitempty"`
}

const maxDMScreenAlso = 12

const maxDMScreenMeters = 6

// fieldKeyPattern matches the sheet field keys presets declare.
var fieldKeyPattern = regexp.MustCompile(`^[a-z0-9_]+$`)

// validateDMScreen rejects a block the screen could not draw, so a typo in a
// package shows up at install rather than as a silently empty panel.
func validateDMScreen(d *DMScreenDef) error {
	if d == nil {
		return nil
	}
	if len(d.Party) > maxDMScreenMeters {
		return fmt.Errorf("too many party meters (%d, max %d)", len(d.Party), maxDMScreenMeters)
	}
	for i, m := range d.Party {
		if !fieldKeyPattern.MatchString(m.Current) {
			return fmt.Errorf("party meter %d: current must be a sheet field key", i)
		}
		if m.Max != "" && !fieldKeyPattern.MatchString(m.Max) {
			return fmt.Errorf("party meter %d: max must be a sheet field key", i)
		}
		if m.LabelField != "" && !fieldKeyPattern.MatchString(m.LabelField) {
			return fmt.Errorf("party meter %d: label_field must be a sheet field key", i)
		}
		if m.Label == "" && m.LabelField == "" {
			return fmt.Errorf("party meter %d: label or label_field is required", i)
		}
		if m.CountsUp && m.Max == "" {
			return fmt.Errorf("party meter %d: counts_up needs a max", i)
		}
		if m.WarnBelow < 0 || m.WarnBelow > 1 {
			return fmt.Errorf("party meter %d: warn_below must be between 0 and 1", i)
		}
	}
	if d.HeroSubtitle != "" && !fieldKeyPattern.MatchString(d.HeroSubtitle) {
		return fmt.Errorf("hero_subtitle must be a sheet field key")
	}
	if d.HeroConditions != "" && !fieldKeyPattern.MatchString(d.HeroConditions) {
		return fmt.Errorf("hero_conditions must be a sheet field key")
	}
	if c := d.Conditions; c != nil {
		if !slugPattern.MatchString(c.Category) {
			return fmt.Errorf("conditions: category must be a category slug")
		}
		if (c.Property == "") != (c.Value == "") {
			return fmt.Errorf("conditions: property and value go together")
		}
		if len(c.Also) > maxDMScreenAlso {
			return fmt.Errorf("conditions: too many also entries (%d, max %d)", len(c.Also), maxDMScreenAlso)
		}
		for _, slug := range c.Also {
			if !slugPattern.MatchString(slug) {
				return fmt.Errorf("conditions: also must list entry slugs")
			}
		}
	}
	if err := validateFight(d.Fight); err != nil {
		return err
	}
	if err := validateRespite(d.Respite); err != nil {
		return err
	}
	if err := validateReady(d.Ready); err != nil {
		return err
	}
	return validateAward(d.Award)
}

const (
	maxRespiteRefills = 8
	maxRespiteDays    = 7
)

// validateRespite rejects a rest the party card could not carry out.
func validateRespite(r *RespiteDef) error {
	if r == nil {
		return nil
	}
	if len(r.Refill) == 0 && r.Bank == nil {
		return fmt.Errorf("respite: needs a refill or a bank")
	}
	if len(r.Refill) > maxRespiteRefills {
		return fmt.Errorf("respite: at most %d refills", maxRespiteRefills)
	}
	seen := map[string]bool{}
	var maxes []string
	claim := func(key string) error {
		if !fieldKeyPattern.MatchString(key) {
			return fmt.Errorf("respite: %q is not a sheet field key", key)
		}
		if seen[key] {
			return fmt.Errorf("respite: %q is written twice", key)
		}
		seen[key] = true
		return nil
	}
	for _, f := range r.Refill {
		if f.Label == "" || len(f.Label) > maxFightLabel {
			return fmt.Errorf("respite: each refill needs a label of at most %d characters", maxFightLabel)
		}
		if err := claim(f.Current); err != nil {
			return err
		}
		if !fieldKeyPattern.MatchString(f.Max) || f.Max == f.Current {
			return fmt.Errorf("respite: refill %q needs its own max field", f.Label)
		}
		maxes = append(maxes, f.Max)
	}
	if b := r.Bank; b != nil {
		if b.FromLabel == "" || len(b.FromLabel) > maxFightLabel || b.IntoLabel == "" || len(b.IntoLabel) > maxFightLabel {
			return fmt.Errorf("respite: the bank needs labels of at most %d characters", maxFightLabel)
		}
		if err := claim(b.From); err != nil {
			return err
		}
		if err := claim(b.Into); err != nil {
			return err
		}
	}
	// A ceiling the respite also writes would move under the refill.
	for _, m := range maxes {
		if seen[m] {
			return fmt.Errorf("respite: %q is both a max and a number the respite writes", m)
		}
	}
	if r.Days < 0 || r.Days > maxRespiteDays {
		return fmt.Errorf("respite: days must be between 0 and %d", maxRespiteDays)
	}
	return nil
}

// validateAward rejects an award with no number to add to.
func validateAward(a *AwardDef) error {
	if a == nil {
		return nil
	}
	if !fieldKeyPattern.MatchString(a.Field) {
		return fmt.Errorf("award: field must be a sheet field key")
	}
	if a.Label == "" || len(a.Label) > maxFightLabel {
		return fmt.Errorf("award: needs a label of at most %d characters", maxFightLabel)
	}
	return nil
}

// validateFight rejects fight rules the tab could not follow.
func validateFight(f *FightDef) error {
	if f == nil {
		return nil
	}
	if f.Turns != "" && f.Turns != FightTurnsSides {
		return fmt.Errorf("fight: turns must be %q or left out", FightTurnsSides)
	}
	for name, p := range map[string]*FightPool{"director_pool": f.DirectorPool, "party_pool": f.PartyPool} {
		if p == nil {
			continue
		}
		if p.Label == "" || len(p.Label) > maxFightLabel {
			return fmt.Errorf("fight: %s needs a label of at most %d characters", name, maxFightLabel)
		}
		switch p.Start {
		case "", PoolStartHeroes:
			if p.StartField != "" {
				return fmt.Errorf("fight: %s start_field goes only with start %q", name, PoolStartAverage)
			}
		case PoolStartAverage:
			if !fieldKeyPattern.MatchString(p.StartField) {
				return fmt.Errorf("fight: %s start_field must be a sheet field key", name)
			}
		default:
			return fmt.Errorf("fight: %s start must be %q, %q or left out", name, PoolStartHeroes, PoolStartAverage)
		}
		if p.Grow != "" && p.Grow != PoolGrowHeroesPlusRound {
			return fmt.Errorf("fight: %s grow must be %q or left out", name, PoolGrowHeroesPlusRound)
		}
		if p.Max < 0 || p.Max > maxFightPool {
			return fmt.Errorf("fight: %s max must be 0 to %d", name, maxFightPool)
		}
		if p.Lasts && (name != "director_pool" || p.Grow != "") {
			return fmt.Errorf("fight: %s can't last: only a director_pool that doesn't grow can", name)
		}
	}
	if f.CreatureStamina != "" && !fieldKeyPattern.MatchString(f.CreatureStamina) {
		return fmt.Errorf("fight: creature_stamina must be a sheet field key")
	}
	if f.Organization != "" && !fieldKeyPattern.MatchString(f.Organization) {
		return fmt.Errorf("fight: organization must be a sheet field key")
	}
	if (len(f.Squads) > 0 || len(f.Villains) > 0 || len(f.TwoTurns) > 0) && f.Organization == "" {
		return fmt.Errorf("fight: squads, villains and two_turns need an organization field")
	}
	if len(f.Squads) > maxFightOrgs || len(f.Villains) > maxFightOrgs || len(f.TwoTurns) > maxFightOrgs {
		return fmt.Errorf("fight: at most %d organizations each in squads, villains and two_turns", maxFightOrgs)
	}
	if f.VillainActions < 0 || f.VillainActions > maxFightVillainActions {
		return fmt.Errorf("fight: villain_actions must be between 0 and %d", maxFightVillainActions)
	}
	if (f.VillainActions > 0) != (len(f.Villains) > 0) {
		return fmt.Errorf("fight: villains and villain_actions go together")
	}
	return nil
}
