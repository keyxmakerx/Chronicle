package app

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/a-h/templ"

	"github.com/keyxmakerx/chronicle/internal/plugins/crafting"
	"github.com/keyxmakerx/chronicle/internal/plugins/dmscreen"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	ws "github.com/keyxmakerx/chronicle/internal/websocket"
)

// bellCraftingTurn is the bell notice a respite leaves a player whose hero
// has a project roll ready.
const bellCraftingTurn = "crafting_turn_ready"

// craftingTurnTeller rings the bell of each hero's player and nudges the open
// pages a crafting turn shows on. Messages carry nothing: each page reads its
// own view, so none can say more than that page may show.
type craftingTurnTeller struct {
	pages interface {
		GetByID(ctx context.Context, id string) (*entities.Entity, error)
	}
	bell interface {
		NotifyUsersWithDetail(ctx context.Context, userIDs []string, campaignID, ntype, message, detail, link string) error
	}
	bus ws.EventBus
}

var _ crafting.TurnTeller = (*craftingTurnTeller)(nil)

// player is who claimed the hero, "" for nobody.
func (t *craftingTurnTeller) player(ctx context.Context, campaignID, heroID string) string {
	e, err := t.pages.GetByID(ctx, heroID)
	if err != nil || e == nil || e.CampaignID != campaignID || e.OwnerUserID == nil {
		return ""
	}
	return *e.OwnerUserID
}

func (t *craftingTurnTeller) TurnsReady(ctx context.Context, campaignID, by string, turns []crafting.TurnNotice) {
	for _, n := range turns {
		who := t.player(ctx, campaignID, n.HeroID)
		if who == "" {
			continue
		}
		t.nudge(campaignID, who)
		if who == by {
			continue
		}
		detail := n.Project + " has a roll ready."
		if n.Projects > 1 {
			detail = fmt.Sprintf("%d projects have a roll ready.", n.Projects)
		}
		if err := t.bell.NotifyUsersWithDetail(ctx, []string{who}, campaignID, bellCraftingTurn,
			n.Hero+"’s crafting turn", detail, "/campaigns/"+campaignID+"/entities/"+n.HeroID); err != nil {
			slog.Warn("crafting: a player was not told of their crafting turn",
				slog.String("campaign_id", campaignID), slog.String("entity_id", n.HeroID), slog.Any("error", err))
		}
	}
	t.benches(campaignID)
}

func (t *craftingTurnTeller) TurnChanged(ctx context.Context, campaignID, heroID string) {
	if who := t.player(ctx, campaignID, heroID); who != "" {
		t.nudge(campaignID, who)
	}
	t.benches(campaignID)
}

func (t *craftingTurnTeller) nudge(campaignID, userID string) {
	msg := ws.NewMessage(ws.MsgCraftingTurn, campaignID, "", nil)
	msg.AllowedUsers = []string{userID}
	msg.StrictAudience = true
	msg.Sources = []string{ws.BrowserSource}
	t.bus.Publish(msg)
}

func (t *craftingTurnTeller) benches(campaignID string) {
	msg := ws.NewMessage(ws.MsgCraftingBenches, campaignID, "", nil)
	msg.RequiresDM = true
	msg.Sources = []string{ws.BrowserSource}
	t.bus.Publish(msg)
}

// dmBenchesAdapter draws the DM Screen's "At the benches". The screen is wired
// before crafting, so svc is filled in once it exists.
type dmBenchesAdapter struct {
	svc     crafting.Service
	enabled func(ctx context.Context, campaignID string) bool
}

var _ dmscreen.BenchesSource = (*dmBenchesAdapter)(nil)

func (a *dmBenchesAdapter) BenchesSection(ctx context.Context, campaignID string, v dmscreen.Viewer) (templ.Component, string, bool, error) {
	if a.svc == nil || !a.enabled(ctx, campaignID) {
		return nil, "", false, nil
	}
	b, err := a.svc.Benches(ctx, campaignID, craftingDirector(v))
	if err != nil || b == nil {
		return nil, "", false, err
	}
	summary := "Since the last respite"
	if b.Respite != "" {
		summary = "Respite · " + b.Respite
	}
	return crafting.BenchesCard(b), summary, true, nil
}
