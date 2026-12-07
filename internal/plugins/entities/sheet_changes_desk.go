// sheet_changes_desk.go tells the owner's desk how many Foundry sheet changes
// wait for review. It lives here so campaigns never imports this plugin.

package entities

import (
	"context"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// SheetChangesDeskProvider fills the desk's sheet-changes line under Needs
// you.
type SheetChangesDeskProvider struct{ svc *SheetChangeService }

// NewSheetChangesDeskProvider returns the desk provider for sheet reviews.
func NewSheetChangesDeskProvider(svc *SheetChangeService) *SheetChangesDeskProvider {
	return &SheetChangesDeskProvider{svc: svc}
}

// Slot is the one desk line this provider fills.
func (p *SheetChangesDeskProvider) Slot() campaigns.DeskSlot { return campaigns.DeskSheets }

// Facts counts the campaign's waiting sheet changes, the same list the
// Characters page shows under "Waiting for review" (capped where it is).
func (p *SheetChangesDeskProvider) Facts(ctx context.Context, req campaigns.DeskRequest) (campaigns.DeskFacts, error) {
	waiting, err := p.svc.Waiting(ctx, req.CampaignID)
	if err != nil {
		return campaigns.DeskFacts{}, err
	}
	return campaigns.DeskFacts{Sheets: &campaigns.DeskWaitingFacts{Waiting: len(waiting)}}, nil
}
