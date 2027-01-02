package dmscreen

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/systems"
)

// rowsTable answers a row per level and records who asked.
type rowsTable struct {
	rows map[int]*LevelRow
	err  error
	user string
}

func (f *rowsTable) Row(_ context.Context, _ string, _ LevelUpHero, userID string, level int) (*LevelRow, error) {
	f.user = userID
	return f.rows[level], f.err
}

// A hero is made without the level-up story, so the class table's outright
// gives up to its level are set on its fields; nothing a level asks is.
func TestStartingGives(t *testing.T) {
	table := &rowsTable{rows: map[int]*LevelRow{
		1: {Level: 1, Gives: []LevelGive{
			{Kind: "feature", Name: "Storm Surge", Description: "Wind."},
			{Kind: "ability", Name: "Crackle", Ability: map[string]any{"name": "Crackle", "power_roll": "Reason", "tier1": "2 damage"}},
			{Kind: "increase", Stat: "might", Amount: 1},
			{Kind: "increase", Stat: "nope", Amount: 1},
		}, Asks: []LevelAsk{{ID: "a", Kind: "skill", Count: 1, From: []string{"Climb"}}}},
		2: {Level: 2, Asks: []LevelAsk{{ID: "b", Kind: "perk", Count: 1, From: []string{"Night Owl"}}}},
		3: {Level: 3, Gives: []LevelGive{{Kind: "feature", Name: "Eye of the Gale"}, {Kind: "increase", Stat: "might", Amount: 1}}},
	}}
	svc := NewService(Sources{LevelTable: table})
	fields := map[string]any{"class": "Stormcaller", "might": float64(2), "level": float64(1)}

	got, _ := svc.StartingGives(context.Background(), "c1", "u1", fields, 1, nil)
	want := map[string]any{
		"features_json":  `[{"description":"Wind.","name":"Storm Surge"}]`,
		"abilities_json": `[{"effects":[{"before":false,"description":"\u003cp\u003e11 or less: 2 damage\u003c/p\u003e","sort":1,"text":"2 damage","tier":1}],"name":"Crackle","powerRollChars":["reason"]}]`,
		"might":          float64(3),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("level 1 gives = %v\nwant %v", got, want)
	}
	if table.user != "u1" {
		t.Errorf("the table was read as %q, want the maker", table.user)
	}
	if !reflect.DeepEqual(fields, map[string]any{"class": "Stormcaller", "might": float64(2), "level": float64(1)}) {
		t.Errorf("the fields handed in were changed: %v", fields)
	}

	// A hero made higher takes every level's gives, each increase on the last.
	got, _ = svc.StartingGives(context.Background(), "c1", "u1", fields, 3, nil)
	if got["might"] != float64(4) || got["features_json"] != `[{"description":"Wind.","name":"Storm Surge"},{"name":"Eye of the Gale"}]` {
		t.Errorf("level 3 gives = %v", got)
	}
	if _, has := got["level"]; has {
		t.Error("the level is the maker's to set")
	}
	for _, k := range []string{"skills_json", "perks_json"} {
		if _, has := got[k]; has {
			t.Errorf("%s was set: a choice nobody made must not be answered", k)
		}
	}
}

func TestPastStart(t *testing.T) {
	table := &rowsTable{rows: map[int]*LevelRow{
		1: {Level: 1, Gives: []LevelGive{{Kind: "feature", Name: "Storm Surge"}}, Asks: []LevelAsk{{Kind: "ability", Options: []LevelOption{{Name: "Gale Lash"}}}}},
		2: {Level: 2, Gives: []LevelGive{{Kind: "feature", Name: "Eye of the Gale"}, {Kind: "feature", Name: "Storm Surge"}}},
		5: {Level: 5, Asks: []LevelAsk{{Kind: "ability", Options: []LevelOption{{Name: "Maelstrom"}}}}},
	}}
	sys := fakeSystem{m: &systems.SystemManifest{DMScreen: &systems.DMScreenDef{Respite: drawSteelRespite()}}}
	svc := &service{src: Sources{LevelTable: table, System: fakeSystemSource{sys}}}
	for _, tc := range []struct {
		name   string
		fields map[string]any
		want   bool
	}{
		{"nothing", map[string]any{}, false},
		{"level 1 things", map[string]any{"xp": 0, "features_json": `[{"name":"Storm Surge","level":1}]`, "abilities_json": `["Gale Lash","Charge"]`}, false},
		{"experience points", map[string]any{"xp": float64(17)}, true},
		{"a feature that carries its level", map[string]any{"features_json": `[{"name":"Homemade","level":4}]`}, true},
		{"a feature the table gives later", map[string]any{"features_json": `["eye of the gale"]`}, true},
		{"an ability chosen later", map[string]any{"abilities_json": `[{"name":"Maelstrom"}]`}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := svc.PastStart(context.Background(), "c1", "u1", tc.fields); got != tc.want {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestStartingGivesAddsNothingWithoutATable(t *testing.T) {
	fields := map[string]any{"class": "Fury"}
	for name, svc := range map[string]Service{
		"no table source": NewService(Sources{}),
		"no row":          NewService(Sources{LevelTable: &rowsTable{}}),
		"unreadable":      NewService(Sources{LevelTable: &rowsTable{err: errors.New("x")}}),
		"asks only":       NewService(Sources{LevelTable: &rowsTable{rows: map[int]*LevelRow{1: {Level: 1, Asks: []LevelAsk{{ID: "a", Kind: "skill", Count: 1, From: []string{"Climb"}}}}}}}),
	} {
		if got, _ := svc.StartingGives(context.Background(), "c1", "u1", fields, 1, nil); got != nil {
			t.Errorf("%s: got %v", name, got)
		}
	}
	// A list the maker's fields hold in a form that cannot be read is left alone.
	bad := NewService(Sources{LevelTable: &rowsTable{rows: map[int]*LevelRow{1: {Level: 1, Gives: []LevelGive{{Kind: "feature", Name: "X"}}}}}})
	if got, err := bad.StartingGives(context.Background(), "c1", "u1", map[string]any{"features_json": "{not a list"}, 1, nil); got != nil || err != nil {
		t.Errorf("an unreadable list was overwritten: %v", got)
	}
}

// startTable is a class whose level 1 gives a feature and asks for a perk,
// two skills and an ability.
func startTable() *rowsTable {
	return &rowsTable{rows: map[int]*LevelRow{
		1: {Level: 1, Gives: []LevelGive{{Kind: "feature", Name: "Storm Surge"}}, Asks: []LevelAsk{
			{ID: "p", Kind: "perk", Count: 1, From: []string{"night owl", "Arcane Trick"}},
			{ID: "s", Kind: "skill", Count: 2, From: []string{"Climb", "Swim", "Hide"}},
			{ID: "a", Kind: "ability", Count: 1, Options: []LevelOption{
				{Name: "Gale Lash", Description: "A whip of wind.", Ability: map[string]any{"name": "Gale Lash", "tier1": "2 damage", "secret_note": "GM only"}},
				{Name: "Still Air"},
			}},
			{ID: "none", Kind: "language", Count: 1},
			{ID: "short", Kind: "skill", Count: 3, From: []string{"Climb"}},
			{ID: "", Kind: "skill", Count: 1, From: []string{"Climb"}},
		}},
		2: {Level: 2, Asks: []LevelAsk{{ID: "later", Kind: "perk", Count: 1, From: []string{"Night Owl"}}}},
	}}
}

type onePerk struct{}

func (onePerk) Perk(_ context.Context, _, word string) (string, string, bool) {
	if word == "night owl" {
		return "Night Owl", "You see in dim light.", true
	}
	return "", "", false
}

// The hero maker asks what level 1 asks, with what a player needs to choose:
// a perk's text, and only the parts of an ability the story shows. An ask
// that cannot be answered in full is not offered, and later levels' asks
// belong to the level-up.
func TestStartingAsks(t *testing.T) {
	table := startTable()
	svc := NewService(Sources{LevelTable: table, PerkCatalog: onePerk{}})
	got := svc.StartingAsks(context.Background(), "c1", "u1", map[string]any{"class": "Stormcaller"})
	want := []StartAsk{
		{ID: "p", Kind: "perk", Verb: "Take a perk", Count: 1, Options: []StartOption{{Name: "night owl", Description: "You see in dim light."}, {Name: "Arcane Trick"}}},
		{ID: "s", Kind: "skill", Verb: "Learn a skill", Count: 2, Options: []StartOption{{Name: "Climb"}, {Name: "Swim"}, {Name: "Hide"}}},
		{ID: "a", Kind: "ability", Verb: "Learn an ability", Count: 1, Options: []StartOption{
			{Name: "Gale Lash", Description: "A whip of wind.", Ability: map[string]any{"tier1": "2 damage"}},
			{Name: "Still Air"},
		}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("asks = %+v\nwant %+v", got, want)
	}
	if table.user != "u1" {
		t.Errorf("the table was read as %q, want the maker", table.user)
	}
	for name, s := range map[string]Service{"no table source": NewService(Sources{}), "no row": NewService(Sources{LevelTable: &rowsTable{}})} {
		if got := s.StartingAsks(context.Background(), "c1", "u1", map[string]any{"class": "X"}); got != nil {
			t.Errorf("%s: asks = %v", name, got)
		}
	}
}

// The maker's answers land on the new hero beside what the class gives. An
// ask left out stays unanswered; one answered must be answered in full, from
// its own list, and an answer to nothing is refused rather than dropped.
func TestStartingGivesTakesTheMakersPicks(t *testing.T) {
	svc := NewService(Sources{LevelTable: startTable(), PerkCatalog: onePerk{}, SkillCatalog: nil})
	fields := map[string]any{"class": "Stormcaller"}
	got, err := svc.StartingGives(context.Background(), "c1", "u1", fields, 1, map[string][]string{"p": {"night owl"}, "s": {"Swim", "Climb"}})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"features_json": `[{"name":"Storm Surge"}]`,
		"perks_json":    `[{"description":"You see in dim light.","name":"Night Owl"}]`,
		"skills_json":   `["Swim","Climb"]`,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("gives = %v\nwant %v", got, want)
	}
	for name, picks := range map[string]map[string][]string{
		"not on the list":   {"p": {"Iron Will"}},
		"too few":           {"s": {"Swim"}},
		"too many":          {"p": {"night owl", "Arcane Trick"}},
		"the same twice":    {"s": {"Swim", "Swim"}},
		"an unknown choice": {"zzz": {"Swim"}},
		"a later level's":   {"later": {"Night Owl"}},
		"an empty answer":   {"p": {}},
	} {
		if got, err := svc.StartingGives(context.Background(), "c1", "u1", fields, 1, picks); err == nil || got != nil {
			t.Errorf("%s: got %v, err %v; want a refusal", name, got, err)
		}
	}
	// Answers with no table to answer are refused too.
	if _, err := NewService(Sources{}).StartingGives(context.Background(), "c1", "u1", fields, 1, map[string][]string{"p": {"night owl"}}); err == nil {
		t.Error("picks with no table were accepted")
	}
	if _, err := NewService(Sources{LevelTable: &rowsTable{}}).StartingGives(context.Background(), "c1", "u1", fields, 1, map[string][]string{"p": {"night owl"}}); err == nil {
		t.Error("picks with no row were accepted")
	}
	// A sheet list that cannot be read stops the hero rather than losing the pick.
	if _, err := svc.StartingGives(context.Background(), "c1", "u1", map[string]any{"class": "Stormcaller", "perks_json": "{bad"}, 1, map[string][]string{"p": {"night owl"}}); err == nil {
		t.Error("a pick was dropped in silence")
	}
}
