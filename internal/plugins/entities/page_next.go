package entities

// The "What's next" block: the page after this one in the menu, and the one
// before it, so a category can be read in order. It walks the menu exactly as
// the sidebar draws it for the same reader, so a page they can't see leaves
// neither a gap nor a count behind.

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// BlockWhatsNext is the block's type.
const BlockWhatsNext = "whats_next"

// menuRow is what the menu's order needs of a page. The words are left in the
// database, so a category of hundreds of pages stays a small read.
type menuRow struct {
	ID, Name               string
	ParentID, ParentNodeID *string
	SortOrder              int
	Created                time.Time
}

// MenuRowRepository reads a category's pages as the menu orders them.
type MenuRowRepository interface {
	// MenuRows returns the pages of the categories that this reader's menu
	// lists, in no particular order.
	MenuRows(ctx context.Context, campaignID string, typeIDs []int, role int, userID string) ([]menuRow, error)
}

type menuRowSQL struct{ db *sql.DB }

// NewMenuRowRepository creates the reader behind the What's next block.
func NewMenuRowRepository(db *sql.DB) MenuRowRepository { return &menuRowSQL{db: db} }

// SetMenuRows wires the What's next block; unset, it draws nothing.
func (h *Handler) SetMenuRows(r MenuRowRepository) { h.menuRows = r }

func (r *menuRowSQL) MenuRows(ctx context.Context, campaignID string, typeIDs []int, role int, userID string) ([]menuRow, error) {
	in, typeArgs := entityTypeInClause(typeIDs)
	if in == "" {
		return nil, nil
	}
	filter, visArgs := visibilityFilter(role, userID)
	args := append(append([]any{campaignID}, typeArgs...), visArgs...)
	rows, err := r.db.QueryContext(ctx, `SELECT e.id, e.name, e.parent_id, e.parent_node_id, e.sort_order, e.created_at
		FROM entities e INNER JOIN entity_types et ON et.id = e.entity_type_id
		WHERE e.campaign_id = ?`+in+shopGoodClause(ShopGoodsHide)+filter, args...)
	if err != nil {
		return nil, fmt.Errorf("reading the menu's pages: %w", err)
	}
	defer rows.Close()
	var out []menuRow
	for rows.Next() {
		var m menuRow
		if err := rows.Scan(&m.ID, &m.Name, &m.ParentID, &m.ParentNodeID, &m.SortOrder, &m.Created); err != nil {
			return nil, fmt.Errorf("scanning a menu page: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// menuItem is a page or a folder in the walk.
type menuItem struct {
	menuRow
	folder bool
	pin    int // position among the pinned, or -1
	kids   []*menuItem
}

// menuOrder lists page ids top to bottom as sidebar_tree.js draws them with
// every folder open: pinned pages first in each list, then folders, then
// pages, each list in its own order, a page's sub-pages right after it.
// Whatever hangs under a parent that isn't listed stands at the top level.
func menuOrder(pages []menuRow, folders []SidebarNode, orders map[string]string, pins map[string]int, categoryID int) []string {
	items := make(map[string]*menuItem, len(pages)+len(folders))
	var all []*menuItem
	add := func(it *menuItem) {
		items[it.ID] = it
		all = append(all, it)
	}
	for _, f := range folders {
		add(&menuItem{folder: true, pin: -1, menuRow: menuRow{ID: f.ID, Name: f.Name, ParentID: f.ParentID, SortOrder: f.SortOrder, Created: f.CreatedAt}})
	}
	for _, p := range pages {
		it := &menuItem{menuRow: p, pin: -1}
		if n, ok := pins[p.ID]; ok {
			it.pin = n
		}
		add(it)
	}
	var roots []*menuItem
	for _, it := range all {
		parent := deref(it.ParentNodeID)
		if parent == "" {
			parent = deref(it.ParentID)
		}
		if up := items[parent]; up != nil && up != it {
			up.kids = append(up.kids, it)
		} else {
			roots = append(roots, it)
		}
	}

	out := make([]string, 0, len(pages))
	seen := make(map[*menuItem]bool, len(all))
	var walk func(list []*menuItem, mode string)
	walk = func(list []*menuItem, mode string) {
		slices.SortStableFunc(list, func(a, b *menuItem) int { return compareMenuItems(a, b, mode) })
		for _, it := range list {
			if seen[it] {
				continue
			}
			seen[it] = true
			kind := OrderContainerPage
			if it.folder {
				kind = OrderContainerFolder
			} else {
				out = append(out, it.ID)
			}
			walk(it.kids, childOrderOf(orders, kind, it.ID))
		}
	}
	walk(roots, childOrderOf(orders, OrderContainerCategory, strconv.Itoa(categoryID)))
	return out
}

// compareMenuItems is sortChildren in sidebar_tree.js; the two must agree.
func compareMenuItems(a, b *menuItem, mode string) int {
	first := func(x, y bool) int {
		switch {
		case x == y:
			return 0
		case x:
			return -1
		}
		return 1
	}
	if c := first(a.pin >= 0, b.pin >= 0); c != 0 {
		return c
	}
	if a.pin >= 0 && a.pin != b.pin {
		return cmp.Compare(a.pin, b.pin)
	}
	if c := first(a.folder, b.folder); c != 0 {
		return c
	}
	byName := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	byHand := cmp.Compare(a.SortOrder, b.SortOrder)
	switch mode {
	case OrderHand:
		return cmp.Or(byHand, byName)
	case OrderNew:
		return cmp.Or(b.Created.Compare(a.Created), byName)
	}
	return cmp.Or(byName, byHand)
}

// nextPage is a neighbour as this reader may see it.
type nextPage struct {
	Name, Line, Href string
	DMOnly           bool
}

// whatsNext finds the pages either side of one the caller has checked the
// reader may open. Both are nil when the page is not in the reader's menu.
func (h *Handler) whatsNext(ctx context.Context, cc *campaigns.CampaignContext, userID string, e *Entity) (before, next *nextPage, category string, err error) {
	if h.menuRows == nil {
		return nil, nil, "", nil
	}
	et, err := h.service.GetEntityTypeByID(ctx, e.EntityTypeID)
	if err != nil {
		return nil, nil, "", err
	}
	if et.ParentTypeID != nil {
		if up, err := h.service.GetEntityTypeByID(ctx, *et.ParentTypeID); err == nil && up.CampaignID == cc.Campaign.ID {
			et = up
		}
	}
	if !ViewerSeesType(et, cc.VisibilityRole()) {
		return nil, nil, "", nil
	}
	types, err := h.service.GetEntityTypes(ctx, cc.Campaign.ID)
	if err != nil {
		return nil, nil, "", err
	}
	ids := []int{et.ID}
	for _, t := range types {
		if t.ParentTypeID != nil && *t.ParentTypeID == et.ID {
			ids = append(ids, t.ID)
		}
	}
	rows, err := h.menuRows.MenuRows(ctx, cc.Campaign.ID, ids, cc.VisibilityRole(), userID)
	if err != nil {
		return nil, nil, "", err
	}
	// The owner can leave a page out of the menu for everyone else.
	if !cc.CanAuthorDmOnly() {
		hidden := cc.Campaign.ParseSidebarConfig().HiddenEntityIDs
		rows = slices.DeleteFunc(rows, func(m menuRow) bool { return slices.Contains(hidden, m.ID) })
	}
	// As in the menu, a failed read of the order or the pins leaves every
	// list A to Z rather than the block empty.
	var folders []SidebarNode
	if h.sidebarNodeRepo != nil {
		folders, _ = h.sidebarNodeRepo.ListByType(ctx, cc.Campaign.ID, et.ID)
	}
	var orders map[string]string
	var pins map[string]int
	if h.folders != nil {
		orders, _ = h.folders.ChildOrders(ctx, cc.Campaign.ID)
		pins, _ = h.folders.SidebarPins(ctx, cc.Campaign.ID)
	}
	order := menuOrder(rows, folders, orders, pins, et.ID)
	at := slices.Index(order, e.ID)
	if at < 0 {
		return nil, nil, "", nil
	}
	liner := h.newPageLiner(ctx, cc, userID)
	for i := at - 1; i >= 0 && before == nil; i-- {
		before = h.neighbour(ctx, cc, liner, order[i])
	}
	for i := at + 1; i < len(order) && next == nil; i++ {
		next = h.neighbour(ctx, cc, liner, order[i])
	}
	category = et.NamePlural
	if category == "" {
		category = et.Name
	}
	return before, next, category, nil
}

// neighbour is one page beside this one, asked for as its own address would
// be: the menu and a page's address judge some shares differently, and a
// reader is never offered a page that then says it doesn't exist.
func (h *Handler) neighbour(ctx context.Context, cc *campaigns.CampaignContext, liner *pageLiner, id string) *nextPage {
	access, err := h.service.CheckEntityAccess(ctx, id, cc.VisibilityRole(), liner.userID)
	if err != nil || access == nil || !access.CanView {
		return nil
	}
	e, err := h.service.GetByID(ctx, id)
	if err != nil || e == nil || e.CampaignID != cc.Campaign.ID {
		return nil
	}
	return &nextPage{
		Name: liner.asNow(ctx, e).Name, Line: liner.line(ctx, e),
		Href:   fmt.Sprintf("/campaigns/%s/entities/%s", cc.Campaign.ID, e.ID),
		DMOnly: sidebarDMOnly(cc, e),
	}
}

// WhatsNextFragment draws the block (GET /campaigns/:id/entities/:eid/next).
func (h *Handler) WhatsNextFragment(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	cc = asPlayerReader(cc, campaigns.ViewingAsPlayer(c, cc))
	ctx, userID := c.Request().Context(), auth.GetUserID(c)
	entity, err := h.service.GetByID(ctx, c.Param("eid"))
	if err != nil {
		return err
	}
	if entity.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity not found")
	}
	access, err := h.service.CheckEntityAccess(ctx, entity.ID, cc.VisibilityRole(), userID)
	if err != nil || access == nil || !access.CanView {
		return apperror.NewNotFound("entity not found")
	}
	before, next, category, err := h.whatsNext(ctx, cc, userID, entity)
	if err != nil {
		return err
	}
	return middleware.Render(c, http.StatusOK, whatsNext(before, next, category))
}
