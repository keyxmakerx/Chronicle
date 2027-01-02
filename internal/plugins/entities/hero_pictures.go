package entities

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/a-h/templ"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// HeroPicture is the picture the campaign's game system gives a hero who has
// none of their own, by class or the like. It is worked out on every read and
// never stored on the page, so it follows a change of class and gives way to a
// real picture at once.
type HeroPicture struct {
	URL   string `json:"url"`
	Small string `json:"small"` // a closer still, for cards, lists and hover cards
	// Motion is how the large picture moves, for hero_portrait.js; nil when it
	// stays still.
	Motion json.RawMessage `json:"motion,omitempty"`
}

// HeroPictureSet is one campaign's pictures.
type HeroPictureSet interface {
	// Field is the character field whose value picks a picture.
	Field() string
	// For is the picture for that value, "" meaning not chosen yet; nil when
	// the system has none for it.
	For(value string) *HeroPicture
}

// HeroPictureSource reads a campaign's pictures from its game system, wired at
// the composition root so this plugin never reads a package. Nil: no system,
// or one without pictures.
type HeroPictureSource interface {
	HeroPictures(ctx context.Context, campaignID string) HeroPictureSet
}

// SetHeroPictures wires the game system's pictures for heroes without one.
func (h *Handler) SetHeroPictures(s HeroPictureSource) { h.heroPictures = s }

// isHeroPage reports whether a page is a player's hero: the player-character
// type, or a character page that is played or up for play. NPCs keep the
// drawn figures.
func isHeroPage(e *Entity, t *EntityType) bool {
	if e == nil || t == nil {
		return false
	}
	return isPCType(*t) || isNPCShapedType(*t) && (e.Playable || e.OwnerUserID != nil)
}

// heroPictureOf picks a page's picture from set, reading only what this reader
// may see, so a hidden class never shows through the picture. kept is what the
// page's layout keeps from a reader below the Director's team.
func heroPictureOf(set HeroPictureSet, e *Entity, t *EntityType, kept KeptParts, canSeeGM bool, userID string) *HeroPicture {
	if set == nil || e.HasPicture() || !isHeroPage(e, t) || kept.Picture(e, userID) {
		return nil
	}
	key := set.Field()
	raw := e.FieldsData[key]
	fields := FilterRestrictedFields(e.FieldsData, kept.FieldRules(e, t.Fields, userID), canSeeGM, e.IsOwnedBy(userID))
	v, shown := fields[key]
	if raw != nil && !shown {
		return nil
	}
	if v == nil {
		return set.For("")
	}
	s, ok := v.(string)
	if !ok {
		s = fmt.Sprint(v)
	}
	if p := set.For(s); p != nil {
		return p
	}
	// A homemade class has no picture of its own, so it wears the plain one,
	// as it did in the creator.
	return set.For("")
}

// fillCastPictures gives each card's hero without a picture the game system's.
// The type list is read once for all of them; if it can't be, the cards keep
// their icon.
func (h *Handler) fillCastPictures(ctx context.Context, cc *campaigns.CampaignContext, userID string, lists ...[]CastMember) {
	if h.heroPictures == nil {
		return
	}
	set := h.heroPictures.HeroPictures(ctx, cc.Campaign.ID)
	if set == nil {
		return
	}
	types, err := h.service.GetEntityTypes(ctx, cc.Campaign.ID)
	if err != nil {
		slog.Warn("reading types for hero pictures", slog.String("campaign_id", cc.Campaign.ID), slog.Any("error", err))
		return
	}
	byID := make(map[int]*EntityType, len(types))
	for i := range types {
		byID[types[i].ID] = &types[i]
	}
	var kept KeptParts
	if !cc.CanAuthorDmOnly() {
		var pages []*Entity
		for _, list := range lists {
			for i := range list {
				pages = append(pages, &list[i].Entity)
			}
		}
		kept = KeptPartsOf(ctx, h.service, pages...)
	}
	for _, list := range lists {
		for i := range list {
			e := &list[i].Entity
			list[i].Picture = heroPictureOf(set, e, byID[e.EntityTypeID], kept, cc.CanAuthorDmOnly(), userID)
		}
	}
}

// heroPictureAttr hands a sheet the picture as JSON (data-hero-picture), or
// nothing.
func heroPictureAttr(p *HeroPicture) string {
	if p == nil {
		return ""
	}
	b, err := json.Marshal(p)
	if err != nil {
		return ""
	}
	return ` data-hero-picture="` + templ.EscapeString(string(b)) + `"`
}

// heroPictureJSON is the same for a template's own element.
func heroPictureJSON(p *HeroPicture) string {
	b, err := json.Marshal(p)
	if err != nil {
		return ""
	}
	return string(b)
}
