package rolls

import "testing"

// Which crits a roll in a themed set carries: the theme's, picked by the given
// pick, unless the roller chose their own; and a crit kept to one theme never
// plays on another set.
func TestThemeCrits(t *testing.T) {
	vamp := withSettings(neon, func(s *Settings) { s.DiceSet, s.DiceColour = "vampire", "blood" })
	tests := []struct {
		name string
		st   Settings
		pick DicePick
		n    int // what pick returns, or the last choice where there are fewer
		succ string
		fail string
	}{
		{"campaign's vampire dice play the theme's crits over the campaign's", vamp, DicePick{}, 0, "bloodcrown", "coffin"},
		{"the random pick chooses among the theme's crits", vamp, DicePick{}, 1, "bleeding", "nightcloak"},
		{"the theme's last 1", vamp, DicePick{}, 2, "bleeding", "bloodeyes"},
		{"a member's own vampire dice bring the theme", neon, DicePick{Set: "vampire"}, 1, "bleeding", "nightcloak"},
		{"a member's own crit beats the theme", neon, DicePick{Set: "vampire", CritSucc: "thunder"}, 0, "thunder", "coffin"},
		{"an unthemed set keeps the campaign's crits", neon, DicePick{}, 0, "godlight", "pit"},
		{"a vampire crit picked on another set is skipped", neon, DicePick{CritFail: "coffin"}, 0, "godlight", "pit"},
		{"a campaign's vampire crit on another set plays the default", withSettings(neon, func(s *Settings) { s.CritSucc = "bloodcrown" }), DicePick{}, 0, "", "pit"},
		{"the blood eyes picked on another set are skipped", neon, DicePick{CritFail: "bloodeyes"}, 0, "godlight", "pit"},
		{"the bleeding picked on another set is skipped", neon, DicePick{CritSucc: "bleeding"}, 0, "godlight", "pit"},
		{"the gorgon is open to every set", neon, DicePick{CritFail: "gorgon"}, 0, "godlight", "gorgon"},
		{"the gorgon picked on vampire dice beats the theme", neon, DicePick{Set: "vampire", CritFail: "gorgon"}, 0, "bloodcrown", "gorgon"},
		{"singularity crits stay open to every set", neon, DicePick{CritSucc: "hawking"}, 0, "hawking", "pit"},
		{"the singularity set brings its own", neon, DicePick{Set: "singularity"}, 1, "whitehole", "holeout"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			look, os, of := diceFor(tt.st, tt.pick)
			themeCrits(&look, os, of, func(n int) int { return min(tt.n, n-1) })
			if look.CritSucc != tt.succ || look.CritFail != tt.fail {
				t.Fatalf("got %q/%q, want %q/%q", look.CritSucc, look.CritFail, tt.succ, tt.fail)
			}
		})
	}
}

// Every crit a theme names is one the engine draws, of the right kind, and
// every themed set is a set.
func TestThemesNameRealKeys(t *testing.T) {
	for set, th := range diceThemes {
		if !oneOf(set, DiceSetKeys) {
			t.Errorf("theme %q is not a dice set", set)
		}
		for _, c := range th.Succ {
			if !oneOf(c, CritSuccKeys) {
				t.Errorf("theme %q: %q is not a crit success", set, c)
			}
		}
		for _, c := range th.Fail {
			if !oneOf(c, CritFailKeys) {
				t.Errorf("theme %q: %q is not a crit fail", set, c)
			}
		}
	}
}
