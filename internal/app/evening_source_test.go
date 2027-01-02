package app

import (
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/plugins/encounters"
	"github.com/keyxmakerx/chronicle/internal/plugins/pagetests"
)

func TestEveningMoments(t *testing.T) {
	from := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)
	to := from.Add(24 * time.Hour)
	results := []pagetests.Result{{ID: "r1", Label: "Found"}, {ID: "r2", Label: "Lost"}}
	at := func(h int) time.Time { return from.Add(time.Duration(h) * time.Hour) }

	m, ok := testMoment(pagetests.Test{ID: "t", Results: results, Rolls: []pagetests.Roll{{At: at(9)}, {At: at(-30)}, {At: at(8)}}}, from, to)
	if !ok || !m.At.Equal(at(8)) || m.To == nil || !m.To.Equal(at(9)) || m.Answer != "" || len(m.Choices) != 2 {
		t.Errorf("rolled tonight = %+v, %v", m, ok)
	}
	if _, ok := testMoment(pagetests.Test{ID: "t", Results: results, Rolls: []pagetests.Roll{{At: at(-1)}, {At: to}}}, from, to); ok {
		t.Error("a test rolled on other nights is on this evening")
	}
	if _, ok := testMoment(pagetests.Test{ID: "t", Results: results}, from, to); ok {
		t.Error("an untouched test is on the evening")
	}

	f := fightMoment(encounters.FightRecord{ID: "f", Outcome: "The gate held"})
	if f.Answer != "The gate held" || f.Choices[0] != "The gate held" || len(f.Choices) != len(encounters.FightOutcomes)+1 {
		t.Errorf("an outcome in Foundry's words = %+v", f)
	}
	if len(encounters.FightOutcomes) != 4 {
		t.Errorf("the shared list was changed: %v", encounters.FightOutcomes)
	}
}
