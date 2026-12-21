package app

import (
	"context"

	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/systems"
)

// rulePagesAdapter answers systems.RulePageLinks from the entity service, so
// the systems package never reads another plugin's tables. The entity
// service applies the same visibility filter as backlinks and search, and
// only a page's id, name and kind leave this adapter.
type rulePagesAdapter struct {
	entities entities.EntityService
}

func (a rulePagesAdapter) PagesLinkingRule(ctx context.Context, campaignID string, hrefs []string, r systems.RulesReader, seesSecrets bool, limit int) ([]systems.RulePage, bool, error) {
	pages, more, err := a.entities.PagesLinkingHref(ctx, campaignID, hrefs, r.Role, r.Actor.UserID, seesSecrets, limit)
	if err != nil {
		return nil, false, err
	}
	out := make([]systems.RulePage, 0, len(pages))
	for _, p := range pages {
		out = append(out, systems.RulePage{ID: p.ID, Name: p.Name, TypeName: p.TypeName})
	}
	return out, more, nil
}
