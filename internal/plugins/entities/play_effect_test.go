package entities

import (
	"reflect"
	"strings"
	"testing"
)

func effectDefs() []FieldDefinition {
	zero := 0.0
	return append(playType(), FieldDefinition{Key: "conditions_json", Label: "Conditions",
		Play: &FieldPlay{Edit: "owner", Kind: "conditions", Options: []string{"prone", "dazed", "bleeding"}}},
		FieldDefinition{Key: "wealth", Label: "Wealth", Play: &FieldPlay{Edit: "owner", Kind: "counter", Min: &zero}})
}

// A card's numbers move a hero's sheet within the block's bounds and are never
// refused for going past them.
func TestPlanPlayEffectsNumbers(t *testing.T) {
	cases := []struct {
		name     string
		fields   map[string]any
		effect   PlayEffect
		wantFrom float64
		wantTo   float64
	}{
		{"plain gain", map[string]any{"victories": float64(2)}, PlayEffect{Kind: "number", Field: "victories", By: 3}, 2, 5},
		{"loss clamps at the min", map[string]any{"victories": float64(2)}, PlayEffect{Kind: "number", Field: "victories", By: -5}, 2, 0},
		{"gain clamps at the max field", map[string]any{"stamina_current": float64(15), "stamina_max": float64(18)}, PlayEffect{Kind: "number", Field: "stamina_current", By: 9}, 15, 18},
		{"gain clamps at the literal max", map[string]any{"surges": float64(9)}, PlayEffect{Kind: "number", Field: "surges", By: 5}, 9, 10},
		{"no max field value means no bound", map[string]any{"stamina_current": float64(15)}, PlayEffect{Kind: "number", Field: "stamina_current", By: 9}, 15, 24},
		{"a missing number reads as 0", map[string]any{}, PlayEffect{Kind: "number", Field: "victories", By: 2}, 0, 2},
		{"above the max already, a gain changes nothing", map[string]any{"stamina_current": float64(20), "stamina_max": float64(18)}, PlayEffect{Kind: "number", Field: "stamina_current", By: 2}, 20, 20},
		{"above the max already, a loss still lands", map[string]any{"stamina_current": float64(20), "stamina_max": float64(18)}, PlayEffect{Kind: "number", Field: "stamina_current", By: -3}, 20, 17},
		{"a number saved as text", map[string]any{"stamina_current": "12", "stamina_max": "20"}, PlayEffect{Kind: "number", Field: "stamina_current", By: 3}, 12, 15},
		{"text with spaces", map[string]any{"stamina_current": " 12 "}, PlayEffect{Kind: "number", Field: "stamina_current", By: 3}, 12, 15},
		{"a max saved as text clamps", map[string]any{"stamina_current": "12", "stamina_max": "20"}, PlayEffect{Kind: "number", Field: "stamina_current", By: 30}, 12, 20},
		{"empty text reads as missing", map[string]any{"victories": ""}, PlayEffect{Kind: "number", Field: "victories", By: 2}, 0, 2},
		{"an empty max is no bound", map[string]any{"stamina_current": "12", "stamina_max": " "}, PlayEffect{Kind: "number", Field: "stamina_current", By: 30}, 12, 42},
		{"a fraction keeps its precision", map[string]any{"victories": 2.5}, PlayEffect{Kind: "number", Field: "victories", By: 1}, 2.5, 3.5},
		{"stamina has no min and may go negative", map[string]any{"stamina_current": float64(2), "stamina_max": float64(18)}, PlayEffect{Kind: "number", Field: "stamina_current", By: -5}, 2, -3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := &Entity{ID: "h", FieldsData: tc.fields}
			patch, res, err := PlanPlayEffects(e, effectDefs(), []PlayEffect{tc.effect})
			if err != nil {
				t.Fatalf("err = %v", err)
			}
			if len(res) != 1 || res[0].From != tc.wantFrom || res[0].To != tc.wantTo {
				t.Fatalf("result = %+v, want %v -> %v", res, tc.wantFrom, tc.wantTo)
			}
			if tc.wantTo == tc.wantFrom {
				if len(patch) != 0 {
					t.Errorf("patch = %v, want nothing written for no change", patch)
				}
				return
			}
			if got := patch[tc.effect.Field]; got != tc.wantTo {
				t.Errorf("patch = %v (%T), want the number %v", got, got, tc.wantTo)
			}
			if len(patch) != 1 {
				t.Errorf("patch touches %v, want only %s", patch, tc.effect.Field)
			}
		})
	}
}

// Text that is not a number refuses the whole card, naming the field, and is
// never read as 0; a value that would not change is not written.
func TestPlanPlayEffectsUnreadableNumbers(t *testing.T) {
	cases := []struct {
		name   string
		fields map[string]any
		effect PlayEffect
	}{
		{"text value", map[string]any{"stamina_current": "abc"}, PlayEffect{Kind: "number", Field: "stamina_current", By: 3}},
		{"text max", map[string]any{"stamina_current": "12", "stamina_max": "lots"}, PlayEffect{Kind: "number", Field: "stamina_current", By: 3}},
		{"a list where a number goes", map[string]any{"victories": []any{1}}, PlayEffect{Kind: "number", Field: "victories", By: 1}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := &Entity{ID: "h", FieldsData: tc.fields}
			patch, res, err := PlanPlayEffects(e, effectDefs(), []PlayEffect{tc.effect})
			if err == nil || patch != nil || res != nil {
				t.Fatalf("got patch=%v res=%v err=%v, want a refusal", patch, res, err)
			}
		})
	}
	t.Run("unchanged is not written", func(t *testing.T) {
		e := &Entity{ID: "h", FieldsData: map[string]any{"victories": "0"}}
		patch, _, err := PlanPlayEffects(e, effectDefs(), []PlayEffect{{Kind: "number", Field: "victories", By: -2}})
		if err != nil || len(patch) != 0 {
			t.Errorf("patch=%v err=%v, want nothing written", patch, err)
		}
	})
	t.Run("undo reads text too", func(t *testing.T) {
		e := &Entity{ID: "h", FieldsData: map[string]any{"victories": "5"}}
		patch, _, err := PlanPlayUndo(e, effectDefs(), []PlayEffectResult{{Kind: "number", Field: "victories", From: 2, To: 5}})
		if err != nil || patch["victories"] != float64(2) {
			t.Errorf("patch=%v err=%v, want victories 2", patch, err)
		}
	})
}

// A field the card may not reach refuses the whole card, and nothing is planned.
func TestPlanPlayEffectsRefusals(t *testing.T) {
	cases := []struct {
		name   string
		effect PlayEffect
	}{
		{"unknown field", PlayEffect{Kind: "number", Field: "nope", By: 1}},
		{"gm-only field", PlayEffect{Kind: "number", Field: "doom", By: 1}},
		{"gm-edited field", PlayEffect{Kind: "number", Field: "level", By: 1}},
		{"text field", PlayEffect{Kind: "number", Field: "culture", By: 1}},
		{"number effect on conditions", PlayEffect{Kind: "number", Field: "conditions_json", By: 1}},
		{"condition effect on a number", PlayEffect{Kind: "condition", Field: "victories", Value: "prone"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := &Entity{ID: "h", FieldsData: map[string]any{}}
			patch, res, err := PlanPlayEffects(e, effectDefs(), []PlayEffect{{Kind: "number", Field: "victories", By: 1}, tc.effect})
			if err == nil || patch != nil || res != nil {
				t.Fatalf("got patch=%v res=%v err=%v, want a refusal and nothing planned", patch, res, err)
			}
			if !strings.Contains(err.Error(), tc.effect.Field) {
				t.Errorf("refusal %q does not name the field %q", err, tc.effect.Field)
			}
		})
	}
}

// Conditions are added to the list the sheet keeps as text, preserving what is
// there, and one already on is reported and not duplicated.
func TestPlanPlayEffectsConditions(t *testing.T) {
	cases := []struct {
		name        string
		stored      any
		value       string
		wantPatch   any
		wantAlready bool
	}{
		{"none stored", nil, "prone", `["prone"]`, false},
		{"empty text", "", "prone", `["prone"]`, false},
		{"keeps ids", `["dazed"]`, "prone", `["dazed","prone"]`, false},
		{"keeps objects", `[{"name":"dazed","severity":"2"}]`, "prone", `[{"name":"dazed","severity":"2"},"prone"]`, false},
		{"already an id", `["prone"]`, "prone", nil, true},
		{"already an object", `[{"name":"prone"}]`, "prone", nil, true},
		{"a native list", []any{"dazed"}, "prone", []any{"dazed", "prone"}, false},
		{"case differs on an id", `["Prone"]`, "prone", nil, true},
		{"case differs on an object", `[{"name":"PRONE"}]`, "prone", nil, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := &Entity{ID: "h", FieldsData: map[string]any{"conditions_json": tc.stored}}
			patch, res, err := PlanPlayEffects(e, effectDefs(), []PlayEffect{{Kind: "condition", Field: "conditions_json", Value: tc.value}})
			if err != nil {
				t.Fatalf("err = %v", err)
			}
			if len(res) != 1 || res[0].Already != tc.wantAlready || res[0].Condition != tc.value {
				t.Fatalf("result = %+v", res)
			}
			if tc.wantPatch == nil {
				if _, touched := patch["conditions_json"]; touched {
					t.Errorf("patch %v rewrote a list that already had the condition", patch)
				}
				return
			}
			if !reflect.DeepEqual(patch["conditions_json"], tc.wantPatch) {
				t.Errorf("patch = %v, want %v", patch["conditions_json"], tc.wantPatch)
			}
		})
	}
	t.Run("an unreadable list is never overwritten", func(t *testing.T) {
		e := &Entity{ID: "h", FieldsData: map[string]any{"conditions_json": "prone, dazed"}}
		if _, _, err := PlanPlayEffects(e, effectDefs(), []PlayEffect{{Kind: "condition", Field: "conditions_json", Value: "prone"}}); err == nil {
			t.Fatal("want a refusal")
		}
	})
}

// Undo moves a number back by what the play moved it and takes off only a
// condition the play added.
func TestPlanPlayUndo(t *testing.T) {
	done := []PlayEffectResult{
		{Kind: "number", Field: "stamina_current", From: 15, To: 18},
		{Kind: "number", Field: "victories", From: 2, To: 2},
		{Kind: "condition", Field: "conditions_json", Condition: "prone"},
	}
	e := &Entity{ID: "h", FieldsData: map[string]any{
		"stamina_current": float64(10), "stamina_max": float64(18), "victories": float64(2),
		"conditions_json": `["dazed","prone"]`}}
	patch, res, err := PlanPlayUndo(e, effectDefs(), done)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"stamina_current": float64(7), "conditions_json": `["dazed"]`}
	if !reflect.DeepEqual(patch, want) {
		t.Errorf("patch = %v, want %v", patch, want)
	}
	if len(res) != 2 {
		t.Errorf("results = %+v, want the two lines that changed something", res)
	}

	t.Run("only the one the play added comes off, in the shape stored", func(t *testing.T) {
		e := &Entity{ID: "h", FieldsData: map[string]any{"conditions_json": []any{"Prone", map[string]any{"name": "dazed"}, "prone"}}}
		patch, _, err := PlanPlayUndo(e, effectDefs(), []PlayEffectResult{{Kind: "condition", Field: "conditions_json", Condition: "prone"}})
		want := []any{"Prone", map[string]any{"name": "dazed"}}
		if err != nil || !reflect.DeepEqual(patch["conditions_json"], want) {
			t.Errorf("patch=%v err=%v, want %v", patch, err, want)
		}
	})
	t.Run("a condition that was already there stays", func(t *testing.T) {
		e := &Entity{ID: "h", FieldsData: map[string]any{"conditions_json": `["prone"]`}}
		patch, res, err := PlanPlayUndo(e, effectDefs(), []PlayEffectResult{{Kind: "condition", Field: "conditions_json", Condition: "prone", Already: true}})
		if err != nil || len(patch) != 0 || len(res) != 0 {
			t.Errorf("patch=%v res=%v err=%v, want nothing done", patch, res, err)
		}
	})
	t.Run("clamped again at the min", func(t *testing.T) {
		e := &Entity{ID: "h", FieldsData: map[string]any{"victories": float64(1)}}
		patch, _, err := PlanPlayUndo(e, effectDefs(), []PlayEffectResult{{Kind: "number", Field: "victories", From: 0, To: 3}})
		if err != nil || patch["victories"] != float64(0) {
			t.Errorf("patch=%v err=%v, want victories 0", patch, err)
		}
	})
	t.Run("a field the sheet lost is left alone", func(t *testing.T) {
		e := &Entity{ID: "h", FieldsData: map[string]any{}}
		patch, res, err := PlanPlayUndo(e, effectDefs(), []PlayEffectResult{{Kind: "number", Field: "gone", From: 0, To: 3}})
		if err != nil || len(patch) != 0 || len(res) != 0 {
			t.Errorf("patch=%v res=%v err=%v", patch, res, err)
		}
	})
}

// Only fields of a character category the owner may change in play are offered.
func TestPlayEffectFields(t *testing.T) {
	yes, no := true, false
	types := []EntityType{
		{Slug: "location", Fields: []FieldDefinition{{Key: "surges", Play: &FieldPlay{Edit: "owner", Kind: "counter"}}}},
		{Slug: "character", Claimable: &yes, Fields: effectDefs()},
		{Slug: "drawsteel-character", Fields: []FieldDefinition{{Key: "victories", Label: "Other", Play: &FieldPlay{Edit: "owner", Kind: "counter"}}}},
		{Slug: "npc-character", Claimable: &no, Fields: []FieldDefinition{{Key: "npc_only", Play: &FieldPlay{Edit: "owner", Kind: "counter"}}}},
	}
	got := map[string]string{}
	for _, f := range PlayEffectFields(types) {
		got[f.Key] = f.Label
	}
	for _, k := range []string{"victories", "stamina_current", "conditions_json", "surges"} {
		if _, ok := got[k]; !ok {
			t.Errorf("%s not offered: %v", k, got)
		}
	}
	for _, k := range []string{"doom", "level", "culture", "npc_only"} {
		if _, ok := got[k]; ok {
			t.Errorf("%s offered but a card may not change it", k)
		}
	}
	if got["victories"] != "Victories" {
		t.Errorf("the first category's field wins a shared key, got label %q", got["victories"])
	}
}

// A field a Director hid on just this page is not on its sheet, so a card
// cannot name it; one added to the page is.
func TestPlayDefsForHonoursHidden(t *testing.T) {
	et := &EntityType{Fields: effectDefs()}
	e := &Entity{FieldOverrides: &FieldOverrides{Hidden: []string{"victories"},
		Added: []FieldDefinition{{Key: "boons", Play: &FieldPlay{Edit: "owner", Kind: "counter"}}}}}
	got := byKey(PlayDefsFor(et, e))
	if got["victories"] != nil {
		t.Error("a hidden field is still offered")
	}
	if got["boons"] == nil || got["xp"] == nil {
		t.Errorf("an added or untouched field is missing: %v", got)
	}
}
