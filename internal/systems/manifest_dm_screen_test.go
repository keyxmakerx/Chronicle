package systems

import (
	"encoding/json"
	"testing"
)

func TestValidateDMScreen(t *testing.T) {
	tests := []struct {
		name    string
		d       *DMScreenDef
		wantErr bool
	}{
		{"absent", nil, false},
		{"draw steel shape", &DMScreenDef{
			Party: []DMScreenMeter{
				{Label: "Stamina", Current: "stamina_current", Max: "stamina_max", WarnBelow: 0.5},
				{Label: "Recoveries", Current: "recoveries", Max: "recoveries_max"},
				{LabelField: "heroic_resource_name", Current: "heroic_resource_current"},
			},
			HeroSubtitle:   "class",
			HeroConditions: "conditions_json",
			Conditions:     &DMScreenConditions{Category: "rules-glossary", Property: "category", Value: "condition"},
		}, false},
		{"bad hero subtitle", &DMScreenDef{HeroSubtitle: "Class Name"}, true},
		{"bad hero conditions", &DMScreenDef{HeroConditions: "conds;drop"}, true},
		{"missing current", &DMScreenDef{Party: []DMScreenMeter{{Label: "HP"}}}, true},
		{"bad field key", &DMScreenDef{Party: []DMScreenMeter{{Label: "HP", Current: "hp current"}}}, true},
		{"no label", &DMScreenDef{Party: []DMScreenMeter{{Current: "hp"}}}, true},
		{"warn out of range", &DMScreenDef{Party: []DMScreenMeter{{Label: "HP", Current: "hp", WarnBelow: 2}}}, true},
		{"too many meters", &DMScreenDef{Party: make([]DMScreenMeter, maxDMScreenMeters+1)}, true},
		{"property without value", &DMScreenDef{Conditions: &DMScreenConditions{Category: "conditions", Property: "category"}}, true},
		{"bad category", &DMScreenDef{Conditions: &DMScreenConditions{Category: "../x"}}, true},
		{"category only", &DMScreenDef{Conditions: &DMScreenConditions{Category: "conditions"}}, false},
		{"draw steel fight", &DMScreenDef{Fight: drawSteelFight()}, false},
		{"unknown turns", &DMScreenDef{Fight: &FightDef{Turns: "popcorn"}}, true},
		{"pool without label", &DMScreenDef{Fight: &FightDef{PartyPool: &FightPool{Start: PoolStartHeroes}}}, true},
		{"unknown start", &DMScreenDef{Fight: &FightDef{PartyPool: &FightPool{Label: "Tokens", Start: "dice"}}}, true},
		{"average without field", &DMScreenDef{Fight: &FightDef{DirectorPool: &FightPool{Label: "Malice", Start: PoolStartAverage}}}, true},
		{"field without average", &DMScreenDef{Fight: &FightDef{PartyPool: &FightPool{Label: "Tokens", StartField: "victories"}}}, true},
		{"unknown grow", &DMScreenDef{Fight: &FightDef{DirectorPool: &FightPool{Label: "Malice", Grow: "doubling"}}}, true},
		{"a lasting pool", &DMScreenDef{Fight: &FightDef{DirectorPool: &FightPool{Label: "Dread", Start: PoolStartHeroes, Max: 12, Lasts: true}}}, false},
		{"a lasting pool that grows", &DMScreenDef{Fight: &FightDef{DirectorPool: &FightPool{Label: "Dread", Grow: PoolGrowHeroesPlusRound, Lasts: true}}}, true},
		{"a lasting party pool", &DMScreenDef{Fight: &FightDef{PartyPool: &FightPool{Label: "Tokens", Lasts: true}}}, true},
		{"a pool max below 0", &DMScreenDef{Fight: &FightDef{DirectorPool: &FightPool{Label: "Dread", Max: -1}}}, true},
		{"a meter that counts up", &DMScreenDef{Party: []DMScreenMeter{{Label: "Wounds", Current: "wounds", Max: "wounds_max", CountsUp: true}}}, false},
		{"counting up to nothing", &DMScreenDef{Party: []DMScreenMeter{{Label: "Wounds", Current: "wounds", CountsUp: true}}}, true},
		{"squads without organization", &DMScreenDef{Fight: &FightDef{Squads: []string{"minion"}}}, true},
		{"villains without count", &DMScreenDef{Fight: &FightDef{Organization: "organization", Villains: []string{"solo"}}}, true},
		{"too many villain actions", &DMScreenDef{Fight: &FightDef{Organization: "organization", Villains: []string{"solo"}, VillainActions: 10}}, true},
		{"bad stamina key", &DMScreenDef{Fight: &FightDef{CreatureStamina: "Stamina Max"}}, true},
		{"draw steel respite", &DMScreenDef{Respite: drawSteelRespite(), Award: &AwardDef{Field: "victories", Label: "Award a victory"}}, false},
		{"empty respite", &DMScreenDef{Respite: &RespiteDef{Days: 1}}, true},
		{"refill without label", &DMScreenDef{Respite: &RespiteDef{Refill: []RespiteRefill{{Current: "hp", Max: "hp_max"}}}}, true},
		{"refill onto itself", &DMScreenDef{Respite: &RespiteDef{Refill: []RespiteRefill{{Label: "HP", Current: "hp", Max: "hp"}}}}, true},
		{"field written twice", &DMScreenDef{Respite: &RespiteDef{
			Refill: []RespiteRefill{{Label: "HP", Current: "xp", Max: "xp_max"}},
			Bank:   &RespiteBank{From: "victories", FromLabel: "Victories", Into: "xp", IntoLabel: "XP"},
		}}, true},
		{"bank into itself", &DMScreenDef{Respite: &RespiteDef{Bank: &RespiteBank{From: "xp", FromLabel: "XP", Into: "xp", IntoLabel: "XP"}}}, true},
		{"bank without labels", &DMScreenDef{Respite: &RespiteDef{Bank: &RespiteBank{From: "victories", Into: "xp"}}}, true},
		{"too many days", &DMScreenDef{Respite: &RespiteDef{Bank: &RespiteBank{From: "v", FromLabel: "V", Into: "x", IntoLabel: "X"}, Days: 8}}, true},
		{"max also written", &DMScreenDef{Respite: &RespiteDef{
			Refill: []RespiteRefill{{Label: "HP", Current: "hp", Max: "xp"}},
			Bank:   &RespiteBank{From: "victories", FromLabel: "Victories", Into: "xp", IntoLabel: "XP"},
		}}, true},
		{"conditions also", &DMScreenDef{Conditions: &DMScreenConditions{Category: "rules", Also: []string{"winded", "dying"}}}, false},
		{"conditions also bad slug", &DMScreenDef{Conditions: &DMScreenConditions{Category: "rules", Also: []string{"Winded!"}}}, true},
		{"award without label", &DMScreenDef{Award: &AwardDef{Field: "victories"}}, true},
		{"award bad field", &DMScreenDef{Award: &AwardDef{Field: "Victories!", Label: "Award"}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateDMScreen(tt.d)
			if (err != nil) != tt.wantErr {
				t.Fatalf("validateDMScreen() err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// A bad dm_screen block fails the whole manifest, like other blocks.
func TestValidateManifest_DMScreen(t *testing.T) {
	var m SystemManifest
	raw := `{"id":"t","name":"T","api_version":"1","dm_screen":{"party":[{"label":"HP"}]}}`
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatal(err)
	}
	if err := ValidateManifest(&m); err == nil {
		t.Fatal("expected dm_screen error")
	}
	m.DMScreen.Party[0].Current = "hp_current"
	if err := ValidateManifest(&m); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// drawSteelRespite is the respite block the Draw Steel package declares.
func drawSteelRespite() *RespiteDef {
	return &RespiteDef{
		Refill: []RespiteRefill{
			{Label: "Stamina", Current: "stamina_current", Max: "stamina_max"},
			{Label: "Recoveries", Current: "recoveries", Max: "recoveries_max"},
		},
		Bank: &RespiteBank{From: "victories", FromLabel: "Victories", Into: "xp", IntoLabel: "XP"},
		Days: 1,
	}
}

// drawSteelFight is the fight block the Draw Steel package declares.
func drawSteelFight() *FightDef {
	return &FightDef{
		Turns:           FightTurnsSides,
		DirectorPool:    &FightPool{Label: "Malice", Start: PoolStartAverage, StartField: "victories", Grow: PoolGrowHeroesPlusRound},
		PartyPool:       &FightPool{Label: "Hero tokens", Start: PoolStartHeroes},
		CreatureStamina: "stamina",
		Organization:    "organization",
		Squads:          []string{"minion"},
		Villains:        []string{"leader", "solo"},
		VillainActions:  3,
	}
}
