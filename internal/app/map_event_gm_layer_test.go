package app

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/maps"
)

// fixedLayerLookup answers whether a layer id is a Director layer.
type fixedLayerLookup struct {
	gm  map[string]bool
	err error
}

func (f fixedLayerLookup) IsOnGMLayer(_ context.Context, _ string, id *string) (bool, error) {
	if id == nil {
		return false, nil
	}
	return f.gm[*id], f.err
}

// What sits on a Director layer, and the layer itself, reaches DM-equivalent
// clients only; an unwired or failing lookup restricts.
func TestPublishEvents_GMLayerIsStaffOnly(t *testing.T) {
	gm := strPtr("gm1")
	plain := strPtr("l1")
	lookup := fixedLayerLookup{gm: map[string]bool{"gm1": true}}
	tests := []struct {
		name string
		a    *mapEventPublisherAdapter
		pub  func(*mapEventPublisherAdapter)
		want bool
	}{
		{"drawing on gm layer", &mapEventPublisherAdapter{layers: lookup},
			func(a *mapEventPublisherAdapter) {
				a.PublishDrawingEvent("created", "c", &maps.Drawing{ID: "d", Visibility: "everyone", LayerID: gm})
			}, true},
		{"drawing on ordinary layer", &mapEventPublisherAdapter{layers: lookup},
			func(a *mapEventPublisherAdapter) {
				a.PublishDrawingEvent("created", "c", &maps.Drawing{ID: "d", Visibility: "everyone", LayerID: plain})
			}, false},
		{"drawing, layer lookup unwired", &mapEventPublisherAdapter{},
			func(a *mapEventPublisherAdapter) {
				a.PublishDrawingEvent("created", "c", &maps.Drawing{ID: "d", Visibility: "everyone", LayerID: plain})
			}, true},
		{"drawing, layer lookup fails", &mapEventPublisherAdapter{layers: fixedLayerLookup{err: context.DeadlineExceeded}},
			func(a *mapEventPublisherAdapter) {
				a.PublishDrawingEvent("created", "c", &maps.Drawing{ID: "d", Visibility: "everyone", LayerID: plain})
			}, true},
		{"token on gm layer", &mapEventPublisherAdapter{layers: lookup},
			func(a *mapEventPublisherAdapter) {
				a.PublishTokenEvent("created", "c", &maps.Token{ID: "t", LayerID: gm})
			}, true},
		{"token under a shadow", &mapEventPublisherAdapter{layers: lookup, shadows: fixedShadowLookup{areas: []maps.ShadowArea{{MinX: 0, MinY: 0, MaxX: 50, MaxY: 50}}}, fog: fixedFogLookup{}},
			func(a *mapEventPublisherAdapter) {
				a.PublishTokenEvent("created", "c", &maps.Token{ID: "t", X: 10, Y: 10})
			}, true},
		{"token in the open", &mapEventPublisherAdapter{layers: lookup, shadows: fixedShadowLookup{}, fog: fixedFogLookup{}},
			func(a *mapEventPublisherAdapter) {
				a.PublishTokenEvent("created", "c", &maps.Token{ID: "t", X: 10, Y: 10})
			}, false},
		{"gm layer event", &mapEventPublisherAdapter{},
			func(a *mapEventPublisherAdapter) {
				a.PublishLayerEvent("created", "c", &maps.Layer{ID: "gm1", MapID: "m", LayerType: "gm", Name: "Secret"})
			}, true},
		{"ordinary layer event", &mapEventPublisherAdapter{},
			func(a *mapEventPublisherAdapter) {
				a.PublishLayerEvent("created", "c", &maps.Layer{ID: "l1", MapID: "m", LayerType: "drawing"})
			}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bus := &captureBus{}
			tt.a.bus = bus
			if tt.a.shadows == nil {
				tt.a.shadows, tt.a.fog = fixedShadowLookup{}, fixedFogLookup{}
			}
			tt.pub(tt.a)
			if bus.last == nil {
				t.Fatal("nothing published")
			}
			if bus.last.RequiresDM != tt.want {
				t.Errorf("RequiresDM = %v, want %v", bus.last.RequiresDM, tt.want)
			}
		})
	}
}

// A pin event for everyone carries no page link; a staff-only one keeps it.
func TestPublishMarkerEvent_PageLinkOnlyToStaffAudience(t *testing.T) {
	for _, tc := range []struct {
		name     string
		m        *maps.Marker
		wantLink bool
	}{
		{"everyone", &maps.Marker{ID: "m", Visibility: "everyone", EntityID: strPtr("e"), EntityName: "Secret Page", EntityIcon: "fa-x"}, false},
		{"dm_only", &maps.Marker{ID: "m", Visibility: "dm_only", EntityID: strPtr("e"), EntityName: "Secret Page", EntityIcon: "fa-x"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bus := &captureBus{}
			a := &mapEventPublisherAdapter{bus: bus, shadows: fixedShadowLookup{}, fog: fixedFogLookup{}}
			a.PublishMarkerEvent("updated", "c", tc.m)
			var got maps.Marker
			if err := json.Unmarshal(bus.last.Payload, &got); err != nil {
				t.Fatal(err)
			}
			has := got.EntityID != nil || got.EntityName != "" || got.EntityIcon != ""
			if has != tc.wantLink {
				t.Errorf("link fields present = %v, want %v", has, tc.wantLink)
			}
			if tc.m.EntityID == nil {
				t.Error("the caller's marker was modified")
			}
		})
	}
}
