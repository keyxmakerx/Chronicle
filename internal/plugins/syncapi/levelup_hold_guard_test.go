package syncapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

type stubGuard struct {
	held map[string]string
	side string
}

func (g *stubGuard) GuardKeys(_ context.Context, _ *entities.Entity, side string, patch map[string]any) (map[string]string, error) {
	g.side = side
	out := map[string]string{}
	for k := range g.held {
		if _, ok := patch[k]; ok {
			out[k] = g.held[k]
		}
	}
	return out, nil
}

// While Chronicle holds a hero's level-up, Foundry's class and level are held
// and reported; the rest of the same write is stored.
func TestUpdateEntityFields_LevelUpHoldHoldsClassAndLevel(t *testing.T) {
	roles := map[string]campaigns.Role{"u-1": campaigns.RoleOwner}
	ents := &actingEntitySvc{}
	h := NewAPIHandler(&stubSyncSvcForRole{}, ents, actingCampaignSvc{roles: roles}, nil)
	g := &stubGuard{held: map[string]string{"level": entities.LevelUpHeldReason, "class": entities.LevelUpHeldReason}}
	h.SetLevelUpGuard(g)
	c, rec := gateContext(http.MethodPut, `{"fields_data":{"level":5,"class":"Censor","stamina":40}}`)
	if err := h.UpdateEntityFields(c); err != nil {
		t.Fatalf("write refused: %v", err)
	}
	if g.side != entities.LeaseFoundry {
		t.Fatalf("the sync API writes as Foundry, got %q", g.side)
	}
	if len(ents.merges) != 1 || len(ents.merges[0]) != 1 || ents.merges[0]["stamina"] == nil {
		t.Fatalf("only stamina should be stored, got %v", ents.merges)
	}
	var resp struct {
		Held []struct{ Key string } `json:"held"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || len(resp.Held) != 2 {
		t.Fatalf("held keys should be reported, got %s (%v)", rec.Body.String(), err)
	}
}

// A write that is only class and level, all held, stores nothing.
func TestUpdateEntityFields_LevelUpHoldAllHeldStoresNothing(t *testing.T) {
	roles := map[string]campaigns.Role{"u-1": campaigns.RoleOwner}
	ents := &actingEntitySvc{}
	h := NewAPIHandler(&stubSyncSvcForRole{}, ents, actingCampaignSvc{roles: roles}, nil)
	h.SetLevelUpGuard(&stubGuard{held: map[string]string{"level": entities.LevelUpHeldReason}})
	c, _ := gateContext(http.MethodPut, `{"fields_data":{"level":5}}`)
	if err := h.UpdateEntityFields(c); err != nil {
		t.Fatalf("write refused: %v", err)
	}
	if len(ents.merges) != 0 {
		t.Fatalf("nothing should be stored, got %v", ents.merges)
	}
}
