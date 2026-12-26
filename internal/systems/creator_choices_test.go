package systems

import (
	"reflect"
	"testing"
)

func choiceDecl() *CreatorFeatures {
	return &CreatorFeatures{File: "f.json", Field: "features_json", ClassField: "class", SubclassField: "subclass",
		Kinds: []string{"feature"}, AbilitiesProperty: "abilities"}
}

func choiceItem(slug, sub, kind string, level int, abilities []any, asks ...any) ReferenceItem {
	return ReferenceItem{Slug: slug, Name: slug, Properties: map[string]any{
		"class": "brute", "subclass": sub, "kind": kind, "level": float64(level), "abilities": abilities, "asks": asks}}
}

func TestLevelChoices(t *testing.T) {
	word := func(slug, name, group string) ReferenceItem {
		return ReferenceItem{Slug: slug, Name: name, Properties: map[string]any{"group": group}}
	}
	lists := map[string][]ReferenceItem{
		"perk": {word("p1", "Zeal", "Lore"), word("p2", "Brawny", "Craft"), word("p3", "Sly", "Intrigue")},
		"ability": {
			{Slug: "a1", Name: "Smash (5 Rage)", Properties: map[string]any{"cost": "5 Rage"}},
			{Slug: "a2", Name: "Leap (far)", Properties: map[string]any{"cost": "5 Rage"}}, {Slug: "a3", Name: "Roar"},
		},
	}
	ability := map[string]any{"kind": "ability"}
	features := []ReferenceItem{
		choiceItem("hit", "", "ability choice", 2, []any{"a1", "a2"}, ability),
		choiceItem("perk", "", "perk", 2, nil, map[string]any{"kind": "perk", "groups": []any{"Craft", "Lore"}}, map[string]any{"kind": "perk", "count": 5}),
		choiceItem("other", "Air", "ability choice", 2, []any{"a3"}, ability),
		choiceItem("later", "", "ability choice", 3, []any{"a3"}, ability),
		choiceItem("pool-1", "Stone", "ability choice", 4, []any{"a1"}, map[string]any{"kind": "ability", "pool": "domain"}),
		choiceItem("pool-2", "Sea", "ability choice", 4, []any{"a2"}, map[string]any{"kind": "ability", "pool": "domain"}),
		choiceItem("broken", "", "ability choice", 5, nil, ability, map[string]any{"kind": "nonsense"}),
	}
	type got struct {
		id    string
		count int
		names []string
	}
	run := func(level int, subs []string, have string) []got {
		var out []got
		for _, c := range choiceDecl().LevelChoices(level, features, []string{"Brute"}, subs,
			func(k string) []ReferenceItem { return lists[k] }, func(_, n string) bool { return n == have }) {
			g := got{id: c.ID, count: c.Count}
			for _, o := range c.Options {
				g.names = append(g.names, o.Name)
			}
			out = append(out, g)
		}
		return out
	}
	tests := []struct {
		name  string
		level int
		subs  []string
		have  string
		want  []got
	}{
		{"own level, groups, cost off the name, never more than there are", 2, []string{"Stone"}, "", []got{
			{"hit", 1, []string{"Smash", "Leap (far)"}}, {"perk", 1, []string{"Brawny", "Zeal"}}, {"perk-2", 3, []string{"Brawny", "Sly", "Zeal"}}}},
		{"what the hero has is not offered", 3, nil, "Roar", nil},
		{"a pool is one choice", 4, []string{"Stone", "Sea"}, "", []got{{"domain-4", 1, []string{"Smash", "Leap (far)"}}}},
		{"one that names nothing is dropped", 5, nil, "", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if g := run(tt.level, tt.subs, tt.have); !reflect.DeepEqual(g, tt.want) {
				t.Errorf("got %+v, want %+v", g, tt.want)
			}
		})
	}
}

func TestLevelAbilities(t *testing.T) {
	abilities := []ReferenceItem{{Slug: "a1", Name: "Smash"}, {Slug: "a2", Name: "Leap"}}
	features := []ReferenceItem{
		choiceItem("given", "", "feature", 2, []any{"a1", "gone"}),
		choiceItem("offered", "", "ability choice", 2, []any{"a2"}),
	}
	got := choiceDecl().LevelAbilities(2, features, []string{"brute"}, nil, abilities)
	if len(got) != 1 || got[0].Name != "Smash" {
		t.Errorf("got %+v, want only what a feature gives", got)
	}
}
