package app

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/plugins/rolltables"
	"github.com/keyxmakerx/chronicle/internal/plugins/syncapi"
	"github.com/keyxmakerx/chronicle/internal/plugins/trackers"
	ws "github.com/keyxmakerx/chronicle/internal/websocket"
)

type trackersCaptureBus struct {
	mu   sync.Mutex
	msgs []*ws.Message
}

func (b *trackersCaptureBus) Publish(m *ws.Message) { b.mu.Lock(); b.msgs = append(b.msgs, m); b.mu.Unlock() }
func (b *trackersCaptureBus) count() int            { b.mu.Lock(); defer b.mu.Unlock(); return len(b.msgs) }

// A burst of changes on one campaign is one event, it carries only the
// campaign id, and only Directors' sockets get it.
func TestTrackersLiveCoalescesAndCarriesNoData(t *testing.T) {
	bus := &trackersCaptureBus{}
	l := newTrackersLive(bus)
	l.delay = 20 * time.Millisecond
	for i := 0; i < 5; i++ {
		l.TrackersChanged("c1")
	}
	l.TrackersChanged("c2")
	l.TrackersChanged("")
	time.Sleep(150 * time.Millisecond)
	if bus.count() != 2 {
		t.Fatalf("published %d, want 2 (one per campaign)", bus.count())
	}
	m := bus.msgs[0]
	if m.Type != ws.MsgTrackersChanged || !m.RequiresDM {
		t.Errorf("message = %+v", m)
	}
	var p map[string]string
	if err := json.Unmarshal(m.Payload, &p); err != nil || len(p) != 1 || p["campaignId"] != m.CampaignID {
		t.Errorf("payload = %s", m.Payload)
	}
	// A change after the first event publishes again.
	l.TrackersChanged("c1")
	time.Sleep(100 * time.Millisecond)
	if bus.count() != 3 {
		t.Errorf("published %d, want 3", bus.count())
	}
}

type countObserver struct{ got []string }

func (o *countObserver) TrackersChanged(id string) { o.got = append(o.got, id) }

func TestTrackerObserversFanOut(t *testing.T) {
	a, b := &countObserver{}, &countObserver{}
	trackerObservers{a, b}.TrackersChanged("c1")
	if len(a.got) != 1 || len(b.got) != 1 {
		t.Fatalf("a=%v b=%v", a.got, b.got)
	}
}

type tablesStub struct {
	rolltables.Service
	doc rolltables.Document
}

func (s tablesStub) Get(context.Context, string) (rolltables.Document, error) { return s.doc, nil }

func TestSyncRollTablesAdapter(t *testing.T) {
	a := &syncRollTablesAdapter{
		svc: tablesStub{doc: rolltables.Document{Tables: []rolltables.Table{{ID: "t1", Name: "Omens", Entries: []rolltables.Entry{{Name: "Crow", Brief: "x", Weight: 1}}}}}},
		src: func() float64 { return 0 },
	}
	list, err := a.List(context.Background(), "c1")
	if err != nil {
		t.Fatal(err)
	}
	if s := list.([]rolltables.TableSummary); len(s) != 1 || s[0].Lines != 1 {
		t.Errorf("list = %+v", s)
	}
	out, err := a.Roll(context.Background(), "c1", "t1")
	if err != nil || out.(rolltables.RollResult).Entry.Name != "Crow" {
		t.Errorf("roll = %+v, %v", out, err)
	}
}

type boardStub struct {
	trackers.Service
	got trackers.Viewer
}

func (s *boardStub) Board(_ context.Context, _ string, v trackers.Viewer) ([]trackers.BoardPage, error) {
	s.got = v
	return []trackers.BoardPage{{}}, nil
}

func TestSyncTrackersBoardAdapter(t *testing.T) {
	a := &syncTrackersBoardAdapter{}
	if _, _, err := a.Board(context.Background(), "c1", syncapi.BoardViewer{}); err == nil {
		t.Fatal("an unattached adapter must read as not found")
	}
	stub := &boardStub{}
	a.attach(stub)
	_, total, err := a.Board(context.Background(), "c1", syncapi.BoardViewer{UserID: "jo", MemberRole: 1, VisibilityRole: 3, Director: false})
	if err != nil || total != 1 {
		t.Fatalf("total %d, err %v", total, err)
	}
	if want := (trackers.Viewer{UserID: "jo", MemberRole: 1, VisibilityRole: 3}); stub.got != want {
		t.Errorf("viewer = %+v, want %+v", stub.got, want)
	}
}
