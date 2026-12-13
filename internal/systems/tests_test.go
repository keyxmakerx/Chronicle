package systems

import "testing"

// drawSteelTests is the Test Difficulty Outcomes table from the Draw Steel
// Heroes book, as the Draw Steel package declares it.
func drawSteelTests() CraftingRules {
	r := DefaultCraftingRules()
	r.Tests = &TestRules{Skill: 2, Critical: []int{19, 20}, Difficulties: []TestDifficulty{
		{Key: "easy", Label: "Easy", Outcomes: [3]string{TestSuccessCost, TestSuccess, TestSuccessReward}},
		{Key: "medium", Label: "Medium", Outcomes: [3]string{TestFail, TestSuccessCost, TestSuccess}},
		{Key: "hard", Label: "Hard", Outcomes: [3]string{TestFailCost, TestFail, TestSuccess}},
	}}
	return r
}

func TestJudgeTest(t *testing.T) {
	ds := drawSteelTests()
	cases := []struct {
		name           string
		rules          CraftingRules
		diff           string
		total, natural int
		want           string
		wantTier       int
	}{
		{"medium 11 fails", ds, "medium", 11, 9, TestFail, 0},
		{"medium 12 succeeds at a cost", ds, "medium", 12, 10, TestSuccessCost, 1},
		{"medium 17 succeeds", ds, "medium", 17, 15, TestSuccess, 2},
		{"hard low fails with a consequence", ds, "hard", 5, 5, TestFailCost, 0},
		{"hard middle fails", ds, "hard", 16, 14, TestFail, 1},
		{"easy low still succeeds", ds, "easy", 3, 3, TestSuccessCost, 0},
		{"a natural 19 on hard succeeds with a reward", ds, "hard", 21, 19, TestSuccessReward, 2},
		{"a natural 20 with a low total still rewards", ds, "hard", 18, 20, TestSuccessReward, 2},
		{"an unknown difficulty uses plain tiers", ds, "nope", 14, 12, TestSuccess, 1},
		{"no tests block: plain tiers, no critical", DefaultCraftingRules(), "medium", 20, 20, TestSuccessReward, 2},
		{"no tests block: low fails", DefaultCraftingRules(), "", 4, 4, TestFail, 0},
	}
	for _, c := range cases {
		got, tier := c.rules.JudgeTest(c.diff, c.total, c.natural)
		if got != c.want || tier != c.wantTier {
			t.Errorf("%s: got %s tier %d, want %s tier %d", c.name, got, tier, c.want, c.wantTier)
		}
	}
}

func TestTestResults(t *testing.T) {
	ds := drawSteelTests()
	cases := []struct {
		diff string
		want []string
	}{
		{"medium", []string{TestFail, TestSuccessCost, TestSuccess, TestSuccessReward}},
		{"hard", []string{TestFailCost, TestFail, TestSuccess, TestSuccessReward}},
		{"easy", []string{TestSuccessCost, TestSuccess, TestSuccessReward}},
	}
	for _, c := range cases {
		got := ds.TestResults(c.diff)
		if len(got) != len(c.want) {
			t.Fatalf("%s: got %v, want %v", c.diff, got, c.want)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%s: got %v, want %v", c.diff, got, c.want)
			}
		}
	}
	if got := DefaultCraftingRules().TestResults(""); len(got) != 3 {
		t.Errorf("plain tiers: got %v", got)
	}
	if ds.SkillBonus() != 2 || DefaultCraftingRules().SkillBonus() != 0 {
		t.Error("skill bonus")
	}
}

func TestValidateTests(t *testing.T) {
	ok := drawSteelTests()
	if err := validateCrafting(&ok); err != nil {
		t.Fatalf("Draw Steel's table should pass: %v", err)
	}
	bad := []TestRules{
		{Skill: -1},
		{Difficulties: []TestDifficulty{{Key: "Hard!", Label: "Hard", Outcomes: [3]string{TestFail, TestFail, TestSuccess}}}},
		{Difficulties: []TestDifficulty{{Key: "hard", Label: "Hard", Outcomes: [3]string{"boom", TestFail, TestSuccess}}}},
		{Difficulties: []TestDifficulty{{Key: "hard", Label: "<b>", Outcomes: [3]string{TestFail, TestFail, TestSuccess}}}},
		{Critical: []int{0}},
	}
	for i, b := range bad {
		b := b
		if err := validateTests(&b); err == nil {
			t.Errorf("case %d should be refused", i)
		}
	}
}
