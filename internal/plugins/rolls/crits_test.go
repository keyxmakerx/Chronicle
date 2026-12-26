package rolls

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/systems"
)

var drawSteelCrits = []systems.CritRule{{Dice: "2d10", Judge: "total", Succ: []int{19, 20}}}

type fakeCrits struct{ rules []systems.CritRule }

func (f fakeCrits) PairRoll(context.Context, string) *systems.PairRoll { return nil }

func (f fakeCrits) CritRules(context.Context, string) []systems.CritRule { return f.rules }

// d builds dice as sides:value pairs written like {10, 9}.
func d(pairs ...[2]int) []Die {
	out := make([]Die, 0, len(pairs))
	for _, p := range pairs {
		out = append(out, Die{Sides: p[0], Value: p[1]})
	}
	return out
}

func crits(dice []Die) []string {
	out := make([]string, len(dice))
	for i, x := range dice {
		out[i] = x.Crit
	}
	return out
}

func TestMarkCrits(t *testing.T) {
	tests := []struct {
		name   string
		rules  []systems.CritRule
		dice   []Die
		groups [][2]int
		want   []string
	}{
		{"draw steel 9+10 is a crit on both dice", drawSteelCrits, d([2]int{10, 9}, [2]int{10, 10}), [][2]int{{0, 2}}, []string{"succ", "succ"}},
		{"draw steel 10+8 is not", drawSteelCrits, d([2]int{10, 10}, [2]int{10, 8}), [][2]int{{0, 2}}, []string{"", ""}},
		{"draw steel 1+1 has no fumble", drawSteelCrits, d([2]int{10, 1}, [2]int{10, 1}), [][2]int{{0, 2}}, []string{"", ""}},
		{"draw steel d20 beside the pair is no crit", drawSteelCrits, d([2]int{10, 10}, [2]int{10, 10}, [2]int{20, 20}), [][2]int{{0, 2}, {2, 3}}, []string{"succ", "succ", ""}},
		{"a pair split across two terms is not judged as a pair", drawSteelCrits, d([2]int{10, 10}, [2]int{10, 10}), [][2]int{{0, 1}, {1, 2}}, []string{"", ""}},
		{"three d10s are not a pair", drawSteelCrits, d([2]int{10, 10}, [2]int{10, 10}, [2]int{10, 10}), [][2]int{{0, 3}}, []string{"", "", ""}},
		{"default natural 20", systems.DefaultCritRules(), d([2]int{20, 20}), [][2]int{{0, 1}}, []string{"succ"}},
		{"default natural 1", systems.DefaultCritRules(), d([2]int{20, 1}), [][2]int{{0, 1}}, []string{"fail"}},
		{"default d6 six", systems.DefaultCritRules(), d([2]int{6, 6}), [][2]int{{0, 1}}, []string{""}},
		{"each judges every die by its own face", systems.DefaultCritRules(), d([2]int{20, 20}, [2]int{20, 1}, [2]int{20, 7}), [][2]int{{0, 3}}, []string{"succ", "fail", ""}},
		{"empty rules mean no crits", []systems.CritRule{}, d([2]int{20, 20}, [2]int{20, 1}), [][2]int{{0, 2}}, []string{"", ""}},
		{"an earlier rule that applies wins", []systems.CritRule{{Dice: "d20", Succ: []int{19}}, {Dice: "d20", Succ: []int{20}}}, d([2]int{20, 20}), [][2]int{{0, 1}}, []string{""}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			markCrits(tt.rules, tt.dice, tt.groups, nil)
			if got := crits(tt.dice); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("crits = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestMarkCritsOverwritesClientClaims(t *testing.T) {
	dice := []Die{{Sides: 20, Value: 7, Crit: CritSucc}}
	markCrits(systems.DefaultCritRules(), dice, runGroups(dice), nil)
	if dice[0].Crit != "" {
		t.Fatalf("a client's crit survived: %q", dice[0].Crit)
	}
}

func TestGroupers(t *testing.T) {
	terms, _, _ := parseFormula("2d10+3+1d20")
	if got, want := termGroups(terms), [][2]int{{0, 2}, {2, 3}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("termGroups = %v, want %v", got, want)
	}
	runs := runGroups(d([2]int{10, 1}, [2]int{10, 2}, [2]int{20, 3}, [2]int{10, 4}))
	if want := [][2]int{{0, 2}, {2, 3}, {3, 4}}; !reflect.DeepEqual(runs, want) {
		t.Fatalf("runGroups = %v, want %v", runs, want)
	}
}

// The service's roll func shows every die's highest face, which is a crit
// under the default rules and under Draw Steel's for a pair of d10s.
func TestServiceJudgesEveryPath(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name  string
		rules CritSource
		run   func(s *service) []Die
		want  []string
	}{
		{"table, draw steel pair and a d20", fakeCrits{drawSteelCrits}, func(s *service) []Die {
			v, err := s.Table(ctx, "c1", player, TableInput{Formula: "2d10+1d20"})
			if err != nil {
				t.Fatal(err)
			}
			return v.Dice
		}, []string{"succ", "succ", ""}},
		{"table, no source uses the default", nil, func(s *service) []Die {
			v, err := s.Table(ctx, "c1", player, TableInput{Formula: "1d20+1d6"})
			if err != nil {
				t.Fatal(err)
			}
			return v.Dice
		}, []string{"succ", ""}},
		{"table, a system with no crits", fakeCrits{[]systems.CritRule{}}, func(s *service) []Die {
			v, _ := s.Table(ctx, "c1", player, TableInput{Formula: "1d20"})
			return v.Dice
		}, []string{""}},
		{"foundry report ignores a client's crit", nil, func(s *service) []Die {
			in := ReportInput{Origin: OriginFoundry, OriginID: "m1", RollerName: "Jun", Formula: "1d20", Total: 7, Mode: ModePublic,
				Dice: []Die{{Sides: 20, Value: 7, Crit: CritSucc}}}
			if _, _, err := s.Report(ctx, "c1", in); err != nil {
				t.Fatal(err)
			}
			return s.repo.(*fakeRepo).rolls[0].Dice
		}, []string{""}},
		{"foundry report, draw steel pair", fakeCrits{drawSteelCrits}, func(s *service) []Die {
			in := ReportInput{Origin: OriginFoundry, OriginID: "m1", RollerName: "Jun", Formula: "2d10", Total: 19, Mode: ModePublic,
				Dice: d([2]int{10, 9}, [2]int{10, 10})}
			if _, _, err := s.Report(ctx, "c1", in); err != nil {
				t.Fatal(err)
			}
			return s.repo.(*fakeRepo).rolls[0].Dice
		}, []string{"succ", "succ"}},
		{"foundry report, main-action gated rule with the tag", fakeCrits{[]systems.CritRule{{Dice: "2d10", Judge: systems.JudgeTotal, Succ: []int{19, 20}, When: "main-action"}}}, func(s *service) []Die {
			in := ReportInput{Origin: OriginFoundry, OriginID: "m1", RollerName: "Jun", Formula: "2d10", Total: 19, Mode: ModePublic,
				Dice: d([2]int{10, 9}, [2]int{10, 10}), CritTags: []string{"main-action"}}
			if _, _, err := s.Report(ctx, "c1", in); err != nil {
				t.Fatal(err)
			}
			return s.repo.(*fakeRepo).rolls[0].Dice
		}, []string{"succ", "succ"}},
		{"foundry report, main-action gated rule without the tag", fakeCrits{[]systems.CritRule{{Dice: "2d10", Judge: systems.JudgeTotal, Succ: []int{19, 20}, When: "main-action"}}}, func(s *service) []Die {
			in := ReportInput{Origin: OriginFoundry, OriginID: "m1", RollerName: "Jun", Formula: "2d10", Total: 19, Mode: ModePublic,
				Dice: d([2]int{10, 9}, [2]int{10, 10})}
			if _, _, err := s.Report(ctx, "c1", in); err != nil {
				t.Fatal(err)
			}
			return s.repo.(*fakeRepo).rolls[0].Dice
		}, []string{"", ""}},
		{"record from crafting, draw steel pair", fakeCrits{drawSteelCrits}, func(s *service) []Die {
			_, err := s.Record(ctx, "c1", LogInput{Source: SourceCrafting, Formula: "2d10", Total: 20, Dice: []Die{{Sides: 10, Value: 10, Crit: CritFail}, {Sides: 10, Value: 10}}})
			if err != nil {
				t.Fatal(err)
			}
			return s.repo.(*fakeRepo).rolls[0].Dice
		}, []string{"succ", "succ"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, _, _ := newTestService()
			s.crits = tt.rules
			if got := crits(tt.run(s)); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("crits = %q, want %q", got, tt.want)
			}
		})
	}
}

// powerRollWire is a Draw Steel crit as the log and the live message carry
// it. test/js/power_roll.test.mjs reads this same text, so the power roll's
// "Critical" headline and the server's judgement agree on the wire.
const powerRollWire = `[{"sides":10,"value":9,"crit":"succ"},{"sides":10,"value":10,"crit":"succ"}]`

func TestPowerRollCritWire(t *testing.T) {
	dice := d([2]int{10, 9}, [2]int{10, 10})
	markCrits(drawSteelCrits, dice, [][2]int{{0, 2}}, nil)
	got, err := json.Marshal(dice)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != powerRollWire {
		t.Fatalf("wire = %s, want %s", got, powerRollWire)
	}
}

func TestMarkCritsWhen(t *testing.T) {
	gated := []systems.CritRule{{Dice: "2d10", Judge: systems.JudgeTotal, Succ: []int{19, 20}, When: "main-action"}}
	ungated := []systems.CritRule{{Dice: "2d10", Judge: systems.JudgeTotal, Succ: []int{19, 20}}}
	fallThrough := []systems.CritRule{
		{Dice: "2d10", Judge: systems.JudgeTotal, Succ: []int{19, 20}, When: "main-action"},
		{Dice: "2d10", Judge: systems.JudgeTotal, Fail: []int{2}},
	}
	tests := []struct {
		name  string
		rules []systems.CritRule
		pair  [2]int
		tags  []string
		want  []string
	}{
		{"gated crits with its tag", gated, [2]int{10, 9}, []string{"main-action"}, []string{"succ", "succ"}},
		{"gated crits with its tag among others", gated, [2]int{10, 10}, []string{"x", "main-action"}, []string{"succ", "succ"}},
		{"gated does not crit untagged", gated, [2]int{10, 10}, nil, []string{"", ""}},
		{"gated does not crit another tag", gated, [2]int{10, 10}, []string{"maneuver"}, []string{"", ""}},
		{"ungated ignores tags", ungated, [2]int{10, 9}, nil, []string{"succ", "succ"}},
		{"ungated with tags is the same", ungated, [2]int{10, 9}, []string{"main-action"}, []string{"succ", "succ"}},
		{"untagged falls through to the next rule", fallThrough, [2]int{1, 1}, nil, []string{"fail", "fail"}},
		{"tagged non-crit total is not a crit", gated, [2]int{10, 8}, []string{"main-action"}, []string{"", ""}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dice := d([2]int{10, tt.pair[0]}, [2]int{10, tt.pair[1]})
			markCrits(tt.rules, dice, [][2]int{{0, 2}}, tt.tags)
			if got := crits(dice); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("crits = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCleanCritTags(t *testing.T) {
	tests := []struct {
		name    string
		tags    []string
		wantErr bool
	}{
		{"none", nil, false},
		{"one", []string{"main-action"}, false},
		{"four", []string{"a", "b", "c", "d"}, false},
		{"five", []string{"a", "b", "c", "d", "e"}, true},
		{"upper case", []string{"Main"}, true},
		{"empty", []string{""}, true},
		{"space", []string{"main action"}, true},
		{"leading digit", []string{"1a"}, true},
		{"too long", []string{"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := cleanCritTags(tt.tags)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestBentRollTags(t *testing.T) {
	gated := []systems.CritRule{{Dice: "2d10", Judge: systems.JudgeTotal, Succ: []int{19, 20}, When: "main-action"}}
	crit := []Die{{Sides: 10, Value: 10, Crit: CritSucc}, {Sides: 10, Value: 10, Crit: CritSucc}}
	plain := []Die{{Sides: 10, Value: 3}, {Sides: 10, Value: 4}}
	if got := bentRollTags(gated, crit); !reflect.DeepEqual(got, []string{"main-action"}) {
		t.Fatalf("crit roll tags = %v", got)
	}
	if got := bentRollTags(gated, plain); len(got) != 0 {
		t.Fatalf("plain roll tags = %v", got)
	}
}
