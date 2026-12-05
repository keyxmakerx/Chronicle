package dmscreen

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

// Fixes to the player's story found in review: a hero already at the level,
// lists the sheet keeps as plain text, stats the sheet does not hold, skill
// words, and the shape abilities are written in.

func TestSupersededLevelUp(t *testing.T) {
	ctx := context.Background()
	t.Run("the story says so and the row is withdrawn", func(t *testing.T) {
		r := newStoryRig(false, classRow())
		r.sheet.hero.Fields["level"] = float64(4)
		_, err := r.svc.LevelUpStory(ctx, "c1", pat, "lu1")
		if status(err) != http.StatusConflict || !strings.Contains(err.Error(), "Already at level 4") {
			t.Fatalf("err = %v", err)
		}
		if !reflect.DeepEqual(r.repo.settled, []string{"open>withdrawn"}) {
			t.Errorf("settled = %v", r.repo.settled)
		}
		// Asked again, the row is simply not open.
		if _, err := r.svc.LevelUpStory(ctx, "c1", pat, "lu1"); status(err) != http.StatusNotFound {
			t.Errorf("second ask = %v", err)
		}
	})
	t.Run("the card shows nothing and clears the row", func(t *testing.T) {
		r := newStoryRig(false, classRow())
		r.sheet.hero.Fields["level"] = "Level 5"
		card, err := r.svc.LevelUpCard(ctx, "c1", pat, "h1")
		if err != nil || card != nil {
			t.Fatalf("card = %+v %v", card, err)
		}
		if !reflect.DeepEqual(r.repo.settled, []string{"open>withdrawn"}) {
			t.Errorf("settled = %v", r.repo.settled)
		}
	})
	t.Run("a waiting row is cleared too", func(t *testing.T) {
		r := newStoryRig(true, classRow())
		r.repo.rec.Status = LevelUpWaiting
		r.sheet.hero.Fields["level"] = float64(4)
		if card, _ := r.svc.LevelUpCard(ctx, "c1", pat, "h1"); card != nil {
			t.Errorf("card = %+v", card)
		}
		if !reflect.DeepEqual(r.repo.settled, []string{"waiting>withdrawn"}) {
			t.Errorf("settled = %v", r.repo.settled)
		}
	})
	t.Run("a pick says so and writes nothing", func(t *testing.T) {
		r := newStoryRig(false, classRow())
		r.sheet.hero.Fields["level"] = float64(7)
		_, err := r.svc.PickLevelUp(ctx, "c1", pat, "lu1", goodPicks())
		if status(err) != http.StatusConflict || len(r.sheet.patches) != 0 || !strings.Contains(err.Error(), "Already at level 7") {
			t.Errorf("err = %v patches %v", err, r.sheet.patches)
		}
		if !reflect.DeepEqual(r.repo.settled, []string{"open>withdrawn"}) {
			t.Errorf("settled = %v", r.repo.settled)
		}
	})
	t.Run("a hero below the level or with none set is left alone", func(t *testing.T) {
		for _, lv := range []any{float64(3), nil, "no idea"} {
			r := newStoryRig(false, classRow())
			r.sheet.hero.Fields["level"] = lv
			if _, err := r.svc.LevelUpStory(ctx, "c1", pat, "lu1"); err != nil {
				t.Errorf("level %v: %v", lv, err)
			}
			if card, _ := r.svc.LevelUpCard(ctx, "c1", pat, "h1"); card == nil || len(r.repo.settled) != 0 {
				t.Errorf("level %v: card %+v settled %v", lv, card, r.repo.settled)
			}
		}
	})
}

func TestHeldMessage(t *testing.T) {
	tests := []struct {
		side string
		want string
	}{
		{"foundry", "This level-up is open in Foundry right now."},
		{"", "This level-up is open somewhere else right now."},
		{"chronicle", "This level-up is open somewhere else right now."},
	}
	for _, tt := range tests {
		t.Run(tt.side, func(t *testing.T) {
			r := newStoryRig(false, classRow())
			r.hold.held, r.hold.heldSide = true, tt.side
			_, err := r.svc.PickLevelUp(context.Background(), "c1", pat, "lu1", goodPicks())
			if status(err) != http.StatusConflict || err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestMergeListReadsWhatTheSheetReads(t *testing.T) {
	tests := []struct {
		name    string
		cur     any
		add     []any
		want    string
		changed bool
		wantErr bool
	}{
		{"plain comma text", "Caelian, Variac", []any{"Vaslorian"}, `["Caelian","Variac","Vaslorian"]`, true, false},
		{"semicolons too", "Caelian; Variac", []any{"Variac", "Hyrallic"}, `["Caelian","Variac","Hyrallic"]`, true, false},
		{"plain text with nothing new is not rewritten", "Caelian, Variac", []any{"variac"}, `["Caelian","Variac"]`, false, false},
		{"a JSON list", `["Caelian"]`, []any{"Variac"}, `["Caelian","Variac"]`, true, false},
		{"an array", []any{"Caelian"}, []any{"Variac"}, `["Caelian","Variac"]`, true, false},
		{"empty text", "  ", []any{"Variac"}, `["Variac"]`, true, false},
		{"missing", nil, []any{"Variac"}, `["Variac"]`, true, false},
		{"broken JSON is refused", `["Caelian", `, []any{"Variac"}, "", false, true},
		{"JSON that is not a list is refused", `{"a":1}`, []any{"Variac"}, "", false, true},
		{"a number is refused", float64(3), []any{"Variac"}, "", false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, changed, err := mergeList(tt.cur, tt.add, itemName)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v", err)
			}
			if err == nil && (got != tt.want || changed != tt.changed) {
				t.Errorf("got %q %v, want %q %v", got, changed, tt.want, tt.changed)
			}
		})
	}
}

func TestPickLevelUpRefusesAnUnreadableList(t *testing.T) {
	r := newStoryRig(false, classRow())
	r.sheet.hero.Fields["skills_json"] = `["Climb", `
	_, err := r.svc.PickLevelUp(context.Background(), "c1", pat, "lu1", goodPicks())
	if status(err) != http.StatusConflict || !strings.Contains(err.Error(), "skills") {
		t.Fatalf("err = %v", err)
	}
	// Nothing moves: not the row, not the sheet.
	if len(r.repo.settled) != 0 || len(r.sheet.patches) != 0 || r.repo.rec.Status != LevelUpOpen {
		t.Errorf("settled %v patches %v", r.repo.settled, r.sheet.patches)
	}
}

func TestPickLevelUpKeepsPlainTextLanguages(t *testing.T) {
	row := &LevelRow{Level: 4, Asks: []LevelAsk{{ID: "l1", Kind: "language", Count: 1, From: []string{"Vaslorian", "Variac"}}}}
	r := newStoryRig(false, row)
	r.sheet.hero.Fields["languages_json"] = "Caelian, Variac"
	if _, err := r.svc.PickLevelUp(context.Background(), "c1", pat, "lu1", LevelUpPicksInput{Asks: map[string][]string{"l1": {"Vaslorian"}}}); err != nil {
		t.Fatal(err)
	}
	if got := r.sheet.patches[0]["languages_json"]; got != `["Caelian","Variac","Vaslorian"]` {
		t.Errorf("languages_json = %v", got)
	}
}

func TestIncreaseNeedsANumberOnTheSheet(t *testing.T) {
	row := &LevelRow{Level: 4, Gives: []LevelGive{
		{Kind: "increase", Stat: "stamina", Amount: 9},
		{Kind: "increase", Stat: "might", Amount: 1},
		{Kind: "increase", Stat: "recoveries", Amount: 2},
	}}
	hero := &LevelUpHero{Fields: map[string]any{"might": float64(2), "recoveries": "lots"}}
	p, err := buildPatch(4, row, hero, &LevelUpPicks{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"level": 4, "might": float64(3)}
	if !reflect.DeepEqual(p, want) {
		t.Errorf("patch = %v, want %v: a stat the sheet does not hold as a number is never made up", p, want)
	}
}

func TestSkillWords(t *testing.T) {
	ids := []string{"pickLock", "handleAnimals", "climb"}
	row := func(words ...string) *LevelRow {
		return &LevelRow{Level: 4, Asks: []LevelAsk{{ID: "s", Kind: "skill", Count: len(words), From: words}}}
	}
	tests := []struct {
		name  string
		cur   any
		words []string
		ids   []string
		want  string
	}{
		{"a table word becomes the id", `["climb"]`, []string{"Pick Lock"}, ids, `["climb","pickLock"]`},
		{"case and spaces do not matter", nil, []string{"handle animals", "CLIMB"}, ids, `["handleAnimals","climb"]`},
		{"already known under its id", `["pickLock"]`, []string{"Pick lock"}, ids, ""},
		{"an unknown word stays as typed", nil, []string{"Basket Weaving"}, ids, `["Basket Weaving"]`},
		{"no list: only dedupe on space and case", `["Pick Lock"]`, []string{"pick lock", "Hide"}, nil, `["Pick Lock","Hide"]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hero := &LevelUpHero{Fields: map[string]any{"skills_json": tt.cur}}
			picks := &LevelUpPicks{Asks: map[string][]string{"s": tt.words}}
			p, err := buildPatch(4, row(tt.words...), hero, picks, tt.ids)
			if err != nil {
				t.Fatal(err)
			}
			got, has := p["skills_json"]
			if tt.want == "" {
				if has {
					t.Errorf("skills_json = %v, want it left alone", got)
				}
				return
			}
			if got != tt.want {
				t.Errorf("skills_json = %v, want %v", got, tt.want)
			}
		})
	}
}

// The sheet reads Foundry's ability keys, not the table entry's.
func TestSheetAbility(t *testing.T) {
	tests := []struct {
		name string
		in   map[string]any
		want map[string]any
	}{
		{"a full ability", map[string]any{
			"name": "Thunderhead", "flavor": "Wind howls.", "type": "Signature", "action_type": "Main action",
			"cost": float64(0), "keywords": []any{"Melee", "Weapon"}, "distance": "Melee 1", "target": "1 creature or object",
			"trigger": "", "power_roll": "Might or Agility", "tier1": "3 damage", "tier2": "5 damage", "tier3": "7 damage; push 2",
			"effect": "You shift 1.",
		}, map[string]any{
			"name": "Thunderhead", "story": "Wind howls.", "category": "signature", "type": "main",
			"keywords": []string{"melee", "weapon"}, "distanceType": "melee", "distance": 1, "targetCustom": "1 creature or object",
			"powerRollChars": []string{"might", "agility"},
			"effects": []map[string]any{
				{"description": "<p>11 or less: 3 damage</p>", "before": false, "sort": 1},
				{"description": "<p>12 to 16: 5 damage</p>", "before": false, "sort": 2},
				{"description": "<p>17 or more: 7 damage; push 2</p>", "before": false, "sort": 3},
				{"description": "<p>You shift 1.</p>", "before": false, "sort": 4},
			},
		}},
		{"a triggered heroic one with a cost", map[string]any{
			"name": "Last Stand", "type": "heroic", "action_type": "Free triggered action", "cost": "5 Wrath",
			"trigger": "You take damage.", "distance": "Self", "effect": "<b>Hold</b>", "special": "Once a fight.",
		}, map[string]any{
			"name": "Last Stand", "category": "heroic", "type": "freeTriggered", "cost": 5, "trigger": "You take damage.",
			"distanceType": "self",
			"effects": []map[string]any{
				{"description": "<p>&lt;b&gt;Hold&lt;/b&gt;</p>", "before": false, "sort": 1},
				{"description": "<p>Special: Once a fight.</p>", "before": false, "sort": 2},
			},
		}},
		{"shapes that cannot be mapped are left out", map[string]any{
			"name": "Odd", "type": "Mystery", "action_type": "No action", "cost": "two", "keywords": []any{"Area Effect", "Magic"},
			"distance": "a long way", "power_roll": "+3", "target": "  ",
		}, map[string]any{"name": "Odd", "keywords": []string{"magic"}}},
		{"an area", map[string]any{"name": "Boom", "distance": "3 burst"}, map[string]any{"name": "Boom", "distanceType": "burst", "distance": 3}},
		{"two ranges", map[string]any{"name": "Reach", "distance": "Melee 1 or ranged 5"},
			map[string]any{"name": "Reach", "distanceType": "meleeRanged", "distance": 1, "distanceSecondary": 5}},
		{"a whole-number cost", map[string]any{"name": "Pay", "cost": float64(3)}, map[string]any{"name": "Pay", "cost": 3}},
		{"no name is nothing", map[string]any{"type": "Signature"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := sheetAbility(tt.in)
			if !reflect.DeepEqual(got, tt.want) {
				g, _ := json.Marshal(got)
				w, _ := json.Marshal(tt.want)
				t.Errorf("got  %s\nwant %s", g, w)
			}
		})
	}
}

// Abilities reach the sheet in the sheet's own shape, whatever the table held.
func TestPickLevelUpWritesAbilitiesInTheSheetShape(t *testing.T) {
	r := newStoryRig(false, classRow())
	r.sheet.hero.Fields["abilities_json"] = `[{"name":"Existing","type":"main"}]`
	if _, err := r.svc.PickLevelUp(context.Background(), "c1", pat, "lu1", goodPicks()); err != nil {
		t.Fatal(err)
	}
	var got []map[string]any
	if err := json.Unmarshal([]byte(r.sheet.patches[0]["abilities_json"].(string)), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0]["name"] != "Existing" || got[1]["name"] != "Thunderhead" {
		t.Fatalf("abilities = %v", got)
	}
	// "Ranged 10" in the table became the keys the sheet draws a distance from.
	if got[1]["distanceType"] != "ranged" || got[1]["distance"] != float64(10) || got[1]["distance"] == "Ranged 10" {
		t.Errorf("distance keys = %v", got[1])
	}
}
