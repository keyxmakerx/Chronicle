package app

import (
	"context"
	"slices"

	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/syncapi"
	"github.com/keyxmakerx/chronicle/internal/systems"
)

// buildPagesAdapter tells the monster maker's routes which categories hold
// stat blocks and which fields a stat block has, from the campaign's game
// system. The categories are the ones the Fight tab draws stat blocks for.
type buildPagesAdapter struct {
	pages *encountersPageAdapter
}

func (a *buildPagesAdapter) BuildTypes(ctx context.Context, campaignID string) (syncapi.BuildTypes, error) {
	types, err := a.pages.svc.GetEntityTypes(ctx, campaignID)
	if err != nil {
		return syncapi.BuildTypes{}, err
	}
	npcs, err := a.pages.lists.NPCTypeIDs(ctx, campaignID)
	if err != nil {
		return syncapi.BuildTypes{}, err
	}
	out := syncapi.BuildTypes{Creatures: entities.CreatureTypeIDs(types)}
	out.StatBlocks = out.Creatures
	for _, b := range a.pages.statBlocks(ctx, campaignID, out.Creatures, npcs) {
		out.StatBlocks = unionIDs(out.StatBlocks, b.TypeIDs)
	}
	return out, nil
}

func (a *buildPagesAdapter) StatBlockFields(ctx context.Context, campaignID string) map[string]bool {
	out := map[string]bool{}
	s := a.pages.sys.EnabledSystem(ctx, campaignID)
	if s == nil || s.Info() == nil {
		return out
	}
	for _, p := range s.Info().EntityPresets {
		if p.Category != systems.EntityPanelAppliesCreature {
			continue
		}
		for _, f := range p.Fields {
			if !slices.Contains(p.FoundryPullFields, f.Key) {
				out[f.Key] = true
			}
		}
	}
	return out
}
