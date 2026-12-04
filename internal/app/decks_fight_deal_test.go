package app

import (
	"context"
	"reflect"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/decks"
	"github.com/keyxmakerx/chronicle/internal/plugins/encounters"
	"github.com/keyxmakerx/chronicle/internal/plugins/rolls"
	"github.com/keyxmakerx/chronicle/internal/systems"
)

// dealSpy is a decks service that only answers the fight deal.
type dealSpy struct {
	decks.Service
	calls  int
	heroes []string
	v      decks.Viewer
	err    error
}

func (d *dealSpy) DealForFight(_ context.Context, _ string, heroIDs []string, v decks.Viewer) (int, error) {
	d.calls++
	d.heroes, d.v = heroIDs, v
	return 2, d.err
}

// The fight's start deals as the Director who pressed Start, only while card
// decks are on and only for a Director, and never panics on a failure.
func TestDecksFightDealIsTheStartingDirectors(t *testing.T) {
	dir := encounters.Viewer{UserID: "u-dm", VisibilityRole: permissions.RoleOwner}
	t.Run("a Director's start deals", func(t *testing.T) {
		spy := &dealSpy{}
		(&decksFightDeal{svc: spy, on: func(context.Context, string) bool { return true }}).RunStarted(context.Background(), "c1", "e1", dir, []string{"h1", "h2"})
		if spy.calls != 1 || !reflect.DeepEqual(spy.heroes, []string{"h1", "h2"}) || spy.v.UserID != "u-dm" || !spy.v.Director {
			t.Fatalf("spy = %+v", spy)
		}
	})
	t.Run("a player's start deals nothing", func(t *testing.T) {
		spy := &dealSpy{}
		(&decksFightDeal{svc: spy}).RunStarted(context.Background(), "c1", "e1", encounters.Viewer{UserID: "u-p", VisibilityRole: permissions.RolePlayer}, []string{"h1"})
		if spy.calls != 0 {
			t.Error("a non-Director's start dealt")
		}
	})
	t.Run("card decks switched off deal nothing", func(t *testing.T) {
		spy := &dealSpy{}
		(&decksFightDeal{svc: spy, on: func(context.Context, string) bool { return false }}).RunStarted(context.Background(), "c1", "e1", dir, []string{"h1"})
		if spy.calls != 0 {
			t.Error("a deal was made with card decks off")
		}
	})
	t.Run("a failure is only logged", func(t *testing.T) {
		spy := &dealSpy{err: apperror.NewConflict("no")}
		(&decksFightDeal{svc: spy}).RunStarted(context.Background(), "c1", "e1", dir, []string{"h1"})
		(&decksFightDeal{}).RunStarted(context.Background(), "c1", "e1", dir, []string{"h1"})
	})
}

// The roll log reads the power roll from the system's own declaration.
func TestRollsPowerRulesAdapter(t *testing.T) {
	decl := fakeSystem{manifest: &systems.SystemManifest{Crafting: &systems.CraftingRules{
		Dice: "2d10", Edge: 2, Bane: -2, Tiers: []int{11, 16},
		Characteristics: []systems.CraftingStat{{Key: "might", Label: "Might"}, {Key: "agility", Label: "Agility"}},
	}}}
	ctx := context.Background()
	got, ok := (&rollsPowerRulesAdapter{sys: powerSystems{sys: decl}}).PowerRules(ctx, "c1")
	want := rolls.PowerRules{Dice: "2d10", Edge: 2, Bane: -2, Characteristics: []string{"Might", "Agility"}}
	if !ok || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v %v, want %+v", got, ok, want)
	}
	for name, a := range map[string]*rollsPowerRulesAdapter{
		"no source": {}, "no system": {sys: powerSystems{}},
		"no declaration": {sys: powerSystems{sys: fakeSystem{manifest: &systems.SystemManifest{}}}},
	} {
		if _, ok := a.PowerRules(ctx, "c1"); ok {
			t.Errorf("%s: a power roll was declared", name)
		}
	}
}

// The adapter hands the rolls service the viewer and the card's words, and the
// reply keeps every die.
type bendSpy struct {
	rolls.Service
	in  rolls.BendInput
	v   rolls.Viewer
	err error
}

func (b *bendSpy) Bend(_ context.Context, _ string, v rolls.Viewer, in rolls.BendInput) (*rolls.Bent, error) {
	b.in, b.v = in, v
	if b.err != nil {
		return nil, b.err
	}
	return &rolls.Bent{RollID: in.RollID, How: in.How, Note: "n", Label: "l", Formula: "f", Total: 9,
		Dice: []rolls.Die{{Sides: 10, Value: 7, Crit: rolls.CritSucc}}, OldLabel: "ol", OldTotal: 5, OldDice: []rolls.Die{{Sides: 10, Value: 3}}}, nil
}

func TestDecksRollBenderMapsBothWays(t *testing.T) {
	spy := &bendSpy{}
	b := &decksRollBender{}
	b.bind(spy)
	got, err := b.Bend(context.Background(), "c1", decks.BendRequest{RollID: "r1", HeroID: "h1", Card: "Wind", How: decks.BendReroll, Die: 1,
		By: decks.Viewer{UserID: "u1", Director: true}})
	if err != nil {
		t.Fatal(err)
	}
	if spy.in != (rolls.BendInput{RollID: "r1", HeroID: "h1", Card: "Wind", How: "reroll", Die: 1}) || spy.v.UserID != "u1" || !spy.v.Director {
		t.Errorf("asked %+v as %+v", spy.in, spy.v)
	}
	want := &decks.BentRoll{RollID: "r1", How: "reroll", Note: "n", Label: "l", Formula: "f", Total: 9,
		Dice: []decks.BentDie{{Sides: 10, Value: 7, Crit: "succ"}}, OldLabel: "ol", OldTotal: 5, OldDice: []decks.BentDie{{Sides: 10, Value: 3}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	// A refusal passes through untouched, so its status and sentence reach the player.
	spy.err = apperror.NewConflict("That roll was already bent.")
	if _, err := b.Bend(context.Background(), "c1", decks.BendRequest{}); err != spy.err {
		t.Errorf("err = %v, want the roll log's own", err)
	}
}
