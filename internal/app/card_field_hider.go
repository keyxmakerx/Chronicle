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
type npcFieldHider struct{ types cardPages }

func (a npcFieldHider) HideFields(ctx context.Context, campaignID string, cards []npcs.NPCCard, userID string) error {
	byID, err := typesByID(ctx, a.types, campaignID)
	if err != nil {
		return err
	}
	pages := make([]*entities.Entity, len(cards))
	for i := range cards {
		c := &cards[i]
		pages[i] = cardPage(c.ID, c.TypeID, c.Playable, c.Fields, c.OverridesRaw, c.OwnerUserID)
	}
	kept := entities.KeptPartsOf(ctx, a.types, pages...)
	for i, page := range pages {
		cards[i].Fields = fieldsOnPage(byID[page.EntityTypeID], page, kept, userID)
		if kept.Picture(page, userID) {
			cards[i].ImagePath = nil
		}
	}
	return nil
}

type armoryFieldHider struct{ types cardPages }

// cardPages is what the hiders read categories and their layouts through.
type cardPages interface {
	npcStandInTypes
	entities.LayoutAudience
}

// cardPage is the page behind a gallery card, as far as hiding goes. When its
// own field list can't be read, none of its fields is shown.
func cardPage(id string, typeID int, playable bool, stored map[string]any, overridesRaw []byte, owner *string) *entities.Entity {
	page := &entities.Entity{ID: id, EntityTypeID: typeID, Playable: playable, OwnerUserID: owner, FieldsData: stored}
	if len(overridesRaw) > 0 {
		if err := json.Unmarshal(overridesRaw, &page.FieldOverrides); err != nil {
			page.FieldsData = nil
		}
	}
	return page
}

func (a armoryFieldHider) HideFields(ctx context.Context, campaignID string, cards []armory.ItemCard, userID string) error {
	byID, err := typesByID(ctx, a.types, campaignID)
	if err != nil {
		return err
	}
	pages := make([]*entities.Entity, len(cards))
	for i := range cards {
		c := &cards[i]
		pages[i] = cardPage(c.ID, c.TypeID, false, c.Fields, c.OverridesRaw, c.OwnerUserID)
	}
	kept := entities.KeptPartsOf(ctx, a.types, pages...)
	for i, page := range pages {
		cards[i].Fields = fieldsOnPage(byID[page.EntityTypeID], page, kept, userID)
		if kept.Picture(page, userID) {
			cards[i].ImagePath = nil
		}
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
func fieldsOnPage(et *entities.EntityType, page *entities.Entity, kept entities.KeptParts, userID string) map[string]any {
	if et == nil {
		return nil
	}
	fields := entities.FilterRestrictedFields(page.FieldsData, kept.FieldRules(page, et.Fields, userID), false, page.IsOwnedBy(userID))
	if page.FieldOverrides == nil || len(page.FieldOverrides.Hidden) == 0 {
		return fields
	}
	shown := maps.Clone(fields)
	for _, k := range page.FieldOverrides.Hidden {
		delete(shown, k)
	}
	return shown
}
