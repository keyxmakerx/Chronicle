package systems

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestValidateManifest_FightPractice(t *testing.T) {
	tests := []struct {
		name    string
		fp      *FightPracticeDef
		wantErr string
	}{
		{"absent", nil, ""},
		{"valid", &FightPracticeDef{PrivateRolls: []string{"negotiation"}, HeroView: "negotiation", HeroStamina: "stamina_max", HeroStaminaNow: "stamina_current"}, ""},
		{"unknown roll widget", &FightPracticeDef{PrivateRolls: []string{"nope"}}, "must match a widgets[].slug"},
		{"unknown hero view", &FightPracticeDef{HeroView: "nope"}, "must match a widgets[].slug"},
		{"bad field key", &FightPracticeDef{HeroStamina: "Stamina Max"}, "lowercase"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := panelManifest()
			m.FightPractice = tt.fp
			err := ValidateManifest(&m)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error = %v, want containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestFightPracticeKeyNames(t *testing.T) {
	var m SystemManifest
	raw := `{"fight_practice":{"private_rolls":["a"],"hero_view":"b","hero_stamina":"c","hero_stamina_now":"d"}}`
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatal(err)
	}
	fp := m.FightPractice
	if fp == nil || len(fp.PrivateRolls) != 1 || fp.PrivateRolls[0] != "a" || fp.HeroView != "b" || fp.HeroStamina != "c" || fp.HeroStaminaNow != "d" {
		t.Fatalf("decoded: %+v", fp)
	}
}
