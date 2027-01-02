package app

import (
	"reflect"
	"testing"

	ws "github.com/keyxmakerx/chronicle/internal/websocket"
)

// A bell row is one person's own, so the ring reaches their browser tabs and
// nobody else's, a Director's included, and says nothing but the row's id.
func TestBellRingerAudience(t *testing.T) {
	bus := &cutsceneBus{}
	(&bellRinger{bus: bus}).RingBell("camp-1", "ana", "n-1")
	if len(bus.got) != 1 {
		t.Fatalf("published %d messages, want 1", len(bus.got))
	}
	m := bus.got[0]
	if m.Type != ws.MsgBellRang || m.CampaignID != "camp-1" || m.ResourceID != "n-1" {
		t.Errorf("message = %s %s %s", m.Type, m.CampaignID, m.ResourceID)
	}
	if !reflect.DeepEqual(m.AllowedUsers, []string{"ana"}) || !m.StrictAudience || m.Public || !reflect.DeepEqual(m.Sources, []string{ws.BrowserSource}) {
		t.Errorf("audience allowed=%v strict=%v public=%v sources=%v", m.AllowedUsers, m.StrictAudience, m.Public, m.Sources)
	}
	if len(m.Payload) != 0 && string(m.Payload) != "null" {
		t.Errorf("payload = %s, want none", m.Payload)
	}
	// No bus yet, or nobody to tell: nothing is sent.
	(&bellRinger{}).RingBell("camp-1", "ana", "n-2")
	(&bellRinger{bus: bus}).RingBell("camp-1", "", "n-3")
	if len(bus.got) != 1 {
		t.Errorf("published %d messages, want still 1", len(bus.got))
	}
}
