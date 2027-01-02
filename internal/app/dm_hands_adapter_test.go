package app

import (
	"reflect"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/dmscreen"
	ws "github.com/keyxmakerx/chronicle/internal/websocket"
)

type handBus struct{ sent []*ws.Message }

func (b *handBus) Publish(m *ws.Message) { b.sent = append(b.sent, m) }

// A raised hand names one player, so it goes to that player, and to the DM
// team and the GM's module that every non-strict audience includes.
func TestHandLivePublisher_ToldToTheRightPeople(t *testing.T) {
	bus := &handBus{}
	p := &handLivePublisher{}
	p.HandChanged("c-1", dmscreen.HandChange{UserID: "ana", Up: true}) // before the bus exists
	p.bus = bus
	p.HandChanged("c-1", dmscreen.HandChange{Up: true})
	p.HandChanged("c-1", dmscreen.HandChange{UserID: "ana", Go: true})
	if len(bus.sent) != 1 {
		t.Fatalf("sent %d messages, want 1", len(bus.sent))
	}
	m := bus.sent[0]
	if m.Type != ws.MsgHandChanged || m.CampaignID != "c-1" || m.ResourceID != "ana" {
		t.Errorf("message %+v", m)
	}
	if !reflect.DeepEqual(m.AllowedUsers, []string{"ana"}) || m.StrictAudience {
		t.Errorf("audience %v strict %v", m.AllowedUsers, m.StrictAudience)
	}
}
