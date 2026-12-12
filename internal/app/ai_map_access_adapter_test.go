package app

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/maps"
)

// Pins that the draw rule is written alone: the other groups the map holds
// survive the settings merge, and a map of another campaign is refused.
func TestAIMapAccessAdapter_SetDrawWhoKeepsTheRest(t *testing.T) {
	stored, err := maps.MergeDisplaySettings(nil, json.RawMessage(`{"grid":{"type":"hex","size":115,"strength":45},"hexes":{"art":"real"}}`))
	if err != nil {
		t.Fatal(err)
	}
	ms := &hexMapsStub{stored: &maps.Map{ID: "m", CampaignID: "camp", Name: "Imix", Display: stored}}
	ad := aiMapAccessAdapter{maps: ms}
	if err := ad.SetDrawWho(context.Background(), "camp", "m", "owners"); err != nil {
		t.Fatal(err)
	}
	if ms.updated.Name != "Imix" || ms.updated.Description.Present() || ms.updated.ImageID.Present() {
		t.Errorf("update %+v: only the display settings may be named", ms.updated)
	}
	raw, _ := ms.updated.DisplaySettings.Get()
	next, err := maps.MergeDisplaySettings(stored, raw)
	if err != nil {
		t.Fatal(err)
	}
	m := &maps.Map{Display: next}
	if m.DrawWho() != maps.DrawWhoOwners || m.HexArt() != "real" || maps.ResolveDisplay(m, "").GridStrength != 45 {
		t.Errorf("draw %q art %q: only who draws may change", m.DrawWho(), m.HexArt())
	}
	if who, err := ad.DrawWho(context.Background(), "camp", "m"); err != nil || who != maps.DrawWhoScribes {
		t.Errorf("DrawWho = %q, %v (the stub's map is stored with no rule)", who, err)
	}
	if _, err := ad.DrawWho(context.Background(), "other", "m"); err == nil {
		t.Error("read a map of another campaign")
	}
	ms.updated = nil
	if err := ad.SetDrawWho(context.Background(), "other", "m", "owners"); err == nil || ms.updated != nil {
		t.Error("wrote a map of another campaign")
	}
}
