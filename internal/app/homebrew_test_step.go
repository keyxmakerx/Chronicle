package app

// homebrew_make_test.go puts "The player makes a test" in the Homebrew
// Workshop: a hero studies, researches or works something out outside any
// project. The player rolls on their own screen like "The player rolls
// first"; the server makes the roll, reads it with the game system's shared
// test judge (systems.CraftingRules.JudgeTest) and runs the steps the Director
// wrote for that result through the ordinary run engine.

import (
	"bytes"
	"context"
	"crypto/sha1"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/homebrew"
	"github.com/keyxmakerx/chronicle/internal/plugins/rolls"
	"github.com/keyxmakerx/chronicle/internal/systems"
)

func init() {
	addWorkshopSource("the player makes a test", func(reg *homebrew.Registry, d workshopDeps) error {
		if d.Rolls == nil || d.Rules == nil {
			return nil
		}
		return reg.RegisterAction(makeTestAction(&rollFirst{rolls: d.Rolls, power: d.PowerRolls}, d))
	})
}

// MakeTestAction is the step's registered name.
const MakeTestAction = "make-test"

const (
	makeTestMaxSkills    = 12
	makeTestSkillChars   = 40
	makeTestDefaultRetry = homebrew.RetryManual
)

// testRules reads the campaign's game system's crafting block, which holds
// the shared test judge.
type testRules interface {
	CraftingRules(ctx context.Context, campaignID string) (systems.CraftingRules, string)
}

// testSkills lists the skills a hero's sheet names.
type testSkills interface {
	Skills(ctx context.Context, campaignID, characterID string) ([]string, bool, error)
}

// testRespites says whether a respite was logged after a time.
type testRespites interface {
	RespiteSince(ctx context.Context, campaignID string, since time.Time) (bool, error)
}

// sqlRespiteLog reads the crafting plugin's respite log.
type sqlRespiteLog struct{ db *sql.DB }

func (l *sqlRespiteLog) RespiteSince(ctx context.Context, campaignID string, since time.Time) (bool, error) {
	var n int
	err := l.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM crafting_respites WHERE campaign_id = ? AND created_at > ?`, campaignID, since.UTC()).Scan(&n)
	return n > 0, err
}

// makeTestArgs is what a recipe stores. Results holds the steps for each
// result the system's test table can land on at the difficulty, by key.
type makeTestArgs struct {
	Characteristic string                   `json:"characteristic,omitempty"`
	Skills         []string                 `json:"skills,omitempty"`
	Difficulty     string                   `json:"difficulty,omitempty"`
	Retry          string                   `json:"retry,omitempty"`
	Results        map[string][]homebrew.Do `json:"results,omitempty"`
}

type makeTest struct {
	rf   *rollFirst
	deps workshopDeps
}

func makeTestAction(rf *rollFirst, d workshopDeps) homebrew.ActionDef {
	mt := &makeTest{rf: rf, deps: d}
	return homebrew.ActionDef{Name: MakeTestAction, Label: "The player makes a test",
		Fields: []homebrew.Field{
			{Name: "characteristic", Label: "Adds their", Type: homebrew.FieldText, Optional: true},
			{Name: "skills", Label: "Skills that add to the roll", Type: homebrew.FieldList, Optional: true},
			{Name: "difficulty", Label: "How hard", Type: homebrew.FieldText, Optional: true},
			{Name: "retry", Label: "Trying again", Type: homebrew.FieldText, Optional: true},
			{Name: "results", Label: "Steps by result", Type: homebrew.FieldList, Optional: true},
		},
		Check: mt.check,
		Inner: &homebrew.Inner{Read: readResults, Write: writeResults},
		Gives: homebrew.TestGives,
		Kit:   mt.kit,
		Rolls: &homebrew.PlayerRoll{Offer: mt.offer, Roll: mt.roll, Judge: mt.judge, Admit: mt.admit}}
}

func decodeMakeTest(raw json.RawMessage) (makeTestArgs, error) {
	var a makeTestArgs
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&a); err != nil {
		return a, apperror.NewValidation("the test takes a characteristic, skills, a difficulty, a retry rule and steps per result")
	}
	return a, nil
}

func readResults(raw json.RawMessage) (map[string][]homebrew.Do, error) {
	a, err := decodeMakeTest(raw)
	if err != nil {
		return nil, err
	}
	return a.Results, nil
}

func writeResults(raw json.RawMessage, lists map[string][]homebrew.Do) (json.RawMessage, error) {
	a, err := decodeMakeTest(raw)
	if err != nil {
		return nil, err
	}
	a.Results = lists
	return json.Marshal(a)
}

// difficultyOf finds a system difficulty by key or label.
func difficultyOf(r systems.CraftingRules, name string) (systems.TestDifficulty, bool) {
	if r.Tests == nil {
		return systems.TestDifficulty{}, false
	}
	for _, d := range r.Tests.Difficulties {
		if strings.EqualFold(d.Key, name) || strings.EqualFold(d.Label, name) {
			return d, true
		}
	}
	return systems.TestDifficulty{}, false
}

func (mt *makeTest) check(ctx context.Context, campaignID string, raw json.RawMessage) (json.RawMessage, error) {
	a, err := decodeMakeTest(raw)
	if err != nil {
		return nil, err
	}
	rules, _ := mt.deps.Rules.CraftingRules(ctx, campaignID)
	a.Characteristic = strings.Join(strings.Fields(a.Characteristic), " ")
	if a.Characteristic != "" {
		st, _, err := mt.rf.stat(ctx, campaignID, "", "", a.Characteristic)
		if err != nil {
			return nil, err
		}
		a.Characteristic = st.Label
	}
	if a.Skills, err = cleanTestSkills(a.Skills, rules); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(a.Difficulty)
	switch {
	case rules.Tests != nil && len(rules.Tests.Difficulties) > 0:
		d, ok := difficultyOf(rules, name)
		if !ok {
			return nil, apperror.NewValidation("Pick how hard the test is: " + difficultyNames(rules) + ".")
		}
		a.Difficulty = d.Key
	case name != "":
		return nil, apperror.NewValidation("This campaign's game system has no difficulties for a test. Leave it empty.")
	}
	switch a.Retry {
	case "":
		a.Retry = makeTestDefaultRetry
	case homebrew.RetryManual, homebrew.RetryRespite, homebrew.RetryAny:
	default:
		return nil, apperror.NewValidation("Trying again is when you allow it, after a respite or any time.")
	}
	known := map[string]bool{}
	for _, k := range rules.TestResults(a.Difficulty) {
		known[k] = true
	}
	for k, steps := range a.Results {
		if !known[k] {
			return nil, apperror.NewValidation(fmt.Sprintf("%q is not a result this test can come to.", k))
		}
		if len(steps) == 0 {
			delete(a.Results, k)
		}
	}
	if len(a.Results) == 0 {
		a.Results = nil
	}
	return json.Marshal(a)
}

func difficultyNames(r systems.CraftingRules) string {
	var n []string
	for _, d := range r.Tests.Difficulties {
		n = append(n, d.Label)
	}
	return strings.Join(n, ", ")
}

// cleanTestSkills keeps a few short skill names, each once without regard to
// case, written as the Director typed the first.
func cleanTestSkills(in []string, rules systems.CraftingRules) ([]string, error) {
	if len(in) > makeTestMaxSkills {
		return nil, apperror.NewValidation(fmt.Sprintf("A test names at most %d skills.", makeTestMaxSkills))
	}
	if len(in) > 0 && rules.SkillBonus() == 0 {
		return nil, apperror.NewValidation("This campaign's game system gives no bonus for a skill. Leave the skills empty.")
	}
	seen := map[string]bool{}
	out := []string{}
	for _, s := range in {
		s = strings.Join(strings.Fields(s), " ")
		if s == "" {
			continue
		}
		if len([]rune(s)) > makeTestSkillChars {
			return nil, apperror.NewValidation(fmt.Sprintf("A skill is at most %d characters.", makeTestSkillChars))
		}
		if k := strings.ToLower(s); !seen[k] {
			seen[k] = true
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// plan is what the player would roll: the system's dice plus their hero's
// number for the characteristic, plus the skill bonus when their sheet lists
// one of the skills, and the hero's page.
type testPlan struct {
	offer homebrew.RollOffer
	hero  string
	skill bool
	args  makeTestArgs
	rules systems.CraftingRules
}

func (mt *makeTest) plan(ctx context.Context, campaignID string, act homebrew.Act) (testPlan, error) {
	var p testPlan
	a, err := decodeMakeTest(act.Args)
	if err != nil {
		return p, apperror.NewValidation("this test's settings could not be read")
	}
	p.args = a
	p.rules, _ = mt.deps.Rules.CraftingRules(ctx, campaignID)
	mod := 0
	p.offer = homebrew.RollOffer{Test: true}
	if a.Characteristic != "" {
		st, hero, err := mt.rf.stat(ctx, campaignID, act.By.UserID, act.Scope, a.Characteristic)
		if err != nil {
			return p, err
		}
		if st.Value == nil {
			return p, apperror.NewValidation(fmt.Sprintf("Your hero's page has no %s number, so this test can't be made here.", st.Label))
		}
		p.hero, mod, p.offer.Label = hero, *st.Value, st.Label
	} else if mt.rf.power != nil {
		if line, err := mt.rf.power.PowerRollOn(ctx, campaignID, act.By.UserID, act.Scope, false); err == nil {
			p.hero = line.HeroID
		}
	}
	if len(a.Skills) > 0 && p.hero != "" && mt.deps.Skills != nil {
		if have, _, err := mt.deps.Skills.Skills(ctx, campaignID, p.hero); err == nil && hasSkill(have, a.Skills) {
			p.skill = true
			mod += p.rules.SkillBonus()
		}
	}
	dice := p.rules.Dice
	if dice == "" {
		dice = systems.DefaultCraftingRules().Dice
	}
	shown, ok := rolls.CheckFormula(withBonus(dice, mod))
	if !ok {
		return p, apperror.NewValidation("These dice can't be rolled. Your Director can change the game system's test dice.")
	}
	p.offer.Formula = shown
	return p, nil
}

// hasSkill says whether any skill the sheet names is one the test lists,
// without regard to case.
func hasSkill(have, want []string) bool {
	for _, h := range have {
		for _, w := range want {
			if strings.EqualFold(strings.TrimSpace(h), strings.TrimSpace(w)) {
				return true
			}
		}
	}
	return false
}

func (mt *makeTest) offer(ctx context.Context, campaignID string, act homebrew.Act) (homebrew.RollOffer, error) {
	p, err := mt.plan(ctx, campaignID, act)
	return p.offer, err
}

const testRollLabel = "Test"

func (mt *makeTest) roll(ctx context.Context, campaignID string, act homebrew.Act) (homebrew.Rolled, error) {
	p, err := mt.plan(ctx, campaignID, act)
	if err != nil {
		return homebrew.Rolled{}, err
	}
	// The roll is public, so its label never names the recipe or what is
	// being studied.
	label := p.offer.Label
	if label == "" {
		label = testRollLabel
	}
	v, err := mt.rf.rolls.Table(ctx, campaignID, rolls.Viewer{UserID: act.By.UserID, Name: act.By.Name, Director: act.By.Director},
		rolls.TableInput{Formula: p.offer.Formula, Label: label, Mode: rolls.ModePublic, CharacterID: p.hero})
	if err != nil {
		return homebrew.Rolled{}, err
	}
	if v == nil || v.Total == nil {
		return homebrew.Rolled{}, apperror.NewInternal(fmt.Errorf("make test: the roll log gave no total"))
	}
	nat := 0
	for _, d := range v.Dice {
		nat += d.Value
	}
	return homebrew.Rolled{RollOffer: p.offer, Total: *v.Total, RollID: v.ID, Natural: nat}, nil
}

// stepKey names a test by what it asks, not by its steps, so editing a
// result's steps does not give every hero a fresh try.
func stepKey(a makeTestArgs) string {
	sk := append([]string(nil), a.Skills...)
	for i := range sk {
		sk[i] = strings.ToLower(sk[i])
	}
	sort.Strings(sk)
	h := sha1.Sum([]byte(strings.ToLower(a.Characteristic) + "|" + a.Difficulty + "|" + strings.Join(sk, ",")))
	return hex.EncodeToString(h[:])[:16]
}

func (mt *makeTest) tryKey(campaignID string, act homebrew.Act, p testPlan) homebrew.TryKey {
	hero := p.hero
	if hero == "" {
		hero = "u:" + act.By.UserID
	}
	return homebrew.TryKey{CampaignID: campaignID, RecipeID: act.RecipeID, Step: stepKey(p.args), Hero: hero}
}

func (mt *makeTest) judge(ctx context.Context, campaignID string, act homebrew.Act, got homebrew.Rolled) (homebrew.Verdict, error) {
	p, err := mt.plan(ctx, campaignID, act)
	if err != nil {
		return homebrew.Verdict{}, err
	}
	outcome, _ := p.rules.JudgeTest(p.args.Difficulty, got.Total, got.Natural)
	v := homebrew.Verdict{Result: outcome, Words: systems.TestOutcomeLabel(outcome), Succeeded: systems.TestSucceeds(outcome),
		Natural: got.Natural, Steps: p.args.Results[outcome]}
	if mt.deps.Tries != nil {
		k := mt.tryKey(campaignID, act, p)
		now := time.Now().UTC()
		if err := mt.deps.Tries.Record(ctx, k, now); err != nil {
			return homebrew.Verdict{}, apperror.NewInternal(err)
		}
		v.Try = &homebrew.TryRef{Key: k, Rule: p.args.Retry, At: now}
	}
	return v, nil
}

// admit turns a hero away who may not try this test again yet.
func (mt *makeTest) admit(ctx context.Context, campaignID string, act homebrew.Act) (string, error) {
	if mt.deps.Tries == nil {
		return "", nil
	}
	p, err := mt.plan(ctx, campaignID, act)
	if err != nil {
		return "", nil
	}
	if p.args.Retry == homebrew.RetryAny {
		return "", nil
	}
	t, ok, err := mt.deps.Tries.Get(ctx, mt.tryKey(campaignID, act, p))
	if err != nil || !ok || t.Allowed {
		return "", err
	}
	if p.args.Retry == homebrew.RetryRespite && mt.deps.RespiteLog != nil {
		after, err := mt.deps.RespiteLog.RespiteSince(ctx, campaignID, t.At)
		if err != nil || after {
			return "", err
		}
		return "This hero already tried this test. They can try it again after the next respite.", nil
	}
	return "This hero already tried this test. They can try it again when the Director allows it.", nil
}

// testKit is what the inspector needs from the game system.
type testKit struct {
	Dice            string          `json:"dice"`
	Characteristics []testKitStat   `json:"characteristics"`
	SkillBonus      int             `json:"skillBonus"`
	Difficulties    []testKitDiff   `json:"difficulties"`
	Results         []testKitResult `json:"results"`
	System          string          `json:"system,omitempty"`
}

type testKitStat struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

type testKitDiff struct {
	Key     string          `json:"key"`
	Label   string          `json:"label"`
	Results []testKitResult `json:"results"`
}

// testKitResult is one result a Director writes steps for: its key, its
// words ("succeeds, at a cost"), the totals that land on it ("12 to 16") and
// whether it is a failure, whose tells read as true.
type testKitResult struct {
	Key     string `json:"key"`
	Words   string `json:"words"`
	Range   string `json:"range"`
	Success bool   `json:"success"`
}

func (mt *makeTest) kit(ctx context.Context, campaignID string) (any, error) {
	rules, sys := mt.deps.Rules.CraftingRules(ctx, campaignID)
	k := testKit{Dice: rules.Dice, SkillBonus: rules.SkillBonus(), System: sys,
		Characteristics: []testKitStat{}, Difficulties: []testKitDiff{}}
	if mt.rf.power != nil {
		if line, err := mt.rf.power.PowerRollOn(ctx, campaignID, "", "", false); err == nil && line.Declared {
			for _, c := range line.Characteristics {
				k.Characteristics = append(k.Characteristics, testKitStat{Key: c.Key, Label: c.Label})
			}
		}
	}
	k.Results = kitResults(rules, "")
	if rules.Tests != nil {
		for _, d := range rules.Tests.Difficulties {
			k.Difficulties = append(k.Difficulties, testKitDiff{Key: d.Key, Label: d.Label, Results: kitResults(rules, d.Key)})
		}
	}
	return k, nil
}

// kitResults lists each result at a difficulty with the totals it covers,
// worst first, as the shared judge reads them.
func kitResults(rules systems.CraftingRules, difficulty string) []testKitResult {
	tops := rules.Tiers
	if len(tops) != 2 {
		tops = systems.DefaultCraftingRules().Tiers
	}
	outs := [3]string{systems.TestFail, systems.TestSuccess, systems.TestSuccessReward}
	if d, ok := rules.TestDifficulty(difficulty); ok {
		outs = d.Outcomes
	}
	tier := [3]string{fmt.Sprintf("%d or less", tops[0]), fmt.Sprintf("%d to %d", tops[0]+1, tops[1]), fmt.Sprintf("%d or more", tops[1]+1)}
	var crit string
	if rules.Tests != nil && len(rules.Tests.Critical) > 0 {
		nums := make([]string, 0, len(rules.Tests.Critical))
		for _, c := range rules.Tests.Critical {
			nums = append(nums, fmt.Sprint(c))
		}
		crit = "Natural " + strings.Join(nums, " or ")
	}
	out := []testKitResult{}
	for _, key := range rules.TestResults(difficulty) {
		var parts []string
		for t, o := range outs {
			if o == key {
				parts = append(parts, tier[t])
			}
		}
		if crit != "" && key == systems.TestSuccessReward {
			parts = append(parts, crit)
		}
		out = append(out, testKitResult{Key: key, Words: systems.TestOutcomeLabel(key), Range: mergeRanges(parts), Success: systems.TestSucceeds(key)})
	}
	return out
}

// mergeRanges joins the ranges that land on one result.
func mergeRanges(parts []string) string {
	return strings.Join(parts, ", or ")
}
