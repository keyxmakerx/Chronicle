package syncapi

import (
	"context"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// fakeStandIns answers with a public tag picture and, for callers who see
// dm_only tags, a Director-only one ahead of it.
type fakeStandIns struct{ askedDm []bool }

func (f *fakeStandIns) GetEntityTagsBatch(_ context.Context, ids []string, dm bool) (map[string][]entities.EntityTagInfo, error) {
	f.askedDm = append(f.askedDm, dm)
	out := map[string][]entities.EntityTagInfo{}
	for _, id := range ids {
		var list []entities.EntityTagInfo
		if dm {
			list = append(list, entities.EntityTagInfo{Name: "Secret cult", ImagePath: "dm-pic"})
		}
		out[id] = append(list, entities.EntityTagInfo{Name: "Townsfolk", ImagePath: "folk-pic"})
	}
	return out, nil
}

func TestFillStandIns(t *testing.T) {
	own := "own-pic"
	tests := []struct {
		name string
		role int
		page entities.Entity
		want string // "" = no stand-in
	}{
		{"a player gets the public tag's picture", int(campaigns.RolePlayer), entities.Entity{ID: "e1"}, "folk-pic"},
		{"the Director gets the first tag's, Director-only included", int(campaigns.RoleOwner), entities.Entity{ID: "e1"}, "dm-pic"},
		{"a page with its own picture gets none", int(campaigns.RoleOwner), entities.Entity{ID: "e1", ImagePath: &own}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := &APIHandler{}
			h.SetStandInSource(&fakeStandIns{})
			p := tt.page
			h.fillStandIns(context.Background(), tt.role, &p)
			got := ""
			if p.StandIn != nil {
				got = p.StandIn.ImagePath
			}
			if got != tt.want {
				t.Errorf("stand-in = %q, want %q", got, tt.want)
			}
		})
	}
	// Unwired, nothing happens.
	p := entities.Entity{ID: "e1"}
	(&APIHandler{}).fillStandIns(context.Background(), int(campaigns.RoleOwner), &p)
	if p.StandIn != nil {
		t.Error("an unwired handler must not set a stand-in")
	}
}
