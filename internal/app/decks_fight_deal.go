package app

// decks_fight_deal.go is the card decks' ear on the Fight tab. When a fight
// starts, encounters tells it which hero pages are in the fight, and each deck
// that sets a fightDeal tops those heroes' hands up. Encounters declares the
// interface and never imports decks; the deal is the decks service's own, run
// as the Director who pressed Start.

import (
	"context"
	"log/slog"

	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/decks"
	"github.com/keyxmakerx/chronicle/internal/plugins/encounters"
)

// decksFightDeal implements encounters.StartListener over the decks service.
type decksFightDeal struct {
	svc decks.Service
	// on says whether card decks are switched on for a campaign.
	on func(ctx context.Context, campaignID string) bool
}

var _ encounters.StartListener = (*decksFightDeal)(nil)

// RunStarted deals for the fight. It has no one to fail to: the fight has
// started, so every problem is a log line.
func (d *decksFightDeal) RunStarted(ctx context.Context, campaignID, _ string, v encounters.Viewer, heroPageIDs []string) {
	if d.svc == nil || (d.on != nil && !d.on(ctx, campaignID)) {
		return
	}
	if v.VisibilityRole < permissions.RoleOwner {
		return
	}
	dir := decks.Viewer{UserID: v.UserID, MemberRole: permissions.RoleOwner, VisibilityRole: v.VisibilityRole, Director: true}
	n, err := d.svc.DealForFight(ctx, campaignID, heroPageIDs, dir)
	if err != nil {
		slog.Warn("decks: fate cards were not dealt for a fight", slog.String("campaign_id", campaignID), slog.Any("error", err))
		return
	}
	if n > 0 {
		slog.Info("decks: fate cards dealt for a fight", slog.String("campaign_id", campaignID), slog.Int("cards", n))
	}
}
