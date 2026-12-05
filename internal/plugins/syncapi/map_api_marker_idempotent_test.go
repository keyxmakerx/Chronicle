package syncapi

import (
	"context"
	"net/http"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/maps"
)

// stubMapSvcWithMarkers is the linked-map stub plus a fixed marker list.
type stubMapSvcWithMarkers struct {
	stubMapSvcLinkedMap
	markers []maps.Marker
}

func (s *stubMapSvcWithMarkers) ListMarkers(context.Context, string, string, int, string) ([]maps.Marker, error) {
	return s.markers, nil
}

// A create that names a Foundry id the map already holds returns that marker
// and makes no second one; a new Foundry id, or none, creates as before.
func TestMapAPIHandler_CreateMarker_FoundryIDIsIdempotent(t *testing.T) {
	held := "foundry-pin:abc"
	cases := []struct {
		name       string
		body       string
		wantCreate bool
		wantStatus int
	}{
		{"same Foundry id returns the existing marker", `{"name":"Pin","x":1,"y":1,"foundry_id":"foundry-pin:abc"}`, false, http.StatusOK},
		{"new Foundry id creates", `{"name":"Pin","x":1,"y":1,"foundry_id":"foundry-pin:new"}`, true, http.StatusCreated},
		{"no Foundry id creates", `{"name":"Pin","x":1,"y":1}`, true, http.StatusCreated},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &stubMapSvcWithMarkers{markers: []maps.Marker{{ID: "mk-old", MapID: "map-1", FoundryID: &held}}}
			h := NewMapAPIHandler(nil, svc, &stubDrawingSvcOwnerGate{}, &stubCampaignSvcOwnerGate{role: campaigns.RoleOwner})
			c := linkedMapContext(http.MethodPost, tc.body)
			if err := h.CreateMarker(c); err != nil {
				t.Fatalf("CreateMarker: %v", err)
			}
			if got := svc.created != nil; got != tc.wantCreate {
				t.Errorf("created = %v, want %v", got, tc.wantCreate)
			}
			if got := c.Response().(*echo.Response).Status; got != tc.wantStatus {
				t.Errorf("status = %d, want %d", got, tc.wantStatus)
			}
		})
	}
}
