package entities

import (
	"context"
	"reflect"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

type fakeHeroStart struct {
	gives map[string]any
	level int
	user  string
	picks map[string][]string
	err   error
	asks  map[string][]HeroLevelAsk
}

func (f *fakeHeroStart) StartingGives(_ context.Context, _, userID string, _ map[string]any, level int, picks map[string][]string) (map[string]any, error) {
	f.level, f.user, f.picks = level, userID, picks
	return f.gives, f.err
}

func (f *fakeHeroStart) PastStart(_ context.Context, _, _ string, fields map[string]any) bool {
	return fields["xp"] != nil
}
func (f *fakeHeroStart) StartingAsks(_ context.Context, _, userID string, fields map[string]any) []HeroLevelAsk {
	f.user = userID
	name, _ := fields["class"].(string)
	return f.asks[name]
}

// What a class gives outright lands on the new hero's fields, asked for as
// the user named, and with nothing wired the fields are untouched.
func TestAddHeroStart(t *testing.T) {
	fields := map[string]any{"class": "Stormcaller", "might": float64(2)}
	_ = addHeroStart(context.Background(), nil, "c1", "u1", fields, 1, nil)
	if !reflect.DeepEqual(fields, map[string]any{"class": "Stormcaller", "might": float64(2)}) {
		t.Errorf("fields changed with nothing wired: %v", fields)
	}
	start := &fakeHeroStart{gives: map[string]any{"might": float64(3), "features_json": `[{"name":"Storm Surge"}]`}}
	if err := addHeroStart(context.Background(), start, "c1", "u1", fields, 3, map[string][]string{"p": {"Night Owl"}}); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"class": "Stormcaller", "might": float64(3), "features_json": `[{"name":"Storm Surge"}]`}
	if !reflect.DeepEqual(fields, want) {
		t.Errorf("fields = %v, want %v", fields, want)
	}
	if start.level != 3 || start.user != "u1" || !reflect.DeepEqual(start.picks, map[string][]string{"p": {"Night Owl"}}) {
		t.Errorf("asked as %q at level %d with %v", start.user, start.level, start.picks)
	}
	// A refused pick stops the hero and leaves the fields alone; picks with
	// nothing wired to answer are refused too.
	start.err = apperror.NewBadRequest("no")
	before := map[string]any{"class": "Stormcaller"}
	if err := addHeroStart(context.Background(), start, "c1", "u1", before, 1, map[string][]string{"p": {"x"}}); err == nil || len(before) != 1 {
		t.Errorf("err %v, fields %v", err, before)
	}
	if err := addHeroStart(context.Background(), nil, "c1", "u1", before, 1, map[string][]string{"p": {"x"}}); err == nil {
		t.Error("picks with nothing wired were accepted")
	}
}

// The plan says what each class asks at level 1, only for steps that carry a
// level table and only for classes that ask something; a practice hero and a
// try-out are never asked.
func TestHeroLevelAsks(t *testing.T) {
	ask := []HeroLevelAsk{{ID: "p", Kind: "perk", Verb: "Take a perk", Count: 1, Options: []HeroLevelOption{{Name: "Night Owl"}}}}
	start := &fakeHeroStart{asks: map[string][]HeroLevelAsk{"Stormcaller": ask, "Elf": ask}}
	plan := &HeroPlan{Steps: []HeroStep{
		{FieldKey: "ancestry", Choices: []HeroChoice{{Name: "Elf"}}},
		{FieldKey: "class", Levels: &HeroLevels{Max: 10}, Choices: []HeroChoice{{Name: "Stormcaller"}, {Name: "Fury"}}},
	}}
	got := heroLevelAsks(context.Background(), start, "c1", "u1", plan)
	want := map[string]map[string][]HeroLevelAsk{"class": {"stormcaller": ask}}
	if !reflect.DeepEqual(got, want) || start.user != "u1" {
		t.Errorf("asks = %v as %q, want %v", got, start.user, want)
	}
	for name, p := range map[string]*HeroPlan{
		"practice": {Practice: true, Steps: plan.Steps}, "try-out": {Tryout: true, Steps: plan.Steps}, "nothing asks": {Steps: plan.Steps[:1]},
	} {
		if got := heroLevelAsks(context.Background(), start, "c1", "u1", p); got != nil {
			t.Errorf("%s: asks = %v", name, got)
		}
	}
	if got := heroLevelAsks(context.Background(), nil, "c1", "u1", plan); got != nil {
		t.Errorf("nothing wired: asks = %v", got)
	}
}
