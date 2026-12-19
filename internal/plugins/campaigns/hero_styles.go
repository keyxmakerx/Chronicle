package campaigns

import (
	"fmt"
	"slices"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// Hero styles ride in the same look maps as condition, spell and blow looks,
// under two reserved keys, so the Foundry module's existing copy of
// token_effects into the actor flag carries them unchanged:
//
//   - campaign effect_looks: defaults.style is the campaign style (creatures
//     and every hero who has not chosen use it; absent means ember);
//     offered.style and offered.shape list what heroes may pick (absent offers
//     all, an empty list none); abilities[key].style and .shape set a look on
//     one ability.
//   - a page's token_effects: {"*": {"style": s}} is the hero's style for
//     every ability; {"<ability key>": {"style": s, "shape": sh}} is one
//     ability's own.
//
// Who wins, closest last: the campaign style, a look set on the ability, the
// hero's style, the hero's pick for that ability. A hero's pick counts only
// while the campaign offers it; it is kept when it is not, so offering it
// again brings it back.
const (
	// StyleLookKey holds a style in a look map.
	StyleLookKey = "style"
	// ShapeLookKey holds a shape in a look map.
	ShapeLookKey = "shape"
	// EveryAbilityKey is the ability key of a page's style for all its
	// abilities. AbilityLookKey keeps it as it is, and no ability is named
	// "*".
	EveryAbilityKey = "*"
)

// HeroStyles are the styles a look can be played in, the approved one
// first.
var HeroStyles = []string{"ember", "hallowed", "grave", "wild", "void"}

// HeroShapes are the shapes each look that has more than one comes in, the
// approved one first. A shape's name is unique across looks, so a pick and an
// offered list name a shape alone.
var HeroShapes = map[string][]string{
	"mend":  {"thread", "hands", "pillar"},
	"ward":  {"iron-ring", "rune-shell", "bone-cage"},
	"judge": {"sigil", "brand", "chain"},
	"blade": {"clean-arc", "double-cut", "heavy-cleave"},
}

// IsHeroStyle reports whether s names a style.
func IsHeroStyle(s string) bool { return slices.Contains(HeroStyles, s) }

// IsHeroShape reports whether s names a shape of any look.
func IsHeroShape(s string) bool {
	for _, list := range HeroShapes {
		if slices.Contains(list, s) {
			return true
		}
	}
	return false
}

// checkReservedLook checks the value under a reserved key of a look map: a
// style must be a style, a shape a shape. Other keys are conditions, spells
// and blows, which stay free slugs.
func checkReservedLook(what, k, v string) error {
	switch k {
	case StyleLookKey:
		if !IsHeroStyle(v) {
			return apperror.NewBadRequest(fmt.Sprintf("%s: %q is not a style", what, v))
		}
	case ShapeLookKey:
		if !IsHeroShape(v) {
			return apperror.NewBadRequest(fmt.Sprintf("%s: %q is not a shape", what, v))
		}
	}
	return nil
}

// HeroStyleOffered reports whether the campaign offers heroes the style or
// shape v under key k (StyleLookKey or ShapeLookKey): an absent list offers
// every one.
func (l *EffectLooks) HeroStyleOffered(k, v string) bool {
	if l == nil || l.Offered == nil {
		return true
	}
	list, ok := l.Offered[k]
	return !ok || slices.Contains(list, v)
}

// CheckHeroStylePicks refuses a player's token_effects that sets a style or
// shape the campaign does not offer. Only values that differ from what the
// page already holds are judged, so a pick kept from before the Director
// stopped offering it never blocks saving something else. old and next are
// both in the stored form, ability key to look key to value.
func CheckHeroStylePicks(looks *EffectLooks, old, next map[string]map[string]string) error {
	for ab, picks := range next {
		for _, k := range []string{StyleLookKey, ShapeLookKey} {
			v, ok := picks[k]
			if !ok || v == "" || old[ab][k] == v {
				continue
			}
			if !looks.HeroStyleOffered(k, v) {
				return apperror.NewForbidden(fmt.Sprintf("your Director does not offer the %s %q", k, v))
			}
		}
	}
	return nil
}
