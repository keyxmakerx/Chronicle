package app

import (
	"context"

	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/sessions"
)

// hiddenPagesAdapter satisfies sessions.HiddenPageSource over the pages.
type hiddenPagesAdapter struct{ names entities.HiddenNames }

func (a *hiddenPagesAdapter) HiddenPages(ctx context.Context, campaignID string) ([]sessions.HiddenPage, error) {
	list, err := a.names.HiddenNames(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	out := make([]sessions.HiddenPage, len(list))
	for i, n := range list {
		out[i] = sessions.HiddenPage(n)
	}
	return out, nil
}
