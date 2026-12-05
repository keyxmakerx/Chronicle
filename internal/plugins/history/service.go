package history

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// gameNightKept is how many automatic game-night save points a campaign keeps.
const gameNightKept = 8

// maxNameLen bounds a save point's name.
const maxNameLen = 120

// maxYours is how many save points people may keep in one campaign; past it
// they delete one first. Each is a whole copy of the campaign.
const maxYours = 100

// beforeKept is how many "Before going back" copies a campaign keeps; older
// ones are deleted as new ones are made.
const beforeKept = 20

// maxSnapshotBytes refuses a copy larger than this, compressed.
const maxSnapshotBytes = 256 << 20

// Waits between presses: a save point made by hand, and going back.
const (
	makeEvery = 30 * time.Second
	backEvery = 2 * time.Minute
)

// nightsPerPass bounds how many game-night copies one pass makes.
const nightsPerPass = 50

// Hooks are the app-side steps around going back that this package cannot see
// itself: closing live connections, telling Foundry to reload, and dropping
// cached answers built from the old rows.
type Hooks interface {
	// Disconnect closes every live connection to the campaign (pages and
	// Foundry); they reconnect by themselves.
	Disconnect(campaignID string)
	// Resync tells every Foundry world linked to the campaign that its copy is
	// out of date, so it reloads everything from Chronicle on reconnect.
	Resync(ctx context.Context, campaignID string) error
	// FlushCaches drops cached answers that were built from the rows replaced.
	FlushCaches(ctx context.Context) error
}

// Service makes save points and takes campaigns back to them.
type Service struct {
	db    *sql.DB
	repo  Repository
	pause *Pause
	hooks Hooks
	now   func() time.Time

	// running holds the rewinds in progress, by campaign, for the progress check.
	mu      sync.Mutex
	running map[string]*Progress
	// making holds the campaigns a save point is being made for: one at a
	// time each, as every copy reads the whole campaign into memory.
	making map[string]bool
	// lastMade and lastBack are when each campaign last had a save point
	// made by hand and last started going back.
	lastMade, lastBack map[string]time.Time
}

// Progress is how going back is getting on, for the Director's page.
type Progress struct {
	RewindID string
	Step     string
	Done     bool
	Failed   bool
	Problem  string
}

// NewService wires the store, the gate and the app hooks.
func NewService(db *sql.DB, repo Repository, pause *Pause, hooks Hooks) *Service {
	return &Service{db: db, repo: repo, pause: pause, hooks: hooks,
		now: func() time.Time { return time.Now().UTC() }, running: map[string]*Progress{}}
}

// Repo exposes the store to the handler for reads.
func (s *Service) Repo() Repository { return s.repo }

// CleanUpAfterRestart marks rewinds a stopped server left running as failed.
// Going back is one transaction, so nothing was changed by them.
func (s *Service) CleanUpAfterRestart(ctx context.Context) {
	if err := s.repo.FailInterrupted(ctx, s.now()); err != nil {
		slog.Warn("history: could not close interrupted rewinds", slog.Any("error", err))
	}
}

// MakeSavePoint copies the whole campaign as it is now.
func (s *Service) MakeSavePoint(ctx context.Context, campaignID, name, kind, userID, occasion string) (*SavePoint, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, apperror.NewBadRequest("Give the save point a name.")
	}
	if len([]rune(name)) > maxNameLen {
		name = string([]rune(name)[:maxNameLen])
	}
	s.mu.Lock()
	if s.making == nil {
		s.making = map[string]bool{}
	}
	if s.making[campaignID] {
		s.mu.Unlock()
		return nil, apperror.NewConflict("A save point is being made right now. Try again in a moment.")
	}
	s.making[campaignID] = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.making, campaignID)
		s.mu.Unlock()
	}()
	if kind == KindYours {
		s.mu.Lock()
		if s.lastMade == nil {
			s.lastMade = map[string]time.Time{}
		}
		last := s.lastMade[campaignID]
		s.mu.Unlock()
		if !last.IsZero() && s.now().Sub(last) < makeEvery {
			return nil, apperror.NewConflict("A save point was made a moment ago. Try again in half a minute.")
		}
		points, err := s.repo.SavePoints(ctx, campaignID)
		if err != nil {
			return nil, err
		}
		n := 0
		for _, p := range points {
			if p.Kind == KindYours {
				n++
			}
		}
		if n >= maxYours {
			return nil, apperror.NewConflict(fmt.Sprintf("This campaign keeps %d save points already. Delete one you no longer need first.", maxYours))
		}
	}
	now := s.now()
	snap, err := capture(ctx, s.db, campaignID, now)
	if err != nil {
		return nil, fmt.Errorf("copying the campaign: %w", err)
	}
	data, err := encodeSnapshot(snap)
	if err != nil {
		return nil, err
	}
	if len(data) > maxSnapshotBytes {
		return nil, apperror.NewBadRequest("This campaign is too large to keep as a save point.")
	}
	rows, pages, maps := snap.counts()
	sp := &SavePoint{
		ID: uuid.NewString(), CampaignID: campaignID, Name: name, Kind: kind, CreatedBy: userID,
		RowCount: rows, Pages: pages, Maps: maps, Occasion: occasion, CreatedAt: now.Truncate(time.Millisecond),
	}
	if err := s.repo.AddSavePoint(ctx, sp, data); err != nil {
		return nil, err
	}
	keep := map[string]int{KindGameNight: gameNightKept, KindBeforeGoingBack: beforeKept}
	if n, ok := keep[kind]; ok {
		if err := s.repo.Prune(ctx, campaignID, kind, n); err != nil {
			slog.Warn("history: could not prune old save points", slog.String("campaign", campaignID), slog.Any("error", err))
		}
	}
	if kind == KindYours {
		s.mu.Lock()
		s.lastMade[campaignID] = s.now()
		s.mu.Unlock()
	}
	return sp, nil
}

// Progress returns how going back is getting on in a campaign, or nil when
// nothing is running and nothing finished since the last look.
func (s *Service) Progress(campaignID string) *Progress {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.running[campaignID]
	if p == nil {
		return nil
	}
	cp := *p
	return &cp
}

// ClearProgress forgets a finished rewind once the Director has seen it.
func (s *Service) ClearProgress(campaignID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.running[campaignID]; p != nil && (p.Done || p.Failed) {
		delete(s.running, campaignID)
	}
}

func (s *Service) step(campaignID, step string) {
	s.mu.Lock()
	if p := s.running[campaignID]; p != nil {
		p.Step = step
	}
	s.mu.Unlock()
}

// GoBack takes the campaign back to a save point. It returns at once; the work
// runs on its own, on a context the browser cannot cancel, and Progress says
// how it is going. The order matters:
//  1. close the campaign, so nothing changes while it is copied and replaced;
//  2. save it as it is now, as "Before going back", so this can be undone;
//  3. put every row back from the save point, in one transaction;
//  4. tell Foundry to reload, drop cached answers, and open the campaign.
//
// If the "Before going back" copy fails, nothing is put back.
func (s *Service) GoBack(ctx context.Context, campaignID, savePointID, userID string) (string, error) {
	sp, err := s.repo.SavePoint(ctx, campaignID, savePointID)
	if err != nil {
		return "", err
	}
	if sp == nil {
		return "", apperror.NewNotFound("That save point is gone.")
	}
	s.mu.Lock()
	if s.lastBack == nil {
		s.lastBack = map[string]time.Time{}
	}
	last := s.lastBack[campaignID]
	s.mu.Unlock()
	if !last.IsZero() && s.now().Sub(last) < backEvery {
		return "", apperror.NewConflict("This campaign went back a moment ago. Try again in a couple of minutes.")
	}
	if !s.pause.Begin(campaignID) {
		return "", apperror.NewConflict("This campaign is already going back.")
	}
	rw := &Rewind{ID: uuid.NewString(), CampaignID: campaignID, SavePointID: sp.ID, StartedBy: userID, StartedAt: s.now()}
	if err := s.repo.StartRewind(ctx, rw); err != nil {
		s.pause.End(campaignID)
		return "", err
	}
	s.mu.Lock()
	s.running[campaignID] = &Progress{RewindID: rw.ID, Step: "Pausing the campaign"}
	s.lastBack[campaignID] = s.now()
	s.mu.Unlock()

	go s.runGoBack(context.WithoutCancel(ctx), rw, sp, userID)
	return rw.ID, nil
}

func (s *Service) runGoBack(ctx context.Context, rw *Rewind, sp *SavePoint, userID string) {
	campaignID := rw.CampaignID
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()

	var review []ReviewItem
	finish := func(problem string) {
		status := RewindDone
		if problem != "" {
			status = RewindFailed
			slog.Error("history: going back failed", slog.String("campaign", campaignID), slog.String("problem", problem))
		}
		if err := s.repo.FinishRewind(ctx, rw.ID, status, problem, review, s.now()); err != nil {
			slog.Warn("history: could not record how going back ended", slog.Any("error", err))
		}
		s.mu.Lock()
		if p := s.running[campaignID]; p != nil {
			p.Done, p.Failed, p.Problem = problem == "", problem != "", problem
			p.Step = ""
		}
		s.mu.Unlock()
		// Reconnect everyone so pages and Foundry load the campaign afresh.
		if s.hooks != nil {
			s.hooks.Disconnect(campaignID)
		}
		s.pause.End(campaignID)
	}

	if s.hooks != nil {
		s.hooks.Disconnect(campaignID)
	}
	if !s.pause.WaitIdle(ctx, campaignID, 30*time.Second) {
		finish("Some changes were still being saved after 30 seconds, so nothing was put back. Try again in a minute.")
		return
	}

	s.step(campaignID, "Saving the campaign as it is now")
	before, err := s.MakeSavePoint(ctx, campaignID, "Before going back to "+sp.Name, KindBeforeGoingBack, userID, "")
	if err != nil {
		finish("Could not save the campaign as it is now, so nothing was put back: " + err.Error())
		return
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE campaign_rewinds SET before_id = ? WHERE id = ?`, before.ID, rw.ID); err != nil {
		slog.Warn("history: could not record the before-copy", slog.Any("error", err))
	}

	s.step(campaignID, "Putting everything back")
	data, err := s.repo.SavePointData(ctx, sp.ID)
	if err != nil {
		finish("Could not read the save point, so nothing was put back: " + err.Error())
		return
	}
	snap, err := decodeSnapshot(data)
	if err != nil {
		finish("Could not read the save point, so nothing was put back: " + err.Error())
		return
	}
	if review, err = restore(ctx, s.db, campaignID, snap); err != nil {
		finish("Putting the campaign back failed and nothing was changed: " + err.Error())
		return
	}

	s.step(campaignID, "Telling Foundry to reload")
	if s.hooks != nil {
		if err := s.hooks.Resync(ctx, campaignID); err != nil {
			slog.Warn("history: could not tell Foundry to reload", slog.String("campaign", campaignID), slog.Any("error", err))
		}
		if err := s.hooks.FlushCaches(ctx); err != nil {
			slog.Warn("history: could not drop cached answers", slog.Any("error", err))
		}
	}
	finish("")
}

// RunGameNightSaves makes the automatic save point before each game night:
// every few minutes it asks for game nights starting within the hour that have
// no copy yet. It stops when ctx ends.
func (s *Service) RunGameNightSaves(ctx context.Context, upcoming UpcomingNights) {
	if upcoming == nil {
		return
	}
	tick := time.NewTicker(5 * time.Minute)
	defer tick.Stop()
	for {
		s.gameNightPass(ctx, upcoming)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// UpcomingNight is a game night about to start. Occasion tells one night of a
// repeating series from the next.
type UpcomingNight struct {
	CampaignID, Occasion, Name string
	StartsAt                   time.Time
}

// UpcomingNights lists game nights starting between from and to.
type UpcomingNights func(ctx context.Context, from, to time.Time) ([]UpcomingNight, error)

func (s *Service) gameNightPass(ctx context.Context, upcoming UpcomingNights) {
	now := s.now()
	nights, err := upcoming(ctx, now, now.Add(time.Hour))
	if err != nil {
		slog.Warn("history: could not list upcoming game nights", slog.Any("error", err))
		return
	}
	made := 0
	for _, n := range nights {
		if made >= nightsPerPass {
			break
		}
		if s.pause.Paused(n.CampaignID) {
			continue
		}
		has, err := s.repo.HasOccasion(ctx, n.CampaignID, n.Occasion)
		if err != nil || has {
			continue
		}
		name := "Before game night"
		if t := strings.TrimSpace(n.Name); t != "" {
			name = "Before " + t
		}
		if _, err := s.MakeSavePoint(ctx, n.CampaignID, name, KindGameNight, "", n.Occasion); err != nil {
			slog.Warn("history: could not make the game-night save point", slog.String("campaign", n.CampaignID), slog.Any("error", err))
			continue
		}
		made++
		if err := s.repo.MarkOccasion(ctx, n.CampaignID, n.Occasion); err != nil {
			slog.Warn("history: could not record the game night's save point", slog.String("campaign", n.CampaignID), slog.Any("error", err))
		}
	}
}
