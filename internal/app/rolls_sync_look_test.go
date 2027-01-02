package app

import (
	"context"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/rolls"
)

// mixRolls is a rolls service whose campaign and one member hold crit mixes.
type mixRolls struct {
	rolls.Service
}

func (mixRolls) Settings(context.Context, string) (*rolls.Settings, error) {
	return &rolls.Settings{DiceSet: "oak", DiceColour: "walnut", CritSucc: "geode,halo", CritFail: "rot,pit"}, nil
}

func (mixRolls) MembersDice(context.Context, string) (map[string]rolls.DiceLook, error) {
	return map[string]rolls.DiceLook{"u1": {Set: "vampire", CritSucc: "bloodcrown,bleeding", CritFail: "", Own: true}}, nil
}

// The Foundry module reads one crit name per kind, so a mix reaches it as a
// single key it can use, never a comma list it would read as nothing.
func TestSyncLookSendsOneCritOfAMix(t *testing.T) {
	a := &rollsSyncAdapter{svc: mixRolls{}}
	look, err := a.Look(context.Background(), "c1")
	if err != nil {
		t.Fatal(err)
	}
	if look.CritSucc != "geode" || look.CritFail != "rot" || look.DiceSet != "oak" {
		t.Fatalf("campaign look = %+v; want one crit of each mix", look)
	}
	members, err := a.MembersDice(context.Background(), "c1")
	if err != nil {
		t.Fatal(err)
	}
	if len(members) != 1 || members[0].CritSucc != "bloodcrown" || members[0].CritFail != "" {
		t.Fatalf("members = %+v; want one crit of the mix, and an empty mix left empty", members)
	}
}
