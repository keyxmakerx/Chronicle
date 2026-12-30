package systems

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// creatorTestManifest is a small preset shaped like a system that declares creator
// blocks; the real package is not read, so these tests hold with any system.
func creatorTestManifest() *SystemManifest {
	return &SystemManifest{ID: "sys", Name: "Sys", EntityPresets: []EntityPresetDef{{
		Slug: "sys-character", Category: "character",
		CreatorOrder: []string{"ancestry", "class", "subclass", "kit", "nope"},
		Fields: []FieldDef{
			{Key: "class", Label: "Class", Type: "string", Creator: &CreatorDef{Needed: true}},
			{Key: "kit", Label: "Kit", Type: "string", Creator: &CreatorDef{CountFrom: []CreatorCount{
				{Step: "class", Property: "kits", Note: "kit_note"},
				{Step: "subclass", Property: "kits", Note: "kit_note"},
			}}},
			{Key: "subclass", Label: "Subclass", Type: "string", Creator: &CreatorDef{Needed: true, From: &CreatorFrom{Step: "class", Property: "subclasses"}}},
			{Key: "ancestry", Label: "Ancestry", Type: "string", Creator: &CreatorDef{Needed: true}},
			{Key: "complication", Label: "Complication", Type: "string"},
		},
	}}}
}

var creatorTestFiles = map[string]string{
	"sys/data/ancestries.json":    `[{"slug":"orc","name":"Orc"}]`,
	"sys/data/kits.json":          `[{"slug":"panther","name":"Panther"}]`,
	"sys/data/complications.json": `[{"slug":"lucky","name":"Lucky"}]`,
	"sys/data/classes.json": `[
		{"slug":"fury","name":"Fury","properties":{"kits":1,"subclasses":[{"name":"Berserker","summary":"Wild.","kits":0,"kit_note":"Special kits."},"Reaver"]}},
		{"slug":"conduit","name":"Conduit","properties":{"kits":0,"kit_note":"Conduits don't use a kit.","subclasses":["Light","Light"]}},
		{"slug":"beastheart","name":"Beastheart","properties":{"kits":1}}
	]`,
}

func TestCreatorPlanDeclarations(t *testing.T) {
	svc := newTestChoiceService(t, creatorTestFiles, []*SystemManifest{creatorTestManifest()}, fakeAddons{"sys": true})
	plan, err := svc.CreatorPlan(context.Background(), "c1")
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	by := map[string]CreatorStep{}
	for _, s := range plan.Steps {
		keys = append(keys, s.FieldKey)
		by[s.FieldKey] = s
	}
	// creator_order first (unknown names ignored), then the rest in preset order.
	if got, want := strings.Join(keys, ","), "ancestry,class,subclass,kit,complication"; got != want {
		t.Fatalf("order = %s, want %s", got, want)
	}
	if !by["ancestry"].Needed || !by["class"].Needed || !by["subclass"].Needed || by["kit"].Needed || by["complication"].Needed {
		t.Errorf("needed flags wrong: %+v", plan.Steps)
	}
	if by["subclass"].Parent != "class" || by["class"].Parent != "" {
		t.Errorf("parent = %q / %q", by["subclass"].Parent, by["class"].Parent)
	}
	if cf := by["kit"].CountFrom; len(cf) != 2 || cf[0].Step != "class" || cf[1].Step != "subclass" || cf[0].Note != "kit_note" {
		t.Errorf("countFrom = %+v", cf)
	}
}

func TestCreatorPlanCarriesHides(t *testing.T) {
	m := creatorTestManifest()
	m.EntityPresets[0].CreatorHides = []string{"die_max"}
	plan, err := newTestChoiceService(t, creatorTestFiles, []*SystemManifest{m}, fakeAddons{"sys": true}).CreatorPlan(context.Background(), "camp")
	if err != nil || len(plan.Hides) != 1 || plan.Hides[0] != "die_max" {
		t.Fatalf("hides = %+v, %v", plan, err)
	}
}

// A system that declares nothing keeps the order and flags it always had.
func TestCreatorPlanUndeclaredUnchanged(t *testing.T) {
	m := creatorTestManifest()
	p := &m.EntityPresets[0]
	p.CreatorOrder = nil
	for i := range p.Fields {
		p.Fields[i].Creator = nil
	}
	svc := newTestChoiceService(t, creatorTestFiles, []*SystemManifest{m}, fakeAddons{"sys": true})
	plan, _ := svc.CreatorPlan(context.Background(), "c1")
	var keys []string
	for _, s := range plan.Steps {
		keys = append(keys, s.FieldKey)
		if s.Needed || s.Parent != "" || len(s.CountFrom) != 0 {
			t.Errorf("%s carries a declaration it never made: %+v", s.FieldKey, s)
		}
	}
	if got := strings.Join(keys, ","); got != "class,kit,ancestry,complication" {
		t.Errorf("order = %s", got)
	}
}

func TestDependentChoiceList(t *testing.T) {
	svc := newTestChoiceService(t, creatorTestFiles, []*SystemManifest{creatorTestManifest()}, fakeAddons{"sys": true})
	l, err := svc.CharacterChoiceList(context.Background(), "c1", "subclass")
	if err != nil {
		t.Fatal(err)
	}
	type row struct{ name, parent, key string }
	var got []row
	for _, c := range l.Choices {
		got = append(got, row{c.Name, c.Parent, c.Key})
	}
	// Parents come in the class list's order (by name); a repeated item under
	// one parent shows once; Beastheart lists none.
	want := []row{
		{"Light", "Conduit", "conduit--light"},
		{"Berserker", "Fury", "fury--berserker"},
		{"Reaver", "Fury", "fury--reaver"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("row %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	b := l.Choices[1]
	if b.Summary != "Wild." || b.Slug != b.Key || b.Source != ChoiceSourcePackage {
		t.Errorf("object item lost its words: %+v", b)
	}
	if v, ok := b.Properties["kits"].(float64); !ok || v != 0 || b.Properties["kit_note"] != "Special kits." {
		t.Errorf("object keys did not become properties: %+v", b.Properties)
	}
}

// A parent entry can name the level its own pick is made at; the rest take the
// step's. The step is asked of a new hero once any entry is picked at level 1.
func TestCreatorPlanPickLevels(t *testing.T) {
	plan := func(at int, prop string) *CreatorStep {
		m := creatorTestManifest()
		for i := range m.EntityPresets {
			for j := range m.EntityPresets[i].Fields {
				if f := &m.EntityPresets[i].Fields[j]; f.Key == "subclass" {
					f.Creator.At, f.Creator.From.AtProperty = at, prop
				}
			}
		}
		files := map[string]string{}
		for k, v := range creatorTestFiles {
			files[k] = strings.Replace(v, `"name":"Conduit","properties":{`, `"name":"Conduit","properties":{"path_level":1,`, 1)
		}
		p, err := newTestChoiceService(t, files, []*SystemManifest{m}, fakeAddons{"sys": true}).CreatorPlan(context.Background(), "c1")
		if err != nil {
			t.Fatal(err)
		}
		for i := range p.Steps {
			if p.Steps[i].FieldKey == "subclass" {
				return &p.Steps[i]
			}
		}
		return nil
	}
	if plan(3, "") != nil || plan(3, "nothing") != nil {
		t.Error("a step nobody picks at level 1 is asked of a new hero")
	}
	st := plan(3, "path_level")
	if st == nil {
		t.Fatal("the Conduit's own level 1 pick is not asked")
	}
	for _, c := range st.Choices {
		if want := map[string]int{"Conduit": 1, "Fury": 3}[c.Parent]; c.At != want {
			t.Errorf("%s of %s at %d, want %d", c.Name, c.Parent, c.At, want)
		}
	}
}

// Whatever the viewer may not pick at the parent yields no children either.
type dropByName string

func (d dropByName) Limit(_ context.Context, _ string, l *ChoiceList) error {
	if l.FieldKey != "class" {
		return nil
	}
	kept := l.Choices[:0:0]
	for _, c := range l.Choices {
		if c.Name != string(d) {
			kept = append(kept, c)
		}
	}
	l.Choices = kept
	return nil
}

func TestDependentChoiceListFollowsParentLimits(t *testing.T) {
	svc := newTestChoiceService(t, creatorTestFiles, []*SystemManifest{creatorTestManifest()}, fakeAddons{"sys": true})
	svc.SetChoiceLimiter(dropByName("Fury"))
	l, err := svc.CharacterChoiceList(context.Background(), "c1", "subclass")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range l.Choices {
		if c.Parent == "Fury" {
			t.Fatalf("a class the viewer may not pick still offers %q", c.Name)
		}
	}
	if len(l.Choices) != 1 {
		t.Errorf("choices = %+v", l.Choices)
	}
}

func TestSanitizeCreatorBlocks(t *testing.T) {
	str := func(k string) FieldDef { return FieldDef{Key: k, Label: k, Type: "string"} }
	cases := []struct {
		name  string
		build func() []FieldDef
		check func(t *testing.T, f []FieldDef)
	}{
		{"from naming a number field is dropped, field and needed stay", func() []FieldDef {
			a := str("sub")
			a.Creator = &CreatorDef{Needed: true, From: &CreatorFrom{Step: "level", Property: "subs"}}
			return []FieldDef{a, {Key: "level", Label: "L", Type: "number"}}
		}, func(t *testing.T, f []FieldDef) {
			if f[0].Creator.From != nil || !f[0].Creator.Needed {
				t.Errorf("%+v", f[0].Creator)
			}
		}},
		{"from naming itself or a missing step is dropped", func() []FieldDef {
			a := str("a")
			a.Creator = &CreatorDef{From: &CreatorFrom{Step: "a", Property: "x"}}
			b := str("b")
			b.Creator = &CreatorDef{From: &CreatorFrom{Step: "zzz", Property: "x"}}
			return []FieldDef{a, b}
		}, func(t *testing.T, f []FieldDef) {
			if f[0].Creator.From != nil || f[1].Creator.From != nil {
				t.Error("kept a from that names no other string field")
			}
		}},
		{"property that is not an identifier is dropped", func() []FieldDef {
			a := str("a")
			a.Creator = &CreatorDef{From: &CreatorFrom{Step: "b", Property: "../x"}}
			return []FieldDef{a, str("b")}
		}, func(t *testing.T, f []FieldDef) {
			if f[0].Creator.From != nil {
				t.Error("kept a path as a property")
			}
		}},
		{"count_from keeps the good entries and drops the bad", func() []FieldDef {
			k := str("kit")
			k.Creator = &CreatorDef{CountFrom: []CreatorCount{
				{Step: "class", Property: "kits", Note: "kit_note"},
				{Step: "ghost", Property: "kits"},
				{Step: "class", Property: "bad key"},
				{Step: "class", Property: "kits", Note: "a b"},
			}}
			return []FieldDef{k, str("class")}
		}, func(t *testing.T, f []FieldDef) {
			if cf := f[0].Creator.CountFrom; len(cf) != 1 || cf[0].Note != "kit_note" {
				t.Errorf("countFrom = %+v", cf)
			}
		}},
		{"a loop of from steps loses the closing link", func() []FieldDef {
			a := str("a")
			a.Creator = &CreatorDef{From: &CreatorFrom{Step: "b", Property: "x"}}
			b := str("b")
			b.Creator = &CreatorDef{From: &CreatorFrom{Step: "a", Property: "x"}}
			return []FieldDef{a, b}
		}, func(t *testing.T, f []FieldDef) {
			if (f[0].Creator.From == nil) == (f[1].Creator.From == nil) {
				t.Errorf("exactly one link should go: %+v %+v", f[0].Creator, f[1].Creator)
			}
		}},
		{"a good chain is untouched", func() []FieldDef {
			a := str("a")
			a.Creator = &CreatorDef{From: &CreatorFrom{Step: "b", Property: "x"}}
			b := str("b")
			b.Creator = &CreatorDef{From: &CreatorFrom{Step: "c", Property: "y"}}
			return []FieldDef{a, b, str("c")}
		}, func(t *testing.T, f []FieldDef) {
			if f[0].Creator.From == nil || f[1].Creator.From == nil {
				t.Error("dropped a valid chain")
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := &SystemManifest{ID: "s", EntityPresets: []EntityPresetDef{{Slug: "s-character", Fields: tc.build()}}}
			m.sanitizeCreatorBlocks()
			tc.check(t, m.EntityPresets[0].Fields)
		})
	}
}

// The wire names a package author writes.
func TestCreatorManifestJSON(t *testing.T) {
	raw := `{"id":"s","entity_presets":[{"slug":"s-character","creator_order":["a","b"],"fields":[
		{"key":"b","label":"B","type":"string","creator":{"needed":true,"from":{"step":"a","property":"subs"},"count_from":[{"step":"a","property":"kits","note":"kit_note"}]}}]}]}`
	var m SystemManifest
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatal(err)
	}
	p := m.EntityPresets[0]
	c := p.Fields[0].Creator
	if len(p.CreatorOrder) != 2 || c == nil || !c.Needed || c.From.Step != "a" || c.From.Property != "subs" || c.CountFrom[0].Note != "kit_note" {
		t.Fatalf("decoded %+v / %+v", p.CreatorOrder, c)
	}
}

// A step's levels hint reaches the plan; a step without one serves none.
func TestCreatorPlanLevelsHint(t *testing.T) {
	m := creatorTestManifest()
	for i := range m.EntityPresets[0].Fields {
		if m.EntityPresets[0].Fields[i].Key == "class" {
			m.EntityPresets[0].Fields[i].Creator.Levels = &CreatorLevelsDef{Max: 10, Stats: []string{"stamina_max", "nope", "class", "might", "level", "might"}}
		}
	}
	m.EntityPresets[0].Fields = append(m.EntityPresets[0].Fields,
		FieldDef{Key: "level", Label: "Level", Type: "number"}, FieldDef{Key: "might", Label: "Might", Type: "number"},
		FieldDef{Key: "speed", Type: "number"}, FieldDef{Key: "stamina_max", Label: "Max Stamina", Type: "number"})
	svc := newTestChoiceService(t, creatorTestFiles, []*SystemManifest{m}, fakeAddons{"sys": true})
	plan, err := svc.CreatorPlan(context.Background(), "c1")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range plan.Steps {
		switch {
		case s.FieldKey == "class" && (s.Levels == nil || s.Levels.Max != 10):
			t.Errorf("class levels = %+v, want max 10", s.Levels)
		case s.FieldKey != "class" && s.Levels != nil:
			t.Errorf("%s got levels %+v", s.FieldKey, s.Levels)
		}
	}
	raw, _ := json.Marshal(plan.Steps)
	// Only the sheet's own numbers, in the order named: no text field, no
	// unknown name, never the level itself, each once.
	if !strings.Contains(string(raw), `"levels":{"max":10,"stats":[{"key":"stamina_max","label":"Max Stamina"},{"key":"might","label":"Might"}]}`) {
		t.Errorf("not served as levels: %s", raw)
	}
	// With no names, every number but the level, labelled by key when unlabelled.
	got := levelStats(&m.EntityPresets[0], "kit")
	if len(got) != 3 || got[0].Key != "might" || got[1] != (CreatorField{Key: "speed", Label: "speed"}) || got[2].Key != "stamina_max" {
		t.Errorf("default stats = %+v", got)
	}
}

// The words a level may ask for are served by name from the data files the
// hint lists; a kind it does not list, or a name that is not a file's base
// name, serves nothing.
func TestCreatorPlanLevelWords(t *testing.T) {
	m := creatorTestManifest()
	for i := range m.EntityPresets[0].Fields {
		if m.EntityPresets[0].Fields[i].Key == "class" {
			m.EntityPresets[0].Fields[i].Creator.Levels = &CreatorLevelsDef{Max: 10,
				Lists: map[string]string{"perk": "perks", "skill": "../skills", "language": "tongues", "feature": "perks"}}
		}
	}
	files := map[string]string{"sys/data/perks.json": `[{"slug":"arcane-trick","name":"Arcane Trick"},{"slug":"home","name":"Homesteader"}]`,
		"sys/data/skills.json": `[{"slug":"climb","name":"Climb"}]`}
	for k, v := range creatorTestFiles {
		files[k] = v
	}
	svc := newTestChoiceService(t, files, []*SystemManifest{m}, fakeAddons{"sys": true})
	plan, err := svc.CreatorPlan(context.Background(), "c1")
	if err != nil {
		t.Fatal(err)
	}
	var known map[string][]string
	for _, s := range plan.Steps {
		if s.FieldKey == "class" {
			known = s.Levels.Known
		}
	}
	if want := (map[string][]string{"perk": {"Arcane Trick", "Homesteader"}}); !reflect.DeepEqual(known, want) {
		t.Errorf("known = %v, want %v", known, want)
	}
	p := &m.EntityPresets[0]
	if got := p.LevelWordList("perk"); got != "perks" {
		t.Errorf("perk list = %q", got)
	}
	if got := p.LevelWordList("skill"); got != "" {
		t.Errorf("a path is not a list name, got %q", got)
	}
}

func TestCreatorGrantsKeepsOnlyATextField(t *testing.T) {
	p := &EntityPresetDef{Fields: []FieldDef{{Key: "skills_json", Type: "string"}, {Key: "level", Type: "number"}}}
	tests := []struct {
		name string
		in   *CreatorGrantsDef
		keep bool
	}{
		{"a text field", &CreatorGrantsDef{Property: "skill_grants", Field: "skills_json"}, true},
		{"no hint", nil, false},
		{"a number field", &CreatorGrantsDef{Property: "skill_grants", Field: "level"}, false},
		{"a field the preset lacks", &CreatorGrantsDef{Property: "skill_grants", Field: "other"}, false},
		{"a property that is not a plain key", &CreatorGrantsDef{Property: "../x", Field: "skills_json"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := creatorGrants(p, tt.in)
			if (got != nil) != tt.keep {
				t.Fatalf("creatorGrants = %v, keep %v", got, tt.keep)
			}
		})
	}
}

func TestCreatorGrantsKeepsOnlyKnownKindFields(t *testing.T) {
	p := &EntityPresetDef{Fields: []FieldDef{{Key: "skills_json", Type: "string"}, {Key: "languages_json", Type: "string"}, {Key: "level", Type: "number"}}}
	got := creatorGrants(p, &CreatorGrantsDef{Property: "pick_grants", Field: "skills_json",
		Fields: map[string]string{"language": "languages_json", "ability": "level", "spell": "skills_json", "perk": "missing"}})
	if got == nil || len(got.Fields) != 1 || got.Fields["language"] != "languages_json" {
		t.Fatalf("fields = %v", got)
	}
}
