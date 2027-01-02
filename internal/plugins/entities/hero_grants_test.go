package entities

import (
	"encoding/json"
	"testing"
)

// grantPlan is a class step whose entry gives Lead outright and asks two
// skills from three, and a culture-part step under a build-your-own culture
// whose aspect asks one.
func grantPlan() *HeroPlan {
	opt := func(names ...string) []any {
		var out []any
		for _, n := range names {
			out = append(out, map[string]any{"name": n, "value": "v" + n})
		}
		return out
	}
	g := &HeroGrants{Property: "skill_grants", Field: "skills_json"}
	return &HeroPlan{Steps: []HeroStep{
		{FieldKey: "class", Grants: g, Choices: []HeroChoice{{Name: "Tactician", Properties: map[string]any{"skill_grants": []any{
			map[string]any{"label": "Tactician", "gives": opt("Lead")},
			map[string]any{"label": "Tactician", "count": float64(2), "options": opt("Brag", "Lie", "Sneak")},
		}}}}},
		{FieldKey: "culture", Choices: []HeroChoice{{Name: "Build your own culture"}}},
		{FieldKey: "culture_organization", Parent: "culture", Grants: g, Choices: []HeroChoice{{Name: "Communal organization", Parent: "Build your own culture",
			Properties: map[string]any{"skill_grants": []any{map[string]any{"label": "Communal organization", "count": float64(1), "options": opt("Lift", "Jump")}}}}}},
	}}
}

func skillsOf(t *testing.T, fields map[string]any) []string {
	t.Helper()
	var out []string
	if s, _ := fields["skills_json"].(string); s != "" {
		if err := json.Unmarshal([]byte(s), &out); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func TestAddHeroGrants(t *testing.T) {
	picks := map[string]HeroPick{"class": {Name: "Tactician"}, "culture": {Name: "Build your own culture"}, "culture_organization": {Name: "Communal organization"}}
	tests := []struct {
		name    string
		answers map[string][]string
		have    string
		want    []string
		wantErr bool
	}{
		{name: "given skills land without answers", want: []string{"vLead"}},
		{name: "answers land after what the hero holds, once each", have: `["vLie"]`,
			answers: map[string][]string{"grant:class:0": {"Brag", "Lie"}, "grant:culture_organization:0": {"jump"}},
			want:    []string{"vLie", "vLead", "vBrag", "vJump"}},
		{name: "fewer than it gives", answers: map[string][]string{"grant:class:0": {"Brag"}}, want: []string{"vLead", "vBrag"}},
		{name: "too many", answers: map[string][]string{"grant:class:0": {"Brag", "Lie", "Jump"}}, wantErr: true},
		{name: "the same skill twice", answers: map[string][]string{"grant:class:0": {"Brag", "brag"}}, wantErr: true},
		{name: "a skill the choice does not offer", answers: map[string][]string{"grant:class:0": {"Brag", "Lift"}}, wantErr: true},
		{name: "an id that names no choice", answers: map[string][]string{"grant:class:1": {"Brag", "Lie"}}, wantErr: true},
		{name: "an id for a field with no grants", answers: map[string][]string{"grant:culture:0": {"Lift"}}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fields := map[string]any{}
			if tt.have != "" {
				fields["skills_json"] = tt.have
			}
			err := addHeroGrants(grantPlan(), picks, tt.answers, fields)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			got := skillsOf(t, fields)
			if len(got) != len(tt.want) {
				t.Fatalf("skills = %v, want %v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("skills = %v, want %v", got, tt.want)
				}
			}
		})
	}
}

func TestAddHeroGrantsAskFirstGivesNothing(t *testing.T) {
	plan := grantPlan()
	plan.Steps[0].Choices[0].State = HeroChoiceStateAskFirst
	fields := map[string]any{}
	answers := map[string][]string{"grant:class:0": {"Brag", "Lie"}}
	if err := addHeroGrants(plan, map[string]HeroPick{"class": {Name: "Tactician"}}, answers, fields); err != nil {
		t.Fatal(err)
	}
	if got := skillsOf(t, fields); len(got) != 0 {
		t.Fatalf("an entry waiting on a Director gave %v", got)
	}
}

func TestAddHeroGrantsBoundsAnswers(t *testing.T) {
	answers := map[string][]string{}
	for i := 0; i <= maxGrantPicks; i++ {
		answers["grant:x:"+string(rune('a'+i%26))+string(rune('a'+i/26))] = nil
	}
	if err := addHeroGrants(grantPlan(), nil, answers, map[string]any{}); err == nil {
		t.Fatal("too many answers were accepted")
	}
}

func TestAddHeroGrantsKinds(t *testing.T) {
	g := &HeroGrants{Property: "pick_grants", Field: "skills_json", Fields: map[string]string{"language": "languages_json", "ability": "abilities_json"}}
	plan := &HeroPlan{Steps: []HeroStep{{FieldKey: "class", Grants: g, Choices: []HeroChoice{{Name: "Censor", Properties: map[string]any{"pick_grants": []any{
		map[string]any{"label": "Censor", "kind": "language", "gives": []any{map[string]any{"name": "Caelian", "value": "Caelian"}}},
		map[string]any{"label": "Censor", "kind": "ability", "count": float64(1), "options": []any{map[string]any{"name": "Halt Miscreant!"}, map[string]any{"name": "Back Blasphemer!"}}},
		map[string]any{"label": "Censor", "kind": "perk", "count": float64(1), "options": []any{map[string]any{"name": "Lucky Dog"}}},
	}}}}}}}
	picks := map[string]HeroPick{"class": {Name: "Censor"}}
	fields := map[string]any{"abilities_json": `[{"name":"Judgment","category":"signature"}]`}
	if err := addHeroGrants(plan, picks, map[string][]string{"grant:class:0": {"Halt Miscreant!"}}, fields); err != nil {
		t.Fatal(err)
	}
	if got := fields["languages_json"]; got != `["Caelian"]` {
		t.Fatalf("languages = %v", got)
	}
	if got := fields["abilities_json"]; got != `[{"category":"signature","name":"Judgment"},{"name":"Halt Miscreant!"}]` {
		t.Fatalf("abilities = %v", got)
	}
	if _, ok := fields["perks_json"]; ok {
		t.Fatal("a kind the hint names no field for was written")
	}
	// The perk choice has no field, so it is not numbered: grant:class:1 names nothing.
	if err := addHeroGrants(plan, picks, map[string][]string{"grant:class:1": {"Lucky Dog"}}, map[string]any{}); err == nil {
		t.Fatal("an answer to a choice that is never asked was accepted")
	}
}
