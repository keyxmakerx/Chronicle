package entities

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// StandIn is the picture a page with none of its own shows: the first of its
// tags, in the page's order, that carries a picture. Others names the later
// tags that carry one too, so the page can say which picture lost and that
// dragging the tags changes it. It is worked out per reader, from the tags
// that reader may see, and is never stored on the page.
type StandIn struct {
	ImagePath string   `json:"image_path"`
	Tag       string   `json:"tag"`
	Others    []string `json:"others,omitempty"`
	// Figure names the drawn stand-in (standInFigures) a page shows when no
	// tag has a picture either; ImagePath is empty then. Foundry draws it from
	// its own copy of the same figure.
	Figure string `json:"figure,omitempty"`
	// Hero is the game system's picture for a hero (hero_pictures.go), when no
	// tag has one; ImagePath and Figure are empty then.
	Hero *HeroPicture `json:"-"`
}

// StandInOf picks the stand-in from a page's tags, already in the page's
// order. Nil when no tag has a picture.
func StandInOf(pageTags []EntityTagInfo) *StandIn {
	var s *StandIn
	for _, t := range pageTags {
		if t.ImagePath == "" {
			continue
		}
		if s == nil {
			s = &StandIn{ImagePath: t.ImagePath, Tag: t.Name}
			continue
		}
		s.Others = append(s.Others, t.Name)
	}
	return s
}

// HasPicture reports whether the page has a picture of its own.
func (e *Entity) HasPicture() bool {
	return e != nil && e.ImagePath != nil && *e.ImagePath != ""
}

// fillStandIn sets entity.StandIn for this reader when the page has no
// picture of its own: a tag's picture, else a drawn figure that fits, else, for
// a hero, the game system's picture. A
// failed tag read leaves the page without one: the stand-in is a nicety,
// never a reason to fail the page.
func (h *Handler) fillStandIn(ctx context.Context, cc *campaigns.CampaignContext, entity *Entity, entityType *EntityType, userID string) {
	if h.tagFetcher == nil || entity == nil || entity.HasPicture() {
		return
	}
	seeDmOnly := cc.MemberRole >= campaigns.RoleOwner || cc.IsSiteAdmin || cc.IsDmGranted
	pageTags, err := h.tagFetcher.GetEntityTags(ctx, entity.ID, seeDmOnly)
	if err != nil {
		slog.Warn("reading tags for a stand-in picture", slog.String("entity_id", entity.ID), slog.Any("error", err))
		return
	}
	var kept KeptParts
	if !cc.CanAuthorDmOnly() {
		kept = KeptPartsOf(ctx, h.service, entity)
	}
	entity.StandIn = StandInFor(entity, entityType, pageTags, kept, cc.CanAuthorDmOnly())
	if entity.StandIn != nil || h.heroPictures == nil {
		return
	}
	set := h.heroPictures.HeroPictures(ctx, cc.Campaign.ID)
	if p := heroPictureOf(set, entity, entityType, kept, cc.CanAuthorDmOnly(), userID); p != nil {
		entity.StandIn = &StandIn{Hero: p}
	}
}

// StandInFor picks a page's stand-in from the tags its reader may see, in the
// page's order: the first tag picture, else a drawn figure that fits. The
// figure reads only fields shown to everyone, or to the DM team too when
// canSeeGM. kept is what the page's layout keeps from a reader below it.
// Nil when the page gets neither.
func StandInFor(e *Entity, t *EntityType, pageTags []EntityTagInfo, kept KeptParts, canSeeGM bool) *StandIn {
	if s := StandInOf(pageTags); s != nil {
		return s
	}
	var fields map[string]any
	if e != nil && t != nil {
		fields = FilterRestrictedFields(e.FieldsData, kept.FieldRules(e, t.Fields, ""), canSeeGM, false)
	}
	if f := drawnStandInFigure(e, t, fields, pageTags); f != "" {
		return &StandIn{Figure: f}
	}
	return nil
}

// standInWarning is the hover line on a stand-in whose page has more than one
// tag with a picture.
func standInWarning(s *StandIn) string {
	others := strings.Join(s.Others, ", ")
	word := "has"
	if len(s.Others) > 1 {
		word = "have"
	}
	return "Also " + word + " a picture: " + others + ". The first tag with a picture is used; drag the tags to change which."
}

// layoutHasBlock reports whether a block of this type sits anywhere in the
// layout, inside containers (tabs, sections, columns) included: their children
// live in the block's config, so the layout is searched as written.
func layoutHasBlock(l EntityTypeLayout, blockType string) bool {
	raw, err := json.Marshal(l)
	if err != nil {
		return true // can't tell: add nothing rather than a second copy
	}
	want, _ := json.Marshal(blockType)
	return bytes.Contains(raw, []byte(`"type":`+string(want)))
}
