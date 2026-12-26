package app

import (
	"context"
	"reflect"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/systems"
)

// choiceProvider serves each file by its own name.
type choiceProvider struct {
	featureProvider
	files map[string][]systems.ReferenceItem
}

func (p choiceProvider) List(category string) ([]systems.ReferenceItem, error) {
	return p.files[category], nil
}

func choicesTable(linked bool) levelTableAdapter {
	a, _ := numbersTable(linked)
	s := a.sys.(fakeSkillSystem).sys.(skillSystem)
	s.m.CreatorFeatures.AbilitiesProperty = "abilities"
	f := &s.m.EntityPresets[0].Fields[0]
	f.Creator = &systems.CreatorDef{Levels: &systems.CreatorLevelsDef{Max: 10, Lists: map[string]string{"skill": "skills", "perk": "perks", "ability": "abilities"}}}
	item := func(slug, kind string, level int, props map[string]any) systems.ReferenceItem {
		props["class"], props["subclass"], props["kind"], props["level"] = "brute", "", kind, float64(level)
		return systems.ReferenceItem{Slug: slug, Name: slug, Properties: props}
	}
	files := map[string][]systems.ReferenceItem{
		s.m.CreatorFeatures.Category(): {
			item("Roarer", "feature", 2, map[string]any{"abilities": []any{"roar"}}),
			item("pick-one", "choice", 2, map[string]any{"abilities": []any{"smash", "leap"}, "asks": []any{map[string]any{"kind": "ability"}}}),
			item("pick-skill", "choice", 2, map[string]any{"asks": []any{map[string]any{"kind": "skill"}}}),
			item("pick-ward", "choice", 3, map[string]any{"asks": []any{map[string]any{"kind": "feature", "from": []any{"Thick Hide", "Quick Hide"}}}}),
			item("Thick Hide", "option", 3, map[string]any{"increases": []any{map[string]any{"fields": []any{"hp"}, "by": 3, "at": []any{3, 4}}}}),
			item("Quick Hide", "option", 3, map[string]any{}),
			item("first", "choice", 1, map[string]any{"asks": []any{map[string]any{"kind": "skill"}}}),
		},
		"abilities": {
			{Slug: "roar", Name: "Roar"}, {Slug: "leap", Name: "Leap"},
			{Slug: "smash", Name: "Smash (5 Rage)", Description: "Hit {@combat hard}.", Properties: map[string]any{
				"cost": "5 Rage", "tier1": "3; {@condition prone}", "tier1_display": "3; prone"}},
		},
		"skills": {{Slug: "pickLock", Name: "Pick Lock"}, {Slug: "climb", Name: "Climb"}},
	}
	s.p = choiceProvider{files: files}
	a.sys = fakeSkillSystem{sys: s}
	return a
}

func TestLevelChoicesFromPackage(t *testing.T) {
	ctx := context.Background()
	h := brute()
	h.Fields["skills_json"] = `["pickLock"]`
	row, err := choicesTable(false).Row(ctx, "c1", h, "p1", 2)
	if err != nil || row == nil || len(row.Asks) != 2 {
		t.Fatalf("row = %+v %v", row, err)
	}
	smash := row.Asks[0].Options[1]
	if smash.Name != "Smash" || !smash.Printed || !row.Asks[0].Distinct || smash.Ability["tier1"] != "3; prone" || smash.Ability["flavor"] != "Hit hard." {
		t.Errorf("ability ask = %+v", row.Asks[0])
	}
	if !reflect.DeepEqual(row.Asks[1].From, []string{"Climb"}) {
		t.Errorf("skills = %v, want only the one not held", row.Asks[1].From)
	}
	var given []string
	for _, g := range row.Gives {
		if g.Kind == "ability" && g.Printed {
			given = append(given, g.Name)
		}
	}
	if !reflect.DeepEqual(given, []string{"Roar"}) {
		t.Errorf("given = %v", given)
	}

	// An option that raises a number does it at the level it is picked.
	row, _ = choicesTable(false).Row(ctx, "c1", h, "p1", 3)
	raised := map[string]int{}
	for _, g := range row.Asks[0].Options[0].Gives {
		raised[g.Stat] = g.Amount
	}
	if raised["hp"] != 3 || raised["hp_now"] != 3 || len(row.Asks[0].Options[1].Gives) != 0 {
		t.Errorf("options = %+v", row.Asks[0].Options)
	}

	if row, _ = choicesTable(false).Row(ctx, "c1", h, "p1", 1); row != nil && len(row.Asks) != 0 {
		t.Errorf("level 1 is the hero creator's, got %+v", row.Asks)
	}
}

// Foundry's own level-up asks a linked hero the same choices.
func TestLevelChoicesLinkedHero(t *testing.T) {
	row, err := choicesTable(true).Row(context.Background(), "c1", brute(), "p1", 2)
	if err != nil || (row != nil && len(row.Asks) != 0) {
		t.Errorf("row = %+v %v", row, err)
	}
}

// A class table that asks its own choices replaces the package's.
func TestLevelChoicesOwnTable(t *testing.T) {
	a := choicesTable(false)
	a.entries = &fakeLevelEntries{entry: &systems.SystemEntry{Name: "Brute", Slug: "brute", Status: systems.EntryStatusAccepted, Properties: map[string]any{
		"levels": []any{map[string]any{"level": float64(2), "asks": []any{map[string]any{"id": "own", "kind": "skill", "count": float64(1), "from": []any{"Climb"}}}}}}}}
	row, err := a.Row(context.Background(), "c1", brute(), "p1", 2)
	if err != nil || len(row.Asks) != 1 || row.Asks[0].ID != "own" {
		t.Errorf("row = %+v %v", row, err)
	}
}
