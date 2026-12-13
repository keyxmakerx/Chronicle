package crafting

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/keyxmakerx/chronicle/internal/systems"
)

// StudyTest is what a study's editor picks from: the system's difficulties
// (none when it declares no tests), the results each one comes to, what a
// listed skill adds, and the skills the campaign's sheets list.
type StudyTest struct {
	Skill        int               `json:"skill"`
	Skills       []string          `json:"skills"`
	Difficulties []StudyDifficulty `json:"difficulties"`
	// Plain is the results of a study that sets no difficulty.
	Plain []StudyResultRow `json:"plain"`
}

// StudyDifficulty is one difficulty and the results a study at it can come
// to, worst first.
type StudyDifficulty struct {
	Key     string           `json:"key"`
	Label   string           `json:"label"`
	Results []StudyResultRow `json:"results"`
}

// StudyResultRow is one result a Director writes a line for: its key, its
// plain label, and the totals that land on it ("12 to 16").
type StudyResultRow struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Range string `json:"range"`
}

// studyTest builds the editor's choices from the system's rules. skills are
// the names the campaign's sheets list.
func studyTest(rules systems.CraftingRules, skills []string) StudyTest {
	out := StudyTest{Skill: rules.SkillBonus(), Skills: skills, Difficulties: []StudyDifficulty{}, Plain: resultRows(rules, "")}
	if out.Skills == nil {
		out.Skills = []string{}
	}
	if rules.Tests != nil {
		for _, d := range rules.Tests.Difficulties {
			out.Difficulties = append(out.Difficulties, StudyDifficulty{Key: d.Key, Label: d.Label, Results: resultRows(rules, d.Key)})
		}
	}
	return out
}

// outcomeAtTier is the result a tier comes to at a difficulty, asked of the
// system's judge with a natural total no critical matches.
func outcomeAtTier(rules systems.CraftingRules, difficulty string, tier int) string {
	tops := rules.Tiers
	if len(tops) != 2 {
		tops = systems.DefaultCraftingRules().Tiers
	}
	total := []int{tops[0], tops[0] + 1, tops[1] + 1}[tier]
	out, _ := rules.JudgeTest(difficulty, total, -1)
	return out
}

// naturalWords says which natural totals always succeed with a reward:
// "19 or 20", "18, 19 or 20".
func naturalWords(crit []int) string {
	parts := make([]string, len(crit))
	for i, c := range crit {
		parts[i] = fmt.Sprint(c)
	}
	switch len(parts) {
	case 0:
		return ""
	case 1:
		return parts[0]
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " or " + parts[len(parts)-1]
}

// resultRows lists the results a study at this difficulty can come to, each
// with the totals that land on it, as the system's judge reads them.
func resultRows(rules systems.CraftingRules, difficulty string) []StudyResultRow {
	labels := TierLabels(rules.Tiers)
	ranges := map[string][]string{}
	for tier := 0; tier < 3; tier++ {
		o := outcomeAtTier(rules, difficulty, tier)
		ranges[o] = append(ranges[o], labels[tier])
	}
	var crit []int
	if rules.Tests != nil {
		crit = rules.Tests.Critical
	}
	out := []StudyResultRow{}
	for _, key := range rules.TestResults(difficulty) {
		r := ranges[key]
		text := strings.Join(r, " or ")
		if key == systems.TestSuccessReward && len(crit) > 0 {
			if text != "" {
				text += ", or a natural " + naturalWords(crit)
			} else {
				text = "Natural " + naturalWords(crit)
			}
		}
		out = append(out, StudyResultRow{Key: key, Label: systems.TestOutcomeLabel(key), Range: text})
	}
	return out
}

// cleanStudyExtras checks the fields a study adds to a line: the difficulty
// (a key of the system's tests; dropped when the system declares none), the
// skills, a line for each result the difficulty lists, and the retry rule.
func cleanStudyExtras(l DropLine, rules systems.CraftingRules) (DropLine, error) {
	out := DropLine{}
	if d := strings.TrimSpace(l.Difficulty); d != "" {
		if rules.Tests != nil && len(rules.Tests.Difficulties) > 0 {
			if _, ok := rules.TestDifficulty(d); !ok {
				return out, fmt.Errorf("that difficulty isn’t one this game system has")
			}
			out.Difficulty = d
		}
	}
	if len(l.Skills) > maxStudySkills {
		return out, fmt.Errorf("a study takes at most %d skills", maxStudySkills)
	}
	seen := map[string]bool{}
	for _, k := range l.Skills {
		k = strings.TrimSpace(k)
		if k == "" || seen[strings.ToLower(k)] {
			continue
		}
		if utf8.RuneCountInString(k) > maxSkillLen {
			return out, fmt.Errorf("a skill name is at most %d characters", maxSkillLen)
		}
		seen[strings.ToLower(k)] = true
		out.Skills = append(out.Skills, k)
	}
	listed := map[string]bool{}
	for _, k := range rules.TestResults(out.Difficulty) {
		listed[k] = true
	}
	for k, text := range l.Says {
		known := false
		for _, o := range systems.TestOutcomes {
			known = known || o == k
		}
		if !known {
			return out, fmt.Errorf("that result isn’t one a test can come to")
		}
		text = strings.TrimSpace(text)
		if utf8.RuneCountInString(text) > maxSaysLen {
			return out, fmt.Errorf("what a result tells them is at most %d characters", maxSaysLen)
		}
		// A line for a result this difficulty never comes to would never
		// show, so it isn't kept.
		if text == "" || !listed[k] {
			continue
		}
		if out.Says == nil {
			out.Says = map[string]string{}
		}
		out.Says[k] = text
	}
	switch l.Retry {
	case "", RetryRespite:
	case RetrySay:
		out.Retry = RetrySay
	default:
		return out, fmt.Errorf("say whether a hero tries again after a respite or when you say something changed")
	}
	return out, nil
}

// hasStudyExtras says a line sets any of the fields a study adds, so a line
// that sets none keeps the study's original wording.
func (l SpoilLine) hasStudyExtras() bool {
	return l.StudyDifficulty != "" || len(l.StudySkills) > 0 || len(l.StudySays) > 0 || l.StudyRetry != ""
}

// studySays is what each tier of a study does, lowest first. A line with
// none of the study's extra fields keeps the original words. The Director
// reads that a failure shows a line they wrote ("a wrong answer"); a player
// never does, since it reads as true.
func studySays(rules systems.CraftingRules, l SpoilLine, director bool) []string {
	if !l.hasStudyExtras() {
		low := "not yet"
		if l.Once {
			low = "lose it"
		}
		return []string{low, "learn what it is", "and which recipes use it"}
	}
	out := make([]string, 3)
	for tier := range out {
		o := outcomeAtTier(rules, l.StudyDifficulty, tier)
		switch o {
		case systems.TestSuccessCost:
			out[tier] = "the answer, at a cost"
		case systems.TestSuccess:
			out[tier] = "the answer"
		case systems.TestSuccessReward:
			out[tier] = "the answer, and the recipes that use it"
		default:
			switch {
			case director && l.StudySays[o] != "":
				out[tier] = "a wrong answer"
			case l.Once:
				out[tier] = "lose it"
			default:
				out[tier] = "not yet"
			}
		}
	}
	return out
}
