package rolls

import (
	"context"
	"reflect"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/systems"
)

var testPair = &systems.PairRoll{
	Dice: "2d12", When: "fate",
	First:  systems.PairDie{Key: "light", Label: "Light die", Outcome: "With light"},
	Second: systems.PairDie{Key: "shadow", Label: "Shadow die", Outcome: "With shadow"},
	Match:  &systems.PairMatch{Outcome: "Balance", Crit: true},
}

// pairSource is a system with the pair roll above and the default crits.
type pairSource struct{}

func (pairSource) CritRules(context.Context, string) []systems.CritRule {
	return systems.DefaultCritRules()
}
func (pairSource) PairRoll(context.Context, string) *systems.PairRoll { return testPair }

// rollsOf makes the service roll these values in turn.
func rollsOf(vals ...int) func(int) int {
	i := -1
	return func(int) int { i++; return vals[i] }
}

func TestTablePairRoll(t *testing.T) {
	tag := []string{"fate"}
	tests := []struct {
		name, formula string
		tags          []string
		rolls         []int
		want          []Die
		mod, total    int
		outcome       string
	}{
		{"first die higher", "2d12+2", tag, []int{9, 4},
			[]Die{{Sides: 12, Value: 9, Role: "light"}, {Sides: 12, Value: 4, Role: "shadow"}}, 2, 15, "With light"},
		{"second die higher", "2d12", tag, []int{4, 9},
			[]Die{{Sides: 12, Value: 4, Role: "light"}, {Sides: 12, Value: 9, Role: "shadow"}}, 0, 13, "With shadow"},
		{"equal dice", "2d12", tag, []int{3, 3},
			[]Die{{Sides: 12, Value: 3, Role: "light", Crit: CritSucc}, {Sides: 12, Value: 3, Role: "shadow", Crit: CritSucc}}, 0, 6, "Balance"},
		{"a bigger first die is no natural 20 crit", "1d20+1d12", tag, []int{20, 5},
			[]Die{{Sides: 20, Value: 20, Role: "light"}, {Sides: 12, Value: 5, Role: "shadow"}}, 0, 25, "With light"},
		{"a die taken away", "2d12-1d6+1", tag, []int{8, 5, 4},
			[]Die{{Sides: 12, Value: 8, Role: "light"}, {Sides: 12, Value: 5, Role: "shadow"}, {Sides: 6, Value: 4, Minus: true}}, -7, 10, "With light"},
		{"a third d12 has no role", "3d12", tag, []int{2, 6, 6},
			[]Die{{Sides: 12, Value: 2, Role: "light"}, {Sides: 12, Value: 6, Role: "shadow"}, {Sides: 12, Value: 6}}, 0, 14, "With shadow"},
		{"no tag is an ordinary roll", "2d12", nil, []int{3, 3},
			[]Die{{Sides: 12, Value: 3}, {Sides: 12, Value: 3}}, 0, 6, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, _, _ := newTestService()
			s.crits, s.roll = pairSource{}, rollsOf(tt.rolls...)
			v, err := s.Table(context.Background(), "c1", player, TableInput{Formula: tt.formula, CritTags: tt.tags})
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(v.Dice, tt.want) || *v.Modifier != tt.mod || *v.Total != tt.total || v.Outcome != tt.outcome {
				t.Fatalf("got %+v mod %d total %d %q", v.Dice, *v.Modifier, *v.Total, v.Outcome)
			}
			sum := *v.Modifier
			for _, d := range v.Dice {
				sum += d.Value
			}
			if sum != *v.Total {
				t.Fatalf("dice and modifier add up to %d, total %d", sum, *v.Total)
			}
		})
	}
}

// Only a pair roll may take a die away, and never one of the pair.
func TestTableRefusesTakingDiceAway(t *testing.T) {
	for _, tt := range []struct {
		name, formula string
		tags          []string
		src           CritSource
	}{
		{"an ordinary roll", "2d12-1d6", nil, pairSource{}},
		{"a system with no pair", "2d12-1d6", []string{"fate"}, fakeCrits{}},
		{"the second die", "1d12-1d12", []string{"fate"}, pairSource{}},
		{"the first die", "-1d6+2d12", []string{"fate"}, pairSource{}},
		{"one die", "1d12", []string{"fate"}, pairSource{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, repo, _ := newTestService()
			s.crits = tt.src
			if _, err := s.Table(context.Background(), "c1", player, TableInput{Formula: tt.formula, CritTags: tt.tags}); err == nil {
				t.Fatal("the roll was made")
			}
			if len(repo.rolls) != 0 {
				t.Fatal("the roll was kept")
			}
		})
	}
}

func TestReportPairRoll(t *testing.T) {
	report := func(tags []string) Roll {
		s, repo, _ := newTestService()
		s.crits = pairSource{}
		in := ReportInput{Origin: OriginFoundry, OriginID: "m1", Formula: "1d12 + 1d12 + 3", Total: 13, Mode: ModePublic, CritTags: tags,
			Dice: []Die{{Sides: 12, Value: 3, Role: "shadow"}, {Sides: 12, Value: 7}}}
		if _, _, err := s.Report(context.Background(), "c1", in); err != nil {
			t.Fatal(err)
		}
		return repo.rolls[0]
	}
	got := report([]string{"fate"})
	if got.Outcome != "With shadow" || got.Dice[0].Role != "light" || got.Dice[1].Role != "shadow" {
		t.Fatalf("tagged: %q %+v", got.Outcome, got.Dice)
	}
	got = report(nil)
	if got.Outcome != "" || got.Dice[0].Role != "" {
		t.Fatalf("untagged keeps a client's role: %q %+v", got.Outcome, got.Dice)
	}
}

// The result says how a blind roll went, so its roller must not be told it.
func TestBlindPairRollHidesItsResult(t *testing.T) {
	s, _, _ := newTestService()
	s.crits = pairSource{}
	v, err := s.Table(context.Background(), "c1", player, TableInput{Formula: "2d12", Mode: ModeBlind, CritTags: []string{"fate"}})
	if err != nil {
		t.Fatal(err)
	}
	if !v.Hidden || v.Outcome != "" || v.Dice != nil {
		t.Fatalf("the roller sees %+v", v)
	}
}
