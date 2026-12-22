package app

import (
	"context"

	"github.com/a-h/templ"

	"github.com/keyxmakerx/chronicle/internal/plugins/armory"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/npcs"
)

// galleryCards reads the first cards of a gallery as one reader sees it.
type galleryCards[C any] func(ctx context.Context, campaignID string, role int, userID string, limit int) ([]C, error)

// npcGalleryBlock draws the NPC gallery on a page. It asks as the reader, with
// the promoted role a co-GM has, so it lists what the full gallery lists them,
// a page shared with only that one player included.
func npcGalleryBlock(cards galleryCards[npcs.NPCCard]) entities.BlockRenderer {
	return func(bctx entities.BlockRenderContext) templ.Component {
		limit := entities.BlockConfigLimit(bctx.Block.Config, "limit", 8)
		list, err := cards(context.Background(), bctx.CC.Campaign.ID, bctx.CC.VisibilityRole(), bctx.UserID, limit)
		if err != nil {
			return templ.NopComponent
		}
		return npcs.BlockNPCGallery(bctx.CC, list, limit)
	}
}

// armoryPreviewBlock draws the Armory's item grid on a page, read the same way.
func armoryPreviewBlock(cards galleryCards[armory.ItemCard]) entities.BlockRenderer {
	return func(bctx entities.BlockRenderContext) templ.Component {
		limit := entities.BlockConfigLimit(bctx.Block.Config, "limit", 8)
		list, err := cards(context.Background(), bctx.CC.Campaign.ID, bctx.CC.VisibilityRole(), bctx.UserID, limit)
		if err != nil {
			return templ.NopComponent
		}
		return armory.BlockArmoryPreview(bctx.CC, list, limit)
	}
}
