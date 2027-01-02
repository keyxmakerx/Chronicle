package systems

import (
	"fmt"
	"strings"
)

// ReadyDef says what a sheet needs before it can be played, so Chronicle can
// tell the people who can fill it in. A field counts as missing while it is
// blank, an empty list or 0. List only what every sheet of the kind needs.
type ReadyDef struct {
	Hero     []ReadyNeed `json:"hero,omitempty"`
	Creature []ReadyNeed `json:"creature,omitempty"`
}

// ReadyNeed is one field and the words for it in a sentence ("has no Stamina").
type ReadyNeed struct {
	Field string `json:"field"`
	Label string `json:"label"`
}

const (
	maxReadyNeeds = 12
	maxReadyLabel = 40
)

func validateReady(r *ReadyDef) error {
	if r == nil {
		return nil
	}
	for what, list := range map[string][]ReadyNeed{"hero": r.Hero, "creature": r.Creature} {
		if len(list) > maxReadyNeeds {
			return fmt.Errorf("ready: at most %d %s fields", maxReadyNeeds, what)
		}
		for i, n := range list {
			if !fieldKeyPattern.MatchString(n.Field) {
				return fmt.Errorf("ready: %s %d: field must be a sheet field key", what, i)
			}
			if l := strings.TrimSpace(n.Label); l == "" || len([]rune(l)) > maxReadyLabel {
				return fmt.Errorf("ready: %s %d: label must be 1 to %d characters", what, i, maxReadyLabel)
			}
		}
	}
	return nil
}

// HeroNeeds is what a hero needs to play. A package that doesn't say gets the
// maximum behind each party meter and the line under a hero's name.
func (d *DMScreenDef) HeroNeeds() []ReadyNeed {
	if d == nil {
		return nil
	}
	if d.Ready != nil && len(d.Ready.Hero) > 0 {
		return d.Ready.Hero
	}
	var out []ReadyNeed
	for _, m := range d.Party {
		if m.Max != "" && m.Label != "" {
			out = append(out, ReadyNeed{Field: m.Max, Label: m.Label})
		}
	}
	if d.HeroSubtitle != "" {
		out = append(out, ReadyNeed{Field: d.HeroSubtitle, Label: strings.ReplaceAll(d.HeroSubtitle, "_", " ")})
	}
	return out
}

// CreatureNeeds is what a creature needs before a fight. A package that
// doesn't say gets the number its fights fill a box from.
func (d *DMScreenDef) CreatureNeeds() []ReadyNeed {
	if d == nil {
		return nil
	}
	if d.Ready != nil && len(d.Ready.Creature) > 0 {
		return d.Ready.Creature
	}
	if d.Fight == nil || d.Fight.CreatureStamina == "" {
		return nil
	}
	l := strings.ReplaceAll(d.Fight.CreatureStamina, "_", " ")
	return []ReadyNeed{{Field: d.Fight.CreatureStamina, Label: strings.ToUpper(l[:1]) + l[1:]}}
}
