package homebrew

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// undoRig adds to the run rig two undoable actions that change an in-memory
// value, so the order and the once-only claim can be read off the values.
type undoRig struct {
	*runRig
	value    int
	undone   []string
	failOn   string // an undo of this action's step fails with failErr
	failErr  error
	mayOwner bool
	saved    int
}

func newUndoRig(t *testing.T) *undoRig {
	t.Helper()
	ur := &undoRig{runRig: newRunRig(t), mayOwner: true}
	mk := func(name string, by int) ActionDef {
		return ActionDef{Name: name, Label: "Nudge " + name, Check: okCheck,
			RunUndoable: func(_ context.Context, _ string, a Act) (string, json.RawMessage, error) {
				ur.value += by
				return fmt.Sprintf("%s moved by %d.", name, by), json.RawMessage(fmt.Sprintf(`{"by":%d}`, by)), nil
			},
			Undo: func(_ context.Context, _ string, a Act, data json.RawMessage) (string, error) {
				if ur.failOn == name {
					return "", ur.failErr
				}
				var d struct{ By int }
				if err := json.Unmarshal(data, &d); err != nil {
					return "", err
				}
				ur.value -= d.By
				ur.undone = append(ur.undone, name)
				return fmt.Sprintf("%s back by %d.", name, d.By), nil
			},
			MayUndo: func(context.Context, string, Act) (bool, error) { return ur.mayOwner, nil },
			Credit:  func(json.RawMessage) string { return "test: " + name },
			Marks: func(data json.RawMessage) []Mark {
				var d struct{ By int }
				_ = json.Unmarshal(data, &d)
				return []Mark{{Field: "stamina", Label: "Stamina", By: float64(d.By)}}
			},
		}
	}
	for _, n := range []string{"first", "second"} {
		if err := ur.svc.reg.RegisterAction(mk(n, map[string]int{"first": 5, "second": 7}[n])); err != nil {
			t.Fatal(err)
		}
	}
	return ur
}

// fireAs sets the rule off the way a card play does: a player's move run with
// a Director's standing.
func (ur *undoRig) fireAs(t *testing.T, who string, then ...Do) Run {
	t.Helper()
	ur.saved++
	rec := ur.save(t, fmt.Sprintf("Nudges %d", ur.saved), nil, Rule{When: When{Event: "rest"}, Timing: TimingNow, Then: then})
	v := Viewer{UserID: who, Director: true}
	if err := ur.svc.Fire(context.Background(), camp, v, Fired{Event: "rest", RecipeID: rec.ID, Scope: "hero-1"}); err != nil {
		t.Fatal(err)
	}
	return ur.runs.runs[ur.runs.order[len(ur.runs.order)-1]]
}

func TestUndoableRegistration(t *testing.T) {
	run := func(context.Context, string, Act) (string, json.RawMessage, error) { return "", nil, nil }
	undo := func(context.Context, string, Act, json.RawMessage) (string, error) { return "", nil }
	plain := func(context.Context, string, Act) (string, error) { return "", nil }
	tests := []struct {
		name string
		def  ActionDef
		ok   bool
	}{
		{"both halves", ActionDef{RunUndoable: run, Undo: undo}, true},
		{"run without undo", ActionDef{RunUndoable: run}, false},
		{"undo without run", ActionDef{Undo: undo}, false},
		{"marks alone", ActionDef{Marks: func(json.RawMessage) []Mark { return nil }}, false},
		{"a may-undo alone", ActionDef{MayUndo: func(context.Context, string, Act) (bool, error) { return true, nil }}, false},
		{"both Run and RunUndoable", ActionDef{RunUndoable: run, Undo: undo, Run: plain}, false},
		{"run in the browser", ActionDef{RunUndoable: run, Undo: undo, ClientRun: true}, false},
		{"an ask", ActionDef{RunUndoable: run, Undo: undo, Asks: true}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.def.Name, tt.def.Label, tt.def.Check = "x", "X", okCheck
			err := NewRegistry().RegisterAction(tt.def)
			if (err == nil) != tt.ok {
				t.Fatalf("err = %v, want ok=%v", err, tt.ok)
			}
		})
	}
}

func TestUndoableRunsLikeRun(t *testing.T) {
	ur := newUndoRig(t)
	r := ur.fireAs(t, "jo-1", Do{Action: "first"})
	if r.Status != RunDone || ur.value != 5 {
		t.Fatalf("status %s value %d: an undoable action must run at once like any server action", r.Status, ur.value)
	}
	if len(r.Undo) != 1 || r.Undo[0].Action != "first" || r.Undo[0].Step != 0 {
		t.Fatalf("undo = %+v", r.Undo)
	}
	if r.CreatedBy != "jo-1" {
		t.Errorf("the run must record whose move set it off: created_by = %q", r.CreatedBy)
	}
}

func TestUndo(t *testing.T) {
	ctx := context.Background()

	t.Run("steps are taken back last to first, once", func(t *testing.T) {
		ur := newUndoRig(t)
		r := ur.fireAs(t, "jo-1", Do{Action: "first"}, Do{Action: "second"}, Do{Action: "first"})
		if ur.value != 17 {
			t.Fatalf("value = %d", ur.value)
		}
		out, err := ur.svc.Undo(ctx, camp, r.ID, dm)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(ur.undone, ","); got != "first,second,first" || ur.value != 0 {
			t.Fatalf("undone %s, value %d", got, ur.value)
		}
		if out.CanUndo || !out.Undone || !strings.Contains(strings.Join(out.Lines, "|"), "Undone: second back by 7.") {
			t.Errorf("view = %+v", out)
		}
		_, err = ur.svc.Undo(ctx, camp, r.ID, dm)
		var ae *apperror.AppError
		if !errors.As(err, &ae) || ae.Code != 409 {
			t.Fatalf("second undo err = %v, want 409", err)
		}
		if ur.value != 0 {
			t.Fatalf("a second undo changed the value to %d", ur.value)
		}
	})

	t.Run("a lost claim is a 409 and changes nothing", func(t *testing.T) {
		ur := newUndoRig(t)
		r := ur.fireAs(t, "jo-1", Do{Action: "first"})
		// Another press claimed it between the read and the claim.
		won, err := ur.runs.ClaimUndo(ctx, camp, r.ID, "dm-2")
		if err != nil || !won {
			t.Fatal(err, won)
		}
		_, err = ur.svc.Undo(ctx, camp, r.ID, dm)
		var ae *apperror.AppError
		if !errors.As(err, &ae) || ae.Code != 409 || ur.value != 5 {
			t.Fatalf("err %v value %d", err, ur.value)
		}
	})

	t.Run("who may", func(t *testing.T) {
		tests := []struct {
			name     string
			who      Viewer
			mayOwner bool
			want     int // 0 for allowed
		}{
			{"a Director", dm, false, 0},
			{"the member whose move it was, owner allows", Viewer{UserID: "jo-1"}, true, 0},
			{"the member whose move it was, owner refuses", Viewer{UserID: "jo-1"}, false, 404},
			{"another member", Viewer{UserID: "tam-1"}, true, 404},
			{"nobody signed in", Viewer{}, true, 404},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				ur := newUndoRig(t)
				r := ur.fireAs(t, "jo-1", Do{Action: "first"})
				ur.mayOwner = tt.mayOwner
				_, err := ur.svc.Undo(ctx, camp, r.ID, tt.who)
				if tt.want == 0 {
					if err != nil || ur.value != 0 {
						t.Fatalf("err %v value %d", err, ur.value)
					}
					return
				}
				var ae *apperror.AppError
				if !errors.As(err, &ae) || ae.Code != tt.want || ur.value != 5 {
					t.Fatalf("err %v value %d, want %d and no change", err, ur.value, tt.want)
				}
			})
		}
		t.Run("a run in another campaign is not found", func(t *testing.T) {
			ur := newUndoRig(t)
			r := ur.fireAs(t, "jo-1", Do{Action: "first"})
			_, err := ur.svc.Undo(ctx, "camp-2", r.ID, dm)
			var ae *apperror.AppError
			if !errors.As(err, &ae) || ae.Code != 404 {
				t.Fatalf("err = %v", err)
			}
		})
	})

	t.Run("a failure stops, releases the claim and says why; a retry does only what is left", func(t *testing.T) {
		ur := newUndoRig(t)
		r := ur.fireAs(t, "jo-1", Do{Action: "first"}, Do{Action: "second"})
		ur.failOn, ur.failErr = "first", apperror.NewConflict("The hero's sheet is not there any more.")
		_, err := ur.svc.Undo(ctx, camp, r.ID, dm)
		var ae *apperror.AppError
		if !errors.As(err, &ae) || ae.Code != 409 || ae.Message != "The hero's sheet is not there any more." {
			t.Fatalf("err = %v: a 4xx from the owner stays a 4xx with its own sentence", err)
		}
		// The later step was already taken back; the claim is free again.
		got := ur.runs.runs[r.ID]
		if got.UndoneAt != nil || len(got.Undo) != 1 || got.Undo[0].Action != "first" || ur.value != 5 {
			t.Fatalf("after failure: undone_at %v undo %+v value %d", got.UndoneAt, got.Undo, ur.value)
		}
		ur.failOn = ""
		if _, err := ur.svc.Undo(ctx, camp, r.ID, dm); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(ur.undone, ","); got != "second,first" || ur.value != 0 {
			t.Fatalf("undone %s value %d: the retry must not repeat the step already taken back", got, ur.value)
		}
	})

	t.Run("a raw failure is never shown", func(t *testing.T) {
		ur := newUndoRig(t)
		r := ur.fireAs(t, "jo-1", Do{Action: "first"})
		ur.failOn, ur.failErr = "first", errors.New("dial tcp 10.0.0.5:3306: connection refused")
		_, err := ur.svc.Undo(ctx, camp, r.ID, dm)
		var ae *apperror.AppError
		if !errors.As(err, &ae) || ae.Code != 500 || strings.Contains(ae.Message, "10.0.0.5") {
			t.Fatalf("err = %v", err)
		}
		if ur.runs.runs[r.ID].UndoneAt != nil {
			t.Error("the claim must be released")
		}
	})

	t.Run("only a done run with undo data", func(t *testing.T) {
		ur := newUndoRig(t)
		// A rule with no undoable step leaves nothing.
		plain := ur.fireAs(t, "jo-1", Do{Action: "big"})
		held := ur.save(t, "Held", nil, Rule{When: When{Event: "rest"}, Timing: TimingHeld, Then: []Do{{Action: "first"}}})
		if err := ur.svc.Fire(ctx, camp, dm, Fired{Event: "rest", RecipeID: held.ID, Scope: "hero-1"}); err != nil {
			t.Fatal(err)
		}
		var heldRun Run
		for _, id := range ur.runs.order {
			if r := ur.runs.runs[id]; r.Status == RunHeld {
				heldRun = r
			}
		}
		for name, id := range map[string]string{"a run with nothing to undo": plain.ID, "a held run": heldRun.ID} {
			_, err := ur.svc.Undo(ctx, camp, id, dm)
			var ae *apperror.AppError
			if !errors.As(err, &ae) || ae.Code != 409 {
				t.Errorf("%s: err = %v, want 409", name, err)
			}
		}
	})
}

func TestSheetChanges(t *testing.T) {
	ctx := context.Background()
	ur := newUndoRig(t)
	ur.svc.players = scopePlayers{"hero-1": "jo-1"}
	mine := ur.fireAs(t, "jo-1", Do{Action: "first"})
	other := ur.fireAs(t, "dm-1", Do{Action: "second"})

	t.Run("the hero's player reads them, and may undo only their own move", func(t *testing.T) {
		got, err := ur.svc.SheetChanges(ctx, camp, "hero-1", Viewer{UserID: "jo-1"})
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Changes) != 2 || got.Truncated {
			t.Fatalf("changes = %+v", got)
		}
		// Newest first.
		if got.Changes[0].ID != other.ID || got.Changes[0].CanUndo {
			t.Errorf("the Director's change must be listed but not undoable by the player: %+v", got.Changes[0])
		}
		// Each change says which field it moved, by what it really moved it, so a
		// sheet can wear the mark on that number.
		if m := got.Changes[1].Marks; len(m) != 1 || m[0].Field != "stamina" || m[0].By != 5 {
			t.Errorf("own change marks = %+v", m)
		}
		if got.Changes[1].ID != mine.ID || !got.Changes[1].CanUndo || got.Changes[1].Source != "test: first" || got.Changes[1].By != "A player" {
			t.Errorf("own change = %+v", got.Changes[1])
		}
	})
	t.Run("a Director reads and may undo any", func(t *testing.T) {
		got, err := ur.svc.SheetChanges(ctx, camp, "hero-1", dm)
		if err != nil || len(got.Changes) != 2 || !got.Changes[0].CanUndo || !got.Changes[1].CanUndo {
			t.Fatalf("%+v %v", got, err)
		}
	})
	t.Run("anyone else is told there is no such hero", func(t *testing.T) {
		for _, v := range []Viewer{{UserID: "tam-1"}, {}} {
			_, err := ur.svc.SheetChanges(ctx, camp, "hero-1", v)
			var ae *apperror.AppError
			if !errors.As(err, &ae) || ae.Code != 404 {
				t.Errorf("viewer %+v: err = %v", v, err)
			}
		}
	})
	t.Run("an undone change drops off the list", func(t *testing.T) {
		if _, err := ur.svc.Undo(ctx, camp, mine.ID, dm); err != nil {
			t.Fatal(err)
		}
		got, _ := ur.svc.SheetChanges(ctx, camp, "hero-1", dm)
		if len(got.Changes) != 1 || got.Changes[0].ID != other.ID {
			t.Fatalf("%+v", got)
		}
	})
	t.Run("changes older than twelve hours are not listed", func(t *testing.T) {
		r := ur.runs.runs[other.ID]
		r.CreatedAt = time.Now().UTC().Add(-13 * time.Hour)
		ur.runs.runs[other.ID] = r
		got, _ := ur.svc.SheetChanges(ctx, camp, "hero-1", dm)
		if len(got.Changes) != 0 {
			t.Fatalf("%+v", got)
		}
	})
	t.Run("a long list says it was cut", func(t *testing.T) {
		ur := newUndoRig(t)
		ur.svc.players = scopePlayers{"hero-1": "jo-1"}
		for i := 0; i < changeLimit+3; i++ {
			ur.fireAs(t, "jo-1", Do{Action: "first"})
		}
		got, err := ur.svc.SheetChanges(ctx, camp, "hero-1", dm)
		if err != nil || len(got.Changes) != changeLimit || !got.Truncated {
			t.Fatalf("len %d truncated %v err %v", len(got.Changes), got.Truncated, err)
		}
	})
}
