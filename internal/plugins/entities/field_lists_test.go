package entities

import (
	"bytes"
	"context"
	"reflect"
	"strings"
	"testing"
)

const stalkerTraits = `[{"name": "Pack hunter", "description": "Edge on strikes against a creature adjacent to another Stalker."}]`
const stalkerAbilities = `[{"name": "Bite", "type": "signature", "keywords": "Melee, Strike, Weapon", "distance": "Melee 1", "target": "One creature", "power_roll": "+2", "tier1": "3 damage", "tier2": "5 damage", "tier3": "7 damage; A<2 prone", "auto_damage": true}, {"name": "Scatter", "type": "maneuver", "keywords": "", "distance": "Self", "target": "Self", "effect": "Shift 2."}]`

// TestReadListField pins how a list stored as JSON text reads: named entries,
// a comma line for plain values, and the stored text left alone when it is
// not a list this can read.
func TestReadListField(t *testing.T) {
	cases := []struct {
		name      string
		val       any
		wantOK    bool
		wantWords string
		wantItems []FieldListItem
	}{
		{"trait list", stalkerTraits, true, "", []FieldListItem{
			{Name: "Pack hunter", Text: "Edge on strikes against a creature adjacent to another Stalker."},
		}},
		{"ability list keeps tiers in order and hides tool switches", stalkerAbilities, true, "", []FieldListItem{
			{Name: "Bite", Meta: "Signature · Melee, Strike, Weapon · Melee 1 · One creature", Parts: []FieldListPart{
				{"Power roll", "+2"}, {"Tier 1", "3 damage"}, {"Tier 2", "5 damage"}, {"Tier 3", "7 damage; A<2 prone"},
			}},
			{Name: "Scatter", Meta: "Maneuver · Self · Self", Parts: []FieldListPart{{"Effect", "Shift 2."}}},
		}},
		{"malice spend reads with its cost", `[{"name":"Rend","spend_vp":"2 Malice","spend_effect":"Bleeding"}]`, true, "", []FieldListItem{
			{Name: "Rend", Parts: []FieldListPart{{"Spend 2 Malice", "Bleeding"}}},
		}},
		{"plain values read as a comma line", `["bleeding", "prone"]`, true, "bleeding, prone", nil},
		{"already decoded list", []any{"Caelian", "Variac"}, true, "Caelian, Variac", nil},
		{"empty list shows nothing", `[]`, true, "", nil},
		{"not JSON stays as stored", "Pack hunter", false, "", nil},
		{"broken JSON stays as stored", `[{"name": "Bite"`, false, "", nil},
		{"objects without names stay as stored", `[{"severity": 2}]`, false, "", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			words, items, ok := readListField(tc.val)
			if ok != tc.wantOK || words != tc.wantWords || !reflect.DeepEqual(items, tc.wantItems) {
				t.Fatalf("got (%q, %#v, %v), want (%q, %#v, %v)", words, items, ok, tc.wantWords, tc.wantItems, tc.wantOK)
			}
		})
	}
}

func TestListFieldLabel(t *testing.T) {
	cases := []struct {
		fd   FieldDefinition
		want string
	}{
		{FieldDefinition{Key: "abilities_json", Label: "Abilities Data", JSONList: true}, "Abilities"},
		{FieldDefinition{Key: "conditions_json", Label: "Conditions Data"}, "Conditions"},
		{FieldDefinition{Key: "traits", Label: "Traits", JSONList: true}, "Traits"},
		{FieldDefinition{Key: "notes", Label: "Field Data"}, "Field Data"},
	}
	for _, tc := range cases {
		if got := listFieldLabel(tc.fd); got != tc.want {
			t.Errorf("listFieldLabel(%q) = %q, want %q", tc.fd.Label, got, tc.want)
		}
	}
}

// TestPeekPanel_ListFields renders the panel for a creature like the one in
// the report: the traits and abilities read as entries, no stored JSON shows.
func TestPeekPanel_ListFields(t *testing.T) {
	words, traits, _ := readListField(stalkerTraits)
	_, abilities, _ := readListField(stalkerAbilities)
	if words != "" {
		t.Fatalf("traits read as words %q", words)
	}
	v := PeekView{Name: "Dry-country Stalker", FullURL: "/x", Lists: []PeekList{
		{Label: "Traits", Items: traits}, {Label: "Abilities", Items: abilities},
	}}
	var buf bytes.Buffer
	if err := EntityPeekPanel(v).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{"Pack hunter", "Bite", "Tier 3", "7 damage; A&lt;2 prone", "Abilities"} {
		if !strings.Contains(html, want) {
			t.Errorf("panel lacks %q", want)
		}
	}
	for _, bad := range []string{`{&#34;name`, `&#34;tier1&#34;`, "auto_damage", "Auto damage"} {
		if strings.Contains(html, bad) {
			t.Errorf("panel shows stored text %q", bad)
		}
	}
}

// TestShapeFields_ListFields pins what the page's field list receives for a
// list field: entries with their names as the text and a reader's label, a
// comma line for plain values, and nothing extra for text that is not a list.
func TestShapeFields_ListFields(t *testing.T) {
	defs := []FieldDefinition{
		{Key: "abilities_json", Label: "Abilities Data", JSONList: true},
		{Key: "traits", Label: "Traits", JSONList: true},
		{Key: "conditions_json", Label: "Conditions Data", JSONList: true},
		{Key: "villain_actions_json", Label: "Villain Actions Data", JSONList: true},
	}
	data := map[string]any{
		"abilities_json":       stalkerAbilities,
		"traits":               stalkerTraits,
		"conditions_json":      `["prone"]`,
		"villain_actions_json": "typed by hand",
	}
	got := shapeFields(defs, data, nil, nil, nil, nil)
	ab := got["abilities_json"]
	if ab.Text != "Bite, Scatter" || ab.Label != "Abilities" || len(ab.Items) != 2 {
		t.Errorf("abilities = %+v", ab)
	}
	if tr := got["traits"]; tr.Text != "Pack hunter" || tr.Label != "" || len(tr.Items) != 1 {
		t.Errorf("traits = %+v", tr)
	}
	if c := got["conditions_json"]; c.Text != "prone" || c.Label != "Conditions" || c.Items != nil {
		t.Errorf("conditions = %+v", c)
	}
	if _, has := got["villain_actions_json"]; has {
		t.Errorf("text that is not a list was reshaped: %+v", got["villain_actions_json"])
	}
}

// TestShapeFields_UnflaggedListsAndTokens pins two leaks on pages whose
// category predates the system's list flag: a list of named objects still
// reads as entries, a hand-typed bracket stays as typed, and a token's media
// id never reaches the field list, the hover card or the sheet summary.
func TestShapeFields_UnflaggedListsAndTokens(t *testing.T) {
	defs := []FieldDefinition{
		{Key: "traits", Label: "Traits"},
		{Key: "notes", Label: "Notes"},
		{Key: TokenFieldKey, Label: "Token picture"},
	}
	data := map[string]any{
		"traits":      stalkerTraits,
		"notes":       `["see the map"]`,
		TokenFieldKey: "a89ce807-2dbf-4314-bb0b-bb756e302165",
	}
	got := shapeFields(defs, data, nil, nil, nil, nil)
	if tr := got["traits"]; tr.Text != "Pack hunter" || len(tr.Items) != 1 {
		t.Errorf("unflagged traits = %+v", tr)
	}
	if n, has := got["notes"]; has {
		t.Errorf("a hand-typed bracket was reshaped: %+v", n)
	}
	if tok := got[TokenFieldKey]; !tok.Hidden || tok.Text != "" {
		t.Errorf("token = %+v, want hidden", tok)
	}
	if _, text := fieldLine(defs[2], data[TokenFieldKey]); text != "" {
		t.Errorf("fieldLine shows the token id %q", text)
	}
	if _, text := fieldLine(defs[0], data["traits"]); text != "Pack hunter" {
		t.Errorf("fieldLine traits = %q", text)
	}
}
