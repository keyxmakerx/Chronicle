package systems

import (
	"strings"
	"testing"
)

func testPairRoll() *PairRoll {
	return &PairRoll{
		Dice: "2d12", When: "fate",
		First:  PairDie{Key: "light", Label: "Light die", Outcome: "With light"},
		Second: PairDie{Key: "shadow", Label: "Shadow die", Outcome: "With shadow"},
		Match:  &PairMatch{Outcome: "Balance", Crit: true},
	}
}

func TestValidatePair(t *testing.T) {
	with := func(f func(p *PairRoll)) *PairRoll { p := testPairRoll(); f(p); return p }
	tests := []struct {
		name string
		in   *PairRoll
		want string // part of the error, "" for none
	}{
		{"none", nil, ""},
		{"full", testPairRoll(), ""},
		{"no match", with(func(p *PairRoll) { p.Match = nil }), ""},
		{"three dice", with(func(p *PairRoll) { p.Dice = "3d12" }), "two dice"},
		{"no dice", with(func(p *PairRoll) { p.Dice = "" }), "two dice"},
		{"no tag", with(func(p *PairRoll) { p.When = "" }), "when"},
		{"bad key", with(func(p *PairRoll) { p.First.Key = "Light!" }), "first: key"},
		{"same key", with(func(p *PairRoll) { p.Second.Key = "light" }), "both dice"},
		{"no label", with(func(p *PairRoll) { p.Second.Label = "" }), "second: label"},
		{"long outcome", with(func(p *PairRoll) { p.First.Outcome = strings.Repeat("a", 61) }), "first: outcome"},
		{"empty match", with(func(p *PairRoll) { p.Match.Outcome = "" }), "match"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateRules(&RulesBlock{Pair: tt.in})
			if tt.want == "" && err != nil {
				t.Fatal(err)
			}
			if tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)) {
				t.Fatalf("err = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestPairRollIsACopy(t *testing.T) {
	m := &SystemManifest{Rules: &RulesBlock{Pair: testPairRoll()}}
	m.PairRoll().Match.Outcome = "changed"
	m.RulesBlock().Pair.Match.Outcome = "changed"
	if m.Rules.Pair.Match.Outcome != "Balance" {
		t.Fatal("a reader changed the manifest")
	}
	if (*SystemManifest)(nil).PairRoll() != nil || (&SystemManifest{}).PairRoll() != nil {
		t.Fatal("a system with no rules has a pair roll")
	}
}
