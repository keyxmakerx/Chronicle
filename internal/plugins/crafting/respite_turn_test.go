package crafting

import (
	"bytes"
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/a-h/templ"
)

type fakeTeller struct {
	by      string
	ready   []TurnNotice
	changed []string
}

func (f *fakeTeller) TurnsReady(_ context.Context, _, by string, turns []TurnNotice) {
	f.by, f.ready = by, append(f.ready, turns...)
}
func (f *fakeTeller) TurnChanged(_ context.Context, _, heroID string) {
	f.changed = append(f.changed, heroID)
}

func newTurnFx(t *testing.T) (*projectFx, *ProjectView, *fakeTeller) {
	t.Helper()
	fx := newProjectFx()
	tell := &fakeTeller{}
	fx.s.projects.Turns = tell
	return fx, fx.start(t), tell
}

func (fx *projectFx) respite(t *testing.T, leave ...string) {
	t.Helper()
	if _, err := fx.s.LogRespite(context.Background(), "c", director, leave...); err != nil {
		t.Fatal(err)
	}
	fx.store.respites[len(fx.store.respites)-1].At = fx.s.now()
	fx.store.rolledAt = fx.s.now()
}

func (fx *projectFx) turn(t *testing.T, v Viewer) *BenchTurn {
	t.Helper()
	got, err := fx.s.BenchTurn(context.Background(), "c", "mira", v)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// Only the player who claimed the hero and a Director see a turn. Anyone else
// is told there is no such hero, whether or not a turn is open.
func TestBenchTurn_WhoSeesIt(t *testing.T) {
	fx, _, _ := newTurnFx(t)
	if fx.turn(t, player) != nil {
		t.Fatal("a turn before any respite")
	}
	fx.respite(t)
	mine := fx.turn(t, player)
	if mine == nil || !mine.Mine || mine.Project != "Healing potion" || mine.Rolls != 1 || mine.Goal != 30 || !mine.Work {
		t.Fatalf("the player's turn: %+v", mine)
	}
	if d := fx.turn(t, director); d == nil || d.Mine || d.Hero != "Mira" {
		t.Fatalf("the Director's view: %+v", d)
	}
	for name, v := range map[string]Viewer{
		"another player": {UserID: "other", MemberRole: 1, VisibilityRole: 1},
		"a Scribe":       {UserID: "scribe", MemberRole: 2, VisibilityRole: 2},
	} {
		got, err := fx.s.BenchTurn(context.Background(), "c", "mira", v)
		if got != nil || code(err) != 404 {
			t.Errorf("%s got %+v, %v", name, got, err)
		}
		if err := fx.s.Working(context.Background(), "c", mine.ProjectID, v, true); code(err) != 404 {
			t.Errorf("%s said the hero is at the bench: %v", name, err)
		}
	}
	if b, _ := fx.s.Benches(context.Background(), "c", director); b.Rows[0].State != BenchWaiting {
		t.Errorf("a stranger moved the board: %+v", b.Rows[0])
	}
}

func TestBenchTurn_WhatItOffers(t *testing.T) {
	cases := []struct {
		name       string
		setup      func(fx *projectFx, id string)
		want       bool
		work, roll bool
	}{
		{"steps that may be skipped", nil, true, true, true},
		{"steps the Director asks for", func(fx *projectFx, _ string) { fx.repo.settings.Skip = false }, true, true, false},
		{"a recipe with no steps", func(fx *projectFx, _ string) { r := fx.repo.recipes["heal"]; r.Steps = nil; fx.repo.recipes["heal"] = r }, true, false, true},
		{"a recipe no longer known", func(fx *projectFx, _ string) { r := fx.repo.recipes["heal"]; r.Draft = true; fx.repo.recipes["heal"] = r }, true, false, true},
		{"no roll left", func(fx *projectFx, id string) { fx.ready(id, 0) }, false, false, false},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			fx, p, _ := newTurnFx(t)
			set := DefaultSettings()
			set.Skip = true
			fx.repo.settings = &set
			fx.respite(t)
			if tt.setup != nil {
				tt.setup(fx, p.ID)
			}
			got := fx.turn(t, player)
			if (got != nil) != tt.want {
				t.Fatalf("turn = %+v, want one: %v", got, tt.want)
			}
			if got != nil && (got.Work != tt.work || got.Roll != tt.roll) {
				t.Errorf("work %v roll %v, want %v %v", got.Work, got.Roll, tt.work, tt.roll)
			}
		})
	}
}

// The respite's day is written with the Director's sight. A player who can't
// see the calendar gets no date on the slip.
func TestBenchTurn_DayNeedsTheCalendar(t *testing.T) {
	fx, _, _ := newTurnFx(t)
	fx.days.day = &Day{Label: "Day 14 of Hammer"}
	fx.respite(t)
	if got := fx.turn(t, player); got.Respite != "" {
		t.Errorf("the slip says %q to someone with no calendar", got.Respite)
	}
}

func TestMoveOn(t *testing.T) {
	ctx := context.Background()
	fx, p, tell := newTurnFx(t)
	if err := fx.s.MoveOn(ctx, "c", "", director, false); code(err) != 409 {
		t.Fatalf("moving on before any respite: %v", err)
	}
	fx.respite(t)
	if err := fx.s.MoveOn(ctx, "c", "mira", player, false); code(err) != 403 {
		t.Fatalf("a player moved on: %v", err)
	}
	if _, err := fx.s.Benches(ctx, "c", player); code(err) != 403 {
		t.Fatalf("a player read the board: %v", err)
	}
	if err := fx.s.MoveOn(ctx, "c", "", director, false); err != nil {
		t.Fatal(err)
	}
	if fx.turn(t, player) != nil {
		t.Error("the slip stayed after the Director moved on")
	}
	if fx.store.projects[p.ID].RollsReady != 1 {
		t.Error("moving on took the roll")
	}
	b, err := fx.s.Benches(ctx, "c", director)
	if err != nil || b == nil || b.Waiting != 0 || b.Rows[0].State != BenchPassed {
		t.Fatalf("board after moving on: %+v %v", b, err)
	}
	if err := fx.s.MoveOn(ctx, "c", "mira", director, true); err != nil || fx.turn(t, player) == nil {
		t.Errorf("the turn didn't come back: %v", err)
	}
	if !reflect.DeepEqual(tell.changed, []string{"mira", "mira"}) {
		t.Errorf("told of %v", tell.changed)
	}
	if err := fx.s.MoveOn(ctx, "c", "mira", director, false); err != nil {
		t.Fatal(err)
	}
	fx.respite(t)
	if fx.turn(t, player) == nil {
		t.Error("the next respite brought no slip")
	}
}

func TestBenchesFollowsTheTurn(t *testing.T) {
	ctx := context.Background()
	fx, p, _ := newTurnFx(t)
	state := func() BenchRow {
		t.Helper()
		b, err := fx.s.Benches(ctx, "c", director)
		if err != nil || b == nil || len(b.Rows) != 1 {
			t.Fatalf("board: %+v %v", b, err)
		}
		return b.Rows[0]
	}
	if b, _ := fx.s.Benches(ctx, "c", director); b != nil {
		t.Fatalf("a board before any respite: %+v", b)
	}
	fx.respite(t)
	if r := state(); r.State != BenchWaiting || r.Hero != "Mira" {
		t.Errorf("waiting: %+v", r)
	}
	if err := fx.s.Working(ctx, "c", p.ID, player, true); err != nil {
		t.Fatal(err)
	}
	if r := state(); r.State != BenchWorking {
		t.Errorf("working: %+v", r)
	}
	at := fx.s.now()
	fx.s.projects.Now = func() time.Time { return at.Add(workingFor + time.Minute) }
	if r := state(); r.State != BenchWaiting {
		t.Errorf("a browser closed mid-work still counts as working: %+v", r)
	}
	if _, err := fx.roll(t, p.ID, WorkSteady); err != nil {
		t.Fatal(err)
	}
	if r := state(); r.State != BenchRolled || !strings.HasPrefix(r.Words, "Rolled +14, ") {
		t.Errorf("rolled: %+v", r)
	}
	fx.s.projects.Now = func() time.Time { return at.Add(benchesFor + time.Hour) }
	if b, _ := fx.s.Benches(ctx, "c", director); b != nil {
		t.Errorf("the board outlived its respite: %+v", b)
	}
}

func TestRolledWords(t *testing.T) {
	cases := []struct {
		in   RolledTurn
		want string
	}{
		{RolledTurn{Total: 14, To: 34, Goal: 60, Status: ProjectActive}, "Rolled +14, 34 of 60."},
		{RolledTurn{Total: 14, To: 45, Goal: 45, Status: ProjectMade}, "Rolled +14, 45 of 45. Finished."},
		{RolledTurn{Total: 31, To: 40, Goal: 45, Status: ProjectActive, Breakthrough: true}, "Breakthrough! Rolled +31, 40 of 45."},
		{RolledTurn{Total: -1, To: 0, Goal: 45, Status: ProjectCancelled}, "Rolled −1, 0 of 45. The work was lost."},
	}
	for _, tt := range cases {
		if got := rolledWords(tt.in); got != tt.want {
			t.Errorf("got %q, want %q", got, tt.want)
		}
	}
}

// A respite tells each resting hero's player once, and never one who sat out.
func TestRespiteTellsWhoseTurnItIs(t *testing.T) {
	fx, p, tell := newTurnFx(t)
	fx.respite(t)
	if want := []TurnNotice{{HeroID: "mira", Hero: "Mira", Project: "Healing potion", Projects: 1}}; !reflect.DeepEqual(tell.ready, want) || tell.by != "dm" {
		t.Errorf("told %+v by %q", tell.ready, tell.by)
	}
	second := fx.store.projects[p.ID]
	second.ID = "p2"
	_ = fx.store.CreateProject(context.Background(), second)
	tell.ready = nil
	fx.respite(t)
	if len(tell.ready) != 1 || tell.ready[0].Projects != 2 || tell.ready[0].Project != "" {
		t.Errorf("two projects: %+v", tell.ready)
	}
	if got := fx.turn(t, player); got == nil || got.More != 1 {
		t.Errorf("two projects on the slip: %+v", got)
	}
	tell.ready = nil
	fx.respite(t, "mira")
	if len(tell.ready) != 0 {
		t.Errorf("a hero who sat out was told: %+v", tell.ready)
	}
}

func TestTurnSlipMarkup(t *testing.T) {
	render := func(turn *BenchTurn) string {
		var b bytes.Buffer
		if err := TurnSlip(turn).Render(context.Background(), &b); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	h := render(&BenchTurn{Mine: true, Project: "<b>Sword", Bench: "the forge", Rolls: 1, Points: 34, Goal: 60, Work: true, Roll: true, More: 2})
	for _, want := range []string{"Your crafting turn", "&lt;b&gt;Sword at the forge · 1 roll ready · 34 of 60 points", "2 more projects wait", "Take my turn", "Just roll"} {
		if !strings.Contains(h, want) {
			t.Errorf("slip lacks %q", want)
		}
	}
	h = render(&BenchTurn{Hero: "Mira", Project: "Sword", Rolls: 2, Goal: 60, Draws: true, Roll: true})
	if strings.Contains(h, `data-crt="work"`) || !strings.Contains(h, "Draw a card") || !strings.Contains(h, "Mira’s crafting turn") || !strings.Contains(h, "2 draws ready") {
		t.Errorf("a card draw's slip: %s", h)
	}
}

// Two heroes can move at the same moment. A second live message that arrives
// while the card is still reading the first must not be dropped, or the card
// stays a step behind.
func TestBenchesCard_ReadsAgainForEveryMove(t *testing.T) {
	for name, card := range map[string]templ.Component{
		"with turns": BenchesCard(&BenchBoard{CampaignID: "c"}), "with none": BenchesGone("c"),
	} {
		var b bytes.Buffer
		if err := card.Render(context.Background(), &b); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(b.String(), `hx-sync="this:replace"`) || !strings.Contains(b.String(), `hx-disinherit="hx-sync"`) {
			t.Errorf("%s: a move during a read is lost: %s", name, b.String())
		}
	}
}
