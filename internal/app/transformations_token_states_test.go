package app

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/transformations"
)

// fakeLayersSvc answers ListForPage like the service: the layers a viewer
// may see, oldest first. Layers it marks hiddenFromPlayers are left out for
// any viewer below Owner visibility, the way a hidden layer would be.
type fakeLayersSvc struct {
	transformations.Service
	layers []transformations.Layer
	hidden map[string]bool
	err    error
	seen   transformations.Viewer
}

func (f *fakeLayersSvc) ListForPage(_ context.Context, _, _ string, v transformations.Viewer) (*transformations.PageLayers, error) {
	f.seen = v
	if f.err != nil {
		return nil, f.err
	}
	out := &transformations.PageLayers{}
	for _, l := range f.layers {
		if f.hidden[l.Name] && !v.IsDM() {
			continue
		}
		out.Layers = append(out.Layers, l)
	}
	return out, nil
}

type layerAddons struct {
	on  bool
	err error
}

func (f layerAddons) IsEnabledForCampaign(context.Context, string, string) (bool, error) { return f.on, f.err }

// The states a token may follow are the layers the owner is shown read as a
// plain player, newest first; a layer only the Director sees never counts,
// even when the page's owner is the Director.
func TestTransformationsTokenStates(t *testing.T) {
	layers := []transformations.Layer{{Name: "Wolf Form"}, {Name: "Curse of the Beast"}, {Name: "Risen", Source: "drawsteel:revenant"}}
	tests := []struct {
		name   string
		svc    *fakeLayersSvc
		addons layerAddons
		want   []string
	}{
		{"every layer, newest first", &fakeLayersSvc{layers: layers}, layerAddons{on: true}, []string{"drawsteel:revenant", "name:curse of the beast", "name:wolf form"}},
		{"a hidden layer is left out", &fakeLayersSvc{layers: layers, hidden: map[string]bool{"Curse of the Beast": true}}, layerAddons{on: true}, []string{"drawsteel:revenant", "name:wolf form"}},
		{"the owner cannot see the page", &fakeLayersSvc{err: errors.New("not found")}, layerAddons{on: true}, nil},
		{"the add-on is off", &fakeLayersSvc{layers: layers}, layerAddons{on: false}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := &transformationsTokenStates{svc: tt.svc, addons: tt.addons}
			got, _ := a.VisibleTokenStates(context.Background(), "c1", "e1", "owner-1")
			if len(got) == 0 && len(tt.want) == 0 {
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
			if tt.svc.seen.UserID != "owner-1" || tt.svc.seen.VisibilityRole != permissions.RolePlayer {
				t.Errorf("read as %+v, want the owner as a plain player", tt.svc.seen)
			}
		})
	}
}
