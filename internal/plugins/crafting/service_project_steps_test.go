package crafting

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"
)

// recEvents records what a stored roll told the Workshop.
type recEvents struct {
	mu   sync.Mutex
	seen []ProjectEvent
	by   []Viewer
}

func (r *recEvents) Rolled(_ context.Context, campaignID string, v Viewer, e ProjectEvent) <-chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()
	if campaignID != "c" {
		panic("wrong campaign " + campaignID)
	}
	r.seen = append(r.seen, e)
	r.by = append(r.by, v)
	return nil
}

func withEvents(fx *projectFx) *recEvents {
	ev := &recEvents{}
	fx.s.projects.Events = ev
	return ev
}

func TestRollTellsTheWorkshopOnceAfterItIsStored(t *testing.T) {
	fx, _ := deckFx(DrawnCard{Name: "Ace of Embers", Kind: "Embers", Corner: "7", Deck: "Fate deck"})
	ev := withEvents(fx)
	pv := fx.start(t)
	fx.ready(pv.ID, 1)
	res, err := fx.roll(t, pv.ID, WorkSteady)
	if err != nil {
		t.Fatal(err)
	}
	if len(ev.seen) != 1 {
		t.Fatalf("told %d times, want once", len(ev.seen))
	}
	got := ev.seen[0]
	want := ProjectEvent{ProjectID: pv.ID, HeroID: "mira", Recipe: "Healing potion", HasCard: true, Deck: "Fate deck",
		Card: "Ace of Embers", Kind: "Embers", Number: 7, Total: res.Total, Finished: false}
	if got != want {
		t.Fatalf("event = %+v, want %+v", got, want)
	}
	if res.Total != 9 {
		t.Fatalf("total = %d, want the card 7 plus Reason 2", res.Total)
	}
	// What the rule hears is already stored: the project holds the points.
	if p := fx.store.projects[pv.ID]; p.Points != 9 {
		t.Fatalf("project = %+v", p)
	}
}

func TestRollTellsADiceRollWithNoCard(t *testing.T) {
	fx := newProjectFx()
	ev := withEvents(fx)
	pv := fx.start(t)
	fx.ready(pv.ID, 1)
	fx.dice = []int{3, 4}
	if _, err := fx.roll(t, pv.ID, WorkSteady); err != nil {
		t.Fatal(err)
	}
	if len(ev.seen) != 1 || ev.seen[0].HasCard || ev.seen[0].Card != "" || ev.seen[0].Total != 9 {
		t.Fatalf("event = %+v", ev.seen)
	}
}

func TestRollTellsFinishedWhenTheRollMakesTheProject(t *testing.T) {
	fx, _ := deckFx(DrawnCard{Name: "Big", Corner: "40"})
	ev := withEvents(fx)
	pv := fx.start(t)
	fx.ready(pv.ID, 1)
	if _, err := fx.roll(t, pv.ID, WorkSteady); err != nil {
		t.Fatal(err)
	}
	if len(ev.seen) != 1 || !ev.seen[0].Finished {
		t.Fatalf("event = %+v", ev.seen)
	}
	if p := fx.store.projects[pv.ID]; p.Status != ProjectMade || !p.Delivered {
		t.Fatalf("a rule must hear a finished project that is already delivered: %+v", p)
	}
}

func TestRefusedRollsTellTheWorkshopNothing(t *testing.T) {
	tests := []struct {
		name string
		do   func(fx *projectFx, id string) error
	}{
		{"stale version", func(fx *projectFx, id string) error {
			_, err := fx.s.RollProject(context.Background(), "c", id, player, RollInput{Work: WorkSteady, Version: 99})
			return err
		}},
		{"no roll ready", func(fx *projectFx, id string) error {
			fx.ready(id, 0)
			_, err := fx.roll(t, id, WorkSteady)
			return err
		}},
		{"the deck refuses", func(fx *projectFx, id string) error {
			fx.s.projects.Decks.(*fakeDrawer).err = errConflictMsg("Nothing left in this deck.")
			_, err := fx.roll(t, id, WorkSteady)
			return err
		}},
		{"no work chosen", func(fx *projectFx, id string) error {
			_, err := fx.roll(t, id, "")
			return err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx, _ := deckFx(DrawnCard{Name: "x", Corner: "1"})
			ev := withEvents(fx)
			pv := fx.start(t)
			fx.ready(pv.ID, 1)
			if err := tt.do(fx, pv.ID); err == nil {
				t.Fatal("want a refusal")
			}
			if len(ev.seen) != 0 {
				t.Fatalf("a refused roll told the Workshop: %+v", ev.seen)
			}
		})
	}
}

func TestRollWithNoListenerStillWorks(t *testing.T) {
	fx := newProjectFx()
	pv := fx.start(t)
	fx.ready(pv.ID, 1)
	if _, err := fx.roll(t, pv.ID, WorkSteady); err != nil {
		t.Fatal(err)
	}
}

// ---------- the steps ----------

func (fx *projectFx) activeAt(t *testing.T, points int) string {
	t.Helper()
	pv := fx.start(t)
	p := fx.store.projects[pv.ID]
	p.Points = points
	fx.store.projects[pv.ID] = p
	return pv.ID
}

func TestAddProjectPoints(t *testing.T) {
	tests := []struct {
		name       string
		from       int
		amount     int
		wantPoints int
		wantMade   bool
		wantLine   string
	}{
		{"adds", 5, 4, 9, false, "goes from 5 to 9 of 30"},
		{"clamps at the goal and finishes", 25, 20, 30, true, "It is finished: 1 × Healing potion went to Mira’s pack."},
		{"clamps at zero", 3, -10, 0, false, "goes from 3 to 0 of 30"},
		{"nothing to change says so", 0, -2, 0, false, "stays at 0 of 30"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := newProjectFx()
			id := fx.activeAt(t, tt.from)
			line, err := fx.s.AddProjectPoints(context.Background(), "c", id, director, tt.amount)
			if err != nil {
				t.Fatal(err)
			}
			p := fx.store.projects[id]
			if p.Points != tt.wantPoints || (p.Status == ProjectMade) != tt.wantMade || !strings.Contains(line, tt.wantLine) {
				t.Fatalf("project %+v, line %q", p, line)
			}
			if tt.wantMade && (!p.Delivered || fx.arm.given["potion"] != 1) {
				t.Fatalf("a finish by points must deliver as a roll does: %+v, given %v", p, fx.arm.given)
			}
			if !tt.wantMade && fx.arm.given["potion"] != 0 {
				t.Fatalf("delivered early: %v", fx.arm.given)
			}
		})
	}
}

func TestStepsRefuseWhatTheyCannotAct(t *testing.T) {
	fx := newProjectFx()
	id := fx.activeAt(t, 0)
	ctx := context.Background()
	if _, err := fx.s.AddProjectPoints(ctx, "c", id, player, 3); code(err) != 403 {
		t.Errorf("a player: %v, want 403", err)
	}
	if _, err := fx.s.AddProjectPoints(ctx, "c", "nope", director, 3); code(err) != 404 {
		t.Errorf("no such project: %v, want 404", err)
	}
	if _, err := fx.s.AddProjectPoints(ctx, "c", "", director, 3); code(err) != 404 {
		t.Errorf("no project: %v, want 404", err)
	}
	p := fx.store.projects[id]
	p.Status = ProjectMade
	fx.store.projects[id] = p
	if _, err := fx.s.AddProjectPoints(ctx, "c", id, director, 3); code(err) != 409 {
		t.Errorf("a made project: %v, want 409", err)
	}
}

func TestDrawAnotherAddsTheCardAndTellsNothing(t *testing.T) {
	fx, dr := deckFx(DrawnCard{Name: "First", Corner: "5"}, DrawnCard{Name: "Second", Kind: "Embers", Corner: "6"})
	ev := withEvents(fx)
	pv := fx.start(t)
	fx.ready(pv.ID, 1)
	if _, err := fx.roll(t, pv.ID, WorkSteady); err != nil {
		t.Fatal(err)
	}
	if len(ev.seen) != 1 {
		t.Fatalf("the roll told %d times", len(ev.seen))
	}
	line, err := fx.s.DrawAnother(context.Background(), "c", pv.ID, director)
	if err != nil {
		t.Fatal(err)
	}
	// 5 + Reason 2 from the roll, then 6 from the second card.
	if p := fx.store.projects[pv.ID]; p.Points != 13 || dr.drew != 2 {
		t.Fatalf("project %+v, draws %d", p, dr.drew)
	}
	if !strings.Contains(line, "Drew Second (6)") || !strings.Contains(line, "from 7 to 13") {
		t.Fatalf("line = %q", line)
	}
	if len(ev.seen) != 1 {
		t.Fatalf("a draw-again must not tell the Workshop of a card again: %d", len(ev.seen))
	}
	if len(dr.settled) != 2 || dr.settled[1] != "Second kept" {
		t.Fatalf("settled %v, want the second card kept", dr.settled)
	}
}

// A step that loses a save race re-reads the project and adds to what it
// holds now; one that keeps losing gives up with a conflict, and a draw-again
// that gives up puts its card back.
func TestStepsRetryALostSave(t *testing.T) {
	ctx := context.Background()
	fx := newProjectFx()
	id := fx.activeAt(t, 5)
	fx.store.stale = moveTries - 1
	if line, err := fx.s.AddProjectPoints(ctx, "c", id, director, 4); err != nil || fx.store.projects[id].Points != 9 || !strings.Contains(line, "from 5 to 9") {
		t.Fatalf("retry: line %q err %v project %+v", line, err, fx.store.projects[id])
	}
	fx.store.stale = moveTries
	if _, err := fx.s.AddProjectPoints(ctx, "c", id, director, 4); code(err) != 409 {
		t.Fatalf("always losing: %v, want 409", err)
	}
	if p := fx.store.projects[id]; p.Points != 9 {
		t.Fatalf("points moved on a lost save: %+v", p)
	}
	fx2, dr := deckFx(DrawnCard{Name: "Lost", Corner: "3"})
	id2 := fx2.activeAt(t, 0)
	fx2.store.stale = moveTries
	if _, err := fx2.s.DrawAnother(ctx, "c", id2, director); code(err) != 409 {
		t.Fatalf("draw-again always losing: %v", err)
	}
	if len(dr.settled) != 1 || dr.settled[0] != "Lost back" {
		t.Fatalf("settled %v, want the card put back", dr.settled)
	}
	// A card that moved nothing goes back too.
	fx4, dr4 := deckFx(DrawnCard{Name: "Blank", Corner: "none"})
	id4 := fx4.activeAt(t, 0)
	if _, err := fx4.s.DrawAnother(ctx, "c", id4, director); err != nil || len(dr4.settled) != 1 || dr4.settled[0] != "Blank back" {
		t.Fatalf("a draw that moved nothing: %v, settled %v", err, dr4.settled)
	}
	// A project another writer finished meanwhile keeps its points.
	fx3 := newProjectFx()
	id3 := fx3.activeAt(t, 5)
	fx3.store.stale, fx3.store.staleTo = 1, ProjectMade
	if line, err := fx3.s.AddProjectPoints(ctx, "c", id3, director, 4); err != nil || !strings.Contains(line, "no longer in progress") || fx3.store.projects[id3].Points != 5 {
		t.Fatalf("line %q err %v project %+v", line, err, fx3.store.projects[id3])
	}
}

func TestDrawAnotherRefusals(t *testing.T) {
	ctx := context.Background()
	fx := newProjectFx()
	id := fx.activeAt(t, 0)
	if _, err := fx.s.DrawAnother(ctx, "c", id, director); code(err) != 409 || !strings.Contains(err.Error(), "isn't rolled with a deck") {
		t.Errorf("a dice recipe: %v, want a 409", err)
	}
	fx2, dr := deckFx(DrawnCard{Name: "x", Corner: "1"})
	id2 := fx2.activeAt(t, 0)
	dr.err = errConflictMsg("Nothing left in this deck.")
	if _, err := fx2.s.DrawAnother(ctx, "c", id2, director); code(err) != 409 {
		t.Errorf("an empty deck: %v, want a 409", err)
	}
	if p := fx2.store.projects[id2]; p.Points != 0 {
		t.Errorf("points moved without a card: %+v", p)
	}
}

func TestTakeMaterial(t *testing.T) {
	ctx := context.Background()
	fx := newProjectFx()
	id := fx.activeAt(t, 0)
	before := fx.arm.have["water"]
	line, err := fx.s.TakeMaterial(ctx, "c", id, director, "spring water", 2)
	if err != nil || fx.arm.have["water"] != before-2 || !strings.Contains(line, "Took 2 × spring water from Mira") {
		t.Fatalf("line %q err %v water %d", line, err, fx.arm.have["water"])
	}
	if _, err := fx.s.TakeMaterial(ctx, "c", id, director, "Spring water", 5); err == nil {
		t.Error("taking more than the pack holds must be refused by the Armory")
	}
	if _, err := fx.s.TakeMaterial(ctx, "c", id, director, "Unobtainium", 1); code(err) != 422 {
		t.Errorf("an item the Armory lacks: %v, want 422", err)
	}
	if _, err := fx.s.TakeMaterial(ctx, "c", id, director, "Spring water", 0); code(err) != 422 {
		t.Errorf("zero: %v, want 422", err)
	}
	if _, err := fx.s.TakeMaterial(ctx, "c", id, player, "Spring water", 1); code(err) != 403 {
		t.Errorf("a player: %v, want 403", err)
	}
}

func TestSetOffMishap(t *testing.T) {
	ctx := context.Background()
	fx := newProjectFx()
	fx.s.projects.Tables = fakeTables{"Brew mishaps": {"The cauldron boils over."}}
	id := fx.activeAt(t, 0)
	if _, err := fx.s.SetOffMishap(ctx, "c", id, director); code(err) != 409 {
		t.Fatalf("a recipe with no mishap table: %v, want 409", err)
	}
	rec := fx.repo.recipes["heal"]
	rec.Extras.Mishaps = &Mishaps{Chance: "1 in 2", Table: "Brew mishaps"}
	fx.repo.recipes["heal"] = rec
	line, err := fx.s.SetOffMishap(ctx, "c", id, director)
	if err != nil || line != "A mishap strikes Healing potion: The cauldron boils over." {
		t.Fatalf("line %q err %v", line, err)
	}
	if p := fx.store.projects[id]; p.Points != 0 || p.Version != 1 {
		t.Fatalf("a mishap step changes no number: %+v", p)
	}
	rec.Extras.Mishaps.Table = "Missing"
	fx.repo.recipes["heal"] = rec
	if _, err := fx.s.SetOffMishap(ctx, "c", id, director); code(err) != 409 {
		t.Fatalf("a missing table: %v, want 409", err)
	}
}

// ruleEvents stands in for the Workshop: a roll sets off one rule that adds
// points, on another goroutine, on a context that outlives the request.
type ruleEvents struct {
	s       *service
	amount  int
	another string // a rule may also touch some other project
	hold    chan struct{}
}

func (r *ruleEvents) Rolled(ctx context.Context, campaignID string, _ Viewer, e ProjectEvent) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		if r.hold != nil {
			<-r.hold
		}
		rules := CarryRuleMoves(context.Background(), ctx)
		if r.another != "" {
			_, _ = r.s.AddProjectPoints(rules, campaignID, r.another, director, 3)
		}
		_, _ = r.s.AddProjectPoints(rules, campaignID, e.ProjectID, director, r.amount)
	}()
	return done
}

func TestRollSaysWhatARuleAdded(t *testing.T) {
	tests := []struct {
		name     string
		amount   int
		to       int
		finished bool
	}{
		{"adds", 5, 14, false},
		{"takes away", -4, 5, false},
		{"finishes it", 500, 30, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx, _ := deckFx(DrawnCard{Name: "Ace of Embers", Kind: "Embers", Corner: "7", Deck: "Fate deck"})
			pv := fx.start(t)
			fx.ready(pv.ID, 1)
			fx.s.projects.Events = &ruleEvents{s: fx.s, amount: tt.amount}
			res, err := fx.roll(t, pv.ID, WorkSteady)
			if err != nil {
				t.Fatal(err)
			}
			last := res.Terms[len(res.Terms)-1]
			if last.Text != ruleMoveText || last.N != tt.to-9 {
				t.Errorf("last term = %+v, want the rule's %d", last, tt.to-9)
			}
			sum := 0
			for _, x := range res.Terms {
				sum += x.N
			}
			if res.Total != sum || res.To != tt.to || res.From+res.Total != res.To {
				t.Errorf("total %d, terms %d, from %d to %d, want to %d", res.Total, sum, res.From, res.To, tt.to)
			}
			p := fx.store.projects[pv.ID]
			if res.Project.Points != p.Points || res.Project.Version != p.Version || res.Project.Status != p.Status {
				t.Errorf("answered %+v, stored %+v", res.Project, p)
			}
			if res.Finished != tt.finished || (res.Made != "") != tt.finished || (res.Moment == "success") != tt.finished {
				t.Errorf("finished %v, made %q, moment %q", res.Finished, res.Made, res.Moment)
			}
		})
	}
}

func TestRollLeavesOutARuleOnAnotherProject(t *testing.T) {
	fx, _ := deckFx(DrawnCard{Name: "Ace of Embers", Kind: "Embers", Corner: "7", Deck: "Fate deck"})
	pv := fx.start(t)
	other := fx.store.projects[pv.ID]
	other.ID = "other"
	fx.store.projects[other.ID] = other
	fx.ready(pv.ID, 1)
	fx.s.projects.Events = &ruleEvents{s: fx.s, amount: 0, another: other.ID}
	res, err := fx.roll(t, pv.ID, WorkSteady)
	if err != nil {
		t.Fatal(err)
	}
	if res.To != 9 || res.Terms[len(res.Terms)-1].Text == ruleMoveText {
		t.Errorf("another project's points reached this roll: %+v", res)
	}
}

// A rule too slow to wait for never holds the roll's answer.
func TestRollDoesNotWaitForASlowRule(t *testing.T) {
	fx, _ := deckFx(DrawnCard{Name: "Ace of Embers", Kind: "Embers", Corner: "7", Deck: "Fate deck"})
	pv := fx.start(t)
	fx.ready(pv.ID, 1)
	hold := make(chan struct{})
	fx.s.projects.Events = &ruleEvents{s: fx.s, amount: 5, hold: hold}
	begin := time.Now()
	res, err := fx.roll(t, pv.ID, WorkSteady)
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Since(begin); d > ruleMovesWait+2*time.Second {
		t.Errorf("waited %v", d)
	}
	if res.To != 9 || res.Terms[len(res.Terms)-1].Text == ruleMoveText {
		t.Errorf("answer = %+v, want the roll alone", res)
	}
}

func TestRespiteLeavesAnAbsentHerosProjects(t *testing.T) {
	fx, _ := deckFx(DrawnCard{Name: "Ace of Embers", Kind: "Embers", Corner: "7", Deck: "Fate deck"})
	pv := fx.start(t)
	ready := fx.store.projects[pv.ID].RollsReady
	res, err := fx.s.LogRespite(context.Background(), "c", director, "mira")
	if err != nil {
		t.Fatal(err)
	}
	if got := fx.store.projects[pv.ID].RollsReady; res.Projects != 0 || got != ready {
		t.Errorf("rolled %d, ready %d, want 0 and %d", res.Projects, got, ready)
	}
}

// The table's roll log shows the roll as rolled, and the project where it
// stands after the rule.
func TestRollLogCountsWhatARuleAdded(t *testing.T) {
	fx := newProjectFx()
	log := &fakeRollLog{}
	fx.s.projects.Rolls = log
	pv := fx.start(t)
	fx.ready(pv.ID, 1)
	fx.dice = []int{3, 4}
	fx.s.projects.Events = &ruleEvents{s: fx.s, amount: 5}
	res, err := fx.roll(t, pv.ID, WorkSteady)
	if err != nil {
		t.Fatal(err)
	}
	if len(log.got) != 1 || log.got[0].To != res.To || log.got[0].Total != res.Total-5 {
		t.Errorf("log = %+v, answer %d to %d", log.got, res.Total, res.To)
	}
}
