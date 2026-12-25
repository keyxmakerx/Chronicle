package worldturn

import (
	"context"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// Everything but the news is the Director's. The service has no repository
// here, so a method that read before checking would panic.
func TestOnlyADirectorIsAnswered(t *testing.T) {
	ctx := context.Background()
	s := NewService(nil, nil, nil, nil, nil)
	for _, v := range []Viewer{{}, {UserID: "p", Role: 1}, {UserID: "s", Role: 2}, {UserID: "s", Role: 3}} {
		calls := map[string]func() error{
			"Screen":        func() error { _, _, err := s.Screen(ctx, "c", v); return err },
			"SaveStep":      func() error { return s.SaveStep(ctx, "c", v, StepInput{ID: 1}) },
			"Keep":          func() error { _, err := s.Keep(ctx, "c", v, 1, nil); return err },
			"Drop":          func() error { return s.Drop(ctx, "c", v, 1) },
			"Undo":          func() error { _, err := s.Undo(ctx, "c", v, 1); return err },
			"FindPages":     func() error { _, err := s.FindPages(ctx, "c", "", v); return err },
			"AddFaction":    func() error { return s.AddFaction(ctx, "c", v, "e") },
			"SaveFaction":   func() error { return s.SaveFaction(ctx, "c", v, "e", FactionInput{}) },
			"RemoveFaction": func() error { return s.RemoveFaction(ctx, "c", v, "e") },
			"AddMove":       func() error { return s.AddMove(ctx, "c", v, "e", MoveInput{}) },
			"SaveMove":      func() error { return s.SaveMove(ctx, "c", v, 1, MoveInput{}) },
			"RemoveMove":    func() error { return s.RemoveMove(ctx, "c", v, 1) },
			"AddNews":       func() error { return s.AddNews(ctx, "c", v, "x") },
			"SaveNews":      func() error { return s.SaveNews(ctx, "c", v, 1, "x") },
			"RemoveNews":    func() error { return s.RemoveNews(ctx, "c", v, 1) },
		}
		for name, call := range calls {
			if got := apperror.SafeCode(call()); got != 404 {
				t.Errorf("%s as %+v answered %d, want 404", name, v, got)
			}
		}
	}
}

func TestRingShowsTheNewPieceApart(t *testing.T) {
	c := &Clock{Value: 3, Max: 6, Bounded: true}
	if r := ringOf(c, true); r.Label != "3/6" || r.Now != 50 || r.To != 66 {
		t.Errorf("ticking ring = %+v", r)
	}
	if r := ringOf(c, false); r.Now != 50 || r.To != 50 {
		t.Errorf("still ring = %+v", r)
	}
	if r := ringOf(&Clock{Value: 7}, true); r.Label != "7" || r.To != 0 {
		t.Errorf("unbounded ring = %+v", r)
	}
	if r := ringOf(nil, false); !r.None {
		t.Errorf("no clock = %+v", r)
	}
}

func TestClockLine(t *testing.T) {
	f := Faction{TrackerRef: "t1"}
	for _, tt := range []struct {
		name string
		f    Faction
		c    *Clock
		want string
	}{
		{"no clock", Faction{}, nil, ""},
		{"deleted", f, nil, "Its clock is no longer on its page, so nothing ticks."},
		{"full", f, &Clock{Value: 6, Max: 6, Bounded: true}, "Its clock is full at 6 of 6, so nothing ticks."},
		{"plain", f, &Clock{Value: 2, Max: 6, Bounded: true}, "Clock 2 → 3 of 6."},
		{"unbounded", f, &Clock{Value: 2}, "Clock 2 → 3."},
		{"brings", f, &Clock{Value: 2, Max: 6, Bounded: true, NextAt: 3, NextText: "Riots"}, "Clock 2 → 3 of 6. This brings: Riots"},
		{"later", f, &Clock{Value: 2, Max: 6, Bounded: true, NextAt: 5, NextText: "War"}, "Clock 2 → 3 of 6. At 5: War"},
	} {
		if got := clockLine(tt.f, tt.c); got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestKeepLabel(t *testing.T) {
	step := func(moves, keep bool, news string) StepView {
		return StepView{Step: Step{Moves: moves, Keep: keep, News: news}}
	}
	for _, tt := range []struct {
		want  string
		steps []StepView
	}{
		{"Done, nothing kept", []StepView{step(true, false, "x"), step(false, true, "x")}},
		{"Keep 2", []StepView{step(true, true, ""), step(true, true, "")}},
		{"Keep 2, tell players 1 thing", []StepView{step(true, true, "x"), step(true, true, ""), step(true, false, "y")}},
		{"Keep 2, tell players 2 things", []StepView{step(true, true, "x"), step(true, true, "y")}},
	} {
		if got := keepLabel(tt.steps); got != tt.want {
			t.Errorf("keepLabel = %q, want %q", got, tt.want)
		}
	}
}

// What a Director types is text wherever it is drawn.
func TestDrawnTextIsEscaped(t *testing.T) {
	const bad = `<img src=x onerror=alert(1)>`
	var sb strings.Builder
	v := &ScreenView{CampaignID: "c", News: []News{{ID: 1, Body: bad}},
		Turn:     &TurnView{ID: 1, Steps: []StepView{{Step: Step{ID: 1, Moves: true, Body: bad, News: bad}, Name: bad, Clock: bad}}},
		Factions: []FactionView{{Faction: Faction{EntityID: "e", Wants: bad}, Name: bad, Next: bad, Moves: []Move{{ID: 1, Body: bad}}, Clocks: []Clock{{Ref: "t", Name: bad}}}}}
	if err := Screen(v).Render(context.Background(), &sb); err != nil {
		t.Fatal(err)
	}
	if err := newsBlock([]News{{Body: bad, GameLabel: bad}}, 0, "").Render(context.Background(), &sb); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(sb.String(), "<img") {
		t.Error("typed text reached the page as markup")
	}
}
