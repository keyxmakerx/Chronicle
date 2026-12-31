package syncapi

import (
	"context"
	"net/http"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	ws "github.com/keyxmakerx/chronicle/internal/websocket"
)

type fakeLayers struct {
	gotCampaign, gotEntity, gotUser string
	gotRole                         int
	err                             error
}

func (f *fakeLayers) PageLayers(_ context.Context, campaignID, entityID, userID string, role int) (any, error) {
	f.gotCampaign, f.gotEntity, f.gotUser, f.gotRole = campaignID, entityID, userID, role
	if f.err != nil {
		return nil, f.err
	}
	return map[string]any{"layers": []any{}, "canEdit": true}, nil
}

func TestLayersAPI_NotWiredIs404(t *testing.T) {
	h := NewAPIHandler(nil, nil, &dmScreenRoleCampaigns{role: campaigns.RoleOwner}, nil)
	c, _ := dmScreenContext(http.MethodGet, "", 42, "entityID", "hero-1")
	if got := dmStatusOf(t, h.GetEntityLayers(c)); got != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", got)
	}
}

// The reader decides who sees the page, so the handler must pass the page
// and the caller's real role, and hand back the reader's refusal unchanged.
func TestLayersAPI_PassesPageAndRole(t *testing.T) {
	cases := []struct {
		name   string
		keyID  int
		member campaigns.Role
		want   int
	}{
		{"bearer key", 42, campaigns.RoleOwner, 3},
		{"session player", synthKeySessionID, campaigns.RolePlayer, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeLayers{}
			h := NewAPIHandler(nil, nil, &dmScreenRoleCampaigns{role: tc.member}, nil)
			h.SetLayersReader(f)
			c, rec := dmScreenContext(http.MethodGet, "", tc.keyID, "entityID", "hero-1")
			if err := h.GetEntityLayers(c); err != nil {
				t.Fatal(err)
			}
			if rec.Code != http.StatusOK || f.gotEntity != "hero-1" || f.gotCampaign != "camp-1" || f.gotUser != "user-1" || f.gotRole != tc.want {
				t.Fatalf("code %d entity %q campaign %q user %q role %d", rec.Code, f.gotEntity, f.gotCampaign, f.gotUser, f.gotRole)
			}
		})
	}
	f := &fakeLayers{err: apperror.NewNotFound("page not found")}
	h := NewAPIHandler(nil, nil, &dmScreenRoleCampaigns{role: campaigns.RoleOwner}, nil)
	h.SetLayersReader(f)
	c, _ := dmScreenContext(http.MethodGet, "", 42, "entityID", "hidden")
	if got := dmStatusOf(t, h.GetEntityLayers(c)); got != http.StatusNotFound {
		t.Fatalf("hidden page status = %d, want 404", got)
	}
}

// A reconnecting module re-reads only the heroes whose layers changed, so
// the change must be in the feed, and must not collide with map layers.
func TestClassifyChange_HeroLayers(t *testing.T) {
	rt, op, ok := classifyChange(ws.MsgHeroLayersChanged)
	if rt != "hero_layers" || op != "updated" || !ok {
		t.Fatalf("hero_layers.changed = %q %q %v", rt, op, ok)
	}
	if rt, _, _ := classifyChange(ws.MsgLayerCreated); rt != "layer" {
		t.Fatalf("map layer classified as %q", rt)
	}
}

// A creature page's "Add to Foundry" must reach a world that was closed, so
// the request is a feed row the module replays on connect.
func TestClassifyChange_CreatureAdd(t *testing.T) {
	rt, op, ok := classifyChange(ws.MsgCreatureAddRequested)
	if rt != "creature_add" || op != "created" || !ok {
		t.Fatalf("creature_add.requested = %q %q %v", rt, op, ok)
	}
}

// A ringing bell is one person's own and carries nothing to replay.
func TestClassifyChange_BellRangIsNotRecorded(t *testing.T) {
	if rt, op, ok := classifyChange(ws.MsgBellRang); ok {
		t.Errorf("bell recorded as %s %s", rt, op)
	}
}

// A ready level-up is private to its player, so it never enters the change
// feed a Foundry module reads: its type must stay outside every suffix the
// feed records.
func TestClassifyChange_LevelUpReadyIsNotRecorded(t *testing.T) {
	if rt, op, ok := classifyChange(ws.MsgLevelUpReady); ok {
		t.Errorf("level-up ready recorded as %s %s", rt, op)
	}
}
