package homebrew

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// fakeRuns is an in-memory RunStore with the SQL one's semantics.
type fakeRuns struct {
	finishUndoErr error // when set, FinishUndo fails with it
	runs          map[string]Run
	order         []string
	pruned        int
	occasions     map[string]time.Time
}

func (f *fakeRuns) ClaimOccasions(_ context.Context, c, recipe, rule string, keys []string, now time.Time) (int, error) {
	n := 0
	if f.occasions == nil {
		f.occasions = map[string]time.Time{}
	}
	for _, k := range keys {
		k = strings.Join([]string{c, recipe, rule, k}, "|")
		if _, used := f.occasions[k]; !used {
			f.occasions[k] = now
			n++
		}
	}
	return n, nil
}

func (f *fakeRuns) ForgetOccasions(_ context.Context, c, recipe string) error {
	for k := range f.occasions {
		if strings.HasPrefix(k, c+"|"+recipe+"|") {
			delete(f.occasions, k)
		}
	}
	return nil
}

func (f *fakeRuns) CreateRun(_ context.Context, r Run) error {
	f.runs[r.ID] = r
	f.order = append(f.order, r.ID)
	return nil
}

func (f *fakeRuns) GetRun(_ context.Context, c, id string) (Run, bool, error) {
	r, ok := f.runs[id]
	if !ok || r.CampaignID != c {
		return Run{}, false, nil
	}
	return r, true, nil
}

func (f *fakeRuns) FinishRun(ctx context.Context, r Run, from string) (bool, error) {
	// As the database does: nothing is written for a request that is gone.
	if err := ctx.Err(); err != nil {
		return false, err
	}
	got, ok := f.runs[r.ID]
	if !ok || got.CampaignID != r.CampaignID || got.Status != from {
		return false, nil
	}
	got.Status, got.Lines, got.DoneBy, got.DoneAt = r.Status, r.Lines, r.DoneBy, r.DoneAt
	got.Rule, got.Asked, got.Answer, got.WaitFor = r.Rule, r.Asked, r.Answer, r.WaitFor
	got.Undo, got.Payload = r.Undo, r.Payload
	f.runs[r.ID] = got
	return true, nil
}

// ClaimUndo has the SQL store's condition: a done run with undo data nobody
// has claimed.
func (f *fakeRuns) ClaimUndo(_ context.Context, c, id, by string) (bool, error) {
	r, ok := f.runs[id]
	if !ok || r.CampaignID != c || (r.Status != RunDone && r.Status != RunFailed) || r.UndoneAt != nil || len(r.Undo) == 0 {
		return false, nil
	}
	now := time.Now().UTC()
	r.UndoneAt, r.UndoneBy = &now, by
	f.runs[id] = r
	return true, nil
}

func (f *fakeRuns) ReleaseUndo(_ context.Context, c, id string, left []UndoStep) error {
	r := f.runs[id]
	r.UndoneAt, r.UndoneBy, r.Undo = nil, "", left
	f.runs[id] = r
	return nil
}

func (f *fakeRuns) FinishUndo(_ context.Context, c, id string, lines []string) error {
	if f.finishUndoErr != nil {
		return f.finishUndoErr
	}
	r := f.runs[id]
	r.Lines, r.Undo = lines, nil
	f.runs[id] = r
	return nil
}

func (f *fakeRuns) ListUndoable(_ context.Context, c, scope string, since time.Time, limit int, withFailed bool) ([]Run, error) {
	out := []Run{}
	for i := len(f.order) - 1; i >= 0 && len(out) < limit; i-- {
		r := f.runs[f.order[i]]
		if r.CampaignID == c && r.Scope == scope && (r.Status == RunDone || (withFailed && r.Status == RunFailed)) && r.UndoneAt == nil && len(r.Undo) > 0 && !r.CreatedAt.Before(since) {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *fakeRuns) ListAsks(_ context.Context, c, by string, limit int) ([]Run, error) {
	out := []Run{}
	for i := len(f.order) - 1; i >= 0 && len(out) < limit; i-- {
		r := f.runs[f.order[i]]
		if r.CampaignID == c && (r.CreatedBy == by || r.WaitFor == by) && r.Asked > 0 {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *fakeRuns) ListRuns(_ context.Context, c string, held bool, limit int) ([]Run, error) {
	out := []Run{}
	for i := len(f.order) - 1; i >= 0 && len(out) < limit; i-- {
		r := f.runs[f.order[i]]
		if r.CampaignID == c && (r.Status == RunHeld) == held {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *fakeRuns) EndRunning(_ context.Context, before, now time.Time, line string) (int64, error) {
	var n int64
	for id, r := range f.runs {
		if r.Status == RunRunning && r.DoneAt != nil && r.DoneAt.Before(before) {
			r.Status, r.DoneAt, r.Lines = RunFailed, &now, append(append([]string{}, r.Lines...), line)
			f.runs[id] = r
			n++
		}
	}
	return n, nil
}

func (f *fakeRuns) PruneRuns(context.Context, string, int) error { f.pruned++; return nil }

func (f *fakeRuns) ListRunningAsks(_ context.Context, c string, limit int) ([]Run, error) {
	out := []Run{}
	for i := len(f.order) - 1; i >= 0 && len(out) < limit; i-- {
		r := f.runs[f.order[i]]
		if r.CampaignID == c && r.Status == RunRunning && r.Asked > 0 {
			out = append(out, r)
		}
	}
	return out, nil
}

// rig is a service over a registry with a numbered "counter" part whose
// add action changes an in-memory value and fires counter.reached, so
// rules can set each other off as tracker rules do.
type runRig struct {
	svc    *service
	runs   *fakeRuns
	values map[string]int
	acts   []Act
	big    int // how many times the Waits action ran
}

func newRunRig(t *testing.T) *runRig {
	t.Helper()
	rg := &runRig{runs: &fakeRuns{runs: map[string]Run{}}, values: map[string]int{}}
	reg := NewRegistry()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	whole := []Field{{Name: "value", Label: "Reaches", Type: FieldWhole}}
	must(reg.RegisterPart(PartKind{Name: "counter", Label: "Counter", Check: okCheck}))
	must(reg.RegisterEvent(EventDef{Name: "counter.reached", Label: "A counter reaches", PartKinds: []string{"counter"}, Fields: whole, Check: okCheck,
		Match: func(args, payload json.RawMessage) (bool, error) {
			var a struct{ Value int }
			var p struct{ From, To int }
			if err := json.Unmarshal(args, &a); err != nil {
				return false, err
			}
			if err := json.Unmarshal(payload, &p); err != nil {
				return false, err
			}
			return p.From < a.Value && p.To >= a.Value, nil
		}}))
	must(reg.RegisterEvent(EventDef{Name: "rest", Label: "A rest", Press: "Log a rest", Check: okCheck}))
	must(reg.RegisterEvent(EventDef{Name: "quiet", Label: "Quiet", Check: okCheck}))
	must(reg.RegisterAction(ActionDef{Name: "add", Label: "Add one", PartKinds: []string{"counter"}, Check: okCheck,
		Run: func(ctx context.Context, campaignID string, a Act) (string, error) {
			rg.acts = append(rg.acts, a)
			from := rg.values[a.Part.Key]
			rg.values[a.Part.Key] = from + 1
			payload, _ := json.Marshal(map[string]int{"from": from, "to": from + 1})
			if err := rg.svc.Fire(ctx, campaignID, a.By, Fired{Event: "counter.reached", RecipeID: a.RecipeID, Part: a.Part.Key, Scope: a.Scope, Payload: payload}); err != nil {
				return "", err
			}
			return fmt.Sprintf("%s is now %d.", a.Part.Label, from+1), nil
		}}))
	must(reg.RegisterAction(ActionDef{Name: "boom", Label: "Boom", Check: okCheck,
		Run: func(context.Context, string, Act) (string, error) {
			return "", apperror.NewValidation("the boom is out of powder")
		}}))
	must(reg.RegisterAction(ActionDef{Name: "secret-boom", Label: "Secret boom", Check: okCheck,
		Run: func(context.Context, string, Act) (string, error) { return "", errDB }}))
	must(reg.RegisterAction(ActionDef{Name: "big", Label: "Do the big thing", Check: okCheck, Waits: true,
		Run: func(_ context.Context, _ string, a Act) (string, error) {
			rg.acts = append(rg.acts, a)
			rg.big++
			return "The big thing is done.", nil
		}}))
	must(reg.RegisterAction(ActionDef{Name: "hand", Label: "Do it by hand", Check: okCheck}))
	must(reg.RegisterAction(ActionDef{Name: "browser", Label: "Run in the browser", ClientRun: true, Check: okCheck}))
	rg.svc = NewService(newFakeRepo(), reg, nil, rg.runs).(*service)
	n := 0
	rg.svc.newID = func() string { n++; return fmt.Sprintf("id-%d", n) }
	return rg
}

func counter(key string) Part {
	return Part{Key: key, Kind: "counter", Label: "C " + key, See: SeeParty}
}

func (rg *runRig) save(t *testing.T, name string, parts []Part, rules ...Rule) *Recipe {
	t.Helper()
	r, err := rg.svc.Create(context.Background(), camp, dm, RecipeInput{Name: name, Doc: Doc{Parts: parts, Rules: rules}})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func reached(part string, at int, timing string, then ...Do) Rule {
	return Rule{When: When{Event: "counter.reached", Part: part, Args: raw(fmt.Sprintf(`{"value":%d}`, at))}, Timing: timing, Then: then}
}

func (rg *runRig) statuses() []string {
	var out []string
	for _, id := range rg.runs.order {
		out = append(out, rg.runs.runs[id].Status)
	}
	return out
}

func TestFire(t *testing.T) {
	ctx := context.Background()

	t.Run("a rule timed now runs, and its change sets off the next", func(t *testing.T) {
		rg := newRunRig(t)
		r := rg.save(t, "Chain", []Part{counter("a"), counter("b")},
			Rule{When: When{Event: "rest"}, Timing: TimingNow, Then: []Do{{Action: "add", Part: "a"}}},
			reached("a", 1, TimingNow, Do{Action: "add", Part: "b"}))
		if err := rg.svc.Fire(ctx, camp, dm, Fired{Event: "rest", Scope: "page-1"}); err != nil {
			t.Fatal(err)
		}
		if rg.values["a"] != 1 || rg.values["b"] != 1 {
			t.Fatalf("values = %v", rg.values)
		}
		if got := strings.Join(rg.statuses(), ","); got != "done,done" {
			t.Fatalf("runs = %s", got)
		}
		first := rg.runs.runs["id-3"]
		if first.What != "A counter reaches: C a, reaches 1" || first.RecipeName != "Chain" || first.Scope != "page-1" {
			t.Errorf("chained run = %+v", first)
		}
		for _, a := range rg.acts {
			if a.Note != "Rule from Chain" || a.By.UserID != dm.UserID || a.RecipeID != r.ID || a.Scope != "page-1" {
				t.Errorf("act = %+v", a)
			}
		}
		if rg.runs.pruned == 0 {
			t.Error("finished runs were never pruned")
		}
	})

	t.Run("Match and the part decide which rules start", func(t *testing.T) {
		rg := newRunRig(t)
		r := rg.save(t, "Pick", []Part{counter("a"), counter("b")},
			reached("a", 3, TimingNow, Do{Action: "boom"}),
			reached("b", 1, TimingNow, Do{Action: "boom"}))
		for _, p := range []string{`{"from":0,"to":2}`, `{"from":3,"to":4}`} {
			if err := rg.svc.Fire(ctx, camp, dm, Fired{Event: "counter.reached", RecipeID: r.ID, Part: "a", Payload: raw(p)}); err != nil {
				t.Fatal(err)
			}
		}
		if len(rg.runs.order) != 0 {
			t.Fatalf("no rule should have started: %v", rg.statuses())
		}
		if err := rg.svc.Fire(ctx, camp, dm, Fired{Event: "counter.reached", RecipeID: "someone-else", Part: "a", Payload: raw(`{"from":2,"to":3}`)}); err != nil {
			t.Fatal(err)
		}
		if len(rg.runs.order) != 0 {
			t.Fatal("another recipe's firing started this one")
		}
	})

	t.Run("later, tested, by-hand and browser rules wait", func(t *testing.T) {
		rg := newRunRig(t)
		rest := func(timing, test string, then ...Do) Rule {
			return Rule{When: When{Event: "rest", Test: test}, Timing: timing, Then: then}
		}
		rg.save(t, "Waits", []Part{counter("a")},
			rest(TimingHeld, "", Do{Action: "add", Part: "a"}),
			rest(TimingEncounterEnd, "", Do{Action: "add", Part: "a"}),
			rest(TimingNow, "only if the hero is winded", Do{Action: "add", Part: "a"}),
			rest(TimingNow, "", Do{Action: "add", Part: "a"}, Do{Action: "hand"}),
			rest(TimingNow, "", Do{Action: "browser"}))
		if err := rg.svc.Fire(ctx, camp, dm, Fired{Event: "rest", Scope: "page1"}); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(rg.statuses(), ","); got != "held,held,held,held,held" || rg.values["a"] != 0 {
			t.Fatalf("runs = %s, values = %v", got, rg.values)
		}
		d, err := rg.svc.Drawer(ctx, camp, dm)
		if err != nil {
			t.Fatal(err)
		}
		var waits []string
		for _, w := range d.Waiting {
			waits = append(waits, w.Waits)
		}
		sort.Strings(waits)
		want := []string{"Only if: only if the hero is winded", "Part of it is yours to run.", "Part of it is yours to run.",
			"Set to wait for you.", "Waits for the encounter to end."}
		if strings.Join(waits, "|") != strings.Join(want, "|") {
			t.Errorf("waits = %v", waits)
		}
		w := d.Waiting[0]
		if len(w.Steps) != 1 || !w.Steps[0].Browser || w.Steps[0].Label != "Run in the browser" {
			t.Errorf("newest waiting = %+v", w)
		}
		if w.RecipeID == "" || w.Scope != "page1" {
			t.Errorf("waiting run names recipe %q and page %q, want both", w.RecipeID, w.Scope)
		}
		if len(d.Presses) != 1 || d.Presses[0].Label != "Log a rest" || d.Presses[0].Rules != 5 {
			t.Errorf("presses = %+v", d.Presses)
		}
	})

	t.Run("a failing action stops its rule and says why, plainly", func(t *testing.T) {
		rg := newRunRig(t)
		rg.save(t, "Fails", []Part{counter("a")},
			Rule{When: When{Event: "rest"}, Timing: TimingNow, Then: []Do{{Action: "boom"}, {Action: "add", Part: "a"}}},
			Rule{When: When{Event: "rest"}, Timing: TimingNow, Then: []Do{{Action: "secret-boom"}}})
		if err := rg.svc.Fire(ctx, camp, dm, Fired{Event: "rest"}); err != nil {
			t.Fatal(err)
		}
		a, b := rg.runs.runs["id-2"], rg.runs.runs["id-3"]
		if a.Status != RunFailed || strings.Join(a.Lines, "|") != "Boom did not run: the boom is out of powder" || rg.values["a"] != 0 {
			t.Errorf("first = %+v", a)
		}
		if b.Status != RunFailed || strings.Join(b.Lines, "|") != "Secret boom did not run: something went wrong." {
			t.Errorf("second = %+v", b)
		}
	})

	t.Run("rules that keep setting each other off stop", func(t *testing.T) {
		rg := newRunRig(t)
		rg.save(t, "Loop", []Part{counter("a")},
			Rule{When: When{Event: "rest"}, Timing: TimingNow, Then: []Do{{Action: "add", Part: "a"}}},
			Rule{When: When{Event: "counter.reached", Part: "a", Args: raw(`{"value":0}`)}, Timing: TimingNow, Then: []Do{{Action: "add", Part: "a"}}})
		// value 0 is never reached from below, so make every step reach it.
		rg.svc.reg.events["counter.reached"] = EventDef{Name: "counter.reached", Label: "A counter reaches", PartKinds: []string{"counter"}, Check: okCheck,
			Match: func(json.RawMessage, json.RawMessage) (bool, error) { return true, nil }}
		if err := rg.svc.Fire(ctx, camp, dm, Fired{Event: "rest"}); err != nil {
			t.Fatal(err)
		}
		st := rg.statuses()
		if rg.values["a"] != maxRunSteps || st[len(st)-1] != RunDone {
			t.Fatalf("value = %d, %d runs", rg.values["a"], len(st))
		}
		stopped := 0
		for _, s := range st {
			if s == RunStopped {
				stopped++
			}
		}
		if stopped != 1 {
			t.Errorf("stopped runs = %d, want 1", stopped)
		}
	})

	t.Run("only a Director, and nothing without a store", func(t *testing.T) {
		rg := newRunRig(t)
		if err := rg.svc.Fire(ctx, camp, player, Fired{Event: "rest"}); codeOf(err) != 403 {
			t.Errorf("player: %v", err)
		}
		if err := rg.svc.Fire(ctx, camp, dm, Fired{Event: "nope"}); err == nil {
			t.Error("an unknown event should be an error")
		}
		rg.svc.runs = nil
		if err := rg.svc.Fire(ctx, camp, dm, Fired{Event: "rest"}); err != nil {
			t.Error(err)
		}
	})
}

func TestHeldRuns(t *testing.T) {
	ctx := context.Background()
	setup := func(t *testing.T) (*runRig, string) {
		rg := newRunRig(t)
		rg.save(t, "Held", []Part{counter("a")},
			Rule{When: When{Event: "rest"}, Timing: TimingHeld, Then: []Do{{Action: "add", Part: "a"}, {Action: "browser"}, {Action: "hand"}}})
		if _, err := rg.svc.Press(ctx, camp, "rest", "", dm); err != nil {
			t.Fatal(err)
		}
		return rg, "id-2"
	}

	t.Run("Run does it once, as it was held", func(t *testing.T) {
		rg, id := setup(t)
		// The recipe changing after the rule was held doesn't change it.
		r := rg.svc.repo.(*fakeRepo).recipes["id-1"]
		r.Doc.Rules[0].Then = []Do{{Action: "boom"}}
		rg.svc.repo.(*fakeRepo).recipes["id-1"] = r
		v, err := rg.svc.RunHeld(ctx, camp, id, dm)
		if err != nil {
			t.Fatal(err)
		}
		want := "C a is now 1.|Run in the browser: run in your browser.|Do it by hand: for you to do."
		if v.Status != RunDone || strings.Join(v.Lines, "|") != want || rg.values["a"] != 1 {
			t.Fatalf("ran %+v, values %v", v, rg.values)
		}
		if _, err := rg.svc.RunHeld(ctx, camp, id, dm); codeOf(err) != 409 {
			t.Errorf("second run: %v", err)
		}
		if _, err := rg.svc.Dismiss(ctx, camp, id, dm); codeOf(err) != 409 {
			t.Errorf("dismiss after run: %v", err)
		}
		d, _ := rg.svc.Drawer(ctx, camp, dm)
		if len(d.Waiting) != 0 || len(d.Recent) != 1 || d.Recent[0].Status != RunDone {
			t.Errorf("drawer = %+v", d)
		}
	})

	t.Run("Dismiss sets it aside without running it", func(t *testing.T) {
		rg, id := setup(t)
		v, err := rg.svc.Dismiss(ctx, camp, id, dm)
		if err != nil || v.Status != RunDismissed || rg.values["a"] != 0 {
			t.Fatalf("dismissed %+v, %v", v, err)
		}
		if _, err := rg.svc.RunHeld(ctx, camp, id, dm); codeOf(err) != 409 {
			t.Errorf("run after dismiss: %v", err)
		}
	})

	t.Run("refusals", func(t *testing.T) {
		rg, id := setup(t)
		for name, err := range map[string]error{
			"player run":     func() error { _, err := rg.svc.RunHeld(ctx, camp, id, player); return err }(),
			"player dismiss": func() error { _, err := rg.svc.Dismiss(ctx, camp, id, player); return err }(),
			"player drawer":  func() error { _, err := rg.svc.Drawer(ctx, camp, player); return err }(),
			"player press":   func() error { _, err := rg.svc.Press(ctx, camp, "rest", "", player); return err }(),
		} {
			if codeOf(err) != 403 {
				t.Errorf("%s: %v", name, err)
			}
		}
		for name, err := range map[string]error{
			"other campaign":  func() error { _, err := rg.svc.RunHeld(ctx, "other-camp", id, dm); return err }(),
			"missing":         func() error { _, err := rg.svc.RunHeld(ctx, camp, "nope", dm); return err }(),
			"bad id":          func() error { _, err := rg.svc.Dismiss(ctx, camp, "../x", dm); return err }(),
			"not a button":    func() error { _, err := rg.svc.Press(ctx, camp, "quiet", "", dm); return err }(),
			"unknown button":  func() error { _, err := rg.svc.Press(ctx, camp, "nope", "", dm); return err }(),
			"part event push": func() error { _, err := rg.svc.Press(ctx, camp, "counter.reached", "", dm); return err }(),
		} {
			if codeOf(err) != 404 {
				t.Errorf("%s: %v", name, err)
			}
		}
	})
}

func TestRegisterPressAndRun(t *testing.T) {
	reg := NewRegistry()
	if err := reg.RegisterEvent(EventDef{Name: "hit", PartKinds: []string{"widget"}, Press: "Hit", Check: okCheck}); err == nil {
		t.Error("a part's event can't be a drawer button")
	}
	run := func(context.Context, string, Act) (string, error) { return "", nil }
	if err := reg.RegisterAction(ActionDef{Name: "both", ClientRun: true, Run: run, Check: okCheck}); err == nil {
		t.Error("a browser action can't also run on the server")
	}
}

func TestPressTellsTheOwnerFirst(t *testing.T) {
	ctx := context.Background()
	rig := func(t *testing.T, fail error) (*service, *fakeRuns, *[]Viewer) {
		t.Helper()
		var heard []Viewer
		reg := NewRegistry()
		if err := reg.RegisterEvent(EventDef{Name: "rest", Label: "A rest", Press: "Log a rest", Check: okCheck,
			Pressed: func(_ context.Context, campaignID string, by Viewer) error {
				if campaignID != camp {
					t.Errorf("pressed in %q", campaignID)
				}
				heard = append(heard, by)
				return fail
			}}); err != nil {
			t.Fatal(err)
		}
		if err := reg.RegisterAction(ActionDef{Name: "hand", Label: "Do it by hand", Check: okCheck}); err != nil {
			t.Fatal(err)
		}
		runs := &fakeRuns{runs: map[string]Run{}}
		svc := NewService(newFakeRepo(), reg, nil, runs).(*service)
		if _, err := svc.Create(ctx, camp, dm, RecipeInput{Name: "Rest", Doc: Doc{Rules: []Rule{{When: When{Event: "rest"}, Timing: TimingHeld, Then: []Do{{Action: "hand"}}}}}}); err != nil {
			t.Fatal(err)
		}
		return svc, runs, &heard
	}

	t.Run("the owner hears the press, then the rules run", func(t *testing.T) {
		svc, runs, heard := rig(t, nil)
		if _, err := svc.Press(ctx, camp, "rest", "", dm); err != nil {
			t.Fatal(err)
		}
		if len(*heard) != 1 || (*heard)[0].UserID != dm.UserID || len(runs.runs) != 1 {
			t.Fatalf("heard %+v, runs %d", *heard, len(runs.runs))
		}
	})
	t.Run("a player's press reaches no one", func(t *testing.T) {
		svc, runs, heard := rig(t, nil)
		if _, err := svc.Press(ctx, camp, "rest", "", player); codeOf(err) != 403 {
			t.Fatalf("player press: %v", err)
		}
		if len(*heard) != 0 || len(runs.runs) != 0 {
			t.Fatalf("heard %+v, runs %d", *heard, len(runs.runs))
		}
	})
	t.Run("the owner failing stops the press before any rule", func(t *testing.T) {
		svc, runs, _ := rig(t, errDB)
		if _, err := svc.Press(ctx, camp, "rest", "", dm); codeOf(err) != 500 {
			t.Fatalf("press: %v", err)
		}
		if len(runs.runs) != 0 {
			t.Fatalf("a rule ran: %d runs", len(runs.runs))
		}
	})
}

// A Waits action has a server Run and is still the Director's call: a rule
// timed now is held, nothing runs at firing, and Run does it as the Director
// who pressed it.
func TestWaitsActionIsHeldThenRun(t *testing.T) {
	ctx := context.Background()
	rg := newRunRig(t)
	rg.save(t, "Big", []Part{counter("a")},
		Rule{When: When{Event: "rest"}, Timing: TimingNow, Then: []Do{{Action: "add", Part: "a"}, {Action: "big"}}},
		Rule{When: When{Event: "rest"}, Timing: TimingNow, Then: []Do{{Action: "add", Part: "a"}}})
	if err := rg.svc.Fire(ctx, camp, dm, Fired{Event: "rest", Scope: "page-1"}); err != nil {
		t.Fatal(err)
	}
	// The plain number rule ran at once; the rule that ends in a Waits action
	// ran nothing, not even its number step.
	if got := strings.Join(rg.statuses(), ","); got != "held,done" || rg.values["a"] != 1 || rg.big != 0 {
		t.Fatalf("runs = %s, values = %v, big = %d", got, rg.values, rg.big)
	}
	d, err := rg.svc.Drawer(ctx, camp, dm)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Waiting) != 1 || d.Waiting[0].Waits != "Part of it is your call, so it waits for you." {
		t.Fatalf("waiting = %+v", d.Waiting)
	}
	steps := d.Waiting[0].Steps
	if len(steps) != 2 || steps[1].Browser || steps[1].ByHand {
		t.Errorf("a Waits step is neither a browser step nor by hand: %+v", steps)
	}
	other := Viewer{UserID: "dm-two", Director: true}
	v, err := rg.svc.RunHeld(ctx, camp, d.Waiting[0].ID, other)
	if err != nil {
		t.Fatal(err)
	}
	if v.Status != RunDone || strings.Join(v.Lines, "|") != "C a is now 2.|The big thing is done." || rg.big != 1 {
		t.Fatalf("ran %+v, big = %d", v, rg.big)
	}
	last := rg.acts[len(rg.acts)-1]
	if last.By.UserID != "dm-two" || last.Scope != "page-1" || last.Note != "Rule from Big" {
		t.Errorf("act = %+v", last)
	}
	if _, err := rg.svc.RunHeld(ctx, camp, d.Waiting[0].ID, dm); codeOf(err) != 409 || rg.big != 1 {
		t.Errorf("a second Run must not repeat it: %v, big = %d", err, rg.big)
	}
}

// An event a player can set off at will holds a rule once: the same rule for
// the same page and payload is not stacked while it waits, a different page or
// payload still is, and it can be held again once the Director has answered.
func TestOnceHoldsARuleOnceWhileItWaits(t *testing.T) {
	ctx := context.Background()
	rg := newRunRig(t)
	rg.save(t, "Big", nil, Rule{When: When{Event: "quiet"}, Timing: TimingNow, Then: []Do{{Action: "big"}}})
	fire := func(scope, payload string, once bool) {
		t.Helper()
		if err := rg.svc.Fire(ctx, camp, dm, Fired{Event: "quiet", Scope: scope, Payload: raw(payload), Once: once}); err != nil {
			t.Fatal(err)
		}
	}
	held := func() int {
		t.Helper()
		rs, err := rg.runs.ListRuns(ctx, camp, true, 1000)
		if err != nil {
			t.Fatal(err)
		}
		return len(rs)
	}
	tests := []struct {
		name    string
		scope   string
		payload string
		once    bool
		want    int
	}{
		{"the first is held", "page-1", `{"card":"Ash"}`, true, 1},
		{"the same again is not stacked", "page-1", `{"card":"Ash"}`, true, 1},
		{"spaced differently is still the same", "page-1", `{ "card" : "Ash" }`, true, 1},
		{"another page is its own", "page-2", `{"card":"Ash"}`, true, 2},
		{"another payload is its own", "page-1", `{"card":"Ember"}`, true, 3},
		{"a firing that does not ask for it stacks as before", "page-1", `{"card":"Ash"}`, false, 4},
	}
	for _, tt := range tests {
		fire(tt.scope, tt.payload, tt.once)
		if got := held(); got != tt.want {
			t.Fatalf("%s: %d held, want %d", tt.name, got, tt.want)
		}
	}
	d, err := rg.svc.Drawer(ctx, camp, dm)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range d.Waiting {
		if _, err := rg.svc.RunHeld(ctx, camp, w.ID, dm); err != nil {
			t.Fatal(err)
		}
	}
	fire("page-1", `{"card":"Ash"}`, true)
	if got := held(); got != 1 {
		t.Errorf("after the Director answered, the rule is held again: %d held, want 1", got)
	}
}

// Held runs stay until a Director answers them, so a campaign holds only so
// many: past that a rule is not held, and rules that run at once still run.
func TestHeldRunsAreBounded(t *testing.T) {
	ctx := context.Background()
	rg := newRunRig(t)
	rg.save(t, "Big", []Part{counter("a")},
		Rule{When: When{Event: "quiet"}, Timing: TimingNow, Then: []Do{{Action: "big"}}},
		Rule{When: When{Event: "quiet"}, Timing: TimingNow, Then: []Do{{Action: "add", Part: "a"}}})
	for i := 0; i < maxHeldRuns+5; i++ {
		if err := rg.svc.Fire(ctx, camp, dm, Fired{Event: "quiet", Payload: raw(fmt.Sprintf(`{"n":%d}`, i))}); err != nil {
			t.Fatal(err)
		}
	}
	rs, err := rg.runs.ListRuns(ctx, camp, true, maxHeldRuns*2)
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != maxHeldRuns {
		t.Errorf("%d runs wait, want the bound of %d", len(rs), maxHeldRuns)
	}
	if rg.values["a"] != maxHeldRuns+5 {
		t.Errorf("the rule that runs at once ran %d times, want %d", rg.values["a"], maxHeldRuns+5)
	}
}

// Waits is not a way to give a browser action a server run, and a held
// Waits action fails its run with the owner's plain sentence.
func TestWaitsRegistration(t *testing.T) {
	run := func(context.Context, string, Act) (string, error) { return "", nil }
	if err := NewRegistry().RegisterAction(ActionDef{Name: "both", ClientRun: true, Waits: true, Check: okCheck}); err == nil {
		t.Error("Waits together with ClientRun was accepted")
	}
	if err := NewRegistry().RegisterAction(ActionDef{Name: "ok", Waits: true, Run: run, Check: okCheck}); err != nil {
		t.Errorf("Waits with a server Run: %v", err)
	}
	// With no server Run it is simply held, as any by-hand action is.
	if err := NewRegistry().RegisterAction(ActionDef{Name: "hand", Waits: true, Check: okCheck}); err != nil {
		t.Errorf("Waits with no Run: %v", err)
	}
}

func TestWaitsRunFailureIsPlain(t *testing.T) {
	ctx := context.Background()
	rg := newRunRig(t)
	rg.svc.reg.actions["big"] = ActionDef{Name: "big", Label: "Do the big thing", Check: okCheck, Waits: true,
		Run: func(context.Context, string, Act) (string, error) {
			return "", apperror.NewValidation("There is no deck called Omens.")
		}}
	rg.save(t, "Big", nil, Rule{When: When{Event: "rest"}, Timing: TimingNow, Then: []Do{{Action: "big"}}})
	if err := rg.svc.Fire(ctx, camp, dm, Fired{Event: "rest"}); err != nil {
		t.Fatal(err)
	}
	d, _ := rg.svc.Drawer(ctx, camp, dm)
	v, err := rg.svc.RunHeld(ctx, camp, d.Waiting[0].ID, dm)
	if err != nil || v.Status != RunFailed || strings.Join(v.Lines, "|") != "Do the big thing did not run: There is no deck called Omens." {
		t.Fatalf("ran %+v, %v", v, err)
	}
}

// EncounterEnded runs what waited for the fight, in the order it came up,
// leaves the Director's part to them, and touches nothing else that waits.
func TestEncounterEnded(t *testing.T) {
	ctx := context.Background()
	rg := newRunRig(t)
	rest := func(timing string, then ...Do) Rule {
		return Rule{When: When{Event: "rest"}, Timing: timing, Then: then}
	}
	rg.save(t, "Aftermath", []Part{counter("a"), counter("b")},
		rest(TimingEncounterEnd, Do{Action: "add", Part: "a"}),
		rest(TimingEncounterEnd, Do{Action: "add", Part: "b"}),
		rest(TimingEncounterEnd, Do{Action: "browser"}),
		rest(TimingHeld, Do{Action: "add", Part: "a"}))
	if err := rg.svc.Fire(ctx, camp, dm, Fired{Event: "rest", Scope: "p"}); err != nil {
		t.Fatal(err)
	}
	if err := rg.svc.EncounterEnded(ctx, camp, Occasion{Key: "f1"}, Viewer{UserID: "someone"}); err == nil {
		t.Error("a player ended the wait")
	}
	if err := rg.svc.EncounterEnded(ctx, camp, Occasion{Key: "f1"}, dm); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(rg.statuses(), ","); got != "done,done,held,held" || rg.values["a"] != 1 || rg.values["b"] != 1 {
		t.Fatalf("runs = %s, values = %v", got, rg.values)
	}
	if rg.acts[0].Part.Key != "a" || rg.acts[1].Part.Key != "b" {
		t.Errorf("ran out of order: %+v", rg.acts)
	}
	d, err := rg.svc.Drawer(ctx, camp, dm)
	if err != nil {
		t.Fatal(err)
	}
	if d.Held != 2 || d.Full || d.Waiting[1].Waits != "Part of it is yours to run." || d.Waiting[0].Waits != "Set to wait for you." {
		t.Errorf("drawer = %+v", d)
	}
	if err := rg.svc.EncounterEnded(ctx, camp, Occasion{Key: "f2"}, dm); err != nil || rg.values["a"] != 1 {
		t.Errorf("a second fight's end ran them again: %v %v", rg.values, err)
	}
}

// A rule held before fights let go of them is shown as waiting and stays so.
func TestEncounterEndedLeavesOldWaits(t *testing.T) {
	ctx := context.Background()
	rg := newRunRig(t)
	rule := Rule{When: When{Event: "rest"}, Timing: TimingEncounterEnd, Then: []Do{{Action: "add", Part: "a"}}}
	r := rg.save(t, "Old", []Part{counter("a")}, rule)
	rg.runs.runs["old"] = Run{ID: "old", CampaignID: camp, RecipeID: r.ID, Rule: rule, Status: RunHeld}
	rg.runs.order = append(rg.runs.order, "old")
	if err := rg.svc.EncounterEnded(ctx, camp, Occasion{Key: "f1"}, dm); err != nil {
		t.Fatal(err)
	}
	d, err := rg.svc.Drawer(ctx, camp, dm)
	if err != nil || len(d.Waiting) != 1 || rg.values["a"] != 0 || !strings.Contains(d.Waiting[0].Waits, "Has waited since") {
		t.Fatalf("drawer = %+v, values = %v, %v", d, rg.values, err)
	}
}

// A rule runs once for a firing and once per occasion, whatever order the
// reports come in, until the rule is a new one.
func TestFireUsesAnOccasionOnce(t *testing.T) {
	ctx := context.Background()
	rg := newRunRig(t)
	rg.save(t, "Days", []Part{counter("a"), counter("b")},
		Rule{When: When{Event: "rest"}, Timing: TimingNow, Then: []Do{{Action: "add", Part: "a"}}},
		Rule{When: When{Event: "rest"}, Timing: TimingNow, Then: []Do{{Action: "add", Part: "a"}}},
		Rule{When: When{Event: "rest"}, Timing: TimingNow, Then: []Do{{Action: "add", Part: "b"}}})
	fire := func(keys ...string) {
		t.Helper()
		f := Fired{Event: "rest"}
		for _, k := range keys {
			f.Occasions = append(f.Occasions, Occasion{Key: k, Payload: raw(`{}`)})
		}
		if err := rg.svc.Fire(ctx, camp, dm, f); err != nil {
			t.Fatal(err)
		}
	}
	for _, step := range []struct {
		keys []string
		want int
	}{
		{[]string{"d1", "d2", "d3"}, 1}, // a jump of days runs a rule once
		{[]string{"d1", "d2"}, 1},       // moved back and forward again
		{[]string{"d3", "d4"}, 2},       // one new day among the old
		{[]string{"d4", "d4"}, 2},
	} {
		fire(step.keys...)
		if rg.values["b"] != step.want || rg.values["a"] != 2*step.want {
			t.Fatalf("after %v: %v, want %d", step.keys, rg.values, step.want)
		}
	}
	if what := rg.runs.runs[rg.runs.order[0]].What; !strings.Contains(what, "came up 3 times in the days that passed; runs once") {
		t.Errorf("the jump doesn't say so: %q", what)
	}
}

// Two programs each name a fight their own way; whichever reports second names
// the first one's too, and a fight known by either name is not new.
func TestFireKnowsAnOccasionByItsOtherNames(t *testing.T) {
	ctx := context.Background()
	rg := newRunRig(t)
	rg.save(t, "Deaths", []Part{counter("a")}, Rule{When: When{Event: "rest"}, Timing: TimingNow, Then: []Do{{Action: "add", Part: "a"}}})
	for _, step := range []struct {
		name string
		o    Occasion
		want int
	}{
		{"Chronicle's report", Occasion{Key: "c1"}, 1},
		{"Foundry's, of the same fight", Occasion{Key: "f1", Also: []string{"c1"}}, 1},
		{"Foundry's again", Occasion{Key: "f1"}, 1},
		{"the encounter fought again", Occasion{Key: "c2"}, 2},
		{"both stored before either was told", Occasion{Key: "c3", Also: []string{"f3"}}, 3},
		{"the other of those", Occasion{Key: "f3", Also: []string{"c3"}}, 3},
	} {
		step.o.Payload = raw(`{}`)
		if err := rg.svc.Fire(ctx, camp, dm, Fired{Event: "rest", Occasions: []Occasion{step.o}}); err != nil {
			t.Fatal(err)
		}
		if rg.values["a"] != step.want {
			t.Errorf("%s: ran %d times, want %d", step.name, rg.values["a"], step.want)
		}
	}
}

// What a deleted or switched-off recipe left waiting stays the Director's call.
func TestEncounterEndedLeavesAGoneRecipesRules(t *testing.T) {
	ctx := context.Background()
	rg := newRunRig(t)
	rule := Rule{When: When{Event: "rest"}, Timing: TimingEncounterEnd, Then: []Do{{Action: "add", Part: "a"}}}
	gone := rg.save(t, "Gone", []Part{counter("a")}, rule)
	if err := rg.svc.Fire(ctx, camp, dm, Fired{Event: "rest"}); err != nil {
		t.Fatal(err)
	}
	if err := rg.svc.Delete(ctx, camp, gone.ID, dm); err != nil {
		t.Fatal(err)
	}
	if err := rg.svc.EncounterEnded(ctx, camp, Occasion{Key: "f1"}, dm); err != nil {
		t.Fatal(err)
	}
	d, err := rg.svc.Drawer(ctx, camp, dm)
	if err != nil || rg.values["a"] != 0 || len(d.Waiting) != 1 || d.Waiting[0].Waits != "Set to wait for you." {
		t.Fatalf("drawer = %+v, values = %v, %v", d, rg.values, err)
	}
}

// A recipe whose owners refuse it after it is stored is not left behind under
// an id its maker never learned.
func TestCreateTakesBackARecipeThatDidNotSync(t *testing.T) {
	ctx := context.Background()
	rg := newRunRig(t)
	if err := rg.svc.reg.RegisterPart(PartKind{Name: "stuck", Label: "Stuck", Check: okCheck, Sync: &PartSync{
		Check: func(context.Context, string, string, []Part) error { return nil },
		Apply: func(_ context.Context, _, _ string, ps []Part) error {
			if len(ps) > 0 {
				return errInvalid("no room")
			}
			return nil
		}}}); err != nil {
		t.Fatal(err)
	}
	in := RecipeInput{Name: "Stuck", Doc: Doc{Parts: []Part{{Key: "s", Kind: "stuck", Label: "S", See: SeeParty, Data: raw(`{}`)}}}}
	if _, err := rg.svc.Create(ctx, camp, dm, in); err == nil {
		t.Fatal("it was saved")
	}
	if got, _ := rg.svc.List(ctx, camp, dm); len(got) != 0 {
		t.Errorf("left behind: %+v", got)
	}
}

// One rule whose When can't be matched must not keep the next from starting.
func TestFireSkipsARuleItCannotMatch(t *testing.T) {
	ctx := context.Background()
	rg := newRunRig(t)
	r := rg.save(t, "Odd", []Part{counter("a"), counter("b")},
		reached("a", 1, TimingNow, Do{Action: "boom"}),
		reached("a", 1, TimingNow, Do{Action: "add", Part: "b"}))
	repo := rg.svc.repo.(*fakeRepo)
	rec := repo.recipes[r.ID]
	rec.Doc.Rules[0].When.Args = raw(`{"value":"three"}`)
	repo.recipes[r.ID] = rec
	if err := rg.svc.Fire(ctx, camp, dm, Fired{Event: "counter.reached", RecipeID: r.ID, Part: "a", Payload: raw(`{"from":0,"to":1}`)}); err != nil {
		t.Fatal(err)
	}
	if rg.values["b"] != 1 {
		t.Errorf("the readable rule did not run: %v", rg.values)
	}
}

type fakePages map[string]string

func (f fakePages) PageName(_ context.Context, _, id string) (string, bool) {
	n, ok := f[id]
	return n, ok
}

func TestDrawerNamesThePage(t *testing.T) {
	ctx := context.Background()
	rg := newRunRig(t)
	rg.svc.pages = fakePages{"p1": "Orla Fenn"}
	rg.save(t, "Held", []Part{counter("a")}, Rule{When: When{Event: "rest"}, Timing: TimingHeld, Then: []Do{{Action: "add", Part: "a"}}})
	for _, scope := range []string{"p1", "gone", ""} {
		if err := rg.svc.Fire(ctx, camp, dm, Fired{Event: "rest", Scope: scope}); err != nil {
			t.Fatal(err)
		}
	}
	d, err := rg.svc.Drawer(ctx, camp, dm)
	if err != nil || len(d.Waiting) != 3 {
		t.Fatalf("%+v %v", d, err)
	}
	if got := d.Waiting[2].Page + "|" + d.Waiting[1].Page + "|" + d.Waiting[0].Page; got != "Orla Fenn||" {
		t.Errorf("pages = %q", got)
	}
}

func TestChoices(t *testing.T) {
	ctx := context.Background()
	rg := newRunRig(t)
	if err := rg.svc.reg.RegisterChoices("decks", func(_ context.Context, c string) ([]Choice, error) {
		return []Choice{{Value: "d1", Label: c + " fate"}}, nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := rg.svc.reg.RegisterChoices("decks", nil); err == nil {
		t.Error("a list with no source was registered")
	}
	if got, err := rg.svc.Choices(ctx, camp, "decks", dm); err != nil || len(got) != 1 || got[0].Label != camp+" fate" {
		t.Errorf("choices = %+v %v", got, err)
	}
	if _, err := rg.svc.Choices(ctx, camp, "decks", Viewer{UserID: "player"}); err == nil {
		t.Error("a player read a Director's list")
	}
	if _, err := rg.svc.Choices(ctx, camp, "nope", dm); err == nil {
		t.Error("an unknown list answered")
	}
}
