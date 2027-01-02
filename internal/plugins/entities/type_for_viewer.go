package entities

import (
	"encoding/json"

	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// ForPlayers is the category as someone below Owner visibility may receive it
// as data. The layouts carry the text of DM-only blocks and the pins can name
// hidden pages, and the pages themselves draw both with their own checks, so
// they are left out whole rather than picked through. So are the definitions
// of GM-only fields.
func (et *EntityType) ForPlayers() *EntityType {
	if et == nil {
		return nil
	}
	cp := *et
	cp.Layout = EntityTypeLayout{Rows: []TemplateRow{}}
	cp.DashboardLayout = nil
	cp.PinnedEntityIDs = nil
	cp.Fields = make([]FieldDefinition, 0, len(et.Fields))
	for _, f := range et.Fields {
		if !f.GMOnly {
			cp.Fields = append(cp.Fields, f)
		}
	}
	return &cp
}

// TypeForViewer is the category as role may receive it: whole for the owner
// and Co-DMs, ForPlayers for anyone else.
func TypeForViewer(et *EntityType, role int) *EntityType {
	if role >= permissions.RoleOwner {
		return et
	}
	return et.ForPlayers()
}

// BlockHiddenFromPlayers reports whether the block with blockID is one the
// page wearing the layout key names shows only to the DM team, itself or
// through a container that is DM-only. A block the worn layout lacks is hidden
// when another of the category's layouts holds it as DM-only. A block no
// layout holds is not hidden here: blocks the page adds by itself have ids of
// their own and no setting to hide them.
func (p PageLayouts) BlockHiddenFromPlayers(et *EntityType, key, blockID string) bool {
	if shown, _ := findBlock(p.LayoutFor(et, key), blockID); shown {
		return false
	}
	layouts := make([]EntityTypeLayout, 0, len(p.Extra)+1)
	if et != nil {
		layouts = append(layouts, et.Layout)
	}
	for _, l := range p.Extra {
		layouts = append(layouts, l.Layout)
	}
	for _, l := range layouts {
		if _, hidden := findBlock(l, blockID); hidden {
			return true
		}
	}
	return false
}

// findBlock looks for blockID anywhere in the layout, tiles and nested blocks
// included, and reports whether it sits somewhere players see and somewhere
// they do not. It walks the layout as plain JSON because each container type
// keeps its blocks under a key of its own.
func findBlock(l EntityTypeLayout, blockID string) (shown, hidden bool) {
	return findBlocks(l, func(b map[string]any) bool { return b["id"] == blockID })
}

// findBlocks is findBlock for every block match accepts.
func findBlocks(l EntityTypeLayout, match func(block map[string]any) bool) (shown, hidden bool) {
	raw, err := json.Marshal(l)
	if err != nil {
		// Unreadable is treated as hidden, never as shown.
		return false, true
	}
	var root any
	if err := json.Unmarshal(raw, &root); err != nil {
		return false, true
	}
	var walk func(v any, dm bool)
	walk = func(v any, dm bool) {
		switch n := v.(type) {
		case []any:
			for _, c := range n {
				walk(c, dm)
			}
		case map[string]any:
			if cfg, ok := n["config"].(map[string]any); ok && blockVisibility(TemplateBlock{Config: cfg}) == "dm_only" {
				dm = true
			}
			if _, isBlock := n["type"].(string); isBlock && match(n) {
				shown = shown || !dm
				hidden = hidden || dm
			}
			for _, c := range n {
				walk(c, dm)
			}
		}
	}
	walk(root, false)
	return shown, hidden
}
