package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/plugins/homebrew"
	"github.com/keyxmakerx/chronicle/internal/systems"
)

type fixedRules struct{ r systems.CraftingRules }

func (f fixedRules) CraftingRules(context.Context, string) (systems.CraftingRules, string) {
	return f.r, "Draw Steel"
}

type fixedSkills struct{ have []string }

func (f fixedSkills) Skills(context.Context, string, string) ([]string, bool, error) {
	return f.have, len(f.have) > 0, nil
}

type fixedRespites struct{ after bool }

func (f fixedRespites) RespiteSince(context.Context, string, time.Time) (bool, error) {
	return f.after, nil
}

type memTries struct {
	rows map[homebrew.TryKey]homebrew.Try
}

func (m *memTries) DeleteRecipe(_ context.Context, c, r string) error {
	for k := range m.rows {
		if k.CampaignID == c && k.RecipeID == r {
			delete(m.rows, k)
		}
	}
	return nil
}

func (m *memTries) Get(_ context.Context, k homebrew.TryKey) (homebrew.Try, bool, error) {
	t, ok := m.rows[k]
	return t, ok, nil
}
func (m *memTries) Record(_ context.Context, k homebrew.TryKey, at time.Time) error {
	m.rows[k] = homebrew.Try{At: at}
	return nil
}
func (m *memTries) Allow(_ context.Context, k homebrew.TryKey) (bool, error) {
	t, ok := m.rows[k]
	t.Allowed = true
	m.rows[k] = t
	return ok, nil
}

// drawSteelRules is a system with a tests block like the Draw Steel package's:
// skill +2, three difficulties, naturals 19 and 20. The outcomes are this
// test's own.
func drawSteelRules() systems.CraftingRules {
	r := systems.DefaultCraftingRules()
	r.Tests = &systems.TestRules{Skill: 2, Critical: []int{19, 20}, Difficulties: []systems.TestDifficulty{
		{Key: "easy", Label: "Easy", Outcomes: [3]string{systems.TestFail, systems.TestSuccess, systems.TestSuccessReward}},
		{Key: "medium", Label: "Medium", Outcomes: [3]string{systems.TestFailCost, systems.TestSuccessCost, systems.TestSuccess}},
		{Key: "hard", Label: "Hard", Outcomes: [3]string{systems.TestFail, systems.TestFail, systems.TestSuccessCost}},
	}}
	return r
}

func noCrit() systems.CraftingRules {
	r := drawSteelRules()
	r.Tests.Critical = nil
	return r
}

func newMakeTest(rules systems.CraftingRules, have []string) (*makeTest, *fakeTable, *memTries) {
	tbl := &fakeTable{total: 15}
	tries := &memTries{rows: map[homebrew.TryKey]homebrew.Try{}}
	d := workshopDeps{Rules: fixedRules{rules}, Skills: fixedSkills{have}, Tries: tries, RespiteLog: fixedRespites{}}
	return &makeTest{rf: &rollFirst{rolls: tbl, power: fakePower{declared: true}}, deps: d}, tbl, tries
}

func TestMakeTestCheck(t *testing.T) {
	tests := []struct {
		name  string
		rules systems.CraftingRules
		args  string
		want  string
		bad   string
	}{
		{"a full test", drawSteelRules(), `{"characteristic":"might","skills":["Magic","magic"," Alchemy "],"difficulty":"Medium","results":{"fail_cost":[{"action":"tell"}],"success":[]}}`,
			`{"characteristic":"Might","skills":["Magic","Alchemy"],"difficulty":"medium","retry":"manual","results":{"fail_cost":[{"action":"tell"}]}}`, ""},
		{"a difficulty is needed when the system has them", drawSteelRules(), `{"characteristic":"Might"}`, "", "Pick how hard"},
		{"a made up difficulty", drawSteelRules(), `{"characteristic":"Might","difficulty":"brutal"}`, "", "Pick how hard"},
		{"a result the difficulty cannot reach", noCrit(), `{"difficulty":"hard","results":{"success_reward":[{"action":"tell"}]}}`, "", "not a result"},
		{"a characteristic the system lacks", drawSteelRules(), `{"characteristic":"Luck","difficulty":"easy"}`, "", "not one of"},
		{"another retry rule", drawSteelRules(), `{"difficulty":"easy","retry":"never"}`, "", "Trying again"},
		{"any time", drawSteelRules(), `{"difficulty":"easy","retry":"any"}`, `{"difficulty":"easy","retry":"any"}`, ""},
		{"plain tiers: no difficulty, three results", systems.DefaultCraftingRules(), `{"characteristic":"Might","results":{"fail":[{"action":"tell"}]}}`,
			`{"characteristic":"Might","retry":"manual","results":{"fail":[{"action":"tell"}]}}`, ""},
		{"plain tiers refuse a difficulty", systems.DefaultCraftingRules(), `{"difficulty":"easy"}`, "", "no difficulties"},
		{"plain tiers refuse a skill", systems.DefaultCraftingRules(), `{"skills":["Magic"]}`, "", "no bonus"},
		{"an unknown arg", drawSteelRules(), `{"difficulty":"easy","total":20}`, "", "takes"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mt, _, _ := newMakeTest(tt.rules, nil)
			got, err := mt.check(context.Background(), "camp", json.RawMessage(tt.args))
			if tt.bad != "" {
				if err == nil || !strings.Contains(err.Error(), tt.bad) {
					t.Fatalf("got %s, %v; want %q", got, err, tt.bad)
				}
				return
			}
			if err != nil || string(got) != tt.want {
				t.Fatalf("got %s, %v; want %s", got, err, tt.want)
			}
		})
	}
}

func TestMakeTestRollAddsTheSheetAndTheSkill(t *testing.T) {
	tests := []struct {
		name    string
		have    []string
		args    string
		formula string
	}{
		{"characteristic only", nil, `{"characteristic":"Might","difficulty":"medium"}`, "2d10+2"},
		{"a skill on the sheet adds the system's bonus", []string{"alchemy"}, `{"characteristic":"Might","skills":["Magic","Alchemy"],"difficulty":"medium"}`, "2d10+4"},
		{"a skill the hero lacks adds nothing", []string{"Cooking"}, `{"characteristic":"Might","skills":["Magic"],"difficulty":"medium"}`, "2d10+2"},
		{"no characteristic: dice and skill", []string{"Magic"}, `{"skills":["Magic"],"difficulty":"medium"}`, "2d10+2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mt, tbl, _ := newMakeTest(drawSteelRules(), tt.have)
			act := homebrew.Act{RecipeID: "r1", Args: json.RawMessage(tt.args), By: homebrew.Viewer{UserID: "mira", Name: "Mira"}}
			if tt.name == "no characteristic: dice and skill" {
				act.Scope = "hero-mira"
			}
			got, err := mt.roll(context.Background(), "camp", act)
			if err != nil {
				t.Fatal(err)
			}
			if tbl.asked[0].Formula != tt.formula || got.Formula != tt.formula || !got.Test {
				t.Errorf("asked %+v, rolled %+v", tbl.asked[0], got)
			}
		})
	}
}

func TestMakeTestJudgesWithTheSharedJudge(t *testing.T) {
	tests := []struct {
		name    string
		rules   systems.CraftingRules
		diff    string
		total   int
		natural int
		want    string
		ok      bool
	}{
		{"medium low", drawSteelRules(), "medium", 9, 7, systems.TestFailCost, false},
		{"medium middle", drawSteelRules(), "medium", 14, 12, systems.TestSuccessCost, true},
		{"medium top", drawSteelRules(), "medium", 19, 17, systems.TestSuccess, true},
		{"hard middle is a plain fail", drawSteelRules(), "hard", 14, 12, systems.TestFail, false},
		{"a natural 19 is a reward whatever the total", drawSteelRules(), "hard", 10, 19, systems.TestSuccessReward, true},
		{"plain tiers", systems.DefaultCraftingRules(), "", 9, 7, systems.TestFail, false},
		{"plain tiers top", systems.DefaultCraftingRules(), "", 20, 18, systems.TestSuccessReward, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mt, _, tries := newMakeTest(tt.rules, nil)
			args, _ := json.Marshal(makeTestArgs{Characteristic: "Might", Difficulty: tt.diff, Retry: homebrew.RetryManual,
				Results: map[string][]homebrew.Do{tt.want: {{Action: "tell", Args: json.RawMessage(`{"text":"x"}`)}}}})
			act := homebrew.Act{RecipeID: "r1", Args: args, By: homebrew.Viewer{UserID: "mira"}}
			v, err := mt.judge(context.Background(), "camp", act, homebrew.Rolled{Total: tt.total, Natural: tt.natural})
			if err != nil {
				t.Fatal(err)
			}
			if v.Result != tt.want || v.Succeeded != tt.ok || len(v.Steps) != 1 || v.Natural != tt.natural {
				t.Fatalf("verdict = %+v", v)
			}
			if v.Try == nil || v.Try.Key.Hero != "hero-mira" || len(tries.rows) != 1 {
				t.Errorf("try = %+v rows %v", v.Try, tries.rows)
			}
		})
	}
}

func TestMakeTestRetryRules(t *testing.T) {
	tests := []struct {
		name    string
		retry   string
		tried   bool
		allowed bool
		respite bool
		blocked string
	}{
		{"never tried", homebrew.RetryManual, false, false, false, ""},
		{"manual, not allowed", homebrew.RetryManual, true, false, false, "when the Director allows it"},
		{"manual, allowed", homebrew.RetryManual, true, true, false, ""},
		{"respite, none since", homebrew.RetryRespite, true, false, false, "after the next respite"},
		{"respite, one since", homebrew.RetryRespite, true, false, true, ""},
		{"any time", homebrew.RetryAny, true, false, false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mt, _, tries := newMakeTest(drawSteelRules(), nil)
			mt.deps.RespiteLog = fixedRespites{after: tt.respite}
			args, _ := json.Marshal(makeTestArgs{Characteristic: "Might", Difficulty: "easy", Retry: tt.retry})
			act := homebrew.Act{RecipeID: "r1", Args: args, By: homebrew.Viewer{UserID: "mira"}}
			p, _ := mt.plan(context.Background(), "camp", act)
			if tt.tried {
				_ = tries.Record(context.Background(), mt.tryKey("camp", act, p), time.Now())
				if tt.allowed {
					_, _ = tries.Allow(context.Background(), mt.tryKey("camp", act, p))
				}
			}
			why, err := mt.admit(context.Background(), "camp", act)
			if err != nil || (tt.blocked == "") != (why == "") || !strings.Contains(why, tt.blocked) {
				t.Fatalf("admit = %q, %v", why, err)
			}
			// Another hero has not tried it.
			other := act
			other.By.UserID = "tam"
			if why, _ := mt.admit(context.Background(), "camp", other); why != "" {
				t.Errorf("another hero was turned away: %q", why)
			}
		})
	}
}

func TestMakeTestKitListsEveryResultWithItsRange(t *testing.T) {
	mt, _, _ := newMakeTest(drawSteelRules(), nil)
	got, err := mt.kit(context.Background(), "camp")
	if err != nil {
		t.Fatal(err)
	}
	k := got.(testKit)
	if k.SkillBonus != 2 || len(k.Difficulties) != 3 || len(k.Characteristics) != 2 {
		t.Fatalf("kit = %+v", k)
	}
	medium := k.Difficulties[1]
	var words []string
	for _, r := range medium.Results {
		words = append(words, r.Key+"="+r.Range)
	}
	want := "fail_cost=11 or less success_cost=12 to 16 success=17 or more success_reward=Natural 19 or 20"
	if strings.Join(words, " ") != want {
		t.Errorf("medium = %q\nwant     %q", strings.Join(words, " "), want)
	}
	if plain, _, _ := newMakeTest(systems.DefaultCraftingRules(), nil); true {
		g, _ := plain.kit(context.Background(), "camp")
		if pk := g.(testKit); len(pk.Difficulties) != 0 || len(pk.Results) != 3 {
			t.Errorf("plain kit = %+v", pk)
		}
	}
}

func TestStepKeyTellsTestsApartByPlaceNotByResults(t *testing.T) {
	a := makeTestArgs{Characteristic: "Reason", Difficulty: "medium", Skills: []string{"Lore"}}
	b := a
	b.Results = map[string][]homebrew.Do{"fail": {{Action: "tell"}}}
	if stepKey(a, "0") != stepKey(b, "0") {
		t.Error("editing a result's steps changed the try")
	}
	if stepKey(a, "0") == stepKey(a, "0/success.1") || stepKey(a, "0") == stepKey(a, "2") {
		t.Error("a nested or sibling test with the same settings shares a try")
	}
}
