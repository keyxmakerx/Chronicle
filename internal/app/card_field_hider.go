package app

import (
	"context"
	"encoding/json"
	"maps"

	"github.com/keyxmakerx/chronicle/internal/plugins/armory"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/npcs"
)

// npcFieldHider and armoryFieldHider implement each gallery's FieldHider with
// the rule the page itself follows, so a card never says what its page leaves
// out. They are asked only for readers below the owner and Co-DMs.
type npcFieldHider struct{ types npcStandInTypes }

func (a npcFieldHider) HideFields(ctx context.Context, campaignID string, cards []npcs.NPCCard, userID string) error {
	byID, err := typesByID(ctx, a.types, campaignID)
	if err != nil {
		return err
	}
	for i := range cards {
		c := &cards[i]
		c.Fields = fieldsOnPage(byID[c.TypeID], c.Fields, c.OverridesRaw, c.OwnerUserID, userID)
	}
	return nil
}

type armoryFieldHider struct{ types npcStandInTypes }

func (a armoryFieldHider) HideFields(ctx context.Context, campaignID string, cards []armory.ItemCard, userID string) error {
	byID, err := typesByID(ctx, a.types, campaignID)
	if err != nil {
		return err
	}
	for i := range cards {
		c := &cards[i]
		c.Fields = fieldsOnPage(byID[c.TypeID], c.Fields, c.OverridesRaw, c.OwnerUserID, userID)
	}
	return nil
}

func typesByID(ctx context.Context, types npcStandInTypes, campaignID string) (map[int]*entities.EntityType, error) {
	list, err := types.GetEntityTypes(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	byID := make(map[int]*entities.EntityType, len(list))
	for i := range list {
		byID[list[i].ID] = &list[i]
	}
	return byID, nil
}

// fieldsOnPage is the values a reader finds on the page itself: none that are
// restricted from them, and none switched off on that one page. With nothing
// to say which fields are hidden, it is none at all.
func fieldsOnPage(et *entities.EntityType, stored map[string]any, overridesRaw []byte, owner *string, userID string) map[string]any {
	page := &entities.Entity{OwnerUserID: owner}
	if len(overridesRaw) > 0 {
		if err := json.Unmarshal(overridesRaw, &page.FieldOverrides); err != nil {
			return nil
		}
	}
	if et == nil {
		return nil
	}
	fields := entities.FilterRestrictedFields(stored, entities.RestrictionDefs(et.Fields, page.FieldOverrides), false, page.IsOwnedBy(userID))
	if page.FieldOverrides == nil || len(page.FieldOverrides.Hidden) == 0 {
		return fields
	}
	kept := maps.Clone(fields)
	for _, k := range page.FieldOverrides.Hidden {
		delete(kept, k)
	}
	return kept
}
