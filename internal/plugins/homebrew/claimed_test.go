package homebrew

import (
	"context"
	"testing"
)

// A request that drops after a run is claimed must not leave it running: each
// of the three ways in still records how it ended.
func TestAClaimedRunFinishesWhenTheRequestDrops(t *testing.T) {
	check := func(t *testing.T, runs *fakeRuns, id string, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if got := runs.runs[id].Status; got != RunDone {
			t.Errorf("status = %q, want %q", got, RunDone)
		}
	}
	t.Run("run", func(t *testing.T) {
		rg := newRunRig(t)
		ctx, cancel := context.WithCancel(context.Background())
		if err := rg.svc.reg.RegisterAction(ActionDef{Name: "drop", Label: "Drop", Check: okCheck, Waits: true,
			Run: func(context.Context, string, Act) (string, error) { cancel(); return "Done.", nil }}); err != nil {
			t.Fatal(err)
		}
		rg.save(t, "Rest", nil, Rule{When: When{Event: "rest"}, Timing: TimingHeld, Then: []Do{{Action: "drop"}}})
		if err := rg.svc.Fire(context.Background(), camp, dm, Fired{Event: "rest"}); err != nil {
			t.Fatal(err)
		}
		id := rg.runs.order[0]
		_, err := rg.svc.RunHeld(ctx, camp, id, dm)
		check(t, rg.runs, id, err)
	})
	t.Run("answer", func(t *testing.T) {
		or := newOwnerRig(t)
		ctx, cancel := context.WithCancel(context.Background())
		or.during = cancel
		id := or.plea(t, "Pact", "copy-1").ID
		_, err := or.svc.Answer(ctx, camp, id, dm, AnswerInput{Answer: AnswerYes})
		check(t, or.runs, id, err)
	})
	t.Run("roll", func(t *testing.T) {
		rr := newRollRig(t)
		rr.total = 20
		ctx, cancel := context.WithCancel(context.Background())
		rr.during = cancel
		id := rr.rollRecipe(t, miraFires, "hero-1", false).ID
		_, err := rr.svc.Roll(ctx, camp, id, miraFires)
		check(t, rr.runs, id, err)
	})
}
