package app

import (
	"context"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/crafting"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	ws "github.com/keyxmakerx/chronicle/internal/websocket"
)

type turnPages map[string]*entities.Entity

func (p turnPages) GetByID(_ context.Context, id string) (*entities.Entity, error) { return p[id], nil }

type turnBell struct{ rang []string }

func (b *turnBell) NotifyUsersWithDetail(_ context.Context, userIDs []string, _, ntype, message, detail, link string) error {
	b.rang = append(b.rang, userIDs[0]+"|"+ntype+"|"+message+"|"+detail+"|"+link)
	return nil
}

// The bell goes to each hero's own player only, never to whoever logged the
// respite, and the live messages say nothing and reach only who may look.
func TestCraftingTurnTeller(t *testing.T) {
	tam, dm := "tam", "dm"
	pages := turnPages{
		"h1": {ID: "h1", CampaignID: "c", OwnerUserID: &tam},
		"h2": {ID: "h2", CampaignID: "c", OwnerUserID: &dm},
		"h3": {ID: "h3", CampaignID: "c"},
		"h4": {ID: "h4", CampaignID: "other", OwnerUserID: &tam},
	}
	bell, bus := &turnBell{}, &sliceBus{}
	tell := &craftingTurnTeller{pages: pages, bell: bell, bus: bus}
	tell.TurnsReady(context.Background(), "c", dm, []crafting.TurnNotice{
		{HeroID: "h1", Hero: "Tyne", Project: "Sword", Projects: 1}, {HeroID: "h2", Hero: "Mara", Projects: 2},
		{HeroID: "h3", Hero: "Nobody", Projects: 1}, {HeroID: "h4", Hero: "Elsewhere", Projects: 1},
	})
	if len(bell.rang) != 1 || bell.rang[0] != "tam|crafting_turn_ready|Tyne’s crafting turn|Sword has a roll ready.|/campaigns/c/entities/h1" {
		t.Errorf("the bell rang for %q", bell.rang)
	}
	var players []string
	benches := 0
	for _, m := range bus.msgs {
		if len(m.Payload) > 0 && string(m.Payload) != "null" {
			t.Errorf("%s carries %s", m.Type, m.Payload)
		}
		switch m.Type {
		case ws.MsgCraftingTurn:
			if !m.StrictAudience || len(m.AllowedUsers) != 1 {
				t.Errorf("a turn message is open to more than its player: %+v", m)
			}
			players = append(players, m.AllowedUsers...)
		case ws.MsgCraftingBenches:
			benches++
			if !m.RequiresDM || m.Public {
				t.Errorf("the benches message is not the Directors' alone: %+v", m)
			}
		}
	}
	if len(players) != 2 || players[0] != tam || players[1] != dm || benches != 1 {
		t.Errorf("nudged %v, benches %d", players, benches)
	}
}
