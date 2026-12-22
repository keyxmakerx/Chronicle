package homebrew

import (
	"context"
	"testing"
	"time"
)

func inBrowser(v *RunView) []string {
	out := []string{}
	for _, st := range v.InBrowser {
		out = append(out, st.Part+string(st.Args))
	}
	return out
}

// The page runs only the browser steps the rule got to: one after a failed
// "Only if", or after a question still waiting, stays unrun.
func TestRunNamesOnlyTheBrowserStepsItReached(t *testing.T) {
	step := func(n string) Do { return Do{Action: "browser", Args: raw(`{"n":` + n + `}`)} }
	tests := []struct {
		name string
		then []Do
		want int
	}{
		{"all of them when the rule finishes", []Do{step("1"), onlyIf("kind", "Fate"), step("2")}, 2},
		{"none past a failed Only if", []Do{step("1"), onlyIf("kind", "Embers"), step("2")}, 1},
		{"none past a step that failed", []Do{step("1"), {Action: "boom"}, step("2")}, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			rg := onlyIfRig(t)
			rg.save(t, "R", nil, Rule{When: When{Event: "draw"}, Timing: TimingHeld, Then: tt.then})
			if err := rg.svc.Fire(ctx, camp, dm, Fired{Event: "draw", Payload: drew("Fate", 1)}); err != nil {
				t.Fatal(err)
			}
			got, err := rg.svc.RunHeld(ctx, camp, rg.runs.order[0], dm)
			if err != nil {
				t.Fatal(err)
			}
			if n := len(got.InBrowser); n != tt.want {
				t.Fatalf("browser steps %v, want %d", inBrowser(got), tt.want)
			}
		})
	}
}

func TestAnswerNamesTheBrowserStepsItReachedAsChanged(t *testing.T) {
	ctx := context.Background()
	ar := newAskRig(t)
	ar.save(t, "R", nil, Rule{When: When{Event: "rest"}, Timing: TimingNow, Then: []Do{
		{Action: AskAction, Args: raw(`{"ask":"wants to draw a card"}`)},
		{Action: "browser", Args: raw(`{"n":1}`)}, {Action: "boom"}, {Action: "browser", Args: raw(`{"n":3}`)}}})
	if err := ar.svc.Fire(ctx, camp, miraFires, Fired{Event: "rest", Scope: "hero-1"}); err != nil {
		t.Fatal(err)
	}
	got, err := ar.svc.Answer(ctx, camp, ar.runs.order[0], dm, AnswerInput{Answer: AnswerYes, Steps: []StepEdit{{Step: 1, Args: raw(`{"n":9}`)}}})
	if err != nil {
		t.Fatal(err)
	}
	if n := inBrowser(got); len(n) != 1 || n[0] != `{"n":9}` {
		t.Fatalf("browser steps = %v, want the changed first one alone", n)
	}
}

// A Director's change to a step keeps the step's place in the saved recipe,
// which is what a later test's retry rule is counted by.
func TestAnswerKeepsAStepsPlace(t *testing.T) {
	rg := newRunRig(t)
	rule := Rule{When: When{Event: "rest"}, Then: []Do{
		{Action: "hand", Path: "0"}, {Action: "hand", Path: "0/success.0"}, {Action: "hand", Path: "1"}}}
	docs := rg.svc.stepRecipes(context.Background(), camp, Recipe{ID: "r"})
	got, _, err := rg.svc.applyEdits(context.Background(), camp, docs, Run{Rule: rule, Asked: 1}, []StepEdit{{Step: 2, Args: raw(`{"n":1}`)}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Then[2].Path != "1" {
		t.Fatalf("path = %q, want 1", got.Then[2].Path)
	}
}

// A run whose process died while it ran is ended, so it does not read as
// running for ever; one still inside its time is left alone.
func TestEndStuckRuns(t *testing.T) {
	ctx := context.Background()
	rg := newRunRig(t)
	now := time.Now().UTC()
	old, fresh := now.Add(-2*stuckAfter), now.Add(-time.Second)
	for id, at := range map[string]*time.Time{"old": &old, "fresh": &fresh} {
		_ = rg.runs.CreateRun(ctx, Run{ID: id, CampaignID: camp, Status: RunRunning, Lines: []string{"First step."}, DoneAt: at, CreatedAt: now})
	}
	_ = rg.runs.CreateRun(ctx, Run{ID: "held", CampaignID: camp, Status: RunHeld, CreatedAt: old})
	if err := rg.svc.EndStuckRuns(ctx); err != nil {
		t.Fatal(err)
	}
	if r := rg.runs.runs["old"]; r.Status != RunFailed || len(r.Lines) != 2 || r.Lines[1] != stuckLine {
		t.Fatalf("old run = %s %q", r.Status, r.Lines)
	}
	if rg.runs.runs["fresh"].Status != RunRunning || rg.runs.runs["held"].Status != RunHeld {
		t.Fatalf("another run was touched: %+v", rg.runs.runs)
	}
}
