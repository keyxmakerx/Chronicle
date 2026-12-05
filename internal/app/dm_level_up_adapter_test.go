package app

import (
	"encoding/json"
	"reflect"
	"sort"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/dmscreen"
	ws "github.com/keyxmakerx/chronicle/internal/websocket"
)

// A ready level-up goes to one player's browser tabs and nobody else's, with
// four payload fields and no more. A Director's tab, another player's, or the
// Foundry module hearing it would tell the wrong person about someone's hero.
func TestLevelUpLivePublisherAudience(t *testing.T) {
	bus := &cutsceneBus{}
	p := &levelUpLivePublisher{bus: bus}
	p.Ready("camp-1", "ana", dmscreen.LevelUpReady{LevelUpID: "lu-1", HeroID: "h-1", To: 4, URL: "/campaigns/camp-1/level-ups/lu-1"})
	if len(bus.got) != 1 {
		t.Fatalf("published %d messages, want 1", len(bus.got))
	}
	m := bus.got[0]
	if m.Type != ws.MsgLevelUpReady || m.CampaignID != "camp-1" || m.ResourceID != "lu-1" {
		t.Fatalf("message = %s %s %s", m.Type, m.CampaignID, m.ResourceID)
	}
	if !reflect.DeepEqual(m.AllowedUsers, []string{"ana"}) || !m.StrictAudience || m.RequiresDM || !reflect.DeepEqual(m.Sources, []string{ws.BrowserSource}) {
		t.Errorf("audience allowed=%v strict=%v dm=%v sources=%v", m.AllowedUsers, m.StrictAudience, m.RequiresDM, m.Sources)
	}
	var payload map[string]any
	if err := json.Unmarshal(m.Payload, &payload); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for k := range payload {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if want := []string{"heroId", "levelUpId", "to", "url"}; !reflect.DeepEqual(keys, want) {
		t.Errorf("payload keys %v, want %v", keys, want)
	}

	// No bus yet, or no one to tell: nothing is sent and nothing panics.
	(&levelUpLivePublisher{}).Ready("camp-1", "ana", dmscreen.LevelUpReady{})
	none := &cutsceneBus{}
	(&levelUpLivePublisher{bus: none}).Ready("camp-1", "", dmscreen.LevelUpReady{LevelUpID: "lu-2"})
	if len(none.got) != 0 {
		t.Errorf("a message with no player was published: %+v", none.got)
	}
}
