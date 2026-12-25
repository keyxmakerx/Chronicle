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

func raiseRow() *LevelRow {
	ask := func(id string) LevelAsk {
		return LevelAsk{ID: id, Kind: "raise", Count: 1, Amount: 1, Max: 20, From: []string{"Grit", "Brawn"}, Stats: []string{"grit", "brawn"}}
	}
	return &LevelRow{
		Gives: []LevelGive{{Kind: "increase", Stat: "hp", Amount: 7}},
		Asks: []LevelAsk{ask("a"), ask("b"), {ID: "pick-path", Kind: "pick", Count: 1, Field: "path", Options: []LevelOption{
			{Name: "Stone", Gives: []LevelGive{{Kind: "feature", Name: "Rooted", Level: 3}, {Kind: "increase", Stat: "hp", Amount: 3}}}}}},
		Follows: []LevelFollow{
			{Field: "hp", Of: "grit", Moves: func(was, total, _ int) int { return 4 * (total/2 - was/2) }},
			{Field: "hp_now", Of: "hp", Moves: func(was, total, _ int) int { return total - was }},
		},
	}
}

// The numbers that follow a chosen score move once everything else has.
func TestChosenRaisesMoveWhatFollows(t *testing.T) {
	hero := &LevelUpHero{Fields: map[string]any{"grit": float64(14), "brawn": float64(19), "hp": float64(30), "hp_now": float64(20)}}
	in := func(a, b string) LevelUpPicksInput {
		return LevelUpPicksInput{Asks: map[string][]string{"a": {a}, "b": {b}, "pick-path": {"Stone"}}}
	}
	row := raiseRow()
	picks, err := validatePicks(row, nil, in("Grit", "Grit"))
	if err != nil {
		t.Fatal(err)
	}
	if err := checkRaises(row, hero, picks); err != nil {
		t.Fatal(err)
	}
	patch, err := buildPatch(4, row, hero, picks, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	// 30, the level's 7, the path's 3, and 4 levels of one more.
	if patch["grit"] != float64(16) || patch["hp"] != float64(44) || patch["path"] != "Stone" {
		t.Errorf("patch = %v", patch)
	}
	if got := patch["features_json"]; got != `[{"level":3,"name":"Rooted"}]` {
		t.Errorf("features = %v", got)
	}
	picks, err = validatePicks(row, nil, in("Brawn", "Brawn"))
	if err != nil {
		t.Fatal(err)
	}
	if err := checkRaises(row, hero, picks); err == nil || !strings.Contains(err.Error(), "past 20") {
		t.Errorf("a score past its most: %v", err)
	}
	bad := in("Grit", "Brawn")
	bad.Asks["pick-path"] = []string{"Air"}
	if _, err := validatePicks(row, nil, bad); err == nil {
		t.Error("a path that is not on offer was accepted")
	}
}

// Armor Class without armor follows its scores and a path that changes how it
// is worked out, but only while the sheet holds exactly that total.
func TestLevelSumsFollowTheSheet(t *testing.T) {
	guard := func(f map[string]any) (int, bool) {
		dex, ok := sheetNumber(f["dex"])
		cha, _ := sheetNumber(f["cha"])
		total := 10 + int(dex-10)/2
		if f["path"] == "Draconic" {
			total += int(cha-10) / 2
		}
		return total, ok
	}
	row := &LevelRow{
		Asks: []LevelAsk{
			{ID: "path", Kind: "pick", Field: "path", Count: 1, Options: []LevelOption{{Name: "Draconic"}, {Name: "Wild"}}},
			{ID: "up", Kind: "raise", Count: 1, Amount: 2, From: []string{"Dex", "Cha"}, Stats: []string{"dex", "cha"}},
		},
		Sums: []LevelSum{{Fields: []string{"ac"}, Total: guard}},
	}
	for name, tc := range map[string]struct {
		ac       any
		path, up string
		dex      any
		want     any
	}{
		"a raise without armor":     {float64(12), "Wild", "Dex", float64(14), float64(13)},
		"a raise in worn armor":     {float64(16), "Wild", "Dex", float64(14), nil},
		"a path without armor":      {float64(12), "Draconic", "Cha", float64(14), float64(16)},
		"a path in worn armor":      {float64(15), "Draconic", "Cha", float64(14), nil},
		"a raise that moves none":   {float64(12), "Wild", "Cha", float64(14), nil},
		"no number on the sheet":    {nil, "Wild", "Dex", float64(14), nil},
		"no score to work out from": {float64(12), "Wild", "Dex", nil, nil},
	} {
		t.Run(name, func(t *testing.T) {
			hero := &LevelUpHero{Fields: map[string]any{"ac": tc.ac, "dex": tc.dex, "cha": float64(16)}}
			patch, err := buildPatch(4, row, hero, &LevelUpPicks{Asks: map[string][]string{"path": {tc.path}, "up": {tc.up}}}, nil, nil)
			if err != nil || patch["ac"] != tc.want {
				t.Errorf("ac = %v %v, want %v", patch["ac"], err, tc.want)
			}
		})
	}
	if _, err := buildPatch(4, row, &LevelUpHero{}, &LevelUpPicks{}, nil, nil); err != nil {
		t.Errorf("a hero with no fields: %v", err)
	}
}
