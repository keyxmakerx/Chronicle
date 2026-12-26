package dmscreen

import (
	"os"
	"strings"
	"testing"
)

func perkAsk(id string) LevelAsk {
	return LevelAsk{ID: id, Kind: "perk", Count: 1, Distinct: true, From: []string{"Brawny", "Sly"},
		Options: []LevelOption{{Name: "Brawny", Description: "Strong.", Group: "Craft"}, {Name: "Sly", Group: "Intrigue"}}}
}

func TestDistinctPicks(t *testing.T) {
	row := &LevelRow{Asks: []LevelAsk{perkAsk("a"), perkAsk("b")}}
	in := func(a, b string) LevelUpPicksInput {
		return LevelUpPicksInput{Asks: map[string][]string{"a": {a}, "b": {b}}}
	}
	if _, err := validatePicks(row, nil, in("Brawny", "Brawny")); err == nil {
		t.Error("the same perk twice was accepted")
	}
	if _, err := validatePicks(row, nil, in("Brawny", "Sly")); err != nil {
		t.Errorf("two perks refused: %v", err)
	}
}

func TestPrintedPicksReachTheSheet(t *testing.T) {
	row := &LevelRow{
		Gives: []LevelGive{{Kind: "ability", Name: "Roar", Printed: true, Ability: map[string]any{"name": "Roar", "effect": "Loud."}}},
		Asks: []LevelAsk{
			{ID: "ab", Kind: "ability", Count: 1, Options: []LevelOption{{Name: "Smash", Printed: true, Ability: map[string]any{"name": "Smash", "tier1": "3"}}}},
			{ID: "ward", Kind: "feature", Count: 1, Options: []LevelOption{{Name: "Thick Hide", Description: "Tough.", Gives: []LevelGive{
				{Kind: "increase", Stat: "hp", Amount: 3}, {Kind: "ability", Name: "Brace", Printed: true}}}}},
		},
	}
	hero := &LevelUpHero{Fields: map[string]any{"hp": float64(20), "abilities_json": `[{"name":"Old"}]`}}
	picks := &LevelUpPicks{Asks: map[string][]string{"ab": {"Smash"}, "ward": {"Thick Hide"}}}
	patch, err := buildPatch(3, row, hero, picks, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := patch["abilities_json"]; got != `[{"name":"Old"},{"name":"Roar"},{"name":"Smash"},{"name":"Brace"}]` {
		t.Errorf("abilities = %v", got)
	}
	if patch["hp"] != float64(23) {
		t.Errorf("hp = %v, want 23", patch["hp"])
	}
}

func TestStoryAskGroups(t *testing.T) {
	st := &LevelUpStory{HeroName: "Wren", To: 4, Cards: []StoryCard{{Kind: CardAsk, Ask: storyAsk(perkAsk("a"), 1, 1)}}}
	var b strings.Builder
	if err := levelUpStoryBody("c1", st, "/back").Render(t.Context(), &b); err != nil {
		t.Fatal(err)
	}
	html := b.String()
	for _, want := range []string{`data-distinct="perk"`, `<h2 class="lus-group">Craft</h2>`, `<h2 class="lus-group">Intrigue</h2>`, "Strong."} {
		if !strings.Contains(html, want) {
			t.Errorf("story lacks %s", want)
		}
	}
	if strings.Contains(html, "data-long") {
		t.Error("two options are not a long list")
	}
}

// TestDumpLevelUpDistinctForBrowser writes a story of two choices that may not
// repeat each other to $DMS_STORY_DISTINCT_OUT, for the browser test.
func TestDumpLevelUpDistinctForBrowser(t *testing.T) {
	out := os.Getenv("DMS_STORY_DISTINCT_OUT")
	if out == "" {
		t.Skip("DMS_STORY_DISTINCT_OUT not set")
	}
	st := &LevelUpStory{ID: "lu1", HeroName: "Wren", To: 4, Cards: []StoryCard{
		{Kind: CardAsk, Ask: storyAsk(perkAsk("a"), 1, 2)}, {Kind: CardAsk, Ask: storyAsk(perkAsk("b"), 2, 2)}, {Kind: CardFinish}}}
	var b strings.Builder
	if err := levelUpStoryBody("c1", st, "/campaigns/c1/entities/h1").Render(t.Context(), &b); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}
