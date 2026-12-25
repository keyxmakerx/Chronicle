package entities

import (
	"encoding/json"
	"strings"
	"testing"
)

// playType is a hero's category with play blocks as a system declares them:
// awarded numbers that ring the bell, a bounded counter, one the GM keeps,
// and an owner block on a field the type marks GM-only.
func playType() []FieldDefinition {
	zero, ten := 0.0, 10.0
	return []FieldDefinition{
		{Key: "victories", Label: "Victories", Play: &FieldPlay{Edit: "owner", Kind: "counter", Min: &zero, Step: 1, Bell: true}},
		{Key: "xp", Label: "XP", Play: &FieldPlay{Edit: "owner", Kind: "counter", Min: &zero, Step: 1, Bell: true}},
		{Key: "stamina_current", Label: "Stamina", Play: &FieldPlay{Edit: "owner", Kind: "counter", MaxField: "stamina_max", Step: 1}},
		{Key: "stamina_max", Label: "Max Stamina"},
		{Key: "focus", Label: "Focus", Play: &FieldPlay{Edit: "owner", Kind: "counter", MaxField: "focus_max", Step: 1}},
		{Key: "focus_max", Label: "Max Focus", Play: &FieldPlay{Edit: "owner", Kind: "counter", Min: &zero, Max: &ten, Step: 1}},
		{Key: "surges", Label: "Surges", Play: &FieldPlay{Edit: "owner", Kind: "resource", Min: &zero, Max: &ten}},
		{Key: "level", Label: "Level", Play: &FieldPlay{Edit: "gm", Kind: "counter"}},
		{Key: "doom", Label: "Doom", GMOnly: true, Play: &FieldPlay{Edit: "owner", Kind: "counter"}},
		{Key: "culture", Label: "Culture", Play: &FieldPlay{Edit: "owner", Kind: "text"}},
	}
}

// A claimed owner may write a number the system's play block lets them
// change, within its bounds, and nothing else of the kind.
func TestOwnerFieldVerdicts_PlayNumbers(t *testing.T) {
	e := &Entity{ID: "e1", FieldsData: map[string]any{"victories": float64(2), "stamina_max": float64(18)}}
	cases := []struct {
		name  string
		patch map[string]any
		want  string // refusal text for the one key, "" when it may be written
	}{
		{"a victory added", map[string]any{"victories": float64(3)}, ""},
		{"banked at a respite", map[string]any{"victories": float64(0), "xp": float64(6)}, ""},
		{"a number sent as JSON number", map[string]any{"xp": json.Number("4")}, ""},
		{"cleared", map[string]any{"xp": nil}, ""},
		{"below the min", map[string]any{"victories": float64(-1)}, "Victories can't go below 0"},
		{"a fraction", map[string]any{"xp": 1.5}, "XP takes a whole number"},
		{"words", map[string]any{"xp": "lots"}, "XP takes a number"},
		{"a number as text", map[string]any{"xp": "4"}, "XP takes a number"},
		{"too large", map[string]any{"xp": 1e12}, "XP is too large"},
		{"within the max field", map[string]any{"stamina_current": float64(18)}, ""},
		{"above the max field", map[string]any{"stamina_current": float64(19)}, "Stamina can't go above 18"},
		{"above the literal max", map[string]any{"surges": float64(11)}, "Surges can't go above 10"},
		{"a number the GM keeps", map[string]any{"level": float64(2)}, "your GM's to change"},
		{"a GM-only field whatever its block says", map[string]any{"doom": float64(1)}, "your GM's to change"},
		{"a field with no play block", map[string]any{"stamina_max": float64(30)}, "your GM's to change"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			held := ownerFieldVerdicts(e, tc.patch, playType(), nil, false)
			if tc.want == "" {
				if len(held) != 0 {
					t.Fatalf("refused: %v", held)
				}
				return
			}
			if len(held) != 1 {
				t.Fatalf("want one refusal %q, got %v", tc.want, held)
			}
			for _, err := range held {
				if !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("refusal %q, want it to say %q", err.Error(), tc.want)
				}
			}
		})
	}

	// A max the owner may also set bounds by the same write's value, once
	// that value passes its own check.
	f := &Entity{ID: "e1", FieldsData: map[string]any{"focus_max": float64(3)}}
	if held := ownerFieldVerdicts(f, map[string]any{"focus": float64(5), "focus_max": float64(6)}, playType(), nil, false); len(held) != 0 {
		t.Fatalf("the patch's own max should bound: %v", held)
	}
	if held := ownerFieldVerdicts(f, map[string]any{"focus": float64(11), "focus_max": float64(11)}, playType(), nil, false); held["focus"] == nil || held["focus_max"] == nil {
		t.Fatalf("a max over its own bound must not lift the number it bounds: %v", held)
	}
	// A max the owner may not set never bounds by the write's value: on a door
	// that holds that key and writes the rest, it would lift or clear the
	// bound on the number it is bounding.
	for _, raised := range []any{float64(999), nil} {
		held := ownerFieldVerdicts(e, map[string]any{"stamina_current": float64(999), "stamina_max": raised}, playType(), nil, false)
		if held["stamina_max"] == nil {
			t.Fatalf("max %v: the max is the GM's: %v", raised, held)
		}
		if err := held["stamina_current"]; err == nil || !strings.Contains(err.Error(), "can't go above 18") {
			t.Fatalf("max %v: the stored max must still bound: %v", raised, held)
		}
	}
	// Without the type the door can't read a play block, so the number stays the GM's.
	if held := ownerFieldVerdicts(e, map[string]any{"victories": float64(3)}, nil, nil, false); held["victories"] == nil {
		t.Fatal("with no type known, a play number must be refused")
	}
}

// A number whose play block asks for the bell rings with its old and new
// values; an unchanged resend, a number without the bell, and filling one for
// the first time from nothing all behave as the table expects.
func TestHeroBellChanges_PlayNumbers(t *testing.T) {
	e := &Entity{ID: "e1", FieldsData: map[string]any{"victories": float64(2), "xp": float64(4), "stamina_current": float64(10)}}
	cases := []struct {
		name  string
		patch map[string]any
		want  string
	}{
		{"a victory added", map[string]any{"victories": float64(3)}, "number Victories 2>3 + -"},
		{"banked at a respite", map[string]any{"victories": float64(0), "xp": float64(6)}, "number Victories 2>0 + -|number XP 4>6 + -"},
		{"sent back unchanged", map[string]any{"victories": float64(2), "xp": float64(4)}, ""},
		{"a number without the bell", map[string]any{"stamina_current": float64(5)}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.Join(bellSummary(heroBellChanges(e, tc.patch, nil, nil, playType())), "|")
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
	blank := &Entity{ID: "e2", FieldsData: map[string]any{}}
	if got := strings.Join(bellSummary(heroBellChanges(blank, map[string]any{"victories": float64(1)}, nil, nil, playType())), "|"); got != "number Victories 0>1 + -" {
		t.Fatalf("a first award: got %q", got)
	}
	// A play number is never locked by the Director's window for changing heroes.
	for _, c := range heroBellChanges(e, map[string]any{"victories": float64(3)}, nil, nil, playType()) {
		if c.locked() {
			t.Fatal("a play number must never be locked")
		}
	}
}

// A claimed owner may put on and take off the conditions the system lists,
// and nothing else in that field.
func TestOwnerFieldVerdicts_PlayConditions(t *testing.T) {
	defs := []FieldDefinition{
		{Key: "conditions_json", Label: "Conditions", Play: &FieldPlay{Edit: "owner", Kind: "conditions", Options: []string{"dazed", "prone", "bleeding"}}},
		{Key: "curse_json", Label: "Curses", GMOnly: true, Play: &FieldPlay{Edit: "owner", Kind: "conditions", Options: []string{"hexed"}}},
		{Key: "marks_json", Label: "Marks", Play: &FieldPlay{Edit: "gm", Kind: "conditions", Options: []string{"marked"}}},
	}
	e := &Entity{ID: "e1", FieldsData: map[string]any{}}
	cases := []struct {
		name  string
		patch map[string]any
		want  string
	}{
		{"two listed, as text", map[string]any{"conditions_json": `["dazed","prone"]`}, ""},
		{"as a list", map[string]any{"conditions_json": []any{"bleeding"}}, ""},
		{"any case", map[string]any{"conditions_json": `["Dazed"]`}, ""},
		{"cleared as an empty list", map[string]any{"conditions_json": `[]`}, ""},
		{"cleared as empty text", map[string]any{"conditions_json": ""}, ""},
		{"cleared as null", map[string]any{"conditions_json": nil}, ""},
		{"one not listed", map[string]any{"conditions_json": `["dazed","dead"]`}, "only hold the conditions the system lists"},
		{"twice", map[string]any{"conditions_json": `["prone","prone"]`}, "lists a condition twice"},
		{"not JSON", map[string]any{"conditions_json": "dazed"}, "takes a list of conditions"},
		{"an object", map[string]any{"conditions_json": `[{"name":"dazed"}]`}, "only hold the conditions the system lists"},
		{"a number", map[string]any{"conditions_json": float64(1)}, "takes a list of conditions"},
		{"a GM-only field whatever its block says", map[string]any{"curse_json": `["hexed"]`}, "your GM's to change"},
		{"the GM keeps it", map[string]any{"marks_json": `["marked"]`}, "your GM's to change"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			held := ownerFieldVerdicts(e, tc.patch, defs, nil, false)
			if tc.want == "" {
				if len(held) != 0 {
					t.Fatalf("refused: %v", held)
				}
				return
			}
			if len(held) != 1 {
				t.Fatalf("want one refusal %q, got %v", tc.want, held)
			}
			for _, err := range held {
				if !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("refusal %q, want it to say %q", err.Error(), tc.want)
				}
			}
		})
	}
}

func TestOwnerFieldVerdicts_PlayNames(t *testing.T) {
	defs := []FieldDefinition{
		{Key: "spells_json", Label: "Spells", Play: &FieldPlay{Edit: "owner", Kind: "names"}},
		{Key: "secrets_json", Label: "Secrets", GMOnly: true, Play: &FieldPlay{Edit: "owner", Kind: "names"}},
		{Key: "boons_json", Label: "Boons", Play: &FieldPlay{Edit: "gm", Kind: "names"}},
	}
	e := &Entity{ID: "e1", FieldsData: map[string]any{"spells_json": `[{"name":"Shield","level":1},"Light"]`}}
	many := `["a0"` + strings.Repeat(`,"x"`, 200) + `]`
	cases := []struct {
		name  string
		patch map[string]any
		want  string
	}{
		{"names", map[string]any{"spells_json": `["Light","Fire Bolt"]`}, ""},
		{"a held object kept, a name added", map[string]any{"spells_json": `[{"name":"Shield","level":1},"Fire Bolt"]`}, ""},
		{"cleared", map[string]any{"spells_json": `[]`}, ""},
		{"cleared as null", map[string]any{"spells_json": nil}, ""},
		{"a held object changed", map[string]any{"spells_json": `[{"name":"Shield","level":9}]`}, "takes names only"},
		{"an object of their own", map[string]any{"spells_json": `[{"name":"Wish"}]`}, "takes names only"},
		{"a number in the list", map[string]any{"spells_json": `[7]`}, "takes names only"},
		{"twice", map[string]any{"spells_json": `["Light","light"]`}, "different names"},
		{"the name of a held object again", map[string]any{"spells_json": `[{"name":"Shield","level":1},"shield"]`}, "different names"},
		{"a blank name", map[string]any{"spells_json": `[" "]`}, "different names"},
		{"a very long name", map[string]any{"spells_json": `["` + strings.Repeat("a", 101) + `"]`}, "different names"},
		{"too many", map[string]any{"spells_json": many}, "at most 200"},
		{"plain text", map[string]any{"spells_json": "Light"}, "takes a list of names"},
		{"a GM-only field whatever its block says", map[string]any{"secrets_json": `["x"]`}, "your GM's to change"},
		{"the GM keeps it", map[string]any{"boons_json": `["x"]`}, "your GM's to change"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			held := ownerFieldVerdicts(e, tc.patch, defs, nil, false)
			if tc.want == "" {
				if len(held) != 0 {
					t.Fatalf("refused: %v", held)
				}
				return
			}
			if len(held) != 1 {
				t.Fatalf("want one refusal %q, got %v", tc.want, held)
			}
			for _, err := range held {
				if !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("refusal %q, want it to say %q", err.Error(), tc.want)
				}
			}
		})
	}
}
