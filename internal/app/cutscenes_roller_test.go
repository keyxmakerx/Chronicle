package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/cutscenes"
	"github.com/keyxmakerx/chronicle/internal/plugins/rolls"
)

type fakeCutsceneTable struct {
	got  rolls.TableInput
	who  rolls.Viewer
	dice []rolls.Die
	tot  int
	err  error
	made int
}

func (f *fakeCutsceneTable) Table(_ context.Context, _ string, v rolls.Viewer, in rolls.TableInput) (*rolls.View, error) {
	f.made++
	f.got, f.who = in, v
	if f.err != nil {
		return nil, f.err
	}
	return &rolls.View{ID: "r1", Dice: f.dice, Total: &f.tot}, nil
}

type fakeCutscenePower struct {
	line rolls.PowerRollLine
	err  error
	user string
	hero string
}

func (f *fakeCutscenePower) PowerRollOn(_ context.Context, _, userID, heroID string, _ bool) (rolls.PowerRollLine, error) {
	f.user, f.hero = userID, heroID
	return f.line, f.err
}

func csNum(n int) *int { return &n }

func drawSteelLine() rolls.PowerRollLine {
	return rolls.PowerRollLine{Declared: true, Dice: "2d10", HeroID: "hero-1", Hero: "Orrin", Characteristics: []rolls.PowerStat{
		{Key: "might", Label: "Might", Value: csNum(2)}, {Key: "agility", Label: "Agility", Value: csNum(-1)}, {Key: "reason", Label: "Reason"}}}
}

// The roll is the Table's power roll for the viewer's own hero: the system's
// dice plus the hero's number, public, as that hero, so it is in the log.
func TestCutsceneRollerRollsTheViewersOwnHero(t *testing.T) {
	table := &fakeCutsceneTable{dice: []rolls.Die{{Sides: 10, Value: 9}, {Sides: 10, Value: 10}}, tot: 21}
	power := &fakeCutscenePower{line: drawSteelLine()}
	r := &cutsceneRoller{rolls: table, power: power}
	got, err := r.RollTest(context.Background(), "camp-1", cutscenes.Viewer{UserID: "ana", Name: "Ana"}, "might", "Might test (medium): Brown Wall")
	if err != nil {
		t.Fatal(err)
	}
	if got.Total != 21 || got.Natural != 19 {
		t.Errorf("rolled %+v", got)
	}
	if table.got.Formula != "2d10+2" || table.got.Label != "Might test (medium): Brown Wall" || table.got.Mode != rolls.ModePublic || table.got.CharacterID != "hero-1" {
		t.Errorf("the roll asked for: %+v", table.got)
	}
	if table.who.UserID != "ana" || table.who.Name != "Ana" || table.who.Director {
		t.Errorf("rolled as %+v", table.who)
	}
	if power.user != "ana" || power.hero != "" {
		t.Errorf("the hero was read for %q / %q, want the viewer's own first hero", power.user, power.hero)
	}
	// A negative number is subtracted, as the Table does.
	if _, err := r.RollTest(context.Background(), "camp-1", cutscenes.Viewer{UserID: "ana"}, "agility", "x"); err != nil || table.got.Formula != "2d10-1" {
		t.Errorf("agility: %v %q", err, table.got.Formula)
	}
}

func TestCutsceneRollerRefusals(t *testing.T) {
	tests := []struct {
		name  string
		r     *cutsceneRoller
		test  string
		code  int
		words string
	}{
		{name: "the roll log is degraded", r: &cutsceneRoller{}, test: "might", code: 409, words: "isn't available"},
		{name: "no power roll in the game system", r: &cutsceneRoller{rolls: &fakeCutsceneTable{}, power: &fakeCutscenePower{}}, test: "might", code: 409, words: "no hero to roll for"},
		{name: "the viewer has no hero", r: &cutsceneRoller{rolls: &fakeCutsceneTable{}, power: &fakeCutscenePower{line: rolls.PowerRollLine{Declared: true, Dice: "2d10"}}}, test: "might", code: 409, words: "no hero to roll for"},
		{name: "the hero has no number for it", r: &cutsceneRoller{rolls: &fakeCutsceneTable{}, power: &fakeCutscenePower{line: drawSteelLine()}}, test: "reason", code: 409, words: "no Reason number"},
		{name: "the system has no such characteristic", r: &cutsceneRoller{rolls: &fakeCutsceneTable{}, power: &fakeCutscenePower{line: drawSteelLine()}}, test: "luck", code: 409, words: "no luck number"},
		{name: "the hero can't be read", r: &cutsceneRoller{rolls: &fakeCutsceneTable{}, power: &fakeCutscenePower{err: errors.New("db down")}}, test: "might", code: 500},
		{name: "the roll log refuses", r: &cutsceneRoller{rolls: &fakeCutsceneTable{err: apperror.NewTooManyRequests("slow down")}, power: &fakeCutscenePower{line: drawSteelLine()}}, test: "might", code: 429},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tt.r.RollTest(context.Background(), "camp-1", cutscenes.Viewer{UserID: "ana"}, tt.test, "label")
			var ae *apperror.AppError
			if !errors.As(err, &ae) || ae.Code != tt.code {
				t.Fatalf("err %v, want code %d", err, tt.code)
			}
			if tt.words != "" && !strings.Contains(ae.Message, tt.words) {
				t.Errorf("message %q", ae.Message)
			}
		})
	}
}
