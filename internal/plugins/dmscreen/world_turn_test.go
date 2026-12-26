package dmscreen

import (
	"context"
	"errors"
	"testing"

	"github.com/a-h/templ"
)

// turnSource is a WorldTurnSource that counts what it hears.
type turnSource struct {
	days, asked int
	err         error
}

func (s *turnSource) WorldTurnSection(context.Context, string, Viewer) (templ.Component, string, int, bool, error) {
	s.asked++
	return templ.Raw("<div>plans</div>"), "The world has moved", 1, true, nil
}

func (s *turnSource) DayPassed(context.Context, string) error {
	s.days++
	return s.err
}

func TestOnlyAPassingDayOffersATurn(t *testing.T) {
	dm := Viewer{UserID: "u", Role: 3}
	for _, tt := range []struct {
		name string
		key  string
		v    Viewer
		err  error
		days int
		ok   bool
	}{
		{"an hour does not", "1h", dm, nil, 0, true},
		{"a day does", "1d", dm, nil, 1, true},
		{"a turn that fails leaves the day passed", "1d", dm, errors.New("db down"), 1, true},
		{"a refused step does not", "1d", Viewer{UserID: "u", Role: 2}, nil, 0, false},
	} {
		src := &turnSource{err: tt.err}
		err := NewService(Sources{World: &fakeWorld{canStep: true}, WorldTurn: src}).StepTime(context.Background(), "c1", tt.v, tt.key)
		if (err == nil) != tt.ok || src.days != tt.days {
			t.Errorf("%s: err %v, told %d times", tt.name, err, src.days)
		}
	}
}

func TestAScribesScreenNeverAsksForTheWorldTurn(t *testing.T) {
	src := &turnSource{}
	if _, err := NewService(Sources{WorldTurn: src}).Build(context.Background(), "c1", Viewer{UserID: "u", Role: 2}); err == nil || src.asked != 0 {
		t.Errorf("err %v, asked %d times", err, src.asked)
	}
	v, err := NewService(Sources{WorldTurn: src}).Build(context.Background(), "c1", Viewer{UserID: "u", Role: 3})
	if err != nil || v.WorldTurn == nil || v.WorldTurnWaiting != 1 {
		t.Errorf("the owner's screen: %+v, %v", v, err)
	}
}
