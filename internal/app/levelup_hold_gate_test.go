package app

import (
	"context"
	"errors"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/dmscreen"
)

type gateSettings struct {
	on  bool
	err error
}

func (g gateSettings) SelfServe(context.Context, string) (bool, error) { return g.on, g.err }

type gateUps struct{ rec *dmscreen.LevelUpRecord }

func (g gateUps) LiveForHero(context.Context, string, string) (*dmscreen.LevelUpRecord, error) {
	return g.rec, nil
}

// A player may start a level-up when the switch is on or the Director has one
// open for the hero, and not otherwise.
func TestLevelUpOfferGate(t *testing.T) {
	open := &dmscreen.LevelUpRecord{}
	tests := []struct {
		name string
		g    levelUpOfferGate
		want bool
		err  bool
	}{
		{"switch on", levelUpOfferGate{gateSettings{on: true}, gateUps{}}, true, false},
		{"offer open, switch off", levelUpOfferGate{gateSettings{}, gateUps{open}}, true, false},
		{"neither", levelUpOfferGate{gateSettings{}, gateUps{}}, false, false},
		{"settings unreadable", levelUpOfferGate{gateSettings{err: errors.New("db")}, gateUps{}}, false, true},
	}
	for _, tt := range tests {
		got, err := tt.g.MayStart(context.Background(), "c", "e")
		if got != tt.want || (err != nil) != tt.err {
			t.Errorf("%s: got %v, %v", tt.name, got, err)
		}
	}
}
