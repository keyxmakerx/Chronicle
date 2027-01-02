package rolls

import (
	"strings"
	"testing"
)

// Which crit a roll carries: one of the member's own mix, else one of the
// campaign's, where the theme's own stand in on a themed set the member chose;
// and a crit kept to one theme never plays on another set.
func TestSettledCrits(t *testing.T) {
	vamp := withSettings(neon, func(s *Settings) { s.DiceSet, s.DiceColour, s.CritSucc, s.CritFail = "vampire", "blood", "", "" })
	vampMix := withSettings(vamp, func(s *Settings) { s.CritSucc, s.CritFail = "bleeding,thunder", "gorgon" })
	tests := []struct {
		name string
		st   Settings
		pick DicePick
		n    int // what pick returns, or the last choice where there are fewer
		succ string
		fail string
	}{
		{"campaign's vampire dice with no mix play the theme's", vamp, DicePick{}, 0, "bloodcrown", "coffin"},
		{"the random pick chooses among the theme's crits", vamp, DicePick{}, 1, "bleeding", "nightcloak"},
		{"the theme's last 1", vamp, DicePick{}, 2, "bleeding", "bloodeyes"},
		{"the campaign's own mix plays on its vampire dice", vampMix, DicePick{}, 1, "thunder", "gorgon"},
		{"a member on the campaign's vampire dice gets its mix", vampMix, DicePick{Set: "vampire"}, 0, "bleeding", "gorgon"},
		{"a member's own vampire dice bring the theme over the campaign's crits", neon, DicePick{Set: "vampire"}, 1, "bleeding", "nightcloak"},
		{"a member's own crit beats the theme", neon, DicePick{Set: "vampire", CritSucc: "thunder"}, 0, "thunder", "coffin"},
		{"a member's own mix is shuffled", neon, DicePick{Set: "vampire", CritSucc: "bloodcrown,thunder,seal"}, 2, "seal", "bloodeyes"},
		{"an unthemed set keeps the campaign's crits", neon, DicePick{}, 0, "godlight", "pit"},
		{"the campaign's mix on an unthemed set", withSettings(neon, func(s *Settings) { s.CritSucc = "geode,halo" }), DicePick{}, 1, "halo", "pit"},
		{"a vampire crit picked on another set is skipped", neon, DicePick{CritFail: "coffin"}, 0, "godlight", "pit"},
		{"only the part of a mix that may play on the set plays", neon, DicePick{CritFail: "coffin,rot"}, 0, "godlight", "rot"},
		{"a campaign's vampire crit on another set plays the default", withSettings(neon, func(s *Settings) { s.CritSucc = "bloodcrown" }), DicePick{}, 0, "", "pit"},
		{"a member's no-theme dice skip the campaign's vampire crits", withSettings(vampMix, func(s *Settings) { s.CritSucc = "bleeding" }), DicePick{Set: "oak"}, 0, "", "gorgon"},
		{"the blood eyes picked on another set are skipped", neon, DicePick{CritFail: "bloodeyes"}, 0, "godlight", "pit"},
		{"the bleeding picked on another set is skipped", neon, DicePick{CritSucc: "bleeding"}, 0, "godlight", "pit"},
		{"the gorgon is open to every set", neon, DicePick{CritFail: "gorgon"}, 0, "godlight", "gorgon"},
		{"the gorgon picked on vampire dice beats the theme", neon, DicePick{Set: "vampire", CritFail: "gorgon"}, 0, "bloodcrown", "gorgon"},
		{"a singularity crit picked on another set is skipped", neon, DicePick{CritSucc: "hawking"}, 0, "godlight", "pit"},
		{"the singularity set brings its own", neon, DicePick{Set: "singularity"}, 1, "whitehole", "holeout"},
		{"the Warded set brings its own", neon, DicePick{Set: "runestone"}, 1, "runeheart", "misfire"},
		{"a Warded crit picked on another set is skipped", neon, DicePick{CritFail: "wardbreak"}, 0, "godlight", "pit"},
		{"a retired name in a stored mix plays its replacement", neon, DicePick{CritFail: "grasp"}, 0, "godlight", "pit"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			look := effectiveDice(tt.st, tt.pick)
			settleCrits(&look, func(n int) int { return min(tt.n, n-1) })
			if look.CritSucc != tt.succ || look.CritFail != tt.fail {
				t.Fatalf("got %q/%q, want %q/%q", look.CritSucc, look.CritFail, tt.succ, tt.fail)
			}
		})
	}
}

// A mix sent by a picker is stored in catalogue order, once each, or refused
// whole when any key is wrong for its kind or kept to another set's theme.
func TestCleanCrits(t *testing.T) {
	tests := []struct {
		name, in, set, want string
		bad                 bool
	}{
		{"empty is the theme's or campaign's own", "", "oak", "", false},
		{"one crit", "seal", "oak", "seal", false},
		{"catalogue order, repeats dropped", "thunder,godlight,thunder", "oak", "godlight,thunder", false},
		{"blanks and spaces", " halo , ,geode", "oak", "geode,halo", false},
		{"a retired name saves as its replacement", "phoenix,seal", "oak", "seal", false},
		{"a fail crit in a success mix", "godlight,pit", "oak", "", true},
		{"an unknown key", "godlight,../x", "oak", "", true},
		{"a vampire crit on vampire dice", "bleeding,bloodcrown", "vampire", "bloodcrown,bleeding", false},
		{"a vampire crit on another set", "bloodcrown", "oak", "", true},
		{"a singularity crit on singularity dice", "whitehole,hawking", "singularity", "hawking,whitehole", false},
		{"a singularity crit on another set", "hawking", "oak", "", true},
		{"a Warded crit on Warded dice", "runeheart,armillary", "runestone", "armillary,runeheart", false},
		{"a Warded crit on another set", "armillary", "oak", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := cleanCrits(tt.in, CritSuccKeys, tt.set, "bad")
			if (err != nil) != tt.bad || got != tt.want {
				t.Fatalf("cleanCrits(%q) = %q, %v; want %q, bad %v", tt.in, got, err, tt.want, tt.bad)
			}
		})
	}
	var vamp []string
	for _, k := range CritFailKeys {
		if critAllowed(k, "vampire") {
			vamp = append(vamp, k)
		}
	}
	if all, err := cleanCrits(strings.Join(vamp, ","), CritFailKeys, "vampire", "bad"); err != nil || all != strings.Join(vamp, ",") {
		t.Fatalf("every fail crit vampire dice may use = %q, %v", all, err)
	}
}

// The one crit a reader that takes a single name is given.
func TestFirstCrit(t *testing.T) {
	for in, want := range map[string]string{"": "", "seal": "seal", "geode,halo": "geode", " ,rot": "rot", "grasp,rot": "pit"} {
		if got := FirstCrit(in); got != want {
			t.Errorf("FirstCrit(%q) = %q, want %q", in, got, want)
		}
	}
}

// A roll's pick of a mix is spread over every crit in it, from the secure
// random source the dice use.
func TestRollPicksEveryCritOfTheMix(t *testing.T) {
	st := withSettings(neon, func(s *Settings) { s.CritSucc = "geode,halo,seal" })
	seen := map[string]bool{}
	for i := 0; i < 200 && len(seen) < 3; i++ {
		look := effectiveDice(st, DicePick{})
		settleCrits(&look, func(n int) int { return cryptoRoll(n) - 1 })
		seen[look.CritSucc] = true
	}
	if len(seen) != 3 || !seen["geode"] || !seen["halo"] || !seen["seal"] {
		t.Fatalf("200 rolls played %v; want each of geode, halo and seal", seen)
	}
}

// The pickers list the themes in order, each with what it brings.
func TestThemesForThePickers(t *testing.T) {
	got := Themes()
	if len(got) != len(diceThemes) || len(themeOrder) != len(diceThemes) {
		t.Fatalf("themes %+v, order %v; want every theme once", got, themeOrder)
	}
	for _, th := range got {
		if _, ok := diceThemes[th.Set]; !ok || th.Note == "" || len(th.Succ) == 0 {
			t.Errorf("theme %+v: want a known set, a note and its crits", th)
		}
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
