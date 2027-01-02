package app

import (
	"context"

	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/sessions"
)

// logbookPagesAdapter names the pages beside a logbook night. The viewer check
// comes first, so a page they can't open is never even looked up, and a picture
// the page's layout keeps for the Director's team is left off.
type logbookPagesAdapter struct {
	svc interface {
		FilterViewableEntityIDs(ctx context.Context, campaignID string, entityIDs []string, role int, userID string) (map[string]bool, error)
		entities.LayoutAudience
	}
	cards entities.PageCards
}

func (a *logbookPagesAdapter) LogbookPages(ctx context.Context, campaignID string, ids []string, role int, userID string) (map[string]sessions.LogbookPage, error) {
	viewable, err := a.svc.FilterViewableEntityIDs(ctx, campaignID, ids, role, userID)
	if err != nil {
		return nil, err
	}
	keep := make([]string, 0, len(viewable))
	for id, ok := range viewable {
		if ok {
			keep = append(keep, id)
		}
	}
	cards, err := a.cards.InCampaign(ctx, campaignID, keep)
	if err != nil {
		return nil, err
	}
	var kept map[string]bool
	if role < permissions.RoleOwner {
		kept = entities.KeptPictures(ctx, a.svc, campaignID, cards, userID)
	}
	out := make(map[string]sessions.LogbookPage, len(cards))
	for id, c := range cards {
		if kept[id] {
			c.ImagePath = ""
		}
		out[id] = sessions.LogbookPage{ID: id, Name: c.Name, Kind: c.TypeName, Image: c.ImagePath}
	}
	return out, nil
}
