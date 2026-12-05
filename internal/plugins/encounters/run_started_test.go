package encounters

import (
	"context"
	"reflect"
	"testing"
	"time"
)

// recStarted records what the start listener was told, and what context it
// was told it in.
type recStarted struct {
	calls  []startedCall
	panics bool
}

type startedCall struct {
	campaign, encounter string
	v                   Viewer
	heroes              []string
	ctxErr              error
	hasDeadline         bool
}

func (r *recStarted) RunStarted(ctx context.Context, campaignID, encounterID string, v Viewer, heroes []string) {
	_, dl := ctx.Deadline()
	r.calls = append(r.calls, startedCall{campaignID, encounterID, v, heroes, ctx.Err(), dl})
	if r.panics {
		panic("the deal blew up")
	}
}

func startListenerRun(t *testing.T, l StartListener) (RunService, string) {
	t.Helper()
	runs, _, _, id := newRunTest(t)
	rs := runs.(*runService)
	rs.SetStartListener(l)
	rs.spawn = func(f func()) { f() }
	return runs, id
}

// Starting a fight tells the listener which hero pages are in it, once, after
// the fight is stored, as the Director who pressed Start.
func TestRunStartTellsTheListenerTheHeroes(t *testing.T) {
	l := &recStarted{}
	runs, id := startListenerRun(t, l)
	view, err := runs.Start(context.Background(), "c1", dm, RunStart{EncounterID: id})
	if err != nil {
		t.Fatal(err)
	}
	if view.Run == nil {
		t.Fatal("the fight was not stored")
	}
	if len(l.calls) != 1 {
		t.Fatalf("told %d times, want once", len(l.calls))
	}
	got := l.calls[0]
	if got.campaign != "c1" || got.encounter != id || got.v != dm || !reflect.DeepEqual(got.heroes, []string{"hero1", "hero2"}) {
		t.Errorf("told %+v", got)
	}
	// A refused second start is not a start.
	if _, err := runs.Start(context.Background(), "c1", dm, RunStart{EncounterID: id}); err == nil {
		t.Fatal("a second start was allowed")
	}
	if len(l.calls) != 1 {
		t.Errorf("a refused start told the listener: %d calls", len(l.calls))
	}
}

// The listener is told on a context cut loose from the request, with a
// deadline of its own, so a closed tab cannot cancel the deal half way.
func TestRunStartTellsTheListenerOnItsOwnContext(t *testing.T) {
	l := &recStarted{}
	runs, id := startListenerRun(t, l)
	ctx, cancel := context.WithCancel(context.Background())
	if _, err := runs.Start(ctx, "c1", dm, RunStart{EncounterID: id}); err != nil {
		t.Fatal(err)
	}
	cancel()
	if len(l.calls) != 1 || l.calls[0].ctxErr != nil || !l.calls[0].hasDeadline {
		t.Fatalf("calls = %+v, want a live context with a deadline", l.calls)
	}
}

// A panic in the listener never fails the start or reaches the caller, and the
// fight stays stored.
func TestRunStartSurvivesAPanickingListener(t *testing.T) {
	l := &recStarted{panics: true}
	runs, id := startListenerRun(t, l)
	view, err := runs.Start(context.Background(), "c1", dm, RunStart{EncounterID: id})
	if err != nil || view.Run == nil {
		t.Fatalf("start: %v %+v", err, view)
	}
	if cur, _ := runs.Current(context.Background(), "c1", dm); cur.Run == nil {
		t.Error("the fight is gone")
	}
}

// By default the listener runs on its own goroutine: Start does not wait for it.
func TestRunStartDoesNotWaitForTheListener(t *testing.T) {
	block, entered := make(chan struct{}), make(chan struct{})
	l := listenerFunc(func(context.Context, string, string, Viewer, []string) {
		close(entered)
		<-block
	})
	runs, _, _, id := newRunTest(t)
	runs.(*runService).SetStartListener(l)
	finished := make(chan error, 1)
	go func() {
		_, err := runs.Start(context.Background(), "c1", dm, RunStart{EncounterID: id})
		finished <- err
	}()
	select {
	case err := <-finished:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Start waited for the listener")
	}
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the listener was never told")
	}
	close(block)
}

type listenerFunc func(context.Context, string, string, Viewer, []string)

func (f listenerFunc) RunStarted(ctx context.Context, c, e string, v Viewer, h []string) {
	f(ctx, c, e, v, h)
}

// A run with no listener, a scene and an encounter with no hero pages tell
// no one.
func TestRunStartTellsNoOneWhenThereIsNothingToDeal(t *testing.T) {
	// No listener: the nil-safe path.
	runs, _, _, id := newRunTest(t)
	if _, err := runs.Start(context.Background(), "c1", dm, RunStart{EncounterID: id}); err != nil {
		t.Fatal(err)
	}
	// An encounter whose heroes name no pages.
	l := &recStarted{}
	run := newRun(&Encounter{ID: "e", Name: "Bare", Heroes: []Hero{{Name: "No page"}}})
	rs := &runService{started: l, spawn: func(f func()) { f() }}
	rs.tellStarted(context.Background(), "c1", dm, run)
	if len(l.calls) != 0 {
		t.Errorf("told %+v for a fight with no hero pages", l.calls)
	}
	// A scene.
	scene := newRun(&Encounter{ID: "s", Name: "Scene", Kind: KindScene, Heroes: []Hero{{ID: "h", Name: "H"}}})
	rs.tellStarted(context.Background(), "c1", dm, scene)
	if len(l.calls) != 0 {
		t.Errorf("told %+v for a scene", l.calls)
	}
}
