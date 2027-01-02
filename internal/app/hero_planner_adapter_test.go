package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/systems"
)

// The plan is served as JSON, so the entry key a rule names must survive the
// conversion from the systems list: the hero builder matches rules by it.
func TestHeroChoicesServeKey(t *testing.T) {
	in := []systems.Choice{
		{Key: "fury", Slug: "fury", Name: "Fury", Source: systems.ChoiceSourcePackage},
		{Key: "12", Slug: "mothfolk", Name: "Mothfolk", Source: systems.ChoiceSourceCampaign},
	}
	raw, err := json.Marshal(heroChoices(context.Background(), in))
	if err != nil {
		t.Fatal(err)
	}
	var got []map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"fury", "12"} {
		if got[i]["key"] != want {
			t.Errorf("choice %d: key = %v, want %q", i, got[i]["key"], want)
		}
	}
}

// planSpy is a choice service that records the context the plan was read
// with and answers a plan full of rule detail.
type planSpy struct {
	systems.CharacterChoiceService
	ctx context.Context
}

func (p *planSpy) CreatorPlan(ctx context.Context, _ string) (*systems.CreatorPlan, error) {
	p.ctx = ctx
	return &systems.CreatorPlan{SystemID: "sys", SystemName: "Test", Steps: []systems.CreatorStep{{
		FieldKey: "class", Label: "Class", CanMake: true,
		Choices:  []systems.Choice{{Key: "conduit", Name: "Conduit", Source: systems.ChoiceSourcePackage}},
		Excluded: []systems.Choice{{Key: "fury", Name: "Fury", Source: systems.ChoiceSourcePackage}},
		Rules:    &systems.FieldRules{Limited: true, NotHere: []systems.NotHere{{Name: "Fury", Reason: "Too many"}}},
	}}}, nil
}

// A visitor's plan is read as a visitor (the context says so, whatever it
// came with) and is copied across as lists of entries only: no rules, no held
// entries, no offer to make your own.
func TestVisitorPlanCopiesEntriesOnly(t *testing.T) {
	spy := &planSpy{}
	director := systems.WithChoiceViewer(context.Background(), true)
	plan, err := heroPlannerAdapter{choices: spy}.VisitorPlan(director, "camp")
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Steps) != 1 || len(plan.Steps[0].Choices) != 1 || plan.Steps[0].Choices[0].Name != "Conduit" {
		t.Fatalf("plan = %+v", plan)
	}
	st := plan.Steps[0]
	if st.Rules != nil || len(st.Held) != 0 || st.CanMake {
		t.Errorf("step carries rule detail: %+v", st)
	}
	if systems.ChoiceViewerIsDirector(spy.ctx) || systems.ChoiceViewerUser(spy.ctx) != "" {
		t.Error("the plan was read as someone other than a visitor")
	}
}

// termsSpy answers the rules words a system reads from its glossary.
type termsSpy struct {
	systems.CharacterChoiceService
	terms *systems.RulesTerms
}

func (s termsSpy) RulesTerms(context.Context, string) (*systems.RulesTerms, error) {
	return s.terms, nil
}

// The builder's words cross from the systems package to the entities plugin
// intact, and the served shape names only name, category and text.
func TestHeroTermsAdapterCopiesWords(t *testing.T) {
	spy := termsSpy{terms: &systems.RulesTerms{Present: true, Terms: map[string]systems.RulesTerm{
		"save-ends": {Name: "Save Ends", Category: "duration", Text: "Roll at end of turn."},
	}}}
	got, err := heroTermsAdapter{choices: spy}.HeroTerms(context.Background(), "camp")
	if err != nil {
		t.Fatal(err)
	}
	if !got.Present || len(got.Terms) != 1 || got.Terms["save-ends"].Name != "Save Ends" || got.Terms["save-ends"].Category != "duration" || got.Terms["save-ends"].Text != "Roll at end of turn." {
		t.Fatalf("terms = %+v", got)
	}
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `{"terms":{"save-ends":{"name":"Save Ends","category":"duration","text":"Roll at end of turn."}}}` {
		t.Errorf("wire = %s", raw)
	}
}

// shapedSpy answers a plan whose steps carry a system's declarations.
type shapedSpy struct{ systems.CharacterChoiceService }

func (shapedSpy) CreatorPlan(context.Context, string) (*systems.CreatorPlan, error) {
	return &systems.CreatorPlan{Hides: []string{"die_max"}, Steps: []systems.CreatorStep{{
		FieldKey: "subclass", Label: "Subclass", Needed: true, Parent: "class",
		Choices:   []systems.Choice{{Key: "fury--reaver", Name: "Reaver", Parent: "Fury"}},
		CountFrom: []systems.CreatorCount{{Step: "class", Property: "kits", Note: "kit_note"}},
		Levels: &systems.CreatorLevels{Max: 10, Stats: []systems.CreatorField{{Key: "might", Label: "Might"}},
			Known: map[string][]string{"perk": {"Arcane Trick"}}},
	}}}, nil
}

// The needed flag, the parent step, the counts and each entry's parent reach
// the creator for a player and for a visitor alike; none of it holds a secret.
func TestPlansCarryStepDeclarations(t *testing.T) {
	a := heroPlannerAdapter{choices: shapedSpy{}}
	player, err := a.HeroPlan(context.Background(), "camp", "u1", false)
	if err != nil {
		t.Fatal(err)
	}
	visitor, err := a.VisitorPlan(context.Background(), "camp")
	if err != nil {
		t.Fatal(err)
	}
	for name, plan := range map[string]*entities.HeroPlan{"player": player, "visitor": visitor} {
		st := plan.Steps[0]
		if !st.Needed || st.Parent != "class" || len(st.CountFrom) != 1 || st.CountFrom[0].Note != "kit_note" || st.Choices[0].Parent != "Fury" {
			t.Errorf("%s plan dropped a declaration: %+v", name, st)
		}
		if len(plan.Hides) != 1 || plan.Hides[0] != "die_max" {
			t.Errorf("%s plan would print what the system hides: %v", name, plan.Hides)
		}
	}
}

// The levels hint reaches the entry editor as the wire it reads; without it
// the editor never shows a class's level table. A visitor's plan has no
// editor, so it carries none.
func TestHeroPlanCarriesLevelsHint(t *testing.T) {
	a := heroPlannerAdapter{choices: shapedSpy{}}
	plan, err := a.HeroPlan(context.Background(), "camp", "u1", true)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(plan.Steps[0].Levels)
	if want := `{"max":10,"stats":[{"key":"might","label":"Might"}],"known":{"perk":["Arcane Trick"]}}`; string(raw) != want {
		t.Errorf("levels = %s, want %s", raw, want)
	}
	visitor, _ := a.VisitorPlan(context.Background(), "camp")
	if visitor.Steps[0].Levels != nil {
		t.Errorf("a visitor's plan carries levels: %+v", visitor.Steps[0].Levels)
	}
}

// A card border an entry names is lifted into the plan's look and taken out of
// the properties the plan carries, on a copy: the entry's own map is shared
// and cached, so it must come back untouched.
func TestHeroChoicesLiftLook(t *testing.T) {
	src := map[string]any{"card_border": "Fire", "card_colour": "#ABCDEF", "speed": 5.0}
	good := map[string]any{"card_border": "fire", "card_colour": "#ABCDEF", "speed": 5.0}
	noColour := map[string]any{"card_border": "vine"}
	colourOnly := map[string]any{"card_colour": "#112233", "size": "1M"}
	plain := map[string]any{"speed": 6.0}
	out := heroChoices(context.Background(), []systems.Choice{
		{Name: "Good", Properties: good}, {Name: "NoColour", Properties: noColour},
		{Name: "Unknown", Properties: src}, {Name: "ColourOnly", Properties: colourOnly}, {Name: "Plain", Properties: plain},
	})
	if l := out[0].Look; l == nil || l.Border != "fire" || l.Colour != "#abcdef" {
		t.Errorf("good entry's look = %+v", l)
	}
	if l := out[1].Look; l == nil || l.Border != "vine" || l.Colour != "#6fae4f" {
		t.Errorf("no colour should take the border's own: %+v", l)
	}
	for _, i := range []int{2, 3, 4} {
		if out[i].Look != nil {
			t.Errorf("%s should have no look: %+v", out[i].Name, out[i].Look)
		}
	}
	for i, c := range out {
		if _, has := c.Properties["card_border"]; has {
			t.Errorf("%s still carries card_border as a property", c.Name)
		}
		if _, has := c.Properties["card_colour"]; has {
			t.Errorf("%s still carries card_colour as a property", c.Name)
		}
		_ = i
	}
	if out[0].Properties["speed"] != 5.0 || out[3].Properties["size"] != "1M" {
		t.Error("other properties must stay")
	}
	if len(good) != 3 || good["card_border"] != "fire" || len(src) != 3 || len(colourOnly) != 2 || len(noColour) != 1 {
		t.Errorf("the entry's own map was changed: %v %v %v %v", good, src, colourOnly, noColour)
	}
	raw, _ := json.Marshal(out[0])
	if !json.Valid(raw) || !strings.Contains(string(raw), `"look":{"border":"fire","colour":"#abcdef"}`) {
		t.Errorf("look is not served as JSON: %s", raw)
	}
	raw, _ = json.Marshal(out[4])
	if strings.Contains(string(raw), `"look"`) {
		t.Errorf("a plain entry serves no look: %s", raw)
	}
}

type fakeHeroPlanner struct {
	plan     *entities.HeroPlan
	director bool
	unlimit  bool
}

func (f *fakeHeroPlanner) HeroPlan(ctx context.Context, _, _ string, director bool) (*entities.HeroPlan, error) {
	f.director, f.unlimit = director, entities.PlanUnlimited(ctx)
	return f.plan, nil
}

// The review's check reads the plan the creator draws, without the player
// limits for a Director only, and words what is off the list.
func TestHeroPickChecker(t *testing.T) {
	plan := &entities.HeroPlan{Steps: []entities.HeroStep{{FieldKey: "ancestry", Label: "Ancestry", Choices: []entities.HeroChoice{{Name: "Dwarf"}, {Name: "Elf"}}}}}
	tests := []struct {
		name     string
		director bool
	}{{"director", true}, {"player", false}}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := &fakeHeroPlanner{plan: plan}
			got := heroPickChecker{planner: p}.HeroPickWarnings(context.Background(), "c1", "u1", tc.director,
				map[string]any{"ancestry": "Dwarff"}, []string{"ancestry"})
			if len(got) != 1 || !strings.Contains(got[0], `Ancestry: "Dwarff" is not on the ancestry list. Closest on the campaign's list: Dwarf`) {
				t.Errorf("warnings = %q", got)
			}
			if p.director != tc.director || p.unlimit != tc.director {
				t.Errorf("director %v unlimited %v, want both %v", p.director, p.unlimit, tc.director)
			}
		})
	}
}

// A choice's name may reach the other players only when every reader of the
// campaign may see its entry, and never through what it belongs to.
func TestHeroPlanMarksWhatEveryoneMaySee(t *testing.T) {
	camp := systems.ChoiceSourceCampaign
	got := heroChoices(context.Background(), []systems.Choice{
		{Name: "Fury", Source: systems.ChoiceSourcePackage},
		{Name: "Mothfolk", Source: camp},
		{Name: "My draft", Source: camp, Mine: true, Status: "draft"},
		{Name: "Another draft", Source: camp, Status: "draft"},
		{Name: "Directors only", Source: camp, Visibility: systems.EntryVisibilityDirectors},
		{Name: "One hero's", Source: camp, Visibility: systems.EntryVisibilityCharacter, ForName: "Ash"},
		{Name: "Switched off", Source: camp, PlayersOff: true},
	})
	want := map[string]bool{"Fury": true, "Mothfolk": true}
	for _, c := range got {
		if c.Everyone != want[c.Name] {
			t.Errorf("%s: everyone = %v, want %v", c.Name, c.Everyone, want[c.Name])
		}
	}

	steps := []entities.HeroStep{
		{FieldKey: "class", Choices: []entities.HeroChoice{{Name: "Fury", Everyone: true}, {Name: "Hollow King"}}},
		{FieldKey: "subclass", Parent: "class", Choices: []entities.HeroChoice{
			{Name: "Reaver", Parent: "fury", Everyone: true}, {Name: "Crown Eater", Parent: "hollow king", Everyone: true},
		}},
	}
	keepInsidePrivate(steps)
	if sub := steps[1].Choices; !sub[0].Everyone || sub[1].Everyone {
		t.Errorf("subclasses: %+v", sub)
	}
}
