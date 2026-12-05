package dmscreen

import (
	"context"
	"errors"
	"reflect"
	"testing"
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

	got := svc.StartingGives(context.Background(), "c1", "u1", fields, 1)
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
	got = svc.StartingGives(context.Background(), "c1", "u1", fields, 3)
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

func TestStartingGivesAddsNothingWithoutATable(t *testing.T) {
	fields := map[string]any{"class": "Fury"}
	for name, svc := range map[string]Service{
		"no table source": NewService(Sources{}),
		"no row":          NewService(Sources{LevelTable: &rowsTable{}}),
		"unreadable":      NewService(Sources{LevelTable: &rowsTable{err: errors.New("x")}}),
		"asks only":       NewService(Sources{LevelTable: &rowsTable{rows: map[int]*LevelRow{1: {Level: 1, Asks: []LevelAsk{{ID: "a", Kind: "skill", Count: 1, From: []string{"Climb"}}}}}}}),
	} {
		if got := svc.StartingGives(context.Background(), "c1", "u1", fields, 1); got != nil {
			t.Errorf("%s: got %v", name, got)
		}
	}
	// A list the maker's fields hold in a form that cannot be read is left alone.
	bad := NewService(Sources{LevelTable: &rowsTable{rows: map[int]*LevelRow{1: {Level: 1, Gives: []LevelGive{{Kind: "feature", Name: "X"}}}}}})
	if got := bad.StartingGives(context.Background(), "c1", "u1", map[string]any{"features_json": "{not a list"}, 1); got != nil {
		t.Errorf("an unreadable list was overwritten: %v", got)
	}
}
