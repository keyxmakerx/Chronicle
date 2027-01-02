package app

// sync_trackers_rolltables.go gives the Foundry module's GM client the
// campaign's page trackers and rolling tables over the sync API, and tells it
// when a tracker changed. The sync handler has already checked the key is the
// owner's or a co-DM's; these adapters only translate, so syncapi never imports
// the trackers or rolltables plugins.

import (
	"context"
	"sync"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/rolltables"
	"github.com/keyxmakerx/chronicle/internal/plugins/syncapi"
	"github.com/keyxmakerx/chronicle/internal/plugins/trackers"
	ws "github.com/keyxmakerx/chronicle/internal/websocket"
)

// syncTrackersBoardAdapter implements syncapi.TrackersBoardService. The routes
// are registered before the trackers service is built, so it is attached
// afterwards; until then, or while the plugin is degraded, a read is not found.
type syncTrackersBoardAdapter struct {
	svc trackers.Service
}

var _ syncapi.TrackersBoardService = (*syncTrackersBoardAdapter)(nil)

func (a *syncTrackersBoardAdapter) attach(svc trackers.Service) { a.svc = svc }

func (a *syncTrackersBoardAdapter) Board(ctx context.Context, campaignID string, v syncapi.BoardViewer) (any, int, error) {
	if a.svc == nil {
		return nil, 0, apperror.NewNotFound("trackers are not available")
	}
	pages, err := a.svc.Board(ctx, campaignID, trackers.Viewer{
		UserID:         v.UserID,
		MemberRole:     v.MemberRole,
		VisibilityRole: v.VisibilityRole,
		Director:       v.Director,
	})
	if err != nil {
		return nil, 0, err
	}
	return pages, len(pages), nil
}

// syncRollTablesAdapter implements syncapi.RollTablesAPIService over the
// rolltables service. src is injectable for tests.
type syncRollTablesAdapter struct {
	svc rolltables.Service
	src rolltables.Source
}

var _ syncapi.RollTablesAPIService = (*syncRollTablesAdapter)(nil)

func (a *syncRollTablesAdapter) List(ctx context.Context, campaignID string) (any, error) {
	doc, err := a.svc.Get(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	return rolltables.Summaries(doc), nil
}

func (a *syncRollTablesAdapter) Roll(ctx context.Context, campaignID, tableID string) (any, error) {
	doc, err := a.svc.Get(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	src := a.src
	if src == nil {
		src = rolltables.CryptoSource
	}
	return rolltables.Roll(doc, tableID, src)
}

// trackerObservers tells several observers about one change. The trackers
// service holds a single observer, and the decks watcher must keep hearing it.
type trackerObservers []trackers.ChangeObserver

func (o trackerObservers) TrackersChanged(campaignID string) {
	for _, obs := range o {
		obs.TrackersChanged(campaignID)
	}
}

func (o trackerObservers) TrackersShownChanged(campaignID string, a trackers.Audience) {
	for _, obs := range o {
		if ao, ok := obs.(trackers.AudienceObserver); ok {
			ao.TrackersShownChanged(campaignID, a)
		}
	}
}

// trackersChangedDelay lets a burst of writes (a rule logging on many pages)
// land so the module refetches once.
const trackersChangedDelay = 500 * time.Millisecond

// trackersLive publishes trackers.changed on the sync socket, coalesced per
// campaign. The message carries the campaign id and nothing else: the module
// refetches the board with its own visibility, so no tracker value or name can
// leak through the socket. It is Directors-only; players' open pages get
// trackers.stale, and only for a change they can see.
type trackersLive struct {
	bus   ws.EventBus
	delay time.Duration

	mu      sync.Mutex
	pending map[string]bool
	shown   map[string]trackers.Audience
}

func newTrackersLive(bus ws.EventBus) *trackersLive {
	return &trackersLive{bus: bus, delay: trackersChangedDelay, pending: map[string]bool{}, shown: map[string]trackers.Audience{}}
}

// TrackersChanged never blocks the write that caused it.
func (l *trackersLive) TrackersChanged(campaignID string) {
	if l.bus == nil || campaignID == "" {
		return
	}
	l.mu.Lock()
	if l.pending[campaignID] {
		l.mu.Unlock()
		return
	}
	l.pending[campaignID] = true
	l.mu.Unlock()
	time.AfterFunc(l.delay, func() { l.publish(campaignID) })
}

func (l *trackersLive) publish(campaignID string) {
	// Cleared before publishing, so a change during it schedules another.
	l.mu.Lock()
	delete(l.pending, campaignID)
	l.mu.Unlock()
	msg := ws.NewMessage(ws.MsgTrackersChanged, campaignID, "", map[string]string{"campaignId": campaignID})
	msg.RequiresDM = true
	l.bus.Publish(msg)
}

// TrackersShownChanged tells the pages of those who can see the change. It
// coalesces like TrackersChanged, joining the audiences of a burst.
func (l *trackersLive) TrackersShownChanged(campaignID string, a trackers.Audience) {
	if l.bus == nil || campaignID == "" {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	have, waiting := l.shown[campaignID]
	have.Everyone = have.Everyone || a.Everyone
	have.Players = append(have.Players, a.Players...)
	l.shown[campaignID] = have
	if !waiting {
		time.AfterFunc(l.delay, func() { l.publishShown(campaignID) })
	}
}

func (l *trackersLive) publishShown(campaignID string) {
	l.mu.Lock()
	a := l.shown[campaignID]
	delete(l.shown, campaignID)
	l.mu.Unlock()
	msg := ws.NewMessage(ws.MsgTrackersStale, campaignID, "", nil)
	msg.Sources = []string{ws.BrowserSource, ws.NotesAppSource}
	if a.Everyone {
		msg.Public = true
	} else {
		msg.AllowedUsers = a.Players
	}
	l.bus.Publish(msg)
}
