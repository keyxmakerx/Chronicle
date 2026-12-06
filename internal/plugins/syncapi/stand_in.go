package syncapi

import (
	"context"
	"log/slog"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// StandInSource reads pages' tags, each page's in its own order, so a page
// with no picture can carry its tag's picture (entities.StandInOf).
type StandInSource interface {
	GetEntityTagsBatch(ctx context.Context, entityIDs []string, includeDmOnly bool) (map[string][]entities.EntityTagInfo, error)
}

// SetStandInSource wires stand-in pictures into page answers. Unset, pages
// carry no stand-in.
func (h *APIHandler) SetStandInSource(s StandInSource) { h.standIns = s }

// fillStandIns sets the stand-in on each page without a picture of its own,
// from the tags this caller may see: a dm_only tag's picture reaches only
// callers who see dm_only tags. A failed read leaves the pages without one.
func (h *APIHandler) fillStandIns(ctx context.Context, role int, pages ...*entities.Entity) {
	if h.standIns == nil {
		return
	}
	var ids []string
	for _, p := range pages {
		if p != nil && !p.HasPicture() {
			ids = append(ids, p.ID)
		}
	}
	if len(ids) == 0 {
		return
	}
	byPage, err := h.standIns.GetEntityTagsBatch(ctx, ids, role >= int(campaigns.RoleOwner))
	if err != nil {
		slog.Warn("api: reading tags for stand-in pictures", slog.Any("error", err))
		return
	}
	for _, p := range pages {
		if p != nil && !p.HasPicture() {
			p.StandIn = entities.StandInOf(byPage[p.ID])
		}
	}
}
