package app

import (
	"context"
	"encoding/json"

	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/npcs"
)

// npcStandInTags reads pages' tags with their pictures, each page's in its
// own order.
type npcStandInTags interface {
	GetEntityTagsBatch(ctx context.Context, entityIDs []string, includeDmOnly bool) (map[string][]entities.EntityTagInfo, error)
}

// npcStandInTypes reads the campaign's categories, whose fields say which are
// hidden and which hold people or creatures.
type npcStandInTypes interface {
	GetEntityTypes(ctx context.Context, campaignID string) ([]entities.EntityType, error)
}

// npcStandInAdapter implements npcs.StandInPicker with the choice the page
// itself makes (entities.StandInFor), so a card and its page always agree.
type npcStandInAdapter struct {
	tags  npcStandInTags
	types npcStandInTypes
}

// StandIns picks a stand-in for each card. dmTeam says the reader may see
// GM-only tags and fields; a player's figure is chosen without them.
func (a *npcStandInAdapter) StandIns(ctx context.Context, campaignID string, cards []npcs.NPCCard, dmTeam bool) (map[string]npcs.StandIn, error) {
	ids := make([]string, len(cards))
	for i := range cards {
		ids[i] = cards[i].ID
	}
	byPage, err := a.tags.GetEntityTagsBatch(ctx, ids, dmTeam)
	if err != nil {
		return nil, err
	}
	types, err := a.types.GetEntityTypes(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	typesByID := make(map[int]*entities.EntityType, len(types))
	for i := range types {
		typesByID[types[i].ID] = &types[i]
	}

	out := make(map[string]npcs.StandIn, len(cards))
	for i := range cards {
		c := &cards[i]
		page := &entities.Entity{
			ID: c.ID, CampaignID: campaignID, EntityTypeID: c.TypeID, Name: c.Name,
			TypeLabel: c.TypeLabel, Playable: c.Playable, FieldsData: c.Fields,
		}
		if len(c.OverridesRaw) > 0 {
			// Overrides can hide a field. If they can't be read, no field is
			// used, so nothing hidden can show through the figure.
			if err := json.Unmarshal(c.OverridesRaw, &page.FieldOverrides); err != nil {
				page.FieldsData = nil
			}
		}
		// The list takes hidden fields off its cards first (npcFieldHider), those
		// the page's layout keeps included, so there is nothing left to keep.
		if s := entities.StandInFor(page, typesByID[c.TypeID], byPage[c.ID], entities.KeptParts{}, dmTeam); s != nil {
			out[c.ID] = npcs.StandIn{MediaPath: s.ImagePath, StaticPath: s.FigurePath()}
		}
	}
	return out, nil
}
