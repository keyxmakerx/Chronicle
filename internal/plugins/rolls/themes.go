package rolls

import "strings"

// A themed set brings its own crit animations. A pick holds a mix of crits
// per kind (critSucc and critFail are comma-separated keys), and each roll
// plays one of the mix, picked at random once, when the roll is made; the roll
// carries that one crit (rollerDice), so every screen, Chronicle's and
// Foundry's, plays the same one. An empty mix on a themed set plays one of the
// theme's own; on any other set it plays the campaign's mix.
type diceTheme struct {
	Succ, Fail []string
	// Only keeps the theme's crits to its own set: on any other set a pick of
	// one is skipped, never deleted, as other stale picks are.
	Only bool
	// Note is what the theme brings besides its crits, as the pickers say it.
	Note string
}

var diceThemes = map[string]diceTheme{
	"vampire":     {Succ: []string{"bloodcrown", "bleeding"}, Fail: []string{"coffin", "nightcloak", "bloodeyes"}, Only: true, Note: "Bats carry the dice in"},
	"singularity": {Succ: []string{"hawking", "whitehole"}, Fail: []string{"holeout"}, Only: true, Note: "Black-hole dice"},
	"runestone":   {Succ: []string{"armillary", "runeheart"}, Fail: []string{"wardbreak", "misfire"}, Only: true, Note: "Conjured from a ring of signs"},
}

// themeOrder is the order the pickers list the themes in.
var themeOrder = []string{"vampire", "singularity", "runestone"}

// ThemeView is one theme as the pickers read it from the settings answer.
type ThemeView struct {
	Set  string   `json:"set"`
	Note string   `json:"note"`
	Succ []string `json:"succ"`
	Fail []string `json:"fail"`
	Only bool     `json:"only"`
}

// Themes lists the themed sets for the pickers, in themeOrder.
func Themes() []ThemeView {
	out := make([]ThemeView, 0, len(themeOrder))
	for _, k := range themeOrder {
		th := diceThemes[k]
		out = append(out, ThemeView{Set: k, Note: th.Note, Succ: th.Succ, Fail: th.Fail, Only: th.Only})
	}
	return out
}

// critAllowed is whether crit may play on a die of set: a crit kept to a theme
// plays only on that theme's set.
func critAllowed(crit, set string) bool {
	for k, th := range diceThemes {
		if th.Only && k != set && (oneOf(crit, th.Succ) || oneOf(crit, th.Fail)) {
			return false
		}
	}
	return true
}

// critList reads a stored mix: its keys in the order stored, each under the
// name it plays today, without blanks or repeats. Keys are not checked here.
func critList(s string) []string {
	var out []string
	for _, k := range strings.Split(s, ",") {
		k = currentCrit(strings.TrimSpace(k))
		if k != "" && !oneOf(k, out) {
			out = append(out, k)
		}
	}
	return out
}

// currentCrits is a stored mix with every retired name read as the crit that
// replaced it.
func currentCrits(s string) string { return strings.Join(critList(s), ",") }

// cleanCrits checks a mix sent by a picker and returns it as stored: each key
// one of keys and allowed on set, in catalogue order, once each. So a stored
// mix is never longer than every key of its kind joined.
func cleanCrits(s string, keys []string, set, msg string) (string, error) {
	in := critList(s)
	for _, k := range in {
		if !oneOf(k, keys) {
			return "", errInvalid(msg)
		}
		if !critAllowed(k, set) {
			return "", errInvalid("That crit comes only with its own themed dice.")
		}
	}
	var out []string
	for _, k := range keys {
		if oneOf(k, in) {
			out = append(out, k)
		}
	}
	return strings.Join(out, ","), nil
}

// playable is the part of a stored mix that may play on set: known keys of
// the kind, not kept to another set's theme.
func playable(s string, keys []string, set string) string {
	var out []string
	for _, k := range critList(s) {
		if oneOf(k, keys) && critAllowed(k, set) {
			out = append(out, k)
		}
	}
	return strings.Join(out, ",")
}

// settleCrits turns look's mixes into the one crit of each kind a roll
// carries, each picked by pick(n), which returns 0..n-1. An empty mix on a
// themed set is the theme's own; otherwise it stays empty, the engine's
// default.
func settleCrits(look *DiceLook, pick func(n int) int) {
	th := diceThemes[look.Set]
	look.CritSucc = oneOfMix(critList(look.CritSucc), th.Succ, pick)
	look.CritFail = oneOfMix(critList(look.CritFail), th.Fail, pick)
}

func oneOfMix(mix, theme []string, pick func(n int) int) string {
	if len(mix) == 0 {
		mix = theme
	}
	if len(mix) == 0 {
		return ""
	}
	return mix[pick(len(mix))]
}

// FirstCrit is one crit of a stored mix, for a reader that takes only one
// name: the first, or "" for an empty mix.
func FirstCrit(s string) string {
	if l := critList(s); len(l) > 0 {
		return l[0]
	}
	return ""
}
