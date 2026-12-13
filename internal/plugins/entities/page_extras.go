package entities

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"github.com/a-h/templ"
)

// page_extras.go covers the page pieces that are blocks the owner places
// rather than sections drawn under every layout: sub-pages, writing prompts,
// backlinks, the game system's panels and the items-and-money panel (posts
// was already a block). Nothing shows on a page unless its layout places it;
// the one default is the items-and-money panel on player-character pages.
// The page a game-system renderer owns has no layout, so it still draws them.

// Block types for the pieces above.
const (
	BlockSubPages        = "children"
	BlockPosts           = "posts"
	BlockWritingPrompts  = "writing_prompts"
	BlockBacklinks       = "backlinks"
	BlockSystemPanels    = "system_panels"
	BlockCharacterItems  = "character_items"
	blockInventoryLegacy = "inventory"
)

// RenderCharacterItemsBlock renders the Items & Money block: the page panel
// set with SetCharacterPagePanel, when its addon is on.
func RenderCharacterItemsBlock(BlockRenderContext) templ.Component { return blockCharacterItems(false) }

type pageChildrenKey struct{}

// withPageChildren carries the page's sub-pages to the Sub-pages block.
func withPageChildren(ctx context.Context, children []Entity) context.Context {
	return context.WithValue(ctx, pageChildrenKey{}, children)
}

// pageChildren returns the sub-pages the show handler loaded, or nil.
func pageChildren(ctx context.Context) []Entity {
	c, _ := ctx.Value(pageChildrenKey{}).([]Entity)
	return c
}

type playerHiddenKey struct{}

// withPlayerHidden carries the ids of the listed pages a player can't see,
// so the Sub-pages and Referenced by rows can carry the Director-only mark
// (data-dm-only) that player view hides.
func withPlayerHidden(ctx context.Context, ids map[string]bool) context.Context {
	return context.WithValue(ctx, playerHiddenKey{}, ids)
}

// hiddenFromPlayers reports whether the listed page id is one a player can't see.
func hiddenFromPlayers(ctx context.Context, id string) bool {
	ids, _ := ctx.Value(playerHiddenKey{}).(map[string]bool)
	return ids[id]
}

// playerHiddenIDs lists which of the pages shown to this viewer a player
// would not be shown: the ids in shown that are missing from asPlayer, the
// same list read with the player role and no personal grants.
func playerHiddenIDs(shown, asPlayer []string) map[string]bool {
	seen := make(map[string]bool, len(asPlayer))
	for _, id := range asPlayer {
		seen[id] = true
	}
	hidden := map[string]bool{}
	for _, id := range shown {
		if !seen[id] {
			hidden[id] = true
		}
	}
	return hidden
}

// childrenHiddenFromPlayers counts the sub-pages a player can't see.
func childrenHiddenFromPlayers(ctx context.Context, children []Entity) int {
	n := 0
	for _, c := range children {
		if hiddenFromPlayers(ctx, c.ID) {
			n++
		}
	}
	return n
}

// backlinksForPlayers counts the Referenced by rows a player would get.
func backlinksForPlayers(entries []BacklinkEntry) int {
	n := 0
	for _, e := range entries {
		if !e.DmOnly {
			n++
		}
	}
	return n
}

// entityIDs lists the ids of the pages.
func entityIDs(es []Entity) []string {
	ids := make([]string, len(es))
	for i, e := range es {
		ids[i] = e.ID
	}
	return ids
}

type autoPanelKey struct{}

// withAutoPagePanel marks that the items-and-money panel goes under the page
// without the layout placing it.
func withAutoPagePanel(ctx context.Context) context.Context {
	return context.WithValue(ctx, autoPanelKey{}, true)
}

// autoPagePanel reports whether the show page draws the panel on its own.
func autoPagePanel(ctx context.Context) bool {
	v, _ := ctx.Value(autoPanelKey{}).(bool)
	return v
}

// isPlayerCharacterPageType is the exception to "nothing is on a page unless
// placed": the types players claim as their characters.
func isPlayerCharacterPageType(et *EntityType) bool {
	if et == nil {
		return false
	}
	return isClaimableType(et) || isPlayerCharacterType(derefStr(et.PresetCategory), et.Slug)
}

// layoutPlacesBlock reports whether any block of the given type appears in
// the layout. Container blocks (tabs, columns, sections) keep their children
// in free-form config, so the check scans the serialized layout rather than
// walking a fixed shape.
func layoutPlacesBlock(layout EntityTypeLayout, blockType string) bool {
	raw, err := json.Marshal(layout)
	if err != nil {
		return false
	}
	needle, _ := json.Marshal(blockType)
	return strings.Contains(string(raw), `"type":`+string(needle))
}

// autoCharacterPanel reports whether a page shows the items-and-money panel
// although its layout does not place it: player-character pages only, and
// only when the layout has neither that block nor the Inventory block, so a
// page never shows two inventories.
func autoCharacterPanel(et *EntityType) bool {
	if !isPlayerCharacterPageType(et) {
		return false
	}
	return !layoutPlacesBlock(et.Layout, BlockCharacterItems) &&
		!layoutPlacesBlock(et.Layout, blockInventoryLegacy)
}

// PageExtrasPlan says which panels a type's pages showed outside its layout,
// so placing them as blocks keeps those pages as they were.
type PageExtrasPlan struct {
	SystemPanels   bool // game-system panels under the title (NPC pages)
	CharacterItems bool // the items-and-money panel after the layout
}

// MapHandoutField is the fields_data key that marks a page as a map handed
// to players through the Armory's Give; its value is the map's id. It is no
// field of any entity type, so no form shows or types it.
const MapHandoutField = "chronicle_map_handout"

// blockMapEditor is the framed map preview block the maps plugin registers.
const blockMapEditor = "map_editor"

// BlockConfigOpenOnArrival is the config flag on the map block a handout's
// page gets: the map unfolds over the page as it opens. It is set on the
// block this plugin adds while drawing; a layout that set it by hand would
// only open its own map early, which shows nothing the viewer can't see.
const BlockConfigOpenOnArrival = "open_on_arrival"

// handoutMapBlock is the map block a handout's page is drawn with.
func handoutMapBlock() TemplateBlock {
	return TemplateBlock{ID: "blk-handout-map", Type: blockMapEditor, Config: map[string]any{BlockConfigOpenOnArrival: true}}
}

// isMapHandout reports whether the page is a map handout: marked with the
// map it hands out and still assigned that same map.
func isMapHandout(e *Entity) bool {
	if e == nil || e.MapID == nil || *e.MapID == "" {
		return false
	}
	mid, _ := e.FieldsData[MapHandoutField].(string)
	return mid == *e.MapID
}

// withHandoutMap is the type a map handout's page is drawn with: its layout
// plus the map preview just above the page's text, so opening the handout
// shows the map. The live map unfolds over the page as it opens, and again
// from the preview after it is closed. The
// stored layout is never changed; a layout that already places the map, a
// type with no stored layout (its fallback draws the preview itself), and
// every other page are returned as they are.
func withHandoutMap(e *Entity, et *EntityType) *EntityType {
	if et == nil || !isMapHandout(e) || len(et.Layout.Rows) == 0 || layoutPlacesBlock(et.Layout, blockMapEditor) {
		return et
	}
	cp := *et
	cp.Layout = insertBeforeEntry(layoutOrDefault(et.Layout), handoutMapBlock())
	return &cp
}

// insertBeforeEntry puts b right before the first rich-text block, or in a
// full-width row under the layout when there is none. The column's blocks are
// rebuilt rather than appended to, so a shared slice is never written.
func insertBeforeEntry(layout EntityTypeLayout, b TemplateBlock) EntityTypeLayout {
	for r := range layout.Rows {
		for c := range layout.Rows[r].Columns {
			blocks := layout.Rows[r].Columns[c].Blocks
			for i := range blocks {
				if blocks[i].Type == "entry" {
					out := make([]TemplateBlock, 0, len(blocks)+1)
					out = append(out, blocks[:i]...)
					out = append(out, b)
					out = append(out, blocks[i:]...)
					layout.Rows[r].Columns[c].Blocks = out
					return layout
				}
			}
		}
	}
	rows := make([]TemplateRow, 0, len(layout.Rows)+1)
	rows = append(rows, layout.Rows...)
	layout.Rows = append(rows, fullWidthRow("row-handout-map", b))
	return layout
}

// placePageExtras adds the blocks drawn outside a layout and
// reports whether anything changed. Each block is added only when the layout
// does not already place it, so running it again changes nothing.
func placePageExtras(stored EntityTypeLayout, plan PageExtrasPlan) (EntityTypeLayout, bool) {
	layout := layoutOrDefault(stored)
	changed := false
	if plan.SystemPanels && !layoutPlacesBlock(layout, BlockSystemPanels) {
		layout = insertAfterTitle(layout, TemplateBlock{ID: "blk-system-panels", Type: BlockSystemPanels})
		changed = true
	}
	if plan.CharacterItems && !layoutPlacesBlock(layout, BlockCharacterItems) &&
		!layoutPlacesBlock(layout, blockInventoryLegacy) {
		layout.Rows = append(layout.Rows, fullWidthRow("row-character-items", TemplateBlock{ID: "blk-character-items", Type: BlockCharacterItems}))
		changed = true
	}
	// The order these were drawn in under the layout.
	var below []TemplateBlock
	for _, t := range []string{BlockSubPages, BlockPosts, BlockWritingPrompts, BlockBacklinks} {
		if !layoutPlacesBlock(layout, t) {
			below = append(below, TemplateBlock{ID: "blk-" + t, Type: t})
		}
	}
	if len(below) > 0 {
		layout.Rows = append(layout.Rows, fullWidthRow("row-page-extras", below...))
		changed = true
	}
	if !changed {
		return stored, false
	}
	return layout, true
}

// layoutOrDefault is the layout a page draws with: the stored one, or the
// default when the type stores no rows (which means "use the default").
// Placing a block into an empty layout without this would leave a layout of
// that block alone, and the default would never apply again. The rows are
// copied because the caller edits blocks in place.
func layoutOrDefault(layout EntityTypeLayout) EntityTypeLayout {
	if len(layout.Rows) == 0 {
		layout = DefaultLayout()
	}
	rows := make([]TemplateRow, len(layout.Rows))
	for r, row := range layout.Rows {
		cols := make([]TemplateColumn, len(row.Columns))
		copy(cols, row.Columns)
		row.Columns = cols
		rows[r] = row
	}
	layout.Rows = rows
	return layout
}

// repairSystemPanelsOnlyLayout fixes the layout an empty type was left with
// when panels were placed before the default applied: a first row holding
// only the Game System Panels block, then at most the rows placePageExtras
// appends. Only that exact shape is matched, so a layout an owner arranged is
// never touched. The appended rows are kept as they are.
func repairSystemPanelsOnlyLayout(layout EntityTypeLayout) (EntityTypeLayout, bool) {
	rows := layout.Rows
	if len(rows) == 0 || rows[0].ID != "row-system-panels" || len(rows[0].Columns) != 1 ||
		len(rows[0].Columns[0].Blocks) != 1 || rows[0].Columns[0].Blocks[0].Type != BlockSystemPanels {
		return layout, false
	}
	// The trailing rows may only be the two placePageExtras adds, in its order.
	rest := rows[1:]
	order := []string{"row-character-items", "row-page-extras"}
	for _, row := range rest {
		for len(order) > 0 && order[0] != row.ID {
			order = order[1:]
		}
		if len(order) == 0 {
			return layout, false
		}
		order = order[1:]
	}
	fixed := layoutOrDefault(EntityTypeLayout{})
	fixed = insertAfterTitle(fixed, TemplateBlock{ID: "blk-system-panels", Type: BlockSystemPanels})
	fixed.Rows = append(fixed.Rows, rest...)
	return fixed, true
}

// RepairPanelOnlyLayout turns a layout whose only content is the Game System
// Panels block back into the default page with the block under the title.
// Such layouts were written by placing the block on an empty layout. Any other
// layout is returned unchanged with false.
func RepairPanelOnlyLayout(layout EntityTypeLayout) (EntityTypeLayout, bool) {
	if len(layout.Rows) != 1 || len(layout.Rows[0].Columns) != 1 {
		return layout, false
	}
	blocks := layout.Rows[0].Columns[0].Blocks
	if len(blocks) != 1 || blocks[0].Type != BlockSystemPanels {
		return layout, false
	}
	return insertAfterTitle(DefaultLayout(), TemplateBlock{ID: "blk-system-panels", Type: BlockSystemPanels}), true
}

// insertAfterTitle puts a block right after the first top-level title block,
// where the panels sit, or in a row of its own at the top.
func insertAfterTitle(layout EntityTypeLayout, b TemplateBlock) EntityTypeLayout {
	for r := range layout.Rows {
		for c := range layout.Rows[r].Columns {
			blocks := layout.Rows[r].Columns[c].Blocks
			for i := range blocks {
				if blocks[i].Type == "title" {
					out := make([]TemplateBlock, 0, len(blocks)+1)
					out = append(out, blocks[:i+1]...)
					out = append(out, b)
					out = append(out, blocks[i+1:]...)
					layout.Rows[r].Columns[c].Blocks = out
					return layout
				}
			}
		}
	}
	layout.Rows = append([]TemplateRow{fullWidthRow("row-system-panels", b)}, layout.Rows...)
	return layout
}

// withCreaturePanels gives a creature type the Game System Panels block under
// its title, so a game system's stat block shows on its pages from the start.
// Every way a category is made goes through it (by hand, a new campaign's
// starting categories, a genre preset), so none of them misses the block. A
// layout that already places the block, or a type that isn't a creature type,
// is returned as it is. The rows are copied first because seeded layouts can
// share their slices with package-level defaults.
func withCreaturePanels(et EntityType, layout EntityTypeLayout) EntityTypeLayout {
	if !isCreatureType(et) || layoutPlacesBlock(layout, BlockSystemPanels) {
		return layout
	}
	return insertAfterTitle(layoutOrDefault(layout), TemplateBlock{ID: "blk-system-panels", Type: BlockSystemPanels})
}

// fullWidthRow builds a one-column row holding the given blocks.
func fullWidthRow(id string, blocks ...TemplateBlock) TemplateRow {
	return TemplateRow{ID: id, Columns: []TemplateColumn{{ID: id + "-col", Width: 12, Blocks: blocks}}}
}

// PlacePageExtras places the page pieces drawn outside the layout into every
// entity type of a campaign, so existing pages keep their look. plans is keyed by entity type id. Types
// whose layout already places everything are left untouched. Returns the
// number of layouts changed.
func (s *entityService) PlacePageExtras(ctx context.Context, campaignID string, plans map[int]PageExtrasPlan) (int, error) {
	types, err := s.types.ListByCampaign(ctx, campaignID)
	if err != nil {
		return 0, fmt.Errorf("listing entity types: %w", err)
	}
	changed := 0
	for i := range types {
		layout, ok := placePageExtras(types[i].Layout, plans[types[i].ID])
		if !ok {
			continue
		}
		// Written as is rather than through UpdateEntityTypeLayout: a stored
		// layout may hold a retired block type that validation would refuse,
		// and this only adds registered blocks to what is already there.
		raw, err := json.Marshal(layout)
		if err == nil {
			err = s.types.UpdateLayout(ctx, types[i].ID, string(raw))
		}
		if err != nil {
			// One bad layout must not stop the rest of the campaign.
			slog.Warn("placing page extras failed",
				slog.String("campaign_id", campaignID), slog.Int("entity_type_id", types[i].ID), slog.Any("error", err))
			continue
		}
		changed++
	}
	return changed, nil
}

// PlaceSystemPanels adds the Game System Panels block under the title of each
// listed type whose layout does not place it yet, and nothing else. It runs
// when a type starts counting as an NPC type, so its pages show the game
// system's panels without the owner placing the block by hand; a block the
// owner later removes stays removed until the type joins the list again.
// Returns the number of layouts changed.
func (s *entityService) PlaceSystemPanels(ctx context.Context, campaignID string, typeIDs []int) (int, error) {
	if len(typeIDs) == 0 {
		return 0, nil
	}
	types, err := s.types.ListByCampaign(ctx, campaignID)
	if err != nil {
		return 0, fmt.Errorf("listing entity types: %w", err)
	}
	plans := make(map[int]PageExtrasPlan, len(typeIDs))
	for _, id := range typeIDs {
		plans[id] = PageExtrasPlan{SystemPanels: true}
	}
	changed := 0
	for i := range types {
		if !plans[types[i].ID].SystemPanels || layoutPlacesBlock(types[i].Layout, BlockSystemPanels) {
			continue
		}
		layout := insertAfterTitle(layoutOrDefault(types[i].Layout), TemplateBlock{ID: "blk-system-panels", Type: BlockSystemPanels})
		// Written as is, for the same reason as PlacePageExtras.
		raw, err := json.Marshal(layout)
		if err == nil {
			err = s.types.UpdateLayout(ctx, types[i].ID, string(raw))
		}
		if err != nil {
			return changed, fmt.Errorf("placing system panels on entity type %d: %w", types[i].ID, err)
		}
		changed++
	}
	return changed, nil
}

// RepairSystemPanelsLayouts rewrites the layouts that hold only the Game
// System Panels block (see repairSystemPanelsOnlyLayout) as the default layout
// with that block placed. Returns the number of layouts changed; running it
// again changes none.
func (s *entityService) RepairSystemPanelsLayouts(ctx context.Context, campaignID string) (int, error) {
	types, err := s.types.ListByCampaign(ctx, campaignID)
	if err != nil {
		return 0, fmt.Errorf("listing entity types: %w", err)
	}
	changed := 0
	for i := range types {
		layout, ok := repairSystemPanelsOnlyLayout(types[i].Layout)
		if !ok {
			continue
		}
		raw, err := json.Marshal(layout)
		if err == nil {
			err = s.types.UpdateLayout(ctx, types[i].ID, string(raw))
		}
		if err != nil {
			slog.Warn("repairing system panels layout failed",
				slog.String("campaign_id", campaignID), slog.Int("entity_type_id", types[i].ID), slog.Any("error", err))
			continue
		}
		changed++
	}
	return changed, nil
}
