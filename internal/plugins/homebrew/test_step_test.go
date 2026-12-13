package homebrew

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

type fakeTries struct {
	rows    map[TryKey]Try
	allowed []TryKey
}

func (f *fakeTries) Get(_ context.Context, k TryKey) (Try, bool, error) {
	t, ok := f.rows[k]
	return t, ok, nil
}
func (f *fakeTries) Record(_ context.Context, k TryKey, at time.Time) error {
	f.rows[k] = Try{At: at}
	return nil
}
func (f *fakeTries) Allow(_ context.Context, k TryKey) (bool, error) {
	t, ok := f.rows[k]
	t.Allowed = true
	f.rows[k] = t
	f.allowed = append(f.allowed, k)
	return ok, nil
}

func (f *fakeTries) DeleteRecipe(_ context.Context, c, r string) error {
	for k := range f.rows {
		if k.CampaignID == c && k.RecipeID == r {
			delete(f.rows, k)
		}
	}
	return nil
}

type testRig struct {
	*rollRig
	tries   *fakeTries
	blocked string
}

type testArgs struct {
	Results map[string][]Do `json:"results"`
}

// newTestRig is the roll rig with a "test" step holding steps per result
// ("fail" below 12, "win" from 12), the tell step and the only-if step.
func newTestRig(t *testing.T) *testRig {
	t.Helper()
	tr := &testRig{rollRig: newRollRig(t), tries: &fakeTries{rows: map[TryKey]Try{}}}
	tr.svc.tries = tr.tries
	reg := tr.svc.reg
	for _, a := range []ActionDef{Tell(), OnlyIf()} {
		if err := reg.RegisterAction(a); err != nil {
			t.Fatal(err)
		}
	}
	offer := func(context.Context, string, Act) (RollOffer, error) {
		return RollOffer{Label: "Reason", Formula: "2d10+2", Test: true}, nil
	}
	err := reg.RegisterAction(ActionDef{Name: "test", Label: "The player makes a test", Check: okCheck, Gives: TestGives,
		Inner: &Inner{
			Read: func(raw json.RawMessage) (map[string][]Do, error) {
				var a testArgs
				return a.Results, json.Unmarshal(raw, &a)
			},
			Write: func(_ json.RawMessage, l map[string][]Do) (json.RawMessage, error) {
				return json.Marshal(testArgs{Results: l})
			},
		},
		Rolls: &PlayerRoll{Offer: offer,
			Roll: func(ctx context.Context, c string, a Act) (Rolled, error) {
				o, _ := offer(ctx, c, a)
				return Rolled{RollOffer: o, Total: tr.total, RollID: "roll-1", Natural: tr.total - 2}, nil
			},
			Judge: func(_ context.Context, c string, a Act, got Rolled) (Verdict, error) {
				var args testArgs
				_ = json.Unmarshal(a.Args, &args)
				key := TryKey{CampaignID: c, RecipeID: a.RecipeID, Step: "s", Hero: "hero-1"}
				now := time.Now().UTC()
				_ = tr.tries.Record(context.Background(), key, now)
				ref := &TryRef{Key: key, Rule: RetryManual, Hero: "Tam", At: now}
				if got.Total >= 12 {
					return Verdict{Result: "success", Words: "succeeds", Succeeded: true, Natural: got.Natural, Steps: args.Results["success"], Try: ref}, nil
				}
				return Verdict{Result: "fail", Words: "fails", Natural: got.Natural, Steps: args.Results["fail"], Try: ref}, nil
			},
			Admit: func(context.Context, string, Act) (string, error) { return tr.blocked, nil }}})
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

const testSteps = `{"results":{
	"fail":[{"action":"tell","args":{"text":"Troll blood. It should close wounds."}},{"action":"add","part":"a"}],
	"success":[{"action":"tell","args":{"text":"Drake blood."}},{"action":"only-if","args":{"test":"outcome","is":"success"}},{"action":"add","part":"b"}]}}`

func (tr *testRig) fireTest(t *testing.T) Run {
	t.Helper()
	tr.save(t, "Black blood", []Part{counter("a"), counter("b"), counter("c")},
		Rule{When: When{Event: "rest"}, Timing: TimingNow, Then: []Do{
			{Action: "test", Args: raw(testSteps)},
			{Action: "add", Part: "c"}}})
	if err := tr.svc.Fire(context.Background(), camp, miraFires, Fired{Event: "rest", Scope: "hero-1"}); err != nil {
		t.Fatal(err)
	}
	for _, id := range tr.runs.order {
		if r := tr.runs.runs[id]; r.Asked > 0 {
			return r
		}
	}
	t.Fatalf("no run stopped: %v", tr.statuses())
	return Run{}
}

func TestTestRunsTheStepsOfItsResult(t *testing.T) {
	tests := []struct {
		name      string
		total     int
		a, b, c   int
		state     string
		told      string
		line      string
		succeeded bool
	}{
		{"a failure runs its steps and reads as true", 9, 1, 0, 1, AskMissed, "Troll blood. It should close wounds.", `Told the hero, and it reads as true: "Troll blood`, false},
		{"a success runs its steps, an Only if reading the outcome, and what follows", 14, 0, 1, 1, AskRolled, "Drake blood.", `Told the hero: "Drake blood."`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			tr := newTestRig(t)
			r := tr.fireTest(t)
			tr.total = tt.total
			got, err := tr.svc.Roll(ctx, camp, r.ID, mira)
			if err != nil {
				t.Fatal(err)
			}
			if got.State != AskTested || got.Roll == nil || !got.Roll.Test || got.Roll.Made {
				t.Fatalf("view = %+v roll %+v", got, got.Roll)
			}
			// The player is never told how it came out, only what they were told.
			if b, _ := json.Marshal(got); strings.Contains(string(b), "fail") || strings.Contains(string(b), "succeed") {
				t.Errorf("the player's view gives the result away: %s", b)
			}
			if len(got.Told) != 1 || got.Told[0] != tt.told {
				t.Errorf("told = %q", got.Told)
			}
			if tr.values["a"] != tt.a || tr.values["b"] != tt.b || tr.values["c"] != tt.c {
				t.Errorf("values = %v", tr.values)
			}
			stored := tr.runs.runs[r.ID]
			if stored.Status != RunDone {
				t.Errorf("status = %s", stored.Status)
			}
			if !strings.Contains(strings.Join(stored.Lines, "\n"), tt.line) {
				t.Errorf("lines = %q", stored.Lines)
			}
			var p map[string]any
			_ = json.Unmarshal(stored.Payload, &p)
			if p["passed"] != map[bool]string{true: "yes", false: "no"}[tt.succeeded] || int(p["total"].(float64)) != tt.total {
				t.Errorf("payload = %s", stored.Payload)
			}
			// The Director's drawer shows the record, not the hero's words alone.
			d, _ := tr.svc.Drawer(ctx, camp, dm)
			if len(d.Recent) == 0 {
				t.Fatal("no recent run")
			}
		})
	}
}

func TestTestOnlyIfAfterTheOutcomeSkipsTheRest(t *testing.T) {
	ctx := context.Background()
	tr := newTestRig(t)
	tr.save(t, "Gate", []Part{counter("a")}, Rule{When: When{Event: "rest"}, Timing: TimingNow, Then: []Do{
		{Action: "test", Args: raw(`{"results":{}}`)},
		{Action: "only-if", Args: raw(`{"test":"passed","is":"yes"}`)},
		{Action: "add", Part: "a"}}})
	if err := tr.svc.Fire(ctx, camp, miraFires, Fired{Event: "rest", Scope: "hero-1"}); err != nil {
		t.Fatal(err)
	}
	r := tr.runs.runs[tr.runs.order[0]]
	tr.total = 5
	if _, err := tr.svc.Roll(ctx, camp, r.ID, mira); err != nil {
		t.Fatal(err)
	}
	if tr.values["a"] != 0 {
		t.Errorf("a failed test passed an Only if passed = yes: %v", tr.values)
	}
}

func TestTestValidatesItsStepsRecursively(t *testing.T) {
	tr := newTestRig(t)
	n := 0
	save := func(args string, then ...Do) error {
		n++
		_, err := tr.svc.Create(context.Background(), camp, dm, RecipeInput{Name: "Recipe " + strings.Repeat("x", n), Doc: Doc{
			Parts: []Part{counter("a"), counter("b")},
			Rules: []Rule{{When: When{Event: "rest"}, Timing: TimingNow, Then: append([]Do{{Action: "test", Args: raw(args)}}, then...)}}}})
		return err
	}
	nest := func(depth int) string {
		s := `{"results":{"fail":[{"action":"tell","args":{"text":"x"}}]}}`
		for i := 0; i < depth; i++ {
			s = `{"results":{"fail":[{"action":"test","args":` + s + `}]}}`
		}
		return s
	}
	steps := strings.Repeat(`{"action":"tell","args":{"text":"x"}},`, MaxThen+1)
	tests := []struct {
		name string
		args string
		bad  string
	}{
		{"a good test", testSteps, ""},
		{"a step the campaign lacks, inside a result", `{"results":{"fail":[{"action":"nope"}]}}`, "which this campaign doesn't have"},
		{"a tell with no words", `{"results":{"fail":[{"action":"tell","args":{"text":""}}]}}`, "write what the hero is told"},
		{"a tell too long", `{"results":{"fail":[{"action":"tell","args":{"text":"` + strings.Repeat("a", 501) + `"}}]}}`, "too long"},
		{"an Only if testing a value nothing carries", `{"results":{"fail":[{"action":"only-if","args":{"test":"colour","is":"red"}}]}}`, "doesn't carry"},
		{"a part the recipe lacks", `{"results":{"fail":[{"action":"add","part":"zzz"}]}}`, "zzz"},
		{"too many steps in one result", `{"results":{"fail":[` + strings.TrimSuffix(steps, ",") + `]}}`, "at most"},
		{"a test inside a result, still within the limit", nest(1), ""},
		{"nested past the limit", nest(maxInnerDepth + 1), "nested too deep"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := save(tt.args)
			if tt.bad == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.bad) {
				t.Fatalf("err = %v, want %q", err, tt.bad)
			}
		})
	}
}

func TestTestTurnsAwayAHeroWhoMayNotTryAgain(t *testing.T) {
	ctx := context.Background()
	tr := newTestRig(t)
	tr.blocked = "This hero already tried this test. They can try it again when the Director allows it."
	r := tr.fireTest(t)
	stored := tr.runs.runs[r.ID]
	if stored.Status != RunDone || stored.Answer == nil || stored.Answer.Test == nil || stored.Answer.Test.Blocked != tr.blocked {
		t.Fatalf("run = %+v", stored)
	}
	mine, err := tr.svc.MyAsks(ctx, camp, mira)
	if err != nil {
		t.Fatal(err)
	}
	if len(mine) != 1 || mine[0].State != AskBlocked || mine[0].Blocked != tr.blocked || mine[0].CanRoll {
		t.Fatalf("asks = %+v", mine)
	}
	if _, err := tr.svc.Roll(ctx, camp, r.ID, mira); appCode(err) != 409 {
		t.Errorf("roll = %v, want 409", err)
	}
}

func TestAllowAnotherTry(t *testing.T) {
	ctx := context.Background()
	tr := newTestRig(t)
	r := tr.fireTest(t)
	tr.total = 5
	if _, err := tr.svc.Roll(ctx, camp, r.ID, mira); err != nil {
		t.Fatal(err)
	}
	d, err := tr.svc.Drawer(ctx, camp, dm)
	if err != nil {
		t.Fatal(err)
	}
	var rv *RunView
	for i := range d.Recent {
		if d.Recent[i].ID == r.ID {
			rv = &d.Recent[i]
		}
	}
	if rv == nil || rv.AllowRetry == nil || rv.AllowRetry.Hero != "Tam" {
		t.Fatalf("recent = %+v", d.Recent)
	}
	if _, err := tr.svc.AllowRetry(ctx, camp, r.ID, mira); appCode(err) != 403 {
		t.Errorf("a player allowing their own retry = %v, want 403", err)
	}
	out, err := tr.svc.AllowRetry(ctx, camp, r.ID, dm)
	if err != nil {
		t.Fatal(err)
	}
	if out.AllowRetry != nil || len(tr.tries.allowed) != 1 {
		t.Errorf("after allowing: %+v, allowed %v", out.AllowRetry, tr.tries.allowed)
	}
	// Nothing is left to allow, and another test's run has nothing to allow.
	if _, err := tr.svc.AllowRetry(ctx, camp, "no-such-run", dm); appCode(err) != 404 {
		t.Errorf("unknown run = %v, want 404", err)
	}
}

func TestTellCheck(t *testing.T) {
	tests := []struct {
		name, args, want string
	}{
		{"words", `{"text":"  Drake   blood. "}`, `{"text":"Drake blood."}`},
		{"empty", `{"text":" "}`, ""},
		{"another arg", `{"text":"x","by":1}`, ""},
		{"a line break", "{\"text\":\"a\\nb\"}", `{"text":"a b"}`},
		{"500 characters", `{"text":"` + strings.Repeat("é", 500) + `"}`, `{"text":"` + strings.Repeat("é", 500) + `"}`},
		{"501 characters", `{"text":"` + strings.Repeat("é", 501) + `"}`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := checkTell(context.Background(), "c", raw(tt.args))
			if tt.want == "" {
				if err == nil {
					t.Fatalf("took %s", got)
				}
				return
			}
			if err != nil || string(got) != tt.want {
				t.Fatalf("got %s, %v", got, err)
			}
		})
	}
}

func TestInnerRegistration(t *testing.T) {
	reg := NewRegistry()
	if err := reg.RegisterAction(ActionDef{Name: "x", Label: "X", Check: okCheck, Inner: &Inner{}}); err == nil {
		t.Error("an Inner with no Read and Write was taken")
	}
}

func TestCatalogTellsTheToolAboutATestStep(t *testing.T) {
	tr := newTestRig(t)
	c := tr.svc.reg.Catalog()
	var got CatalogEntry
	for _, a := range c.Actions {
		if a.Name == "test" {
			got = a
		}
	}
	if !got.Inner || !got.Rolls || len(got.Gives) != 4 {
		t.Fatalf("entry = %+v", got)
	}
	tail := catalogTail(got)
	for _, want := range []string{"`results` maps a result key", "reads as true", "`outcome`", "`passed`", "an `only-if` step to test"} {
		if !strings.Contains(tail, want) {
			t.Errorf("the tool's line lacks %q:\n%s", want, tail)
		}
	}
}

func TestWaitingTestSaysItIsATest(t *testing.T) {
	ctx := context.Background()
	tr := newTestRig(t)
	tr.fireTest(t)
	d, err := tr.svc.Drawer(ctx, camp, dm)
	if err != nil || len(d.Waiting) != 1 {
		t.Fatalf("drawer = %+v, %v", d, err)
	}
	if w := d.Waiting[0].Waits; !strings.Contains(w, "to make a test, rolling Reason (2d10+2)") {
		t.Errorf("waits = %q", w)
	}
}

func TestRollAdmitsAgainBeforeRolling(t *testing.T) {
	ctx := context.Background()
	tr := newTestRig(t)
	r := tr.fireTest(t)
	// Another run of the same test used the hero's try after this one stopped.
	tr.blocked = "This hero already tried this test."
	tr.total = 14
	if _, err := tr.svc.Roll(ctx, camp, r.ID, mira); err != nil {
		t.Fatal(err)
	}
	stored := tr.runs.runs[r.ID]
	if stored.Status != RunDone || stored.Answer == nil || stored.Answer.Test == nil || stored.Answer.Test.Blocked != tr.blocked {
		t.Fatalf("run = %+v", stored)
	}
	if stored.Answer.Roll != nil || tr.values["b"] != 0 || tr.values["c"] != 0 {
		t.Errorf("the hero rolled anyway: %+v %v", stored.Answer.Roll, tr.values)
	}
}

func TestSpliceResultGivesEveryStepAStablePath(t *testing.T) {
	rule := Rule{Then: []Do{{Action: "test"}, {Action: "test"}}}
	got := spliceResult(rule, 0, "success", []Do{{Action: "tell"}, {Action: "test"}})
	var paths []string
	for _, d := range got.Then {
		paths = append(paths, d.Path)
	}
	want := []string{"0", "0/success.0", "0/success.1", "1"}
	if strings.Join(paths, ",") != strings.Join(want, ",") {
		t.Errorf("paths = %v, want %v", paths, want)
	}
}

func TestDeletingARecipeForgetsItsTries(t *testing.T) {
	ctx := context.Background()
	tr := newTestRig(t)
	r := tr.fireTest(t)
	tr.total = 14
	if _, err := tr.svc.Roll(ctx, camp, r.ID, mira); err != nil {
		t.Fatal(err)
	}
	other := TryKey{CampaignID: camp, RecipeID: "someone-else", Step: "s", Hero: "hero-1"}
	tr.tries.rows[other] = Try{}
	if len(tr.tries.rows) != 2 {
		t.Fatalf("rows = %v", tr.tries.rows)
	}
	if err := tr.svc.Delete(ctx, camp, r.RecipeID, dm); err != nil {
		t.Fatal(err)
	}
	if _, kept := tr.tries.rows[other]; len(tr.tries.rows) != 1 || !kept {
		t.Errorf("rows after delete = %v", tr.tries.rows)
	}
}
