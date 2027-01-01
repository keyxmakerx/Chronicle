package rolls

// A themed set brings its own crit animations. When a roll is thrown in a
// themed set and the roller hasn't picked a crit of their own, the server picks
// one of the theme's at random, once, when the roll is made; the roll carries
// that pick (rollerDice), so every screen, Chronicle's and Foundry's, plays the
// same one. A theme's crits beat the campaign's for its own set, because the
// set was chosen for the whole look; a roller's own pick still wins.
type diceTheme struct {
	Succ, Fail []string
	// Only keeps the theme's crits to its own set: on any other set a pick of
	// one is skipped, never deleted, as other stale picks are.
	Only bool
}

var diceThemes = map[string]diceTheme{
	"vampire":     {Succ: []string{"bloodcrown", "bleeding"}, Fail: []string{"coffin", "nightcloak", "bloodeyes"}, Only: true},
	"singularity": {Succ: []string{"hawking", "whitehole"}, Fail: []string{"holeout"}},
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

// themeCrits fills the crits a themed set brings into look, one picked from
// each of the theme's lists by pick(n), which returns 0..n-1. A crit the roller
// picked themselves (ownSucc, ownFail) stays.
func themeCrits(look *DiceLook, ownSucc, ownFail bool, pick func(n int) int) {
	th, ok := diceThemes[look.Set]
	if !ok {
		return
	}
	if !ownSucc && len(th.Succ) > 0 {
		look.CritSucc = th.Succ[pick(len(th.Succ))]
	}
	if !ownFail && len(th.Fail) > 0 {
		look.CritFail = th.Fail[pick(len(th.Fail))]
	}
}
