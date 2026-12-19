package systems

import (
	"encoding/json"
	"testing"
)

func TestMatchCreatorFeatures(t *testing.T) {
	decl := &CreatorFeatures{File: "f.json", Field: "features_json", ClassField: "class", SubclassField: "subclass", Kinds: []string{"feature"}}
	item := func(name, class, sub, kind string, lv any) ReferenceItem {
		return ReferenceItem{Name: name, Description: name + " text", Properties: map[string]any{"class": class, "subclass": sub, "kind": kind, "level": lv}}
	}
	items := []ReferenceItem{
		item("Wide1", "fury", "", "feature", float64(1)),
		item("Berserker2", "fury", "Berserker", "feature", float64(2)),
		item("Reaver2", "fury", "Reaver", "feature", float64(2)),
		item("Pick1", "fury", "", "choice", float64(1)),
		item("Wide3", "fury", "", "feature", float64(3)),
		item("Other1", "tactician", "", "feature", float64(1)),
		item("NoLevel", "fury", "", "feature", nil),
	}
	names := func(fs []CreatorFeature) []string {
		var o []string
		for _, f := range fs {
			o = append(o, f.Name)
		}
		return o
	}
	tests := []struct {
		name    string
		decl    *CreatorFeatures
		class   []string
		sub     []string
		level   int
		atLevel bool
		want    []string
	}{
		{"new hero up to level", decl, []string{"Fury"}, []string{"berserker"}, 2, false, []string{"Wide1", "Berserker2"}},
		{"level-up exact level", decl, []string{"fury"}, []string{"Berserker"}, 2, true, []string{"Berserker2"}},
		{"no subclass takes class-wide only", decl, []string{"fury"}, nil, 3, false, []string{"Wide1", "Wide3"}},
		{"class by any spelling", decl, []string{"x", "FURY"}, nil, 1, false, []string{"Wide1"}},
		{"other class", decl, []string{"tactician"}, nil, 5, false, []string{"Other1"}},
		{"unknown class", decl, []string{"none"}, nil, 5, false, nil},
		{"kind filter", &CreatorFeatures{File: "f.json", Field: "x", ClassField: "class", SubclassField: "subclass", Kinds: []string{"choice"}}, []string{"fury"}, nil, 1, false, []string{"Pick1"}},
		{"no declaration", nil, []string{"fury"}, nil, 5, false, nil},
		{"incomplete declaration", &CreatorFeatures{File: "f.json"}, []string{"fury"}, nil, 5, false, nil},
		{"level zero", decl, []string{"fury"}, nil, 0, false, nil},
		{"no subclass key is incomplete", &CreatorFeatures{File: "f.json", Field: "x", ClassField: "class", Kinds: []string{"feature"}}, []string{"fury"}, nil, 2, false, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := names(MatchCreatorFeatures(items, tc.decl, tc.class, tc.sub, tc.level, tc.atLevel))
			if len(got) != len(tc.want) {
				t.Fatalf("got %v want %v", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("got %v want %v", got, tc.want)
				}
			}
		})
	}
}

// A manifest without the key, and one with it, both load: unknown root keys
// were never rejected, so release order does not matter.
func TestManifestCreatorFeaturesDecode(t *testing.T) {
	var m SystemManifest
	if err := json.Unmarshal([]byte(`{"creator_features":{"file":"a.json","field":"features_json","class_field":"class","subclass_field":"subclass","kinds":["feature"]}}`), &m); err != nil {
		t.Fatal(err)
	}
	if !m.CreatorFeatures.Valid() || m.CreatorFeatures.Category() != "a" {
		t.Fatalf("not decoded: %+v", m.CreatorFeatures)
	}
	var none SystemManifest
	if err := json.Unmarshal([]byte(`{}`), &none); err != nil || none.CreatorFeatures.Valid() {
		t.Fatal("absent declaration must be a no-op")
	}
}
