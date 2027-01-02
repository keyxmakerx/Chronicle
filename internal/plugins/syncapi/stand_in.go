package syncapi

import (
	"context"
	"log/slog"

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
// from its public tags and fields only, whatever the key's role: Foundry writes the
// stand-in into actor and token pictures players can see, and Director-only
// content never goes into a saved Foundry document. A failed read leaves the
// pages without one.
func (h *APIHandler) fillStandIns(ctx context.Context, pages ...*entities.Entity) {
	if h.standIns == nil {
		return
	}
	var ids []string
	var bare []*entities.Entity
	campaignID := ""
	for _, p := range pages {
		if p != nil && !p.HasPicture() {
			ids = append(ids, p.ID)
			bare = append(bare, p)
			campaignID = p.CampaignID
		}
	}
	if len(ids) == 0 {
		return
	}
	byPage, err := h.standIns.GetEntityTagsBatch(ctx, ids, false)
	if err != nil {
		slog.Warn("api: reading tags for stand-in pictures", slog.Any("error", err))
		return
	}
	var kept entities.KeptParts
	// Types decide which pages get a drawn figure; without them pages still
	// get their tag pictures.
	typesByID := map[int]*entities.EntityType{}
	if h.entitySvc != nil {
		if types, terr := h.entitySvc.GetEntityTypes(ctx, campaignID); terr == nil {
			for i := range types {
				typesByID[types[i].ID] = &types[i]
			}
			kept = entities.KeptPartsOf(ctx, h.entitySvc, bare...)
		} else {
			slog.Warn("api: reading types for stand-in figures", slog.Any("error", terr))
		}
	}
	for _, p := range pages {
		if p != nil && !p.HasPicture() {
			p.StandIn = entities.StandInFor(p, typesByID[p.EntityTypeID], byPage[p.ID], kept, false)
		}
	}
}
