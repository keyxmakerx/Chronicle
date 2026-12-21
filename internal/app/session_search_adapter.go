package app

import (
	"context"

	"github.com/keyxmakerx/chronicle/internal/plugins/sessions"
)

// sessionSearchAdapter answers quick search for game nights, and finds none
// while a campaign has Game Nights switched off, when their pages answer 404.
type sessionSearchAdapter struct {
	addons addonChecker
	svc    interface {
		SearchSessions(ctx context.Context, campaignID, query string) ([]map[string]string, error)
	}
}

// addonChecker is the one addon question the adapter asks.
type addonChecker interface {
	IsEnabledForCampaign(ctx context.Context, campaignID, slug string) (bool, error)
}

func (a *sessionSearchAdapter) SearchSessions(ctx context.Context, campaignID, query string) ([]map[string]string, error) {
	if on, err := a.addons.IsEnabledForCampaign(ctx, campaignID, sessions.SessionsAddonSlug); err != nil || !on {
		return nil, err
	}
	return a.svc.SearchSessions(ctx, campaignID, query)
}
