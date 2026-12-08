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
	// tag has a picture either; ImagePath is empty then. Web pages only: the
	// sync API sends tag pictures alone.
	Figure string `json:"figure,omitempty"`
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
// picture of its own: a tag's picture, else a drawn figure that fits. A
// failed tag read leaves the page without one: the stand-in is a nicety,
// never a reason to fail the page.
func (h *Handler) fillStandIn(ctx context.Context, cc *campaigns.CampaignContext, entity *Entity, entityType *EntityType) {
	if h.tagFetcher == nil || entity == nil || entity.HasPicture() {
		return
	}
	seeDmOnly := cc.MemberRole >= campaigns.RoleOwner || cc.IsSiteAdmin || cc.IsDmGranted
	pageTags, err := h.tagFetcher.GetEntityTags(ctx, entity.ID, seeDmOnly)
	if err != nil {
		slog.Warn("reading tags for a stand-in picture", slog.String("entity_id", entity.ID), slog.Any("error", err))
		return
	}
	entity.StandIn = StandInOf(pageTags)
	if entity.StandIn == nil {
		var fields map[string]any
		if entityType != nil {
			fields = FilterRestrictedFields(entity.FieldsData, RestrictionDefs(entityType.Fields, entity.FieldOverrides), cc.CanAuthorDmOnly(), false)
		}
		if f := drawnStandInFigure(entity, entityType, fields, pageTags); f != "" {
			entity.StandIn = &StandIn{Figure: f}
		}
	}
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
