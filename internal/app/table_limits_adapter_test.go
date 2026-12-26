package app

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/foundry_vtt"
	ws "github.com/keyxmakerx/chronicle/internal/websocket"
)

// TestTablePauseReachesTheDMTeamOnly runs the message through the hub's own
// gate, and checks that what is sent says nothing but that it happened.
func TestTablePauseReachesTheDMTeamOnly(t *testing.T) {
	bus := &rollsBus{}
	(&tablePausePublisher{bus: bus}).PauseChanged("c1")
	if len(bus.msgs) != 1 {
		t.Fatalf("msgs = %+v", bus.msgs)
	}
	m := bus.msgs[0]
	for _, tt := range []struct {
		name string
		c    *ws.Client
		want bool
	}{
		{"owner", &ws.Client{Role: permissions.RoleOwner, Source: "browser"}, true},
		{"co-DM", &ws.Client{Role: permissions.RolePlayer, IsDmGranted: true, Source: "browser"}, true},
		{"scribe", &ws.Client{Role: permissions.RoleScribe, Source: "browser"}, false},
		{"player", &ws.Client{Role: permissions.RolePlayer, Source: "browser"}, false},
		{"the owner's Foundry", &ws.Client{Role: permissions.RoleOwner, Source: foundry_vtt.ModuleSource}, false},
	} {
		if got := m.DeliversTo(tt.c); got != tt.want {
			t.Errorf("%s receives = %v, want %v", tt.name, got, tt.want)
		}
	}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	for k, v := range out {
		if v != nil && !strings.Contains("type campaignId requiresDm timestamp", k) {
			t.Errorf("the message carries %s = %v", k, v)
		}
	}
}
