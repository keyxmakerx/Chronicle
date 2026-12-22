package app

import (
	"context"
	"time"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// discoverPagesAdapter hands Discover the pages of public worlds, which the
// campaigns plugin may not read itself.
type discoverPagesAdapter struct {
	pages *entities.VisitorPages
}

func (a discoverPagesAdapter) LastChanged(ctx context.Context, campaignIDs []string) (map[string]time.Time, error) {
	return a.pages.LastChanged(ctx, campaignIDs)
}

func (a discoverPagesAdapter) Newest(ctx context.Context, campaignID string, limit int) ([]campaigns.DiscoverPage, error) {
	list, err := a.pages.Newest(ctx, campaignID, limit)
	out := make([]campaigns.DiscoverPage, 0, len(list))
	for _, p := range list {
		out = append(out, campaigns.DiscoverPage(p))
	}
	return out, err
}
