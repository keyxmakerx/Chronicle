package entities

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// The declaration a Draw Steel–shaped system sends: a class fixes some
// characteristics at 2 and offers arrays for the rest; Stamina is class plus
// kit, winded half of it, Recoveries the class's.
func numbersFixture() *HeroNumbers {
	return &HeroNumbers{
		Characteristics: &HeroCharacteristics{Label: "Characteristics", Step: "class", FixedProperty: "primary", FixedValue: 2, ArraysProperty: "arrays",
			Fields: []HeroField{{"might", "Might"}, {"agility", "Agility"}, {"reason", "Reason"}, {"intuition", "Intuition"}, {"presence", "Presence"}}},
		Sums: []HeroSum{
			{Fields: []string{"stamina_max", "stamina_current"}, Parts: []HeroSumPart{{Step: "class", Property: "stamina"}, {Step: "kit", Property: "stamina_bonus"}}},
			{Fields: []string{"winded"}, Parts: []HeroSumPart{{Step: "class", Property: "stamina"}, {Step: "kit", Property: "stamina_bonus"}}, Half: true},
			{Fields: []string{"recoveries", "recoveries_max"}, Parts: []HeroSumPart{{Step: "class", Property: "recoveries"}}},
		},
	}
}

func picked(class, kit *HeroChoice) map[string]heroPickResult {
	r := map[string]heroPickResult{}
	if class != nil {
		r["class"] = heroPickResult{choice: class}
	}
	if kit != nil {
		r["kit"] = heroPickResult{choice: kit}
	}
	return r
}

var (
	shadow = &HeroChoice{Name: "Shadow", Properties: map[string]any{"primary": []any{"Agility"}, "stamina": float64(18), "recoveries": float64(8),
		"arrays": []any{"2, 2, −1, −1", "2, 1, 1, −1", "2, 1, 0, 0", "1, 1, 1, 0"}}}
	censor = &HeroChoice{Name: "Censor", Properties: map[string]any{"primary": []any{"Might", "Presence"}, "stamina": float64(21), "recoveries": float64(12),
		"arrays": []any{"2, −1, −1", "1, 1, −1", "1, 0, 0"}}}
	warriorPriest = &HeroChoice{Name: "Warrior Priest", Properties: map[string]any{"stamina_bonus": float64(9)}}
)

func TestHeroNumberFields(t *testing.T) {
	brannoc := map[string]int{"agility": 2, "might": 2, "reason": 1, "intuition": 0, "presence": 0}
	tests := []struct {
		name    string
		res     map[string]heroPickResult
		placed  map[string]int
		want    map[string]any
		wantErr string
	}{
		{"Brannoc: Shadow with the Warrior Priest kit", picked(shadow, warriorPriest), brannoc,
			map[string]any{"stamina_max": 27, "stamina_current": 27, "winded": 13, "recoveries": 8, "recoveries_max": 8,
				"agility": 2, "might": 2, "reason": 1, "intuition": 0, "presence": 0}, ""},
		{"no kit yet: class Stamina alone", picked(shadow, nil), nil,
			map[string]any{"stamina_max": 18, "stamina_current": 18, "winded": 9, "recoveries": 8, "recoveries_max": 8}, ""},
		{"nothing picked: no numbers", picked(nil, nil), nil, map[string]any{}, ""},
		{"an array in any order", picked(shadow, nil), map[string]int{"agility": 2, "might": -1, "reason": 1, "intuition": 1, "presence": 2},
			nil, ""},
		{"two fixed characteristics, three-number arrays", picked(censor, nil), map[string]int{"might": 2, "presence": 2, "agility": 1, "reason": 0, "intuition": 0},
			nil, ""},
		{"a fixed characteristic moved", picked(shadow, nil), map[string]int{"agility": 1, "might": 2, "reason": 2, "intuition": -1, "presence": -1},
			nil, "Agility is 2 for Shadow"},
		{"numbers that are no array", picked(shadow, nil), map[string]int{"agility": 2, "might": 2, "reason": 2, "intuition": 2, "presence": 2},
			nil, "aren't one of Shadow's arrays"},
		{"one left out", picked(shadow, nil), map[string]int{"agility": 2, "might": 2, "reason": 1, "intuition": 0},
			nil, "every characteristic, or none"},
		{"a field that isn't a characteristic", picked(shadow, nil), map[string]int{"agility": 2, "might": 2, "reason": 1, "intuition": 0, "presence": 0, "stamina_max": 99},
			nil, "isn't a characteristic"},
		{"placed with no class", picked(nil, nil), brannoc, nil, "before placing them"},
		{"an ask-first class adds nothing", map[string]heroPickResult{"class": {choice: &HeroChoice{Name: "Shadow", State: HeroChoiceStateAskFirst, Properties: shadow.Properties}}},
			brannoc, nil, "before placing them"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := heroNumberFields(numbersFixture(), tc.res, tc.placed, nil)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tc.want == nil {
				return
			}
			if len(got) != len(tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
			for k, v := range tc.want {
				if got[k] != v {
					t.Errorf("%s = %v, want %v", k, got[k], v)
				}
			}
		})
	}
}

func TestHeroNumbers_NoDeclaration(t *testing.T) {
	if got, err := heroNumberFields(nil, picked(shadow, nil), nil, nil); err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v; want nothing", got, err)
	}
	if _, err := heroNumberFields(nil, picked(shadow, nil), map[string]int{"might": 2}, nil); err == nil {
		t.Fatal("placed characteristics accepted by a system that declares none")
	}
}

// A pick writes its own field; a number never overwrites it.
func TestAddHeroNumbers_KeepsPickedFields(t *testing.T) {
	fields := map[string]any{"stamina_max": "from a pick"}
	if err := addHeroNumbersFrom(numbersFixture(), picked(shadow, warriorPriest), nil, nil, fields); err != nil {
		t.Fatal(err)
	}
	if fields["stamina_max"] != "from a pick" || fields["stamina_current"] != 27 {
		t.Fatalf("fields = %v", fields)
	}
}

func TestParseArray(t *testing.T) {
	for in, want := range map[string]string{"2, 1, 0, \u22121": "[2 1 0 -1]", "+1,1,\u20131": "[1 1 -1]", "1, x": "fail", "": "fail"} {
		got, ok := parseArray(in)
		s := "fail"
		if ok {
			s = fmt.Sprint(got)
		}
		if s != want {
			t.Errorf("parseArray(%q) = %s, want %s", in, s, want)
		}
	}
}

// Through the creator's own pick check: the picks named in the request find
// their entries in the plan, and the numbers follow from those.
func TestAddHeroNumbers_FromRequest(t *testing.T) {
	plan := &HeroPlan{Numbers: numbersFixture(), Steps: []HeroStep{
		{FieldKey: "class", Label: "Class", Choices: []HeroChoice{*shadow, *censor}},
		{FieldKey: "kit", Label: "Kit", Choices: []HeroChoice{*warriorPriest}},
	}}
	req := HeroRequest{Name: "Brannoc", Picks: map[string]HeroPick{"class": {Name: "shadow"}, "kit": {Name: "Warrior Priest"}},
		Characteristics: map[string]int{"agility": 2, "might": 2, "reason": 1, "intuition": 0, "presence": 0}}
	fields, _, err := buildHeroFields(plan, req.Picks)
	if err != nil {
		t.Fatal(err)
	}
	if err := addHeroNumbers(plan, req, fields); err != nil {
		t.Fatal(err)
	}
	if fields["class"] != "Shadow" || fields["stamina_max"] != 27 || fields["recoveries"] != 8 || fields["reason"] != 1 {
		t.Fatalf("fields = %v", fields)
	}
	req.Characteristics["reason"] = 2
	if err := addHeroNumbers(plan, req, map[string]any{}); err == nil {
		t.Fatal("numbers off every array were accepted")
	}
}

// Two kits don't add up: a tactician with +3 and +9 Stamina kits gets the +9,
// in either order, and a kit to ask for first gives nothing.
func TestHeroNumberFieldsTwoKits(t *testing.T) {
	ranger := &HeroChoice{Name: "Ranger", Properties: map[string]any{"stamina_bonus": float64(3)}}
	asked := &HeroChoice{Name: "Mountain", State: HeroChoiceStateAskFirst, Properties: map[string]any{"stamina_bonus": float64(12)}}
	for _, kits := range [][]*HeroChoice{{ranger, warriorPriest}, {warriorPriest, ranger}, {ranger, warriorPriest, asked}} {
		res := picked(censor, kits[0])
		res["kit"] = heroPickResult{choice: kits[0], choices: kits}
		got, err := heroNumberFields(numbersFixture(), res, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got["stamina_max"] != 30 || got["winded"] != 15 {
			t.Errorf("kits %v: stamina %v, winded %v; want 30 and 15", kits, got["stamina_max"], got["winded"])
		}
	}
}

// scoresFixture is a system whose numbers follow a score's modifier and whose
// second pick raises scores.
func scoresFixture() *HeroNumbers {
	return &HeroNumbers{
		Modifier: &HeroModifier{Base: 10, Per: 2},
		Characteristics: &HeroCharacteristics{Label: "Scores", Step: "class", ArraysProperty: "arrays",
			Fields: []HeroField{{"brawn", "Brawn"}, {"wits", "Wits"}, {"grit", "Grit"}},
			Raises: &HeroRaises{Step: "kit", Property: "raises", Spreads: []string{"2, 1", "1, 1, 1"}, Max: 17}},
		Sums: []HeroSum{
			{Fields: []string{"hp"}, Parts: []HeroSumPart{{Step: "class", Property: "die"}, {ModifierOf: "grit"}}},
			{Fields: []string{"guard"}, Parts: []HeroSumPart{{Value: 10}, {ModifierOf: "wits"}}},
			{Fields: []string{"bonus"}, Parts: []HeroSumPart{{Value: 2}}},
		},
	}
}

func TestHeroNumberFieldsScores(t *testing.T) {
	guard := &HeroChoice{Name: "Guard", Properties: map[string]any{"die": float64(10), "arrays": "15, 9, 14"}}
	bare := &HeroChoice{Name: "Bare", Properties: map[string]any{"arrays": "15, 9, 14"}}
	past := &HeroChoice{Name: "Past", Properties: map[string]any{"raises": "Brawn, Grit"}}
	wide := &HeroChoice{Name: "Wide", Properties: map[string]any{"raises": []any{"brawn", "wits", "grit"}}}
	asked := &HeroChoice{Name: "Asked", State: HeroChoiceStateAskFirst, Properties: map[string]any{"raises": "Brawn, Grit"}}
	placed := map[string]int{"brawn": 15, "wits": 9, "grit": 14}
	tests := []struct {
		name           string
		class, kit     *HeroChoice
		placed, raises map[string]int
		want           map[string]any
		wantErr        string
	}{
		{"no scores, no total that needs one", guard, past, nil, nil, map[string]any{"bonus": 2}, ""},
		{"a low score takes away", guard, past, placed, nil, map[string]any{"brawn": 15, "wits": 9, "grit": 14, "hp": 12, "guard": 9, "bonus": 2}, ""},
		{"raised before the modifiers", guard, past, placed, map[string]int{"grit": 2, "brawn": 1}, map[string]any{"brawn": 16, "wits": 9, "grit": 16, "hp": 13, "guard": 9, "bonus": 2}, ""},
		{"one to each", guard, wide, placed, map[string]int{"brawn": 1, "wits": 1, "grit": 1}, map[string]any{"brawn": 16, "wits": 10, "grit": 15, "hp": 12, "guard": 10, "bonus": 2}, ""},
		{"a class with no die sets no hp", bare, past, placed, nil, map[string]any{"brawn": 15, "wits": 9, "grit": 14, "guard": 9, "bonus": 2}, ""},
		{"a score the entry does not raise", guard, past, placed, map[string]int{"wits": 2, "grit": 1}, nil, "doesn't raise \"wits\""},
		{"more than the entry gives", guard, past, placed, map[string]int{"brawn": 2, "grit": 2}, nil, "that way"},
		{"past the most", guard, past, map[string]int{"brawn": 15, "wits": 9, "grit": 14}, map[string]int{"brawn": 3}, nil, "past 17"},
		{"raises with nothing placed", guard, past, nil, map[string]int{"grit": 2, "brawn": 1}, nil, "place the numbers"},
		{"raises from an entry still asked for", guard, asked, placed, map[string]int{"grit": 2, "brawn": 1}, nil, "choose the entry"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := heroNumberFields(scoresFixture(), picked(tc.class, tc.kit), tc.placed, tc.raises)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v %v, want %v", got, err, tc.want)
			}
		})
	}
}

// An entry can raise some scores by set amounts, and offer a choice among the
// others besides.
func TestHeroNumberFieldsFixedRaises(t *testing.T) {
	guard := &HeroChoice{Name: "Guard", Properties: map[string]any{"arrays": "15, 9, 14"}}
	hill := &HeroChoice{Name: "Hill", Properties: map[string]any{"always": "Grit 2, wits +1"}}
	half := &HeroChoice{Name: "Half", Properties: map[string]any{"always": []any{"grit 2"}, "raises": "Brawn, Wits, Grit"}}
	odd := &HeroChoice{Name: "Odd", Properties: map[string]any{"always": "luck 2, grit, grit x, wits -1"}}
	for name, tc := range map[string]struct {
		kit     *HeroChoice
		raises  map[string]int
		want    map[string]any
		wantErr string
	}{
		"set amounts":               {hill, map[string]int{"grit": 2, "wits": 1}, map[string]any{"brawn": 15, "wits": 10, "grit": 16}, ""},
		"none sent":                 {hill, nil, map[string]any{"brawn": 15, "wits": 9, "grit": 14}, ""},
		"one left out":              {hill, map[string]int{"grit": 2}, nil, "raises Wits by 1"},
		"one changed":               {hill, map[string]int{"grit": 1, "wits": 1}, nil, "raises Grit by 2"},
		"one more than it gives":    {hill, map[string]int{"grit": 2, "wits": 1, "brawn": 1}, nil, "doesn't raise"},
		"a choice besides":          {half, map[string]int{"grit": 2, "wits": 1, "brawn": 1}, map[string]any{"brawn": 16, "wits": 10, "grit": 16}, ""},
		"the choice left out":       {half, map[string]int{"grit": 2}, nil, "that way"},
		"the choice on the set one": {half, map[string]int{"grit": 3, "wits": 1}, nil, "raises Grit by 2"},
		"unreadable amounts":        {odd, map[string]int{"grit": 2}, nil, "doesn't raise"},
	} {
		t.Run(name, func(t *testing.T) {
			n := scoresFixture()
			n.Sums = nil
			n.Characteristics.Raises = &HeroRaises{Step: "kit", Property: "raises", Spreads: []string{"1, 1"}, FixedProperty: "always", Max: 17}
			got, err := heroNumberFields(n, picked(guard, tc.kit), map[string]int{"brawn": 15, "wits": 9, "grit": 14}, tc.raises)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v %v, want %v", got, err, tc.want)
			}
		})
	}
}

// A class whose heroes add a second score to a total (a Barbarian's
// Constitution, a Monk's Wisdom) names it; the rest add nothing.
func TestHeroNumberFieldsNamedModifier(t *testing.T) {
	class := func(adds any) *HeroChoice {
		return &HeroChoice{Name: "C", Properties: map[string]any{"arrays": "15, 9, 14", "adds": adds}}
	}
	n := scoresFixture()
	n.Sums = []HeroSum{{Fields: []string{"guard"}, Parts: []HeroSumPart{{Value: 10}, {ModifierOf: "wits"}, {Step: "class", Property: "adds", Modifier: true}, {Step: "path", Property: "adds", Modifier: true}}}}
	for name, tc := range map[string]struct {
		class          *HeroChoice
		placed, raises map[string]int
		want           any
	}{
		"adds grit":             {class("grit"), map[string]int{"brawn": 9, "wits": 14, "grit": 15}, nil, 14},
		"adds the raised grit":  {class("grit"), map[string]int{"brawn": 9, "wits": 15, "grit": 14}, map[string]int{"grit": 2, "brawn": 1}, 15},
		"adds brawn":            {class("brawn"), map[string]int{"brawn": 15, "wits": 14, "grit": 9}, nil, 14},
		"never takes away":      {class("grit"), map[string]int{"brawn": 15, "wits": 14, "grit": 9}, nil, 12},
		"adds nothing":          {class(nil), map[string]int{"brawn": 15, "wits": 14, "grit": 9}, nil, 12},
		"no scores placed":      {class("grit"), nil, nil, nil},
		"a score there is none": {class("luck"), map[string]int{"brawn": 9, "wits": 14, "grit": 15}, nil, nil},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := heroNumberFields(n, picked(tc.class, &HeroChoice{Name: "Past", Properties: map[string]any{"raises": "Brawn, Grit"}}), tc.placed, tc.raises)
			if err != nil || got["guard"] != tc.want {
				t.Errorf("guard = %v %v, want %v", got["guard"], err, tc.want)
			}
		})
	}
}

// Changing a hero past level 1 must not put a new hero's totals back.
func TestDropStartingSums(t *testing.T) {
	plan := &HeroPlan{Numbers: scoresFixture()}
	for level, want := range map[any]int{nil: 4, float64(1): 4, float64(5): 1} {
		built := map[string]any{"class": "Guard", "hp": 12, "guard": 9, "bonus": 2}
		dropStartingSums(plan, map[string]any{"level": level}, built)
		if len(built) != want {
			t.Errorf("level %v leaves %v", level, built)
		}
	}
}
