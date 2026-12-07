package entities

import "context"

// page_boards.go: a page that holds notice boards shows them even when its
// layout leaves the Notice boards block out. Boards can be made from outside
// the page (AI Import, the Foundry module's links), and a board that exists
// but shows nowhere leaves its owner nowhere to edit it.

// BlockNoticeBoards is the Notice boards block's type.
const BlockNoticeBoards = "notice_boards"

// SetPageBoardsCheck registers the quests plugin's "does this page hold any
// boards" question; nil leaves pages to their layouts.
func (h *Handler) SetPageBoardsCheck(f func(ctx context.Context, campaignID, entityID string) bool) {
	h.pageBoards = f
}

// autoNoticeBoards reports whether the page draws the Notice boards block on
// its own, after its layout (or the default one when the category has none):
// the layout does not place the block, and the page holds boards.
func (h *Handler) autoNoticeBoards(ctx context.Context, campaignID string, entity *Entity, et *EntityType) bool {
	if h.pageBoards == nil || entity == nil || et == nil {
		return false
	}
	if layoutPlacesBlock(et.Layout, BlockNoticeBoards) {
		return false
	}
	return h.pageBoards(ctx, campaignID, entity.ID)
}

type autoBoardsKey struct{}

func withAutoBoards(ctx context.Context) context.Context {
	return context.WithValue(ctx, autoBoardsKey{}, true)
}

// autoBoards reports whether the show page draws the Notice boards block
// after the layout.
func autoBoards(ctx context.Context) bool {
	v, _ := ctx.Value(autoBoardsKey{}).(bool)
	return v
}
