// desk_provider.go tells the owner's desk how many Armory requests wait for
// an answer. It lives here so campaigns never imports this plugin.

package armory

import (
	"context"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// DeskProvider fills the desk's Armory line under Needs you.
type DeskProvider struct {
	buys  PurchaseRequestRepository
	moves StashRepository
}

// NewDeskProvider returns the desk provider for waiting buy and stash
// requests.
func NewDeskProvider(buys PurchaseRequestRepository, moves StashRepository) *DeskProvider {
	return &DeskProvider{buys: buys, moves: moves}
}

// Slot is the one desk line this provider fills.
func (p *DeskProvider) Slot() campaigns.DeskSlot { return campaigns.DeskArmory }

// Facts counts the campaign's pending shop baskets and stash moves, the same
// lists the Stashes page shows the owner to answer. The desk route is
// owner-only and this reads only the campaign the request names.
func (p *DeskProvider) Facts(ctx context.Context, req campaigns.DeskRequest) (campaigns.DeskFacts, error) {
	buys, err := p.buys.ListPending(ctx, req.CampaignID)
	if err != nil {
		return campaigns.DeskFacts{}, err
	}
	moves, err := p.moves.ListPending(ctx, req.CampaignID)
	if err != nil {
		return campaigns.DeskFacts{}, err
	}
	return campaigns.DeskFacts{Armory: &campaigns.DeskArmoryFacts{Buys: len(buys), Moves: len(moves)}}, nil
}
