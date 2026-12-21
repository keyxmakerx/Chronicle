package campaigns

import (
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// EffectLooks is how the campaign's conditions look on tokens: the look each
// condition shows unless something closer says otherwise, the looks players
// may pick for their own heroes, looks for a whole kind of ability (weapon,
// magic, psionic, other), and looks set on an ability wherever it is used. A
// page's own picks (the entities plugin's token_effects) sit above an
// ability's; a creature's own pick wins over everything. The hero styles
// share these maps under reserved keys (hero_styles.go). The looks themselves
// are drawn by the Foundry module and the Hero stage, so a condition and a
// look are short slugs here, never checked against a list: a game system
// names its own conditions, and a look Chronicle does not know is shown as
// the condition's default.
type EffectLooks struct {
	// Defaults maps a condition to the look every token shows.
	Defaults map[string]string `json:"defaults,omitempty"`
	// Offered maps a condition to the looks players may pick for their own
	// hero. A condition with no entry offers every look.
	Offered map[string][]string `json:"offered,omitempty"`
	// Abilities maps an ability's key (AbilityLookKey) to its looks per
	// condition, on every hero and creature that has it.
	Abilities map[string]map[string]string `json:"abilities,omitempty"`
	// Kinds maps a kind of ability (LookKinds) to its looks per condition,
	// for every ability of that kind; an ability's own look wins over it.
	Kinds map[string]map[string]string `json:"kinds,omitempty"`
	// NoGuess turns off choosing a look from an ability's name (a net,
	// stone or chains) when nothing closer chose one.
	NoGuess bool `json:"no_guess,omitempty"`
	// TokenFrame is the frame a new token starts in on the Hero stage; ""
	// keeps the stage's own opening look.
	TokenFrame string `json:"token_frame,omitempty"`
}

// The bounds on what is stored. A campaign has a handful of conditions and a
// few looks each; abilities with looks of their own are the few the Director
// chose, never the whole bestiary.
const (
	maxLookConditions    = 40
	maxLookOffered       = 16
	maxLookAbilities     = 400
	maxLookPicksPerSkill = 12
	maxAbilityKeyRunes   = 80
)

// LookKinds are the kinds of ability a look can be set for at once, from an
// ability's keywords: the Foundry module sorts psionic, then magic, then
// weapon, and everything else is other.
var LookKinds = []string{"weapon", "magic", "psionic", "other"}

var lookSlug = regexp.MustCompile(`^[a-z][a-z0-9-]{0,23}$`)

// IsLookSlug reports whether s may name a condition or a look.
func IsLookSlug(s string) bool { return lookSlug.MatchString(s) }

// AbilityLookKey is the key an ability's looks are kept under: its name in
// lower case with runs of spaces made one, so "Blue Tears" and "blue  tears"
// are one ability. "" means the name cannot be a key (empty, too long or
// holding control characters).
func AbilityLookKey(name string) string {
	k := strings.Join(strings.Fields(strings.ToLower(name)), " ")
	if k == "" || utf8.RuneCountInString(k) > maxAbilityKeyRunes {
		return ""
	}
	for _, r := range k {
		if unicode.IsControl(r) {
			return ""
		}
	}
	return k
}

// NormaliseLookPicks checks a map of condition to look and returns it in its
// stored form; what names the value in an error. An empty map is nil.
func NormaliseLookPicks(what string, m map[string]string) (map[string]string, error) {
	if len(m) == 0 {
		return nil, nil
	}
	if len(m) > maxLookConditions {
		return nil, apperror.NewBadRequest(fmt.Sprintf("%s holds more than %d conditions", what, maxLookConditions))
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		if !IsLookSlug(k) {
			return nil, apperror.NewBadRequest(fmt.Sprintf("%s: %q is not a condition", what, k))
		}
		if v == "" {
			continue
		}
		if !IsLookSlug(v) {
			return nil, apperror.NewBadRequest(fmt.Sprintf("%s: %q is not a look", what, v))
		}
		if err := checkReservedLook(what, k, v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// NormaliseAbilityLooks checks a map of ability key to looks, re-keying each
// ability by AbilityLookKey; at most limit abilities. An empty map is nil.
func NormaliseAbilityLooks(what string, m map[string]map[string]string, limit int) (map[string]map[string]string, error) {
	if len(m) == 0 {
		return nil, nil
	}
	if len(m) > limit {
		return nil, apperror.NewBadRequest(fmt.Sprintf("%s holds more than %d abilities", what, limit))
	}
	out := make(map[string]map[string]string, len(m))
	names := make([]string, 0, len(m))
	for name := range m {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		key := AbilityLookKey(name)
		if key == "" {
			return nil, apperror.NewBadRequest(fmt.Sprintf("%s: an ability's name is empty or too long", what))
		}
		if len(m[name]) > maxLookPicksPerSkill {
			return nil, apperror.NewBadRequest(fmt.Sprintf("%s: %q has more than %d conditions", what, key, maxLookPicksPerSkill))
		}
		picks, err := NormaliseLookPicks(what, m[name])
		if err != nil {
			return nil, err
		}
		// The hero's style for every ability is a style and nothing else.
		if key == EveryAbilityKey {
			for k := range picks {
				if k != StyleLookKey {
					return nil, apperror.NewBadRequest(fmt.Sprintf("%s: %q holds only a style", what, EveryAbilityKey))
				}
			}
		}
		if picks == nil {
			continue
		}
		if prev := out[key]; prev != nil {
			for k, v := range picks {
				prev[k] = v
			}
			continue
		}
		out[key] = picks
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// Normalise checks every part and returns the stored form; nil when nothing
// is chosen, so the settings key goes away.
func (l *EffectLooks) Normalise() (*EffectLooks, error) {
	if l == nil {
		return nil, nil
	}
	out := &EffectLooks{NoGuess: l.NoGuess}
	var err error
	if out.Defaults, err = NormaliseLookPicks("the condition looks", l.Defaults); err != nil {
		return nil, err
	}
	if len(l.Offered) > maxLookConditions {
		return nil, apperror.NewBadRequest(fmt.Sprintf("the offered looks hold more than %d conditions", maxLookConditions))
	}
	for k, list := range l.Offered {
		if !IsLookSlug(k) {
			return nil, apperror.NewBadRequest(fmt.Sprintf("the offered looks: %q is not a condition", k))
		}
		if len(list) > maxLookOffered {
			return nil, apperror.NewBadRequest(fmt.Sprintf("the offered looks: %q offers more than %d looks", k, maxLookOffered))
		}
		seen := map[string]bool{}
		kept := []string{}
		for _, v := range list {
			if !IsLookSlug(v) {
				return nil, apperror.NewBadRequest(fmt.Sprintf("the offered looks: %q is not a look", v))
			}
			if err := checkReservedLook("the offered looks", k, v); err != nil {
				return nil, err
			}
			if !seen[v] {
				seen[v] = true
				kept = append(kept, v)
			}
		}
		if out.Offered == nil {
			out.Offered = map[string][]string{}
		}
		// An empty list is kept: it means players are offered no other look.
		out.Offered[k] = kept
	}
	if out.Abilities, err = NormaliseAbilityLooks("the ability looks", l.Abilities, maxLookAbilities); err != nil {
		return nil, err
	}
	for kind, picks := range l.Kinds {
		if !slices.Contains(LookKinds, kind) {
			return nil, apperror.NewBadRequest(fmt.Sprintf("the looks by kind: %q is not a kind of ability", kind))
		}
		kept, err := NormaliseLookPicks("the looks by kind", picks)
		if err != nil {
			return nil, err
		}
		if kept == nil {
			continue
		}
		if out.Kinds == nil {
			out.Kinds = map[string]map[string]string{}
		}
		out.Kinds[kind] = kept
	}
	if l.TokenFrame != "" {
		if !IsLookSlug(l.TokenFrame) {
			return nil, apperror.NewBadRequest(fmt.Sprintf("%q is not a token frame", l.TokenFrame))
		}
		out.TokenFrame = l.TokenFrame
	}
	if out.Defaults == nil && out.Offered == nil && out.Abilities == nil && out.Kinds == nil && !out.NoGuess && out.TokenFrame == "" {
		return nil, nil
	}
	return out, nil
}

// EffectLooksJSON answers the campaign's effect looks to any member: the Hero
// stage shows a player only the looks offered to players, and the looks are
// what everyone at the table sees on the map. The owner and co-DMs get every
// ability's look. Anyone else gets only the abilities they name with
// ?ability= (the ones on the page they have open), so the list never tells a
// player the names of a creature's abilities they haven't met. An empty
// object when the owner chose nothing.
func (h *Handler) EffectLooksJSON(c *echo.Context) error {
	cc := GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	out := EffectLooks{}
	if looks := cc.Campaign.ParseSettings().EffectLooks; looks != nil {
		out = *looks
	}
	if !cc.CanAuthorDmOnly() {
		out.Abilities = namedAbilityLooks(out.Abilities, c.QueryParams()["ability"])
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.JSON(http.StatusOK, out)
}

// namedAbilityLooks keeps only the looks of the abilities named, at most
// maxLookAbilities names; nil when none of them has a look.
func namedAbilityLooks(all map[string]map[string]string, names []string) map[string]map[string]string {
	if len(all) == 0 || len(names) == 0 {
		return nil
	}
	if len(names) > maxLookAbilities {
		names = names[:maxLookAbilities]
	}
	var out map[string]map[string]string
	for _, n := range names {
		k := AbilityLookKey(n)
		if picks, ok := all[k]; ok && k != "" {
			if out == nil {
				out = map[string]map[string]string{}
			}
			out[k] = picks
		}
	}
	return out
}
