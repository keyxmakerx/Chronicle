package systems

import (
	"fmt"
	"testing"
)

func TestReadyNeeds(t *testing.T) {
	old := &DMScreenDef{
		Party:        []DMScreenMeter{{Label: "Stamina", Current: "stamina_current", Max: "stamina_max"}, {LabelField: "name", Current: "x"}},
		HeroSubtitle: "class", Fight: &FightDef{CreatureStamina: "stamina"},
	}
	said := &DMScreenDef{Ready: &ReadyDef{Hero: []ReadyNeed{{"kit", "kit"}}, Creature: []ReadyNeed{{"ev", "EV"}}}}
	for _, tc := range []struct {
		name           string
		d              *DMScreenDef
		hero, creature string
	}{
		{"no block", nil, "[]", "[]"},
		{"a package that doesn't say", old, "[{stamina_max Stamina} {class class}]", "[{stamina Stamina}]"},
		{"a package that says", said, "[{kit kit}]", "[{ev EV}]"},
	} {
		if h, c := fmt.Sprint(tc.d.HeroNeeds()), fmt.Sprint(tc.d.CreatureNeeds()); h != tc.hero || c != tc.creature {
			t.Errorf("%s: got %s / %s", tc.name, h, c)
		}
	}
	for _, bad := range []ReadyNeed{{"Not A Key", "x"}, {"kit", " "}} {
		if validateReady(&ReadyDef{Hero: []ReadyNeed{bad}}) == nil {
			t.Errorf("accepted %v", bad)
		}
	}
}
