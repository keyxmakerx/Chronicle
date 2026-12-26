package app

import (
	"context"
	"reflect"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/dmscreen"
	"github.com/keyxmakerx/chronicle/internal/systems"
)

type numberChoices struct {
	lists    map[string][]systems.Choice
	director bool
	user     string
}

func (f *numberChoices) CharacterChoiceList(ctx context.Context, _, key string) (*systems.ChoiceList, error) {
	f.director, f.user = systems.ChoiceViewerIsDirector(ctx), systems.ChoiceViewerUser(ctx)
	return &systems.ChoiceList{FieldKey: key, Choices: f.lists[key]}, nil
}

type featureProvider struct {
	systems.DataProvider
	items []systems.ReferenceItem
}

func (p featureProvider) List(cat string) ([]systems.ReferenceItem, error) {
	if cat != "features" {
		return nil, nil
	}
	return p.items, nil
}

func raises(rs ...map[string]any) []any {
	out := make([]any, len(rs))
	for i, r := range rs {
		out[i] = r
	}
	return out
}

func numbersTable(linked bool) (levelTableAdapter, *numberChoices) {
	num := func(keys ...string) (out []systems.FieldDef) {
		for _, k := range keys {
			out = append(out, systems.FieldDef{Key: k, Label: "The " + k, Type: "number"})
		}
		return out
	}
	m := &systems.SystemManifest{ID: "s",
		CreatorFeatures: &systems.CreatorFeatures{File: "features.json", Field: "features_json", ClassField: "class", SubclassField: "subclass", Kinds: []string{"feature"}},
		EntityPresets: []systems.EntityPresetDef{{Slug: "s-character",
			Fields: append([]systems.FieldDef{{Key: "class", Type: "string"}}, num("hp", "hp_now", "half", "brawn", "wits")...),
			CreatorNumbers: &systems.CreatorNumbersDef{Levels: &systems.LevelNumbersDef{Max: 10,
				Parts: []systems.LevelNumberPart{
					{Field: "hp", Step: "class", Property: "hp_per_level", From: 2},
					{Field: "hp", Step: "kit", Property: "hp_bonus", At: []int{4}},
				},
				FeatureKinds: []string{"feature", "score"},
				Traits:       []systems.LevelTraitList{{Step: "ancestry", Property: "traits"}},
				Follow:       []systems.LevelFollow{{Field: "hp_now", Of: "hp"}, {Field: "half", Of: "hp", Half: true}},
			}},
		}}}
	hp := []any{"hp"}
	both := []any{"brawn", "wits"}
	feature := func(name, class, sub, kind string, level int, inc []any) systems.ReferenceItem {
		return systems.ReferenceItem{Name: name, Properties: map[string]any{"class": class, "subclass": sub, "kind": kind, "level": float64(level), "increases": inc}}
	}
	items := []systems.ReferenceItem{
		feature("Scores", "brute", "", "score", 4, raises(
			map[string]any{"fields": []any{"brawn"}, "to": 3},
			map[string]any{"fields": both, "by": 1, "max": 3, "choose": 1})),
		feature("Scores", "sage", "", "score", 4, raises(map[string]any{"fields": both, "to": 5})),
		feature("Tough", "brute", "Stone", "feature", 2, raises(map[string]any{"fields": hp, "by": 6}, map[string]any{"fields": hp, "by": 3, "from": 3})),
		feature("Tougher", "brute", "Air", "feature", 2, raises(map[string]any{"fields": hp, "by": 100, "from": 2})),
		feature("Ward", "brute", "", "option", 1, raises(map[string]any{"fields": hp, "by": 1000, "at": []any{1, 4}})),
	}
	choices := &numberChoices{lists: map[string][]systems.Choice{
		"class": {{Name: "Brute", Slug: "brute", Source: systems.ChoiceSourcePackage, Properties: map[string]any{"hp_per_level": float64(9)}}},
		"kit": {
			{Name: "Light Kit", Source: systems.ChoiceSourcePackage, Properties: map[string]any{"hp_bonus": float64(3)}},
			{Name: "Heavy Kit", Source: systems.ChoiceSourcePackage, Properties: map[string]any{"hp_bonus": float64(12)}},
			{Name: "Draft Kit", Source: systems.ChoiceSourceCampaign, Properties: map[string]any{"hp_bonus": float64(500)}},
		},
		"ancestry": {{Name: "Dweller", Source: systems.ChoiceSourcePackage, Properties: map[string]any{"traits": []any{
			map[string]any{"name": "Stone Skin", "increases": raises(map[string]any{"fields": hp, "by": 6, "at": []any{1, 4}})},
			map[string]any{"name": "Not Bought", "increases": raises(map[string]any{"fields": hp, "by": 700, "at": []any{1, 4}})},
		}}}},
	}}
	return levelTableAdapter{
		sys: fakeSkillSystem{sys: skillSystem{p: featureProvider{items: items}, m: m}}, choices: choices,
		linked: func(_ context.Context, _, id string) bool { return linked && id == "h1" },
	}, choices
}

func brute() dmscreen.LevelUpHero {
	return dmscreen.LevelUpHero{ID: "h1", Fields: map[string]any{
		"class": "Brute", "subclass": "Stone", "kit": "Light Kit, Heavy Kit, Draft Kit", "ancestry": "Dweller",
		"ancestry_choices_json": `["Stone Skin"]`, "hp": float64(40), "hp_now": float64(31), "half": float64(20),
		"brawn": float64(2), "wits": "1",
	}}
}

func increasesOf(row *dmscreen.LevelRow) map[string]int {
	out := map[string]int{}
	if row != nil {
		for _, g := range row.Gives {
			if g.Kind == "increase" {
				out[g.Stat] += g.Amount
			}
		}
	}
	return out
}

func TestLevelNumbers(t *testing.T) {
	ctx := context.Background()
	a, choices := numbersTable(false)

	// Class 9, the better kit 12, the bought trait 6, the subclass 3.
	row, err := a.Row(ctx, "c1", brute(), "p1", 4)
	if err != nil || row == nil {
		t.Fatalf("row = %+v %v", row, err)
	}
	if got := increasesOf(row); !reflect.DeepEqual(got, map[string]int{"hp": 30, "hp_now": 30, "half": 15, "brawn": 1}) {
		t.Errorf("level 4 = %v", got)
	}
	if choices.director || choices.user != "p1" {
		t.Errorf("read as director %v user %q, want the player", choices.director, choices.user)
	}
	// Brawn is already at the most it may be, so only wits is offered.
	if len(row.Asks) != 1 || row.Asks[0].Kind != "raise" || row.Asks[0].Amount != 1 || !reflect.DeepEqual(row.Asks[0].Stats, []string{"wits"}) {
		t.Errorf("asks = %+v", row.Asks)
	}
	for _, g := range row.Gives {
		if (g.Stat == "hp_now" || g.Stat == "half") != g.Quiet && g.Kind == "increase" {
			t.Errorf("quiet is wrong on %+v", g)
		}
	}

	row, _ = a.Row(ctx, "c1", brute(), "p1", 2)
	if got := increasesOf(row)["hp"]; got != 15 {
		t.Errorf("level 2 hp = %d, want 9 and 6", got)
	}
	row, _ = a.Row(ctx, "c1", brute(), "p1", 11)
	if got := increasesOf(row); len(got) != 0 {
		t.Errorf("past the last level = %v", got)
	}

	h := brute()
	h.Fields["features_json"] = `[{"name":"Ward"}]`
	row, _ = a.Row(ctx, "c1", h, "p1", 4)
	if got := increasesOf(row)["hp"]; got != 1030 {
		t.Errorf("with a held option hp = %d", got)
	}
	h = brute()
	delete(h.Fields, "hp")
	row, _ = a.Row(ctx, "c1", h, "p1", 4)
	if got := increasesOf(row); got["hp"] != 0 || got["hp_now"] != 0 {
		t.Errorf("a sheet with no hp was given some: %v", got)
	}
}

// Foundry works out a linked hero's numbers itself.
func TestLevelNumbersLinkedHero(t *testing.T) {
	a, _ := numbersTable(true)
	row, err := a.Row(context.Background(), "c1", brute(), "p1", 4)
	if err != nil || len(increasesOf(row)) != 0 || (row != nil && len(row.Asks) != 0) {
		t.Errorf("row = %+v %v", row, err)
	}
	h := brute()
	h.ID = ""
	if row, _ = a.Row(context.Background(), "c1", h, "p1", 4); increasesOf(row)["hp"] != 30 {
		t.Error("a hero being made has no link yet and must get its numbers")
	}
}

// A homemade class whose own table raises a stat is not raised twice.
func TestLevelNumbersOwnTable(t *testing.T) {
	a, choices := numbersTable(false)
	a.entries = &fakeLevelEntries{entry: &systems.SystemEntry{Name: "Brute", Slug: "brute", Status: systems.EntryStatusAccepted, Properties: map[string]any{
		"levels": []any{map[string]any{"level": float64(2), "gives": []any{map[string]any{"id": "g1", "kind": "increase", "stat": "hp", "amount": float64(4)}}}}}}}
	choices.lists["class"][0].Source = systems.ChoiceSourceCampaign
	row, err := a.Row(context.Background(), "c1", brute(), "p1", 2)
	if err != nil {
		t.Fatal(err)
	}
	if got := increasesOf(row)["hp"]; got != 10 {
		t.Errorf("hp = %d, want the table's 4 and the subclass's 6", got)
	}
}

// scoreTable is a system whose hp follows a score's modifier and whose heroes
// choose a path at level 3.
func scoreTable(linked bool) levelTableAdapter {
	a, choices := numbersTable(linked)
	m := a.sys.(fakeSkillSystem).sys.(skillSystem).m
	p := &m.EntityPresets[0]
	p.Fields = append(p.Fields, systems.FieldDef{Key: "subclass", Label: "Path", Type: "string",
		Creator: &systems.CreatorDef{At: 3, From: &systems.CreatorFrom{Step: "class", Property: "paths"}}})
	p.CreatorNumbers.Modifier = &systems.CreatorModifierDef{Base: 10, Per: 2}
	p.CreatorNumbers.Levels.Parts = []systems.LevelNumberPart{
		{Field: "hp", ModifierOf: "wits", From: 2}, {Field: "half", By: 1, At: []int{5}}}
	p.CreatorNumbers.Levels.Follow = []systems.LevelFollow{
		{Field: "hp", Of: "brawn", Modifier: true, PerLevel: true}, {Field: "hp_now", Of: "hp"}}
	choices.lists["subclass"] = []systems.Choice{
		{Name: "Stone", Parent: "Brute", Description: "Hard."}, {Name: "Air", Parent: "Brute", State: systems.ChoiceStateAskFirst}, {Name: "Ink", Parent: "Sage"}}
	return a
}

func TestLevelPicksAndModifiers(t *testing.T) {
	ctx := context.Background()
	h := brute()
	delete(h.Fields, "subclass")
	h.Fields["wits"] = float64(15)
	a := scoreTable(false)

	row, err := a.Row(ctx, "c1", h, "p1", 2)
	if err != nil || row == nil || len(row.Asks) != 0 || increasesOf(row)["hp"] != 2 {
		t.Fatalf("level 2 = %+v %v, want 2 hp and no path yet", row, err)
	}
	row, _ = a.Row(ctx, "c1", h, "p1", 3)
	if len(row.Asks) != 1 || row.Asks[0].Kind != "pick" || row.Asks[0].Field != "subclass" || row.Asks[0].Verb != "Choose your path" {
		t.Fatalf("level 3 asks = %+v", row.Asks)
	}
	// Only a path of the hero's own class, and not one to ask for first. Tough
	// is due at level 2, before a path can be had, so it is not caught up.
	if o := row.Asks[0].Options; len(o) != 1 || o[0].Name != "Stone" || len(o[0].Gives) == 0 || o[0].Gives[0].Stat != "hp" || o[0].Gives[0].Amount != 3 {
		t.Errorf("options = %+v", row.Asks[0].Options)
	}
	// Level 4 gives the bought trait's 6 and raises brawn from 2 to 3, whose
	// modifier does not move. A hero still without a path is asked again.
	row, _ = a.Row(ctx, "c1", h, "p1", 4)
	if got := increasesOf(row); got["hp"] != 8 || got["brawn"] != 1 || got["hp_now"] != 8 {
		t.Errorf("level 4 = %v", got)
	}
	if row.Asks[0].Kind != "pick" || len(row.Follows) != 2 {
		t.Fatalf("level 4 = %+v", row)
	}
	if n := row.Follows[0].Moves(13, 14, 0); n != 4 {
		t.Errorf("a modifier up by one at level 4 moves hp by %d, want 4", n)
	}
	row, _ = a.Row(ctx, "c1", h, "p1", 5)
	if got := increasesOf(row)["half"]; got != 1 {
		t.Errorf("the fixed raise = %d", got)
	}

	if row, _ = scoreTable(true).Row(ctx, "c1", h, "p1", 3); row != nil && len(row.Asks) != 0 {
		t.Errorf("a hero linked to Foundry was asked: %+v", row.Asks)
	}
}

// A class that picks its path at a level of its own is asked then, not at the
// step's usual one.
func TestLevelPickAtTheClassesOwnLevel(t *testing.T) {
	h := brute()
	delete(h.Fields, "subclass")
	for at, want := range map[int][2]int{0: {0, 1}, 2: {1, 1}, 4: {0, 0}} {
		a := scoreTable(false)
		a.choices.(*numberChoices).lists["subclass"][0].At = at
		for i, level := range []int{2, 3} {
			row, err := a.Row(context.Background(), "c1", h, "p1", level)
			if err != nil {
				t.Fatal(err)
			}
			n := 0
			if row != nil {
				n = len(row.Asks)
			}
			if n != want[i] {
				t.Errorf("path due at %d: level %d asks %d, want %d", at, level, n, want[i])
			}
		}
	}
}

// A total the package keeps in step reads the class, the path and the scores
// off the sheet as the level leaves it.
func TestLevelKeptSums(t *testing.T) {
	ctx := context.Background()
	table := func(linked bool) levelTableAdapter {
		a := scoreTable(linked)
		p := &a.sys.(fakeSkillSystem).sys.(skillSystem).m.EntityPresets[0]
		p.CreatorNumbers.Sums = []systems.CreatorSumDef{
			{Fields: []string{"hp"}, Parts: []systems.CreatorSumPart{{Value: 1}}},
			{Fields: []string{"guard"}, Keep: true, Parts: []systems.CreatorSumPart{{Value: 10}, {ModifierOf: "brawn"},
				{Step: "class", Property: "guard_adds", Modifier: true}, {Step: "subclass", Property: "guard_adds", Modifier: true}}}}
		lists := a.choices.(*numberChoices).lists
		lists["class"] = append(lists["class"], systems.Choice{Name: "Monk", Source: systems.ChoiceSourcePackage, Properties: map[string]any{"guard_adds": "wits"}})
		lists["subclass"][0].Source, lists["subclass"][0].Properties = systems.ChoiceSourcePackage, map[string]any{"guard_adds": "wits"}
		return a
	}
	h := brute()
	delete(h.Fields, "subclass")
	row, err := table(false).Row(ctx, "c1", h, "p1", 3)
	if err != nil || row == nil || len(row.Sums) != 1 || row.Sums[0].Fields[0] != "guard" {
		t.Fatalf("row = %+v %v, want the one kept sum", row, err)
	}
	for name, tc := range map[string]struct {
		class, path string
		wits        any
		want        int
		ok          bool
	}{
		"the plain sum":         {"Brute", "", float64(16), 12, true},
		"a class that adds":     {"Monk", "", float64(16), 15, true},
		"a path that adds":      {"Brute", "Stone", float64(16), 15, true},
		"a low score adds none": {"Monk", "", float64(6), 12, true},
		"a score not set":       {"Monk", "", nil, 0, false},
	} {
		got, ok := row.Sums[0].Total(map[string]any{"class": tc.class, "subclass": tc.path, "brawn": float64(14), "wits": tc.wits})
		if got != tc.want || ok != tc.ok {
			t.Errorf("%s = %d %v, want %d %v", name, got, ok, tc.want, tc.ok)
		}
	}
	if row, _ = table(true).Row(ctx, "c1", h, "p1", 3); row != nil && len(row.Sums) != 0 {
		t.Error("a hero linked to Foundry keeps Foundry's own total")
	}
	// A hero with no fields at all still reads its paths.
	a := table(false)
	s := a.sys.EnabledSystem(ctx, "c1")
	_ = a.subclassGives(ctx, "c1", dmscreen.LevelUpHero{}, "p1", s, s.Info().CharacterPreset(), "Stone", 3, 3)
}
