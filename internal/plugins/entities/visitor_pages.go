package entities

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// VisitorPage is a page somebody who is not in the campaign can open, as the
// site's front page offers it.
type VisitorPage struct {
	ID, Name, Kind string
	// Line is the page's first paragraph; empty when it has none a visitor
	// may read, or when the page keeps its text out of its hover card.
	Line string
}

// visitorPageRepository is the one read visitor pages need that the page
// lists don't have: many campaigns at once.
type visitorPageRepository interface {
	LastChanged(ctx context.Context, campaignIDs []string) (map[string]time.Time, error)
}

// VisitorPages reads a public campaign's pages the way a signed-out visitor
// would find them, whoever is asking. Whether the campaign is public is the
// caller's question.
type VisitorPages struct {
	repo visitorPageRepository
	h    *Handler

	// orderMu guards the last answer LastChanged read, and is held while it
	// is read again so a crowd arriving at once asks the database one time.
	orderMu   sync.Mutex
	orderAt   time.Time
	orderOf   []string
	orderRead map[string]time.Time
}

// NewVisitorPages builds the reader. It goes through the page handler, which
// knows how a page is shown now: with its version for the calendar's era.
func NewVisitorPages(db *sql.DB, h *Handler) *VisitorPages {
	return &VisitorPages{repo: &visitorPageSQL{db: db}, h: h}
}

// visitorPagesRead is how many recent pages are looked at to find the few to
// offer. Each carries its whole text, so it stays small.
const visitorPagesRead = 10

// visitorOrderAge is how old LastChanged's answer may be. It reads every page
// of every public campaign, seconds of work on a big site, for a page anybody
// may ask for as often as they like. Only the order of the campaigns waits:
// which are public and what they offer is read each time.
const visitorOrderAge = 5 * time.Minute

// LastChanged is when a page a visitor can open last changed, by campaign, up
// to visitorOrderAge ago. A campaign with no such page is left out, so a
// hidden page being worked on says nothing here. Callers must not change the
// map.
func (v *VisitorPages) LastChanged(ctx context.Context, campaignIDs []string) (map[string]time.Time, error) {
	ids := slices.Sorted(slices.Values(campaignIDs))
	v.orderMu.Lock()
	defer v.orderMu.Unlock()
	if v.orderRead != nil && time.Since(v.orderAt) < visitorOrderAge && slices.Equal(ids, v.orderOf) {
		return v.orderRead, nil
	}
	read, err := v.repo.LastChanged(ctx, ids)
	if err != nil {
		return nil, err
	}
	v.orderAt, v.orderOf, v.orderRead = time.Now(), ids, read
	return read, nil
}

// Newest is the pages that changed last, up to limit. A page with something to
// read goes before one without. The list and the page's own address judge some
// shares differently, so each page is asked for as its address would be: a
// visitor is never offered a page that then says it doesn't exist.
func (v *VisitorPages) Newest(ctx context.Context, campaignID string, limit int) ([]VisitorPage, error) {
	const visitor, nobody = permissions.RoleNone, ""
	svc := v.h.service
	cc := &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: campaignID}, MemberRole: campaigns.RoleNone, IsAnonymous: true}
	recent, err := svc.ListRecent(ctx, campaignID, visitor, nobody, visitorPagesRead)
	if err != nil {
		return nil, err
	}
	era := sync.OnceValue(func() int { return v.h.currentEraID(ctx, cc, nobody) })
	var worded, bare []VisitorPage
	for i := range recent {
		if len(worded) == limit {
			break
		}
		e := &recent[i]
		access, err := svc.CheckEntityAccess(ctx, e.ID, visitor, nobody)
		if err != nil || access == nil || !access.CanView {
			continue
		}
		if et, err := svc.GetEntityTypeByID(ctx, e.EntityTypeID); err == nil && v.h.wearsEras(ctx, cc, e, et) {
			e = v.h.inEra(ctx, e, era())
		}
		p := VisitorPage{ID: e.ID, Name: e.Name, Kind: e.TypeName}
		if e.EntryHTML != nil && e.EffectivePopupConfig().ShowEntry && !svc.KeptFromPlayers(ctx, entryBlock, e)[e.ID] {
			_, served, _ := serveText(ctx, svc, campaignID, visitor, nobody, nil, e.EntryHTML)
			p.Line = startHereFirstLine(deref(served))
		}
		if p.Line == "" {
			bare = append(bare, p)
		} else {
			worded = append(worded, p)
		}
	}
	pages := append(worded, bare...)
	if len(pages) > limit {
		pages = pages[:limit]
	}
	return pages, nil
}

type visitorPageSQL struct{ db *sql.DB }

func (r *visitorPageSQL) LastChanged(ctx context.Context, campaignIDs []string) (map[string]time.Time, error) {
	out := make(map[string]time.Time, len(campaignIDs))
	if len(campaignIDs) == 0 {
		return out, nil
	}
	args := make([]any, 0, len(campaignIDs))
	for _, id := range campaignIDs {
		args = append(args, id)
	}
	filter, visArgs := visibilityFilter(permissions.RoleNone, "")
	args = append(args, visArgs...)
	rows, err := r.db.QueryContext(ctx, `SELECT e.campaign_id, MAX(e.updated_at) FROM entities e
		WHERE e.campaign_id IN (?`+strings.Repeat(", ?", len(campaignIDs)-1)+`)`+
		shopGoodClause(ShopGoodsHide)+filter+` GROUP BY e.campaign_id`, args...)
	if err != nil {
		return nil, fmt.Errorf("reading when public pages last changed: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var at time.Time
		if err := rows.Scan(&id, &at); err != nil {
			return nil, fmt.Errorf("scanning when a public page last changed: %w", err)
		}
		out[id] = at
	}
	return out, rows.Err()
}
