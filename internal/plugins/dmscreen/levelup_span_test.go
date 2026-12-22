package dmscreen

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

// spanTable answers each level with its own row, and raises hp by a tenth of
// what it already is, so a level read out of order shows.
type spanTable struct{ asked []int }

func (f *spanTable) Row(_ context.Context, _ string, h LevelUpHero, _ string, level int) (*LevelRow, error) {
	f.asked = append(f.asked, level)
	hp, _ := sheetNumber(h.Fields["hp"])
	return &LevelRow{Level: level,
		Gives: []LevelGive{
			{Kind: "increase", Stat: "hp", Amount: int(hp) / 10},
			{Kind: "increase", Stat: "half", Amount: 1, Quiet: true},
			{Kind: "feature", Name: map[int]string{4: "Fourth", 5: "Fifth"}[level], Level: level},
		},
		Asks: []LevelAsk{{ID: "a1", Kind: "raise", Count: 1, Amount: 1, From: []string{"Might", "Wits"}, Stats: []string{"might", "wits"}}},
	}, nil
}

// A level-up of two levels gives both, and each level's choice is its own.
func TestLevelUpSpansLevels(t *testing.T) {
	for _, check := range []bool{false, true} {
		r := newStoryRig(check, nil)
		table := &spanTable{}
		r.repo.rec.To = 5
		r.sheet.hero.Fields["hp"], r.sheet.hero.Fields["half"], r.sheet.hero.Fields["wits"] = float64(100), float64(50), float64(0)
		svc := NewService(Sources{LevelUps: r.repo, LevelUpSettings: &fakeLevelUpSettings{}, LevelUpSheet: r.sheet, LevelTable: table, LevelUpHold: r.hold})

		st, err := svc.LevelUpStory(context.Background(), "c1", pat, "lu1")
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(table.asked, []int{4, 5}) {
			t.Fatalf("levels read = %v", table.asked)
		}
		var asks []string
		for _, c := range st.Cards {
			if c.Kind == CardAsk {
				asks = append(asks, c.Ask.ID)
			}
			if c.Kind == CardNumbers && !reflect.DeepEqual(c.Numbers, []StoryNumber{{Label: "Hp", Amount: 21, Before: "100", After: "121"}}) {
				t.Errorf("numbers = %+v", c.Numbers)
			}
		}
		if !reflect.DeepEqual(asks, []string{"a1", "a1-5"}) {
			t.Fatalf("asks = %v", asks)
		}

		in := LevelUpPicksInput{Asks: map[string][]string{"a1": {"Might"}, "a1-5": {"Wits"}}}
		if _, err := svc.PickLevelUp(context.Background(), "c1", pat, "lu1", LevelUpPicksInput{Asks: map[string][]string{"a1": {"Might"}}}); err == nil {
			t.Error("a skipped level's choice was not asked for")
		}
		if _, err := svc.PickLevelUp(context.Background(), "c1", pat, "lu1", in); err != nil {
			t.Fatal(err)
		}
		if check {
			if len(r.sheet.patches) != 0 {
				t.Fatal("written before the Director allowed it")
			}
			if err := svc.AllowLevelUp(context.Background(), "c1", Viewer{UserID: "dm", Role: 3}, "lu1"); err != nil {
				t.Fatal(err)
			}
		}
		p := r.sheet.patches[0]
		if p["level"] != 5 || p["hp"] != float64(121) || p["half"] != float64(52) || p["might"] != float64(3) || p["wits"] != float64(1) {
			t.Errorf("patch = %v", p)
		}
		if got, _ := p["features_json"].(string); !strings.Contains(got, "Fourth") || !strings.Contains(got, "Fifth") {
			t.Errorf("features = %v", p["features_json"])
		}
	}
}

// With no level on the sheet there is no telling what was skipped.
func TestLevelUpNoLevelOnSheet(t *testing.T) {
	r := newStoryRig(false, nil)
	table := &spanTable{}
	r.repo.rec.To = 5
	delete(r.sheet.hero.Fields, "level")
	svc := NewService(Sources{LevelUps: r.repo, LevelUpSettings: &fakeLevelUpSettings{}, LevelUpSheet: r.sheet, LevelTable: table, LevelUpHold: r.hold})
	if _, err := svc.LevelUpStory(context.Background(), "c1", pat, "lu1"); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(table.asked, []int{5}) {
		t.Errorf("levels read = %v", table.asked)
	}
}
