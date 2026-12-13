package systems

import (
	"fmt"
	"strings"
)

// TestRules is how a game system judges a test, the roll a hero makes to
// study, research or work out something they don't know: how much a skill
// that applies adds, the difficulties the Director picks from and what each
// tier of the roll comes to at each, and the natural totals that always
// succeed with a reward. A system with no block gets plain tiers: no
// difficulty, no skill bonus, and each tier is its own result.
type TestRules struct {
	// Skill is what a skill that applies adds to the roll.
	Skill int `json:"skill,omitempty"`
	// Difficulties are the system's test difficulties, easiest first.
	Difficulties []TestDifficulty `json:"difficulties,omitempty"`
	// Critical are the natural totals (the dice alone) that succeed with a
	// reward whatever the difficulty.
	Critical []int `json:"critical,omitempty"`
}

// TestDifficulty is one difficulty and the result each tier comes to,
// lowest tier first.
type TestDifficulty struct {
	Key      string    `json:"key"`
	Label    string    `json:"label"`
	Outcomes [3]string `json:"outcomes"`
}

// The results a test can come to, worst first. Chronicle words each the same
// way everywhere a test shows.
const (
	TestFailCost      = "fail_cost"
	TestFail          = "fail"
	TestSuccessCost   = "success_cost"
	TestSuccess       = "success"
	TestSuccessReward = "success_reward"
)

// TestOutcomes lists every result, worst first.
var TestOutcomes = []string{TestFailCost, TestFail, TestSuccessCost, TestSuccess, TestSuccessReward}

// TestOutcomeLabel is a result in plain words.
func TestOutcomeLabel(o string) string {
	switch o {
	case TestFailCost:
		return "fails, with a consequence"
	case TestFail:
		return "fails"
	case TestSuccessCost:
		return "succeeds, at a cost"
	case TestSuccess:
		return "succeeds"
	case TestSuccessReward:
		return "succeeds, with a reward"
	}
	return ""
}

// TestSucceeds says whether a result is a success of any kind.
func TestSucceeds(o string) bool {
	return o == TestSuccessCost || o == TestSuccess || o == TestSuccessReward
}

// plainOutcomes is what the three tiers come to for a system with no tests
// block: the lowest fails, the others succeed.
var plainOutcomes = [3]string{TestFail, TestSuccess, TestSuccessReward}

// TestDifficulty finds a difficulty by key; ok is false for a key the system
// doesn't have (or any key when it has none), and the caller then uses the
// plain tiers.
func (r CraftingRules) TestDifficulty(key string) (TestDifficulty, bool) {
	if r.Tests == nil {
		return TestDifficulty{}, false
	}
	for _, d := range r.Tests.Difficulties {
		if d.Key == key {
			return d, true
		}
	}
	return TestDifficulty{}, false
}

// SkillBonus is what a skill that applies adds, 0 when the system says nothing.
func (r CraftingRules) SkillBonus() int {
	if r.Tests == nil {
		return 0
	}
	return r.Tests.Skill
}

// JudgeTest is the result a test lands on: the tier the total falls in,
// read at the difficulty, except that a critical natural total succeeds with
// a reward. tier is 0 to 2.
func (r CraftingRules) JudgeTest(difficulty string, total, natural int) (outcome string, tier int) {
	tops := r.Tiers
	if len(tops) != 2 {
		tops = DefaultCraftingRules().Tiers
	}
	switch {
	case total <= tops[0]:
		tier = 0
	case total <= tops[1]:
		tier = 1
	default:
		tier = 2
	}
	outs := plainOutcomes
	if d, ok := r.TestDifficulty(difficulty); ok {
		outs = d.Outcomes
	}
	outcome = outs[tier]
	if r.Tests != nil {
		for _, c := range r.Tests.Critical {
			if natural == c {
				outcome = TestSuccessReward
			}
		}
	}
	return outcome, tier
}

// TestResults is every result a test at this difficulty can come to, worst
// first, each once: what the Director writes a line for.
func (r CraftingRules) TestResults(difficulty string) []string {
	outs := plainOutcomes
	if d, ok := r.TestDifficulty(difficulty); ok {
		outs = d.Outcomes
	}
	have := map[string]bool{}
	for _, o := range outs {
		have[o] = true
	}
	if r.Tests != nil && len(r.Tests.Critical) > 0 {
		have[TestSuccessReward] = true
	}
	out := []string{}
	for _, o := range TestOutcomes {
		if have[o] {
			out = append(out, o)
		}
	}
	return out
}

// validateTests rejects a tests block the host could not judge with.
func validateTests(t *TestRules) error {
	if t == nil {
		return nil
	}
	if t.Skill < 0 || t.Skill > maxCraftingBonus {
		return fmt.Errorf("tests: skill must be between 0 and %d", maxCraftingBonus)
	}
	if len(t.Difficulties) > 6 {
		return fmt.Errorf("tests: too many difficulties (%d, max 6)", len(t.Difficulties))
	}
	known := map[string]bool{}
	for _, o := range TestOutcomes {
		known[o] = true
	}
	seen := map[string]bool{}
	for i, d := range t.Difficulties {
		if !slugPattern.MatchString(d.Key) {
			return fmt.Errorf("tests: difficulty %d: key %q must contain only lowercase letters, numbers, hyphens, and underscores", i, d.Key)
		}
		if seen[d.Key] {
			return fmt.Errorf("tests: difficulty %q is listed twice", d.Key)
		}
		seen[d.Key] = true
		if err := checkCraftingLabel(d.Label); err != nil || strings.TrimSpace(d.Label) == "" {
			return fmt.Errorf("tests: difficulty %q: label must be up to %d plain words", d.Key, maxCraftingLabel)
		}
		for j, o := range d.Outcomes {
			if !known[o] {
				return fmt.Errorf("tests: difficulty %q: outcome %d must be one of %s", d.Key, j, strings.Join(TestOutcomes, ", "))
			}
		}
	}
	if len(t.Critical) > 6 {
		return fmt.Errorf("tests: too many critical totals (max 6)")
	}
	for _, c := range t.Critical {
		if c < 1 || c > 80 {
			return fmt.Errorf("tests: critical total %d is out of range", c)
		}
	}
	return nil
}
