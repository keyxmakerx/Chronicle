package maps

import (
	"context"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/patch"
)

// partyRepo holds one map whose danger kind is recoloured, and optionally a
// party pin already on it.
func partyRepo(withParty bool) *mockMapRepo {
	party := "party"
	return &mockMapRepo{
		getMapFn: func(_ context.Context, id string) (*Map, error) {
			return &Map{ID: id, CampaignID: "c1", Display: &DisplaySettings{Kinds: map[string]KindDisplay{"danger": {Color: "#101010"}}}}, nil
		},
		getMarkerFn: func(_ context.Context, id string) (*Marker, error) {
			return &Marker{ID: id, MapID: "map-1", Name: "Pin", Visibility: "everyone"}, nil
		},
		listMarkersFn: func(_ context.Context, _ string, _ int) ([]Marker, error) {
			if !withParty {
				return nil, nil
			}
			return []Marker{{ID: "p1", MapID: "map-1", Name: "Us", PinCategory: &party}}, nil
		},
	}
}

func TestCreateMarker_KindBringsItsIconAndColour(t *testing.T) {
	cases := []struct {
		name, kind, icon, color string
		wantIcon, wantColor     string
	}{
		{"a city with nothing else is a dark castle", "city", "", "", "fa-chess-rook", "#334155"},
		{"the map's own kind colour wins", "danger", "", "", "fa-skull", "#101010"},
		{"an icon and colour the caller sent are kept", "town", "fa-anchor", "#123456", "fa-anchor", "#123456"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			k := tc.kind
			mk, err := newTestMapService(partyRepo(false)).CreateMarker(context.Background(), CreateMarkerInput{
				MapID: "map-1", Name: "Pin", X: 1, Y: 1, PinCategory: &k, Icon: tc.icon, Color: tc.color,
			})
			if err != nil {
				t.Fatal(err)
			}
			if mk.Icon != tc.wantIcon || mk.Color != tc.wantColor {
				t.Errorf("got %s %s, want %s %s", mk.Icon, mk.Color, tc.wantIcon, tc.wantColor)
			}
		})
	}
}

func TestPartyPin_OnePerMap(t *testing.T) {
	party := "party"
	ctx := context.Background()
	if _, err := newTestMapService(partyRepo(false)).CreateMarker(ctx, CreateMarkerInput{MapID: "map-1", Name: "Us", PinCategory: &party}); err != nil {
		t.Errorf("first party pin refused: %v", err)
	}
	_, err := newTestMapService(partyRepo(true)).CreateMarker(ctx, CreateMarkerInput{MapID: "map-1", Name: "Us again", PinCategory: &party})
	assertAppError(t, err, 422)

	err = newTestMapService(partyRepo(true)).UpdateMarker(ctx, "other", UpdateMarkerInput{PinCategory: patch.Of("party")}, true)
	assertAppError(t, err, 422)
	// The party pin itself can be saved as the party again (Foundry echoes it).
	if err := newTestMapService(partyRepo(true)).UpdateMarker(ctx, "p1", UpdateMarkerInput{PinCategory: patch.Of("party")}, true); err != nil {
		t.Errorf("saving the party pin again was refused: %v", err)
	}
}

func TestPinCategories_MatchKindDefaults(t *testing.T) {
	for _, k := range KindDefaults {
		if _, ok := pinCategories[k.ID]; !ok {
			t.Errorf("kind %q is not an accepted pin_category", k.ID)
		}
		if !IsValidMarkerIcon(k.Icon) {
			t.Errorf("kind %q icon %q is not in the shared icon catalog", k.ID, k.Icon)
		}
	}
	if len(pinCategories) != len(KindDefaults) {
		t.Errorf("pin categories %d != kinds %d", len(pinCategories), len(KindDefaults))
	}
}
