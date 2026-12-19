package systems

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestParseCompanionFollowRules(t *testing.T) {
	good := CompanionFollowRule{HeroClassField: "class", HeroClassValue: "Beastheart", Copies: []CompanionFollowCopy{
		{HeroField: "stamina_max", CompanionField: "stamina"},
		{HeroField: "stamina_max", CompanionField: "winded", Half: true},
	}}
	long := strings.Repeat("k", maxCompanionFollowKeyLen+1)
	tests := []struct {
		name string
		raw  string
		want []CompanionFollowRule
	}{
		{"absent", ``, nil},
		{"null", `null`, nil},
		{"not a list", `{"class":"x"}`, nil},
		{"text", `"Beastheart"`, nil},
		{"a good rule", `[{"hero_class_field":"class","hero_class_value":"Beastheart","copies":[
			{"hero_field":"stamina_max","companion_field":"stamina"},
			{"hero_field":"stamina_max","companion_field":"winded","half":true}]}]`, []CompanionFollowRule{good}},
		{"entries of the wrong type", `[7, "x", null]`, nil},
		{"no class value", `[{"hero_class_field":"class","hero_class_value":"","copies":[{"hero_field":"a","companion_field":"b"}]}]`, nil},
		{"no copies", `[{"hero_class_field":"class","hero_class_value":"X","copies":[]}]`, nil},
		{"a bad copy is dropped, the good one kept", `[{"hero_class_field":"class","hero_class_value":"X","copies":[
			{"hero_field":"","companion_field":"b"},{"hero_field":"` + long + `","companion_field":"b"},{"hero_field":"a","companion_field":"b"}]}]`,
			[]CompanionFollowRule{{HeroClassField: "class", HeroClassValue: "X", Copies: []CompanionFollowCopy{{HeroField: "a", CompanionField: "b"}}}}},
		{"a bad rule does not hide a good one", `[{"hero_class_field":"","hero_class_value":"X","copies":[{"hero_field":"a","companion_field":"b"}]},
			{"hero_class_field":"class","hero_class_value":"X","copies":[{"hero_field":"a","companion_field":"b"}]}]`,
			[]CompanionFollowRule{{HeroClassField: "class", HeroClassValue: "X", Copies: []CompanionFollowCopy{{HeroField: "a", CompanionField: "b"}}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ParseCompanionFollowRules(json.RawMessage(tt.raw))
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestParseCompanionFollowRulesBounded(t *testing.T) {
	rule := `{"hero_class_field":"class","hero_class_value":"X","copies":[{"hero_field":"a","companion_field":"b"}]}`
	raw := "[" + strings.Repeat(rule+",", maxCompanionFollowRules+5) + rule + "]"
	if got := ParseCompanionFollowRules(json.RawMessage(raw)); len(got) != maxCompanionFollowRules {
		t.Errorf("kept %d rules, want %d", len(got), maxCompanionFollowRules)
	}
}

// A malformed block never fails the manifest the way a broken dm_screen does.
func TestManifestWithBadCompanionFollowStillLoads(t *testing.T) {
	var m SystemManifest
	if err := json.Unmarshal([]byte(`{"id":"x","companion_follows_hero":"nonsense"}`), &m); err != nil {
		t.Fatal(err)
	}
	if rules := m.CompanionFollowRules(); rules != nil {
		t.Errorf("rules = %+v, want none", rules)
	}
}
