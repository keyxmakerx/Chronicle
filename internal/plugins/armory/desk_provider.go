// desk_provider.go tells the owner's desk how many Armory requests wait for
// an answer. It lives here so campaigns never imports this plugin.

package armory

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// DeskProvider fills the desk's Armory line under Needs you.
type DeskProvider struct {
	db *sql.DB
	// on says the Armory is switched on for the campaign; while it is off
	// its requests are not the owner's to answer here.
	on func(ctx context.Context, campaignID string) bool
}

// NewDeskProvider returns the desk provider for waiting buy and stash
// requests.
func NewDeskProvider(db *sql.DB, on func(ctx context.Context, campaignID string) bool) *DeskProvider {
	return &DeskProvider{db: db, on: on}
}

// Slot is the one desk line this provider fills.
func (p *DeskProvider) Slot() campaigns.DeskSlot { return campaigns.DeskArmory }

// Facts counts the campaign's pending shop baskets and stash moves, the same
// requests the Stashes page shows the owner to answer. It counts in SQL, so
// the sidebar's number has no cap and loads no rows. The desk route is
// owner-only and this reads only the campaign the request names.
func (p *DeskProvider) Facts(ctx context.Context, req campaigns.DeskRequest) (campaigns.DeskFacts, error) {
	if p.on != nil && !p.on(ctx, req.CampaignID) {
		return campaigns.DeskFacts{}, nil
	}
	var buys, moves int
	if err := p.db.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM shop_purchase_requests WHERE campaign_id = ? AND status = 'pending'),
		(SELECT COUNT(*) FROM item_moves WHERE campaign_id = ? AND status = 'pending')`,
		req.CampaignID, req.CampaignID).Scan(&buys, &moves); err != nil {
		return campaigns.DeskFacts{}, fmt.Errorf("counting waiting armory requests: %w", err)
	}
	return campaigns.DeskFacts{Armory: &campaigns.DeskArmoryFacts{Buys: buys, Moves: moves}}, nil
}
