package maps

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/patch"
)

// The gathered layout is the default and is not stored; saving a layout keeps
// the rest of the hexes group.
func TestMapService_SetHexLand(t *testing.T) {
	kept := &HexesDisplay{PartyWho: PartyWhoOwners, Art: HexArtRealistic}
	tests := []struct {
		name    string
		current *HexesDisplay
		land    string
		wantErr bool
		want    *DisplaySettings
	}{
		{"scattered onto no settings", nil, HexLandScattered, false, &DisplaySettings{Hexes: &HexesDisplay{Land: HexLandScattered}}},
		{"keeps the party rule and the art", kept, HexLandScattered, false,
			&DisplaySettings{Hexes: &HexesDisplay{PartyWho: PartyWhoOwners, Art: HexArtRealistic, Land: HexLandScattered}}},
		{"the default is not stored", &HexesDisplay{Land: HexLandScattered}, HexLandGathered, false, nil},
		{"an unknown layout is refused", nil, "striped", true, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var saved *Map
			repo := &mockMapRepo{
				getMapFn: func(context.Context, string) (*Map, error) {
					m := &Map{ID: "map-1"}
					if tc.current != nil {
						h := *tc.current
						m.Display = &DisplaySettings{Hexes: &h}
					}
					return m, nil
				},
				updateMapFn: func(_ context.Context, m *Map) error { saved = m; return nil },
			}
			err := NewMapService(repo).(*mapService).SetHexLand(context.Background(), "map-1", tc.land)
			if tc.wantErr {
				if err == nil || saved != nil {
					t.Fatalf("want an error and no save, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			got, _ := json.Marshal(saved.Display)
			want, _ := json.Marshal(tc.want)
			if string(got) != string(want) || saved.HexLand() != tc.land {
				t.Errorf("saved %s (reads %q), want %s", got, saved.HexLand(), want)
			}
		})
	}
}

func TestUpdateLayer_Land(t *testing.T) {
	tests := []struct {
		name    string
		actor   HexActor
		land    patch.Field[string]
		wantErr bool
		want    string
	}{
		{"a DM scatters the land", actorDM, patch.Of(HexLandScattered), false, HexLandScattered},
		{"null restores the default", actorDM, patch.Null[string](), false, HexLandGathered},
		{"an unknown layout is refused", actorDM, patch.Of("striped"), true, ""},
		{"a scribe may not", actorScribe, patch.Of(HexLandScattered), true, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, _, _, _ := artFixture("")
			writes := []string{}
			svc.SetLandWriter(func(_ context.Context, _, land string) error { writes = append(writes, land); return nil })
			res, err := svc.UpdateLayer(context.Background(), "camp-1", "map-1", tc.actor, UpdateHexLayerInput{Land: tc.land})
			if tc.wantErr {
				if err == nil || len(writes) != 0 {
					t.Fatalf("want an error and no write, got %v, writes %v", err, writes)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(writes) != 1 || writes[0] != tc.want || res.Land != tc.want {
				t.Errorf("writes = %v, result %q; want one write of %q", writes, res.Land, tc.want)
			}
		})
	}
}
