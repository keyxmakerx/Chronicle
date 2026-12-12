package app

import (
	"context"

	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// bindingPageAccess answers the widget-binding handler's page check from the
// entities service: the page must be in the campaign, then the member's
// effective permission on it decides.
type bindingPageAccess struct {
	entities entities.EntityService
}

// PageAccess implements widgetbindings.PageAccess.
func (a bindingPageAccess) PageAccess(ctx context.Context, campaignID, pageID string, visibilityRole int, userID string) (bool, bool, error) {
	e, err := a.entities.GetByID(ctx, pageID)
	if err != nil || e == nil || e.CampaignID != campaignID {
		return false, false, err
	}
	p, err := a.entities.CheckEntityAccess(ctx, pageID, visibilityRole, userID)
	if err != nil || p == nil {
		return false, false, err
	}
	return p.CanView, p.CanEdit, nil
}
