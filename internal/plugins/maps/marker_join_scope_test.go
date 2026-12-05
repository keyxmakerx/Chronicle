package maps

import (
	"context"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// The display join must stay inside the pin's own campaign: no DB-free test can
// run the query, so this pins the predicate in the shared JOIN text.
func TestMarkerJoins_EntityJoinScopedToCampaign(t *testing.T) {
	if !strings.Contains(markerJoins, "ent.campaign_id = src.campaign_id") {
		t.Fatalf("markerJoins must scope the entity join to the map's campaign:\n%s", markerJoins)
	}
}

// The by-id read and the list share one link rule: a page the viewer may not
// see loses its id and name, a visible one keeps them, a Director sees all.
func TestBlankHiddenMarkerLinks(t *testing.T) {
	hidden, seen := "ent-hidden", "ent-seen"
	for _, tt := range []struct {
		name     string
		role     int
		gate     bool
		wantHide bool // hidden page's link cleared
	}{
		{"player", permissions.RolePlayer, true, true},
		{"public visitor", permissions.RoleNone, true, true},
		{"no gate wired fails closed", permissions.RolePlayer, false, true},
		{"owner", permissions.RoleOwner, true, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			svc := newTestMapService(&mockMapRepo{}).(*mapService)
			if tt.gate {
				svc.SetEntityVisibilityGate(&fakeEntityVisibilityGate{viewable: map[string]bool{seen: true}})
			}
			in := []Marker{
				{ID: "a", MapID: "map-1", EntityID: &hidden, EntityName: "Secret Page", EntityIcon: "fa-x"},
				{ID: "b", MapID: "map-1", EntityID: &seen, EntityName: "Open Page"},
			}
			out, err := svc.BlankHiddenMarkerLinks(context.Background(), "camp-1", in, tt.role, "u1")
			if err != nil {
				t.Fatal(err)
			}
			cleared := out[0].EntityID == nil && out[0].EntityName == "" && out[0].EntityIcon == ""
			if cleared != tt.wantHide {
				t.Errorf("hidden page cleared = %v, want %v", cleared, tt.wantHide)
			}
			if tt.gate && out[1].EntityID == nil {
				t.Error("a visible page lost its link")
			}
		})
	}
}
