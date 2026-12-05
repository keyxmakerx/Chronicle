package homebrew

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// onlyIfRig adds an event that carries a kind (a name) and a total (a
// number), and the Only if step, to the run rig.
func onlyIfRig(t *testing.T) *runRig {
	t.Helper()
	rg := newRunRig(t)
	reg := rg.svc.reg
	if err := reg.RegisterEvent(EventDef{Name: "draw", Label: "A card is drawn", Check: okCheck,
		Carries: []Carried{{Name: "kind", Label: "Kind"}, {Name: "total", Label: "Total", Number: true}}}); err != nil {
		t.Fatal(err)
	}
	if err := reg.RegisterAction(OnlyIf()); err != nil {
		t.Fatal(err)
	}
	return rg
}

func onlyIf(test, is string) Do {
	b, _ := json.Marshal(map[string]string{"test": test, "is": is})
	return Do{Action: OnlyIfAction, Args: b}
}

func drew(kind string, total int) json.RawMessage {
	b, _ := json.Marshal(map[string]any{"kind": kind, "total": total})
	return b
}

func TestOnlyIf_PassesAndFails(t *testing.T) {
	tests := []struct {
		name    string
		do      Do
		payload json.RawMessage
		runs    bool // the step after the test ran
	}{
		{"text equal", onlyIf("kind", "Fate"), drew("Fate", 3), true},
		{"text without case or spacing", onlyIf("kind", "  fate  "), drew("FATE", 3), true},
		{"text differs", onlyIf("kind", "Fate"), drew("Embers", 3), false},
		{"number equal", onlyIf("total", "15"), drew("x", 15), true},
		{"number differs", onlyIf("total", "15"), drew("x", 14), false},
		{"or more met", onlyIf("total", "15 or more"), drew("x", 18), true},
		{"or more on the edge", onlyIf("total", "15 or more"), drew("x", 15), true},
		{"or more missed", onlyIf("total", "15 or more"), drew("x", 14), false},
		{"or less met", onlyIf("total", "3 OR LESS"), drew("x", 3), true},
		{"or less missed", onlyIf("total", "3 or less"), drew("x", 4), false},
		{"carried as null is not met", onlyIf("total", "0 or less"), json.RawMessage(`{"kind":"x","total":null}`), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rg := onlyIfRig(t)
			rg.save(t, "R", []Part{counter("a")},
				Rule{When: When{Event: "draw"}, Timing: TimingNow, Then: []Do{tt.do, {Action: "add", Part: "a"}}})
			if err := rg.svc.Fire(context.Background(), camp, dm, Fired{Event: "draw", Payload: tt.payload}); err != nil {
				t.Fatal(err)
			}
			if ran := rg.values["a"] == 1; ran != tt.runs {
				t.Fatalf("step after ran = %v, want %v (runs %v)", ran, tt.runs, rg.statuses())
			}
			if !tt.runs && len(rg.runs.order) != 0 {
				t.Fatalf("a rule stopped by its first test must leave no run, got %v", rg.statuses())
			}
		})
	}
}

func TestOnlyIf_MidRuleFailureIsADoneRunNotAnError(t *testing.T) {
	rg := onlyIfRig(t)
	rg.save(t, "R", []Part{counter("a")},
		Rule{When: When{Event: "draw"}, Timing: TimingNow, Then: []Do{{Action: "add", Part: "a"}, onlyIf("kind", "Fate"), {Action: "add", Part: "a"}}})
	if err := rg.svc.Fire(context.Background(), camp, dm, Fired{Event: "draw", Payload: drew("Embers", 1)}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(rg.statuses(), ","); got != "done" || rg.values["a"] != 1 {
		t.Fatalf("runs %s, value %d: the step before ran, the one after did not", got, rg.values["a"])
	}
	line := strings.Join(rg.runs.runs[rg.runs.order[0]].Lines, "|")
	if !strings.Contains(line, "it was Embers, so the rest of this rule was skipped") {
		t.Fatalf("lines = %q", line)
	}
}

func TestOnlyIf_DoesNotHoldARuleThatFailsIt(t *testing.T) {
	rg := onlyIfRig(t)
	rg.save(t, "R", nil,
		Rule{When: When{Event: "draw"}, Timing: TimingNow, Then: []Do{onlyIf("kind", "Fate"), {Action: "big"}}})
	ctx := context.Background()
	if err := rg.svc.Fire(ctx, camp, dm, Fired{Event: "draw", Payload: drew("Embers", 1)}); err != nil {
		t.Fatal(err)
	}
	if len(rg.runs.order) != 0 {
		t.Fatalf("a failed test must not put a Waits rule in the drawer: %v", rg.statuses())
	}
	if err := rg.svc.Fire(ctx, camp, dm, Fired{Event: "draw", Payload: drew("Fate", 1)}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(rg.statuses(), ","); got != "held" {
		t.Fatalf("a passing test leaves the Waits rule held: %s", got)
	}
	d, _ := rg.svc.Drawer(ctx, camp, dm)
	if s := d.Waiting[0].Steps; s[0].ByHand || s[0].Browser {
		t.Fatalf("a test is neither by hand nor in the browser: %+v", s[0])
	}
	// Running it later tests again, with the payload kept on the run.
	v, err := rg.svc.RunHeld(ctx, camp, d.Waiting[0].ID, dm)
	if err != nil || v.Status != RunDone || rg.big != 1 {
		t.Fatalf("run %+v err %v big %d", v, err, rg.big)
	}
	if last := rg.acts[len(rg.acts)-1]; !strings.Contains(string(last.Payload), `"kind":"Fate"`) {
		t.Fatalf("the action must see the payload, got %q", last.Payload)
	}
}

func TestOnlyIf_SaveChecksWhatTheEventCarries(t *testing.T) {
	rg := onlyIfRig(t)
	n := 0
	save := func(event string, do Do) error {
		n++
		_, err := rg.svc.Create(context.Background(), camp, dm, RecipeInput{Name: fmt.Sprintf("R%d", n), Doc: Doc{Rules: []Rule{
			{When: When{Event: event}, Timing: TimingNow, Then: []Do{do, {Action: "boom"}}}}}})
		return err
	}
	tests := []struct {
		name  string
		event string
		do    Do
		want  string // "" saves
	}{
		{"a carried name", "draw", onlyIf("kind", "Fate"), ""},
		{"a carried number as a range", "draw", onlyIf("total", "9 or more"), ""},
		{"a value the event never carried", "draw", onlyIf("deck", "Fate"), `doesn't carry "deck"`},
		{"an event that carries nothing", "quiet", onlyIf("kind", "Fate"), "carries nothing to test"},
		{"a number tested as words", "draw", onlyIf("total", "big"), "is a number"},
		{"no value named", "draw", onlyIf("", "x"), "name the value"},
		{"nothing to compare with", "draw", onlyIf("kind", "  "), "say what the value must be"},
		{"a part", "draw", Do{Action: OnlyIfAction, Part: "a", Args: raw(`{"test":"kind","is":"x"}`)}, "doesn't take a part"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := save(tt.event, tt.do)
			if tt.want == "" {
				if err != nil {
					t.Fatalf("want it saved: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want one saying %q", err, tt.want)
			}
		})
	}
}

func TestOnlyIf_StoresANumberTestInOneSpelling(t *testing.T) {
	got, err := checkOnlyIf(context.Background(), "c", raw(`{"test":"total","is":"  15   OR  More "}`))
	if err != nil || string(got) != `{"test":"total","is":"15 or more"}` {
		t.Fatalf("got %s, %v", got, err)
	}
}

func TestOnlyIf_AMissingValueIsAnErrorNotAQuietSkip(t *testing.T) {
	rg := onlyIfRig(t)
	rg.save(t, "R", nil, Rule{When: When{Event: "draw"}, Timing: TimingNow, Then: []Do{onlyIf("kind", "Fate"), {Action: "boom"}}})
	if err := rg.svc.Fire(context.Background(), camp, dm, Fired{Event: "draw", Payload: raw(`{"total":1}`)}); err != nil {
		t.Fatal(err)
	}
	// The pre-check leaves what it can't read to the run, which says so.
	if got := strings.Join(rg.statuses(), ","); got != "failed" {
		t.Fatalf("runs = %s", got)
	}
}

func TestGateRegistrationRules(t *testing.T) {
	reg := NewRegistry()
	ok := func(context.Context, string, json.RawMessage) (json.RawMessage, error) { return nil, nil }
	gate := func(args, payload json.RawMessage) (bool, string, error) { return true, "", nil }
	needs := func(json.RawMessage, []Carried) error { return nil }
	if err := reg.RegisterAction(ActionDef{Name: "g1", Label: "g", Check: ok, Gate: gate}); err == nil {
		t.Error("a gate with no Needs must be refused")
	}
	if err := reg.RegisterAction(ActionDef{Name: "g2", Label: "g", Check: ok, Gate: gate, Needs: needs, Waits: true}); err == nil {
		t.Error("a gate that waits must be refused")
	}
	if err := reg.RegisterAction(ActionDef{Name: "g3", Label: "g", Check: ok, Gate: gate, Needs: needs, PartKinds: []string{"x"}}); err == nil {
		t.Error("a gate that takes a part must be refused")
	}
	if err := reg.RegisterEvent(EventDef{Name: "e1", Label: "e", Check: ok, Carries: []Carried{{Name: "a"}, {Name: "a"}}}); err == nil {
		t.Error("an event carrying a value twice must be refused")
	}
	if err := reg.RegisterEvent(EventDef{Name: "e2", Label: "e", Check: ok, Carries: []Carried{{Name: "Bad Name"}}}); err == nil {
		t.Error("an event carrying an unnameable value must be refused")
	}
}

func TestOnlyIf_YesAndChangeIsHeldToWhatTheEventCarries(t *testing.T) {
	// A Director's "Yes, and…" may change a test's args, but not to a value
	// the rule's When never carried.
	rg := onlyIfRig(t)
	ev, _ := rg.svc.reg.event("draw")
	kinds := map[string]string{}
	if _, err := checkStep(context.Background(), rg.svc.reg, camp, "step 2", onlyIf("deck", "x"), kinds, ev.Carries); err == nil {
		t.Fatal("a changed test naming an uncarried value must be refused")
	}
	if _, err := checkStep(context.Background(), rg.svc.reg, camp, "step 2", onlyIf("kind", "x"), kinds, ev.Carries); err != nil {
		t.Fatal(err)
	}
}
