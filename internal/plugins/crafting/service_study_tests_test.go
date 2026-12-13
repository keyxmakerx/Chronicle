package crafting

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/systems"
)

// testRules is a system that declares the Draw Steel test table.
type testRules struct{}

func (testRules) CraftingRules(context.Context, string) (systems.CraftingRules, string) {
	r, name := fakeRules{}.CraftingRules(context.Background(), "")
	r.Tests = &systems.TestRules{Skill: 2, Critical: []int{19, 20}, Difficulties: []systems.TestDifficulty{
		{Key: "easy", Label: "Easy", Outcomes: [3]string{systems.TestSuccessCost, systems.TestSuccess, systems.TestSuccessReward}},
		{Key: "medium", Label: "Medium", Outcomes: [3]string{systems.TestFail, systems.TestSuccessCost, systems.TestSuccess}},
		{Key: "hard", Label: "Hard", Outcomes: [3]string{systems.TestFailCost, systems.TestFail, systems.TestSuccess}},
	}}
	return r, name
}

// newJudgedFx is the study campaign on that system: the troll's Bloodmoss
// is a medium study, Magic or Alchemy adding 2 (Mira's sheet lists Magic),
// with a line for each result. Mira's Reason is 2.
func newJudgedFx(t *testing.T, line DropLine) *spoilFx {
	t.Helper()
	fx := newSpoilFx()
	fx.s.rules = testRules{}
	fx.s.projects.Sheets = fakeSheets{"reason": 2, "Magic": -1}
	line.ItemID, line.Mode, line.Qty, line.Study, line.StudyStat = "moss", DropTake, 2, true, "reason"
	fx.sp.drops["troll"] = DropList{PageID: "troll", Version: 1, Lines: []DropLine{line}}
	if _, err := fx.s.FightEnded(context.Background(), "c", director, Fight{Name: "Bridge", Creatures: []FightCreature{
		{PageID: "troll", Name: "Troll", Down: 1, Copies: 1}}}); err != nil {
		t.Fatalf("fight: %v", err)
	}
	return fx
}

var mediumLine = DropLine{Difficulty: "medium", Skills: []string{"magic", "Alchemy"}, Says: map[string]string{
	systems.TestFail:          "Troll blood: it should close wounds.",
	systems.TestSuccessCost:   "Drake blood. Testing used up half the vial.",
	systems.TestSuccess:       "Drake blood, from a drake the Red Tide touched.",
	systems.TestSuccessReward: "...and it stirs near Saatraaol's own blood.",
}}

func TestStudy_RollsThroughTheSystemsJudge(t *testing.T) {
	cases := []struct {
		name    string
		line    DropLine
		dice    []int
		total   int
		outcome string
		known   bool
		says    string
		recipes bool
	}{
		{"medium low fails and the line reads", mediumLine, []int{3, 3}, 6 + 2 + 2, systems.TestFail, false, mediumLine.Says[systems.TestFail], false},
		{"medium middle succeeds at a cost", mediumLine, []int{5, 5}, 10 + 2 + 2, systems.TestSuccessCost, true, mediumLine.Says[systems.TestSuccessCost], false},
		{"medium top succeeds", mediumLine, []int{8, 8}, 16 + 2 + 2, systems.TestSuccess, true, mediumLine.Says[systems.TestSuccess], false},
		{"a natural 19 rewards whatever the total", mediumLine, []int{9, 10}, 19 + 2 + 2, systems.TestSuccessReward, true, mediumLine.Says[systems.TestSuccessReward], true},
		{"natural is the dice alone: 18 plus modifiers is not a 20", DropLine{Difficulty: "hard", Skills: []string{"Magic"}}, []int{9, 9}, 18 + 2 + 2, systems.TestSuccess, true, "", false},
		{"no skill on the sheet adds nothing", DropLine{Difficulty: "medium", Skills: []string{"Alchemy"}}, []int{5, 5}, 10 + 2, systems.TestSuccessCost, true, "", false},
		{"a line with no new fields is the plain tiers", DropLine{}, []int{8, 9}, 17 + 2, systems.TestSuccessReward, true, "", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fx := newJudgedFx(t, c.line)
			got, err := fx.study(fx.lineFor(t, "Troll", "moss"), director, "mira", c.dice...)
			if err != nil {
				t.Fatal(err)
			}
			if got.Total != c.total || got.Outcome != c.outcome || got.Known != c.known || got.Says != c.says || got.Label != systems.TestOutcomeLabel(c.outcome) {
				t.Errorf("got total %d %s %q known %v says %q", got.Total, got.Outcome, got.Label, got.Known, got.Says)
			}
			if (len(got.UsedIn) > 0) != c.recipes {
				t.Errorf("recipes %v, want %v", got.UsedIn, c.recipes)
			}
			skilled := len(got.Terms) == 3
			wantSkill := c.total-got.Terms[0].N-2 == 2
			if skilled != wantSkill {
				t.Errorf("terms %+v", got.Terms)
			}
			if skilled && !strings.Contains(got.Terms[2].Text, "skill") {
				t.Errorf("the skill term doesn't say so: %+v", got.Terms[2])
			}
			// The row keeps the result and the line that was read.
			row := fx.sp.studies[0]
			if row.Result != c.outcome || row.Says != c.says {
				t.Errorf("stored %q %q", row.Result, row.Says)
			}
		})
	}
}

func TestStudy_APlayerNeverReadsThatAFailureHadAConsequence(t *testing.T) {
	line := DropLine{Difficulty: "hard", Says: map[string]string{systems.TestFailCost: "It is harmless, surely."}}
	for _, c := range []struct {
		who     Viewer
		outcome string
		label   string
	}{
		{director, systems.TestFailCost, "fails, with a consequence"},
		{player, systems.TestFail, "fails"},
	} {
		fx := newJudgedFx(t, line)
		got, err := fx.study(fx.lineFor(t, "Troll", "moss"), c.who, "mira", 1, 1)
		if err != nil || got.Known || got.Outcome != c.outcome || got.Label != c.label || got.Says != "It is harmless, surely." {
			t.Errorf("viewer %s: %+v, %v", c.who.UserID, got, err)
		}
		// The Director's history keeps the real result and the line.
		tab, _ := fx.s.Spoils(context.Background(), "c", director)
		if len(tab.Taken) != 1 || !strings.Contains(tab.Taken[0].Text, "fails, with a consequence") || !strings.Contains(tab.Taken[0].Text, "It is harmless, surely.") {
			t.Errorf("taken lately %+v", tab.Taken)
		}
	}
}

func TestStudy_TheTrayShowsTheSetupAndNoLines(t *testing.T) {
	fx := newJudgedFx(t, mediumLine)
	l := trayLine(t, fx.miraTray(t), 0, 0)
	s := l.Study
	if s.Difficulty != "" || !reflect.DeepEqual(s.Skills, []string{"magic", "Alchemy"}) || s.SkillBonus != 2 || s.Roll != "2d10 + Reason" {
		t.Errorf("study %+v", s)
	}
	// A player's chips never tell them a low roll reads wrong.
	if !reflect.DeepEqual(s.Says, []string{"not yet", "the answer, at a cost", "the answer"}) {
		t.Errorf("player chips %v", s.Says)
	}
	tab, _ := fx.s.Spoils(context.Background(), "c", director)
	if got := trayLine(t, tab.Tray, 0, 0).Study.Says; !reflect.DeepEqual(got, []string{"a wrong answer", "the answer, at a cost", "the answer"}) {
		t.Errorf("director chips %v", got)
	}
	// What the Director wrote for each result is in neither view of the tray.
	for _, tray := range [][]SpoilView{fx.miraTray(t), tab.Tray} {
		if strings.Contains(mustJSON(tray), "Troll blood") {
			t.Error("a result line leaked into the tray")
		}
	}
	if tab.Test.Skill != 2 || len(tab.Test.Difficulties) != 3 {
		t.Errorf("editor choices %+v", tab.Test)
	}
}

func TestStudy_RetryWhenTheDirectorSaysSo(t *testing.T) {
	ctx := context.Background()
	say := mediumLine
	say.Retry = RetrySay
	fx := newJudgedFx(t, say)
	id := fx.lineFor(t, "Troll", "moss")
	if _, err := fx.study(id, player, "mira", 1, 1); err != nil {
		t.Fatal(err)
	}
	// A respite changes nothing for this line.
	fx.sp.respite = len(fx.sp.studies)
	if _, err := fx.study(id, player, "mira", 9, 9); code(err) != 409 || !strings.Contains(err.Error(), "when the Director says something has changed") {
		t.Fatalf("after a respite: %v", err)
	}
	if w := trayLine(t, fx.miraTray(t), 0, 0).Study.Wait; w != "Mira tries again when the Director says something has changed" {
		t.Errorf("wait %q", w)
	}
	tab, _ := fx.s.Spoils(ctx, "c", director)
	if m := trayLine(t, tab.Tray, 0, 0).Study.Misses; !reflect.DeepEqual(m, []Named{{ID: "mira", Name: "Mira"}}) {
		t.Errorf("misses %+v", m)
	}
	if m := trayLine(t, fx.miraTray(t), 0, 0).Study.Misses; len(m) != 0 {
		t.Errorf("a player reads who is waiting: %+v", m)
	}
	// Only the Director allows another try, and only for a hero who missed.
	if err := fx.s.AllowRetry(ctx, "c", id, player, TakeInput{CharacterID: "mira"}); code(err) != 403 {
		t.Errorf("a player allowing: %v", err)
	}
	if err := fx.s.AllowRetry(ctx, "c", id, director, TakeInput{CharacterID: "tobin"}); code(err) != 422 {
		t.Errorf("a hero who never missed: %v", err)
	}
	if err := fx.s.AllowRetry(ctx, "c", id, director, TakeInput{CharacterID: "mira"}); err != nil {
		t.Fatal(err)
	}
	if w := trayLine(t, fx.miraTray(t), 0, 0).Study.Wait; w != "" {
		t.Errorf("wait after allowing %q", w)
	}
	if got, err := fx.study(id, player, "mira", 8, 8); err != nil || !got.Known {
		t.Errorf("the second try: %+v, %v", got, err)
	}
}

func TestStudy_AfterARespiteStaysTheDefault(t *testing.T) {
	ctx := context.Background()
	fx := newJudgedFx(t, mediumLine)
	id := fx.lineFor(t, "Troll", "moss")
	if _, err := fx.study(id, player, "mira", 1, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := fx.study(id, player, "mira", 9, 9); code(err) != 409 || !strings.Contains(err.Error(), "after the next respite") {
		t.Fatalf("again: %v", err)
	}
	// A respite lets her try; so does the Director's say-so.
	fx.sp.respite = len(fx.sp.studies)
	if s := trayLine(t, fx.miraTray(t), 0, 0).Study; s.Wait != "" || s.Retry != "" {
		t.Errorf("after a respite %+v", s)
	}
	if err := fx.s.AllowRetry(ctx, "c", id, director, TakeInput{CharacterID: "mira"}); err != nil {
		t.Errorf("allowing on a respite line: %v", err)
	}
}

func TestSaveDrops_StudySetup(t *testing.T) {
	ctx := context.Background()
	long := strings.Repeat("é", 501)
	cases := []struct {
		name  string
		rules RulesSource
		line  DropLine
		code  int
		want  DropLine
	}{
		{"the full setup", testRules{}, DropLine{Difficulty: "medium", Skills: []string{" Magic ", "magic", "Alchemy"}, Retry: RetrySay,
			Says: map[string]string{"fail": " wrong ", "success": "", "fail_cost": "never shown at medium"}}, 0,
			DropLine{Difficulty: "medium", Skills: []string{"Magic", "Alchemy"}, Retry: RetrySay, Says: map[string]string{"fail": "wrong"}}},
		{"respite is the same as nothing", testRules{}, DropLine{Retry: RetryRespite}, 0, DropLine{}},
		{"a difficulty the system lacks", testRules{}, DropLine{Difficulty: "brutal"}, 422, DropLine{}},
		{"a system with none drops the difficulty", fakeRules{}, DropLine{Difficulty: "medium"}, 0, DropLine{}},
		{"a result that doesn't exist", testRules{}, DropLine{Says: map[string]string{"maybe": "x"}}, 422, DropLine{}},
		{"a line over 500 characters", testRules{}, DropLine{Says: map[string]string{"fail": long}}, 422, DropLine{}},
		{"500 characters is fine", testRules{}, DropLine{Difficulty: "medium", Says: map[string]string{"fail": strings.Repeat("é", 500)}}, 0,
			DropLine{Difficulty: "medium", Says: map[string]string{"fail": strings.Repeat("é", 500)}}},
		{"too many skills", testRules{}, DropLine{Skills: []string{"a", "b", "c", "d", "e", "f", "g", "h", "i"}}, 422, DropLine{}},
		{"an unknown retry rule", testRules{}, DropLine{Retry: "never"}, 422, DropLine{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fx := newSpoilFx()
			fx.s.rules = c.rules
			in := c.line
			in.ItemID, in.Mode, in.Qty, in.Study, in.StudyStat = "moss", DropTake, 1, true, "reason"
			got, err := fx.s.SaveDrops(ctx, "c", "goblin", director, DropInput{Lines: []DropLine{in}})
			if code(err) != c.code {
				t.Fatalf("code %d (%v), want %d", code(err), err, c.code)
			}
			if c.code != 0 {
				return
			}
			want := c.want
			want.ItemID, want.Mode, want.Qty, want.Study, want.StudyStat = "moss", DropTake, 1, true, "reason"
			if !reflect.DeepEqual(got.Lines[0], want) {
				t.Errorf("saved %+v, want %+v", got.Lines[0], want)
			}
		})
	}
	// The extras mean nothing on a line that needs no study.
	fx := newSpoilFx()
	fx.s.rules = testRules{}
	got, err := fx.s.SaveDrops(ctx, "c", "goblin", director, DropInput{Lines: []DropLine{{ItemID: "moss", Mode: DropTake, Qty: 1, Difficulty: "hard", Retry: RetrySay}}})
	if err != nil || got.Lines[0].Difficulty != "" || got.Lines[0].Retry != "" {
		t.Errorf("extras on a line with no study: %+v, %v", got, err)
	}
}

func TestStudy_AnOldLineBehavesAsBefore(t *testing.T) {
	fx := newStudyFx(t)
	moss := trayLine(t, fx.miraTray(t), 0, 0).Study
	if moss.Difficulty != "" || len(moss.Skills) != 0 || moss.Retry != "" || moss.Carried != "" ||
		!reflect.DeepEqual(moss.Says, []string{"not yet", "learn what it is", "and which recipes use it"}) {
		t.Errorf("an old line's study %+v", moss)
	}
	got, err := fx.study(fx.lineFor(t, "Troll", "moss"), player, "mira", 8, 9)
	if err != nil || got.Outcome != systems.TestSuccessReward || got.Tier != nil || len(got.Terms) != 2 || got.Says != "" || len(got.UsedIn) == 0 {
		t.Errorf("old line rolled %+v, %v", got, err)
	}
}

func TestStudyCarried(t *testing.T) {
	ctx := context.Background()
	in := CarriedInput{CharacterID: "mira", ItemID: "water", StudyStat: "reason", Difficulty: "medium", Skills: []string{"Magic"},
		Says: map[string]string{systems.TestFail: "Troll blood."}}
	fx := newSpoilFx()
	fx.s.rules = testRules{}
	fx.s.projects.Sheets = fakeSheets{"reason": 2, "Magic": -1}

	if _, err := fx.s.StudyCarried(ctx, "c", player, in); code(err) != 403 {
		t.Errorf("a player: %v", err)
	}
	bad := in
	bad.ItemID = "potion" // Mira's pack holds none
	if _, err := fx.s.StudyCarried(ctx, "c", director, bad); code(err) != 422 {
		t.Errorf("an item she doesn't carry: %v", err)
	}
	bad = in
	bad.CharacterID = "moss"
	if _, err := fx.s.StudyCarried(ctx, "c", director, bad); code(err) != 404 {
		t.Errorf("not a hero: %v", err)
	}
	if _, err := fx.s.StudyCarried(ctx, "c", director, in); err != nil {
		t.Fatal(err)
	}
	if _, err := fx.s.StudyCarried(ctx, "c", director, in); code(err) != 409 {
		t.Errorf("twice: %v", err)
	}

	// A locked line for Mira; a player reads nothing of the item.
	l := trayLine(t, fx.miraTray(t), 0, 0)
	if !l.Locked || l.Name != unidentified || l.ItemID != "" || l.Mode != DropCarried || l.Study.Carried != "Mira" || l.Study.Difficulty != "" {
		t.Errorf("tray line %+v", l)
	}
	id := l.ID

	// Nothing moves it: not Give, Harvest, Take, for the Director either.
	for _, v := range []Viewer{player, director} {
		if _, err := fx.s.TakeSpoil(ctx, "c", id, v, TakeInput{CharacterID: "mira"}); code(err) != 422 {
			t.Errorf("take by %s: %v", v.UserID, err)
		}
	}
	// Only the hero who carries it studies it.
	if _, err := fx.study(id, director, "tobin", 9, 9); code(err) != 422 {
		t.Errorf("another hero: %v", err)
	}
	// A miss leaves it where it is, to try again after a respite.
	if got, err := fx.study(id, player, "mira", 1, 1); err != nil || got.Known || got.Lost || got.Says != "Troll blood." {
		t.Fatalf("miss %+v, %v", got, err)
	}
	if fx.sp.lines[id].Status != SpoilWaiting {
		t.Errorf("a miss changed the line: %+v", fx.sp.lines[id])
	}
	fx.sp.respite = len(fx.sp.studies)
	got, err := fx.study(id, player, "mira", 8, 8)
	if err != nil || !got.Known || got.Item != "Spring water" || got.Outcome != systems.TestSuccess {
		t.Fatalf("success %+v, %v", got, err)
	}
	// The party knows it; the line is done; the pack was never touched.
	if len(fx.arm.spoils) != 0 || len(fx.arm.given) != 0 || len(fx.arm.spent) != 0 || len(fx.arm.gaveFor) != 0 {
		t.Errorf("the pack moved: %+v", fx.arm)
	}
	if _, ok := fx.sp.known["water"]; !ok || fx.sp.lines[id].Status != SpoilCleared {
		t.Errorf("known %v, line %+v", fx.sp.known, fx.sp.lines[id])
	}
	if _, err := fx.s.StudyCarried(ctx, "c", director, in); code(err) != 422 {
		t.Errorf("studying what the party knows: %v", err)
	}
}

func TestStudy_ADeadStudyLeavesNoLockedRow(t *testing.T) {
	fx := newJudgedFx(t, mediumLine)
	ctx, cancel := context.WithCancel(context.Background())
	fx.sp.finishErr, fx.sp.failHook = errors.New("db gone"), cancel
	fx.dice = []int{1, 1}
	if _, err := fx.s.StudySpoil(ctx, "c", fx.lineFor(t, "Troll", "moss"), director, TakeInput{CharacterID: "mira"}); err == nil {
		t.Fatal("the study should have failed")
	}
	if !fx.sp.deleted[1] {
		t.Fatalf("the unfinished row was kept: %v", fx.sp.deleted)
	}
	if fx.sp.deleteCtx != nil {
		t.Errorf("the cleanup ran on the cancelled context: %v", fx.sp.deleteCtx)
	}
	fx.sp.finishErr = nil
	if _, err := fx.study(fx.lineFor(t, "Troll", "moss"), director, "mira", 1, 1); err != nil {
		t.Errorf("the hero is still locked out: %v", err)
	}
}

// studyTier is a study result's tier, -1 when the result leaves it out.
func studyTier(r *StudyResult) int {
	if r.Tier == nil {
		return -1
	}
	return *r.Tier
}

func TestStudy_APlayerIsNeverToldTheTierOrTheDifficulty(t *testing.T) {
	fx := newJudgedFx(t, DropLine{Difficulty: "hard", Says: map[string]string{systems.TestFailCost: "Harmless."}})
	got, err := fx.study(fx.lineFor(t, "Troll", "moss"), player, "mira", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(got)
	if got.Tier != nil || strings.Contains(string(b), `"tier"`) || got.Outcome != systems.TestFail || got.Says != "Harmless." || !got.Player {
		t.Errorf("a player's result gives the tier away or lost the line: %s", b)
	}
	var seen *StudyView
	for _, sp := range fx.miraTray(t) {
		for _, l := range sp.Lines {
			if l.Study != nil {
				seen = l.Study
			}
		}
	}
	if seen == nil || seen.Difficulty != "" {
		t.Errorf("a player reads the difficulty: %+v", seen)
	}
}

func TestStudy_TheDirectorStillSeesTheTier(t *testing.T) {
	fx := newJudgedFx(t, mediumLine)
	got, err := fx.study(fx.lineFor(t, "Troll", "moss"), director, "mira", 8, 8)
	if err != nil || got.Tier == nil || *got.Tier != 2 || got.Player {
		t.Fatalf("got %+v %v", got, err)
	}
}

func TestStudy_TheDirectorStillReadsTheDifficulty(t *testing.T) {
	fx := newJudgedFx(t, mediumLine)
	cc, err := fx.s.Character(context.Background(), "c", "mira", director)
	if err != nil {
		t.Fatal(err)
	}
	if l := trayLine(t, cc.Spoils, 0, 0); l.Study == nil || l.Study.Difficulty != "Medium" {
		t.Errorf("the Director's line %+v", l.Study)
	}
}
