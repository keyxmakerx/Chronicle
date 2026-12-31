package entities

// A page's first line, as one reader may read it. Every place that offers a
// page by its first line (lists, the end of a page, hover cards) asks here, so
// they cannot drift on what a reader is allowed to see.

import (
	"context"
	"log/slog"
	"sync"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// pageLiner answers first lines for one viewer and one request. The era is
// read once, and a category's named layouts once per category.
type pageLiner struct {
	h      *Handler
	cc     *campaigns.CampaignContext
	userID string
	era    func() int
	types  map[int]*lineType
}

type lineType struct {
	et *EntityType
	// named is set when pages of the category can each wear a different layout.
	named bool
}

func (h *Handler) newPageLiner(ctx context.Context, cc *campaigns.CampaignContext, userID string) *pageLiner {
	return &pageLiner{
		h: h, cc: cc, userID: userID,
		era:   sync.OnceValue(func() int { return h.currentEraID(ctx, cc, userID) }),
		types: map[int]*lineType{},
	}
}

func (l *pageLiner) typeOf(ctx context.Context, id int) *lineType {
	if t, ok := l.types[id]; ok {
		return t
	}
	t := &lineType{}
	if et, err := l.h.service.GetEntityTypeByID(ctx, id); err == nil {
		t.et = et
		t.named = l.h.pageLayouts != nil && et != nil && !l.h.pageLayouts.ForType(ctx, et).Empty()
	}
	l.types[id] = t
	return t
}

// line is the first line of a page the caller has already checked this viewer
// may open. It is the text the page itself shows them: the version for the
// calendar's era, with secrets and hidden names left out. It is empty for a
// page that keeps its text out of its hover card, and for one whose layout
// keeps the text for the Director.
func (l *pageLiner) line(ctx context.Context, e *Entity) string {
	if e == nil || e.CampaignID != l.cc.Campaign.ID || !e.EffectivePopupConfig().ShowEntry {
		return ""
	}
	t := l.typeOf(ctx, e.EntityTypeID)
	if t.et == nil {
		return ""
	}
	if l.keptFromReader(ctx, e, "entry") {
		return ""
	}
	e = l.asNow(ctx, e)
	if e.EntryHTML == nil || *e.EntryHTML == "" {
		return ""
	}
	served := e.EntryHTML
	if !l.cc.CanAuthorDmOnly() {
		_, served, _ = serveText(ctx, l.h.service, l.cc.Campaign.ID, l.cc.VisibilityRole(), l.userID, nil, e.EntryHTML)
	}
	return startHereFirstLine(deref(served))
}

// keptFromReader reports whether the layout this page wears keeps a kind of
// block for the Director's team, and this reader is not on it.
func (l *pageLiner) keptFromReader(ctx context.Context, e *Entity, block string) bool {
	if l.cc.CanAuthorDmOnly() {
		return false
	}
	t := l.typeOf(ctx, e.EntityTypeID)
	if t.et == nil {
		return true
	}
	worn := t.et
	if t.named {
		worn, _ = l.h.wornLayout(ctx, l.cc, e, t.et)
	}
	return blockKeptFromPlayers(worn.Layout, block)
}

// asNow is the page as its own address shows it: the version for the calendar's
// era, when it has one.
func (l *pageLiner) asNow(ctx context.Context, e *Entity) *Entity {
	if t := l.typeOf(ctx, e.EntityTypeID); t.et != nil && l.h.wearsEras(ctx, l.cc, e, t.et) {
		return l.h.inEra(ctx, e, l.era())
	}
	return e
}

// addOpenings gives each listed page its first line. A page this reader may not
// open is never quoted, whatever put it in the list; one question covers the
// whole list, and if it fails no page below the Director's team is quoted.
func (h *Handler) addOpenings(ctx context.Context, cc *campaigns.CampaignContext, userID string, entities []Entity) {
	if len(entities) == 0 {
		return
	}
	var open map[string]bool
	if !cc.CanAuthorDmOnly() {
		ids := make([]string, len(entities))
		for i := range entities {
			ids[i] = entities[i].ID
		}
		var err error
		if open, err = h.service.FilterViewableEntityIDs(ctx, cc.Campaign.ID, ids, cc.VisibilityRole(), userID); err != nil {
			slog.Warn("checking listed pages for their first lines failed; the list shows none",
				slog.String("campaign_id", cc.Campaign.ID), slog.Any("error", err))
			return
		}
	}
	l := h.newPageLiner(ctx, cc, userID)
	for i := range entities {
		if e := &entities[i]; cc.CanAuthorDmOnly() || open[e.ID] {
			e.Opening = l.line(ctx, e)
		}
	}
}

// blockKeptFromPlayers reports whether a layout places a kind of block only
// where the Director's team sees it.
func blockKeptFromPlayers(l EntityTypeLayout, block string) bool {
	shown, hidden := findBlocks(l, func(b map[string]any) bool { return b["type"] == block })
	return hidden && !shown
}
