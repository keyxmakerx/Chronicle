package entities

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"github.com/labstack/echo/v5"
)

// fillSvc is ownHeroSvc that lets its hero be seen and written.
type fillSvc struct {
	ownHeroSvc
	wrote *[]map[string]any
}

func (s fillSvc) CheckEntityAccess(context.Context, string, int, string) (*EffectivePermission, error) {
	return &EffectivePermission{CanView: true}, nil
}
func (s fillSvc) MergeFields(_ context.Context, _ string, p map[string]any) error {
	*s.wrote = append(*s.wrote, p)
	return nil
}

func fillPlan() *HeroPlan {
	from := func(step, prop string) []HeroSumPart { return []HeroSumPart{{Step: step, Property: prop}} }
	stamina := append(from("class", "stamina"), from("kit", "bonus")...)
	return &HeroPlan{
		Steps: []HeroStep{
			{FieldKey: "class", Label: "Class", Choices: []HeroChoice{
				{Name: "Fury", Properties: map[string]any{"stamina": float64(21), "recoveries": float64(10)}},
				{Name: "Censor", State: HeroChoiceStateAskFirst, Properties: map[string]any{"stamina": float64(21), "recoveries": float64(12)}},
				{Name: "Ours"}}},
			{FieldKey: "kit", Label: "Kit", Multi: true, Choices: []HeroChoice{{Name: "Panther", Properties: map[string]any{"bonus": float64(6)}}}},
		},
		Numbers: &HeroNumbers{Sums: []HeroSum{
			{Fields: []string{"stamina_max", "stamina_current"}, Parts: stamina},
			{Fields: []string{"winded"}, Parts: stamina, Half: true},
			{Fields: []string{"recoveries", "recoveries_max"}, Parts: from("class", "recoveries")},
			{Fields: []string{"level"}, Parts: []HeroSumPart{{Value: 1}}},
			{Fields: []string{"wealth"}, Parts: from("class", "recoveries")},
		}},
	}
}

func fillFields() []FieldDefinition {
	return []FieldDefinition{{Key: "class"}, {Key: "kit"}, {Key: "level"}, {Key: "stamina_max"}, {Key: "recoveries_max"}, {Key: "winded"}, {Key: "wealth"},
		{Key: "stamina_current", Play: &FieldPlay{Edit: playEditOwner, Kind: playKindCounter, MaxField: "stamina_max"}},
		{Key: "recoveries", Play: &FieldPlay{Edit: playEditOwner, Kind: playKindCounter, MaxField: "recoveries_max"}}}
}

func TestMissingMaximums(t *testing.T) {
	all := map[string]any{"stamina_max": 27, "stamina_current": 27, "winded": 13, "recoveries": 10, "recoveries_max": 10}
	ok := map[string]any{"stamina_max": 27, "winded": 13, "recoveries_max": 10}
	tests := []struct {
		name   string
		had    map[string]any
		sound  bool // start from a hero whose maximums are there
		hidden map[string]bool
		want   map[string]any
	}{
		{"nothing there", nil, false, nil, all},
		{"zeros", map[string]any{"stamina_max": float64(0), "stamina_current": "0", "winded": 0, "recoveries": 0, "recoveries_max": ""}, false, nil, all},
		{"a current amount that is there stays", map[string]any{"stamina_current": float64(4), "recoveries": float64(2)}, false, nil,
			map[string]any{"stamina_max": 27, "winded": 13, "recoveries_max": 10}},
		{"a hero who is down stays down", map[string]any{"stamina_current": float64(0), "recoveries": float64(0)}, true, nil, map[string]any{}},
		{"a maximum set by hand stays", map[string]any{"stamina_max": float64(40)}, true, nil, map[string]any{}},
		{"past level 1", map[string]any{"level": float64(2)}, false, nil, map[string]any{}},
		{"no level", map[string]any{"level": nil}, false, nil, map[string]any{"level": 1, "stamina_max": 27, "stamina_current": 27, "winded": 13, "recoveries": 10, "recoveries_max": 10}},
		{"level 0", map[string]any{"level": "0", "recoveries_max": 10, "stamina_current": 5}, false, nil, map[string]any{"level": 1, "stamina_max": 27, "winded": 13}},
		{"no level, but further on than level 1", map[string]any{"level": nil, "recoveries_max": 10, "stamina_max": 45}, false, nil, map[string]any{}},
		{"only the level missing", map[string]any{"level": nil}, true, nil, map[string]any{}},
		{"no class, and the kit's bonus alone is no maximum", map[string]any{"class": ""}, false, nil, map[string]any{}},
		{"a class without the numbers", map[string]any{"class": "Ours"}, false, nil, map[string]any{}},
		{"a class the Director already agreed to", map[string]any{"class": "Censor", "stamina_max": 27, "winded": 13}, false, nil, map[string]any{"recoveries": 12, "recoveries_max": 12}},
		{"hidden from the player", nil, false, map[string]bool{"stamina_max": true, "winded": true}, map[string]any{"recoveries": 10, "recoveries_max": 10}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			had := map[string]any{"level": float64(1), "class": "Fury", "kit": "Panther"}
			if tc.sound {
				for k, v := range ok {
					had[k] = v
				}
			}
			for k, v := range tc.had {
				had[k] = v
			}
			if got, _ := missingMaximums(fillPlan(), had, fillFields(), tc.hidden, false); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
	asks := []HeroAsk{{FieldKey: "class", EntryName: "Censor"}}
	never := func(map[string]any) bool { return false }
	if got, _ := missingAfter(fillPlan(), map[string]any{"level": 1}, map[string]any{"class": "Censor"}, asks, fillFields(), nil, never); len(got) != 0 {
		t.Errorf("a class that waits for the Director gave %v", got)
	}
}

// A hero with no level is only given level 1's numbers when nothing speaks of
// a higher one.
func TestMissingMaximums_LevelUnclear(t *testing.T) {
	for name, tc := range map[string]struct {
		had     map[string]any
		past    bool
		fills   bool
		unclear bool
	}{
		"no sign":          {map[string]any{"class": "Fury"}, false, true, false},
		"a sign":           {map[string]any{"class": "Fury"}, true, false, true},
		"a high maximum":   {map[string]any{"class": "Fury", "stamina_max": 60}, false, false, true},
		"level 1, a sign":  {map[string]any{"class": "Fury", "level": 1}, true, true, false},
		"level 3, no sign": {map[string]any{"class": "Fury", "level": 3}, false, false, false},
	} {
		got, unclear := missingMaximums(fillPlan(), tc.had, fillFields(), nil, tc.past)
		if (len(got) > 0) != tc.fills || unclear != tc.unclear {
			t.Errorf("%s: got %v, unclear %v", name, got, unclear)
		}
	}
}

func TestStillEmpty(t *testing.T) {
	had := map[string]any{"level": 3, "class": "Fury", "stamina_max": 0, "recoveries_max": nil, "stamina_current": 0}
	if got := stillEmpty(fillPlan(), had, nil, nil, fillFields(), map[string]bool{"recoveries_max": true}); !reflect.DeepEqual(got, []string{"Stamina_max"}) {
		t.Errorf("got %v, want the maximum the player may see", got)
	}
	if got := stillEmpty(fillPlan(), had, nil, map[string]any{"stamina_max": 21, "recoveries_max": 10}, fillFields(), nil); len(got) != 0 {
		t.Errorf("filled maximums were named: %v", got)
	}
}

func TestHeroFillAPI(t *testing.T) {
	owner, other := vPat.id, "someone-else"
	for _, tc := range []struct {
		name  string
		owner *string
		had   map[string]any
		want  []map[string]any
		code  int
	}{
		{"the player's own hero", &owner, map[string]any{"level": 1, "class": "Fury", "stamina_max": 0},
			[]map[string]any{{"stamina_max": 21, "stamina_current": 21, "winded": 10, "recoveries": 10, "recoveries_max": 10}}, 0},
		{"nothing missing writes nothing", &owner, map[string]any{"level": 1, "class": "Fury", "stamina_max": 30, "stamina_current": 0, "winded": 15, "recoveries_max": 10}, nil, 0},
		{"another player's hero", &other, map[string]any{"level": 1, "class": "Fury"}, nil, http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newPracticeRig()
			r.planner.plan = fillPlan()
			var wrote []map[string]any
			hero := &Entity{ID: "e1", CampaignID: "camp-1", EntityTypeID: practiceChar, OwnerUserID: tc.owner, FieldsData: tc.had}
			r.h.service = fillSvc{ownHeroSvc{heroSvc: r.svc, hero: hero, kind: EntityType{ID: practiceChar, Fields: fillFields()}}, &wrote}
			// Numbers sent along are not read.
			_, err := r.call(t, vPat, http.MethodPost, "/campaigns/camp-1/entities/e1/hero-fill", map[string]any{"stamina_max": 999}, "",
				func(h *Handler, c *echo.Context) error { return h.HeroFillAPI(c) })
			if tc.code != 0 {
				assertAppError(t, err, tc.code)
			} else if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(wrote, tc.want) {
				t.Errorf("wrote %v, want %v", wrote, tc.want)
			}
		})
	}
}
