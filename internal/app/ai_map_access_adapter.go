package app

import (
	"context"
	"encoding/json"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/records"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/maps"
)

// The map settings sit with the other map kinds, after them.
func init() {
	addAIKinds(71, func(d *aiDeps) []records.Kind {
		if d.Maps == nil || d.Campaigns == nil {
			return nil
		}
		return []records.Kind{records.MapAccessKind{Svc: aiMapAccessAdapter{maps: d.Maps, campaigns: d.Campaigns}}}
	})
}

// aiMapAccessAdapter changes a map's draw rule through the maps service's own
// settings save, the way the map settings dialog does.
type aiMapAccessAdapter struct {
	maps      maps.MapService
	campaigns campaigns.CampaignService
}

var _ records.MapAccessAPI = aiMapAccessAdapter{}

func (m aiMapAccessAdapter) IsOwner(ctx context.Context, campaignID, userID string) (bool, error) {
	return aiMenuAdapter{campaigns: m.campaigns}.IsOwner(ctx, campaignID, userID)
}

func (m aiMapAccessAdapter) ListMaps(ctx context.Context, campaignID string) ([]records.MapRef, error) {
	return aiMapsAdapter{m.maps}.ListMaps(ctx, campaignID)
}

// get reads a map and refuses one from another campaign, as the settings
// route's campaign check does.
func (m aiMapAccessAdapter) get(ctx context.Context, campaignID, mapID string) (*maps.Map, error) {
	mp, err := m.maps.GetMap(ctx, mapID)
	if err != nil {
		return nil, err
	}
	if mp.CampaignID != campaignID {
		return nil, apperror.NewNotFound("map not found")
	}
	return mp, nil
}

func (m aiMapAccessAdapter) DrawWho(ctx context.Context, campaignID, mapID string) (string, error) {
	mp, err := m.get(ctx, campaignID, mapID)
	if err != nil {
		return "", err
	}
	return mp.DrawWho(), nil
}

func (m aiMapAccessAdapter) SetDrawWho(ctx context.Context, campaignID, mapID, who string) error {
	mp, err := m.get(ctx, campaignID, mapID)
	if err != nil {
		return err
	}
	// Only the draw group is named, so the merge leaves every other group.
	raw, err := json.Marshal(map[string]any{"draw": map[string]string{"who": who}})
	if err != nil {
		return err
	}
	return m.maps.UpdateMap(ctx, mapID, maps.UpdateMapInput{Name: mp.Name, DisplaySettings: patch.Of(json.RawMessage(raw))})
}
