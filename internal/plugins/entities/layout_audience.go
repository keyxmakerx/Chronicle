package entities

// What a page's layout keeps for the Director's team. A layout can place a
// block for the Director only; every route that sends what such a block shows
// asks here, so a page never tells a reader by another way what it does not
// show them.

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// entryBlock is the block type that shows a page's text.
const entryBlock = "entry"

// characterSheetBlock is the core sheet, which shows the page's text, picture
// and fields together.
const characterSheetBlock = "character_surface"

// LayoutAudience says which pages keep a kind of block for the Director's
// team. EntityService is one.
type LayoutAudience interface {
	KeptFromPlayers(ctx context.Context, block string, pages ...*Entity) map[string]bool
}

// KeptFromPlayers returns, by page id, the pages whose worn layout places this
// kind of block only where the Director's team sees it. A page whose category
// can't be read counts as keeping it. Callers serving the owner or a Co-DM
// have no need to ask.
func (s *entityService) KeptFromPlayers(ctx context.Context, block string, pages ...*Entity) map[string]bool {
	kept := map[string]bool{}
	categories := map[int]*blockAudience{}
	for _, e := range pages {
		if e == nil {
			continue
		}
		a, ok := categories[e.EntityTypeID]
		if !ok {
			a = s.audienceOf(ctx, e.EntityTypeID, block)
			categories[e.EntityTypeID] = a
		}
		layout := a.main
		if a.differs {
			_, key := s.pageLayouts.Worn(ctx, e, a.et)
			if k, named := a.named[key]; named {
				layout = k
			}
		}
		if layout {
			kept[e.ID] = true
		}
	}
	return kept
}

// withoutKeptText drops the pages whose text is kept for the Director's team,
// for an answer that says what a page's text holds.
func (s *entityService) withoutKeptText(ctx context.Context, pages []Entity) []Entity {
	ptrs := make([]*Entity, len(pages))
	for i := range pages {
		ptrs[i] = &pages[i]
	}
	kept := s.KeptFromPlayers(ctx, entryBlock, ptrs...)
	out := make([]Entity, 0, len(pages))
	for _, p := range pages {
		if !kept[p.ID] {
			out = append(out, p)
		}
	}
	return out
}

// blockAudience is which of a category's layouts keep one kind of block.
type blockAudience struct {
	et    *EntityType
	main  bool
	named map[string]bool
	// differs is set when the page's own choice of layout decides.
	differs bool
}

func (s *entityService) audienceOf(ctx context.Context, typeID int, block string) *blockAudience {
	et, err := s.types.FindByID(ctx, typeID)
	if err != nil || et == nil {
		slog.Warn("reading a category's layout failed; its pages' blocks are kept for the Director",
			slog.Int("entity_type_id", typeID), slog.Any("error", err))
		return &blockAudience{main: true}
	}
	var pl PageLayouts
	if s.pageLayouts != nil {
		pl = s.pageLayouts.ForType(ctx, et)
	}
	return newBlockAudience(et, pl, block)
}

func newBlockAudience(et *EntityType, pl PageLayouts, block string) *blockAudience {
	a := &blockAudience{et: et, main: blockKeptFromPlayers(et.Layout, block), named: map[string]bool{}}
	for _, l := range pl.Extra {
		a.named[l.Key] = blockKeptFromPlayers(l.Layout, block)
		a.differs = a.differs || a.named[l.Key] != a.main
	}
	return a
}

// categoriesKeepingText lists the categories where a page may keep its text
// for the Director's team. Search matches one text column for every reader, so
// below the Director's team it leaves these categories' text out whole.
func (s *entityService) categoriesKeepingText(ctx context.Context, campaignID string, role int) ([]int, error) {
	if role >= permissions.RoleOwner {
		return nil, nil
	}
	types, err := s.types.ListByCampaign(ctx, campaignID)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("reading categories for a search: %w", err))
	}
	var named map[int]PageLayouts
	if s.pageLayouts != nil {
		named = s.pageLayouts.ForCampaign(ctx, campaignID)
	}
	var out []int
	for i := range types {
		if a := newBlockAudience(&types[i], named[types[i].ID], entryBlock); a.main || a.differs {
			out = append(out, types[i].ID)
		}
	}
	return out, nil
}

// blockKeptFromPlayers reports whether a layout shows what a kind of block
// shows only where the Director's team sees it.
func blockKeptFromPlayers(l EntityTypeLayout, block string) bool {
	shown, hidden := findBlocks(l, func(b map[string]any) bool { return b["type"] == block || b["type"] == characterSheetBlock })
	return hidden && !shown
}
