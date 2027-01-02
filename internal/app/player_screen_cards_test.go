package app

import (
	"slices"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/trackers"
	ws "github.com/keyxmakerx/chronicle/internal/websocket"
)

func TestPublishFightChangedAudiences(t *testing.T) {
	bus := &trackersCaptureBus{}
	publishFightChanged(bus, "c1")
	if len(bus.msgs) != 2 {
		t.Fatalf("messages = %d, want 2", len(bus.msgs))
	}
	tests := []struct {
		typ              ws.MessageType
		public, dmsAlone bool
	}{
		{ws.MsgFightChanged, false, true},
		{ws.MsgFightStale, true, false},
	}
	for i, tt := range tests {
		m := bus.msgs[i]
		if m.Type != tt.typ || m.Public != tt.public || m.RequiresDM != tt.dmsAlone {
			t.Errorf("message %d = %s public=%v dm=%v", i, m.Type, m.Public, m.RequiresDM)
		}
		if len(m.Payload) != 0 && string(m.Payload) != "null" {
			t.Errorf("%s carries %s", m.Type, m.Payload)
		}
		if m.ResourceID != "" || len(m.Sources) == 0 || m.Sources[0] != ws.BrowserSource || (!slices.Contains(m.Sources, ws.NotesAppSource) && tt.public) {
			t.Errorf("%s resource=%q sources=%v, want browser pages only", m.Type, m.ResourceID, m.Sources)
		}
	}
}

func TestPlayerTrackerLine(t *testing.T) {
	tests := []struct {
		name    string
		in      trackers.SharedTracker
		value   string
		percent int
		bounded bool
	}{
		{"steps count from one", trackers.SharedTracker{Shape: trackers.ShapeSteps, Count: 4, Value: 1, Max: 3, Bounded: true}, "2 of 4", 50, true},
		{"a clock measures against its top", trackers.SharedTracker{Shape: trackers.ShapeClock, Value: 2, Max: 6, Bounded: true}, "2 of 6", 33, true},
		{"a pull says its lead unsigned", trackers.SharedTracker{Shape: trackers.ShapePull, Value: -2, Min: -4, Max: 4, Bounded: true}, "2", 25, true},
		{"a count with no top", trackers.SharedTracker{Shape: trackers.ShapeCount, Value: 7}, "7", 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := playerTrackerLine(tt.in)
			if got.Value != tt.value || got.Percent != tt.percent || got.Bounded != tt.bounded {
				t.Errorf("got %+v", got)
			}
		})
	}
}
