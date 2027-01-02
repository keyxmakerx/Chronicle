package crafting

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// The crafting turn: after a respite each hero with a roll ready has a slip on
// their page until the roll is made or the Director moves on, and the DM
// Screen follows the benches. A turn is only how the roll is offered; the roll
// itself, and the roll kept when the Director moves on, are the project's own.

// TurnPass is the crafting_turns kind for a turn the Director moved on from.
const TurnPass = "pass"

const (
	// workingFor is how long "at the bench" stands without news. A player who
	// closes the browser mid-work never says they left.
	workingFor = 20 * time.Minute
	// benchesFor is how long the DM Screen keeps a respite's finished benches
	// once nobody is waited for.
	benchesFor = 12 * time.Hour
)

// BenchTurn is a hero's slip: the project their next roll is for, and how many
// more projects wait after it.
type BenchTurn struct {
	CampaignID string
	HeroID     string
	Hero       string
	// Mine says the viewer plays this hero; a Director reads the hero's name.
	Mine      bool
	Respite   string
	ProjectID string
	Project   string
	Bench     string
	Rolls     int
	Points    int
	Goal      int
	Draws     bool
	// Work says the recipe has steps to work at the bench, Roll that the
	// roll may be made without them.
	Work bool
	Roll bool
	More int
}

// Bench states on the DM Screen.
const (
	BenchWaiting = "waiting"
	BenchWorking = "working"
	BenchRolled  = "rolled"
	BenchPassed  = "passed"
)

// BenchRow is one hero on the DM Screen's "At the benches".
type BenchRow struct {
	HeroID  string
	Hero    string
	Project string
	State   string
	Words   string
}

// BenchBoard is who has a crafting turn since the latest respite. Waiting
// counts the heroes whose turn is still open.
type BenchBoard struct {
	CampaignID string
	Respite    string
	Rows       []BenchRow
	Waiting    int
}

// Summary is the section's one line.
func (b *BenchBoard) Summary() string {
	if b.Waiting == 0 {
		return "Every turn is taken"
	}
	return fmt.Sprintf("%d %s yet to roll", b.Waiting, plural(b.Waiting, "hero has", "heroes have"))
}

// RolledTurn is a project roll made since a respite, as the store keeps it.
type RolledTurn struct {
	CharacterID  string
	Project      string
	Total        int
	To           int
	Goal         int
	Status       string
	Breakthrough bool
	At           time.Time
}

// TurnNotice tells the player of a hero that a respite readied a roll.
// Project is "" when more than one project has a roll.
type TurnNotice struct {
	HeroID   string
	Hero     string
	Project  string
	Projects int
}

// TurnTeller carries crafting turns to open pages and the bell. Implemented in
// internal/app; nil leaves pages to be read again by hand. Neither call may
// fail what it tells of, which is already stored.
type TurnTeller interface {
	// TurnsReady tells each hero's player, except the one who logged the
	// respite.
	TurnsReady(ctx context.Context, campaignID, by string, turns []TurnNotice)
	// TurnChanged tells the Directors' screens, and the hero's player, that
	// this hero's turn moved.
	TurnChanged(ctx context.Context, campaignID, heroID string)
}

// atBench remembers who has the bench open, in memory: it is a glance at who
// is busy, and worth nothing after a restart.
type atBench struct {
	mu sync.Mutex
	at map[string]time.Time
}

func (a *atBench) set(heroID string, t time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.at == nil {
		a.at = map[string]time.Time{}
	}
	for id, was := range a.at {
		if t.Sub(was) > workingFor {
			delete(a.at, id)
		}
	}
	a.at[heroID] = t
}

func (a *atBench) clear(heroID string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.at, heroID)
}

func (a *atBench) working(heroID string, now time.Time) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	t, ok := a.at[heroID]
	return ok && now.Sub(t) <= workingFor
}

// BenchTurn is the hero's open turn, nil when there is none: no respite yet,
// no roll that can be made today, or the Director moved on. Only the player
// who claimed the hero and a Director may ask.
func (s *service) BenchTurn(ctx context.Context, campaignID, characterID string, v Viewer) (*BenchTurn, error) {
	if err := s.projectsReady(); err != nil {
		return nil, err
	}
	e, err := s.hero(ctx, campaignID, characterID, v)
	if err != nil {
		return nil, err
	}
	last, err := s.projects.Store.LastRespite(ctx, campaignID)
	if err != nil {
		return nil, errInternal(err)
	}
	if last == nil {
		return nil, nil
	}
	turns, err := s.turnsFor(ctx, campaignID, e.ID)
	if err != nil {
		return nil, err
	}
	if turns[TurnPass+":"] {
		return nil, nil
	}
	active, err := s.projects.Store.ListProjects(ctx, campaignID, e.ID, ProjectActive, 0)
	if err != nil {
		return nil, errInternal(err)
	}
	recipes, err := s.recipesByID(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	rules, _ := s.systemRules(ctx, campaignID)
	day := s.today(ctx, campaignID)
	var out *BenchTurn
	for _, p := range active {
		pv := s.view(p, e.Name, recipes[p.RecipeID], day, rules, nil, v.Director)
		if pv.RollsReady < 1 || pv.Waits != "" {
			continue
		}
		if out != nil {
			out.More++
			continue
		}
		out = &BenchTurn{CampaignID: campaignID, HeroID: e.ID, Hero: e.Name, ProjectID: p.ID, Project: p.RecipeName,
			Rolls: p.RollsReady, Points: p.Points, Goal: p.Goal, Draws: pv.Draws, Roll: true}
		// A respite's day is written with the Director's sight, so it reaches
		// only a viewer who can see the calendar.
		if s.projects.Calendar != nil && s.projects.Calendar.DefaultCalendarID(ctx, campaignID, v.VisibilityRole, v.UserID) != "" {
			out.Respite = last.DayLabel
		}
		// A recipe the hero no longer knows leaves only a plain roll, as in
		// the block.
		if r := recipes[p.RecipeID]; r != nil && len(r.Steps) > 0 {
			if out.Work, err = s.knows(ctx, campaignID, r, e.ID); err != nil {
				return nil, err
			}
			if out.Work {
				set, err := s.repo.GetSettings(ctx, campaignID)
				if err != nil {
					return nil, errInternal(err)
				}
				out.Roll = set.Skip || v.Director || (s.mastered(ctx, campaignID, p, r.Extras) && r.Extras.Mastery.Gives == "skip")
				out.Bench = s.benchName(ctx, campaignID, r.Bench)
			}
		}
	}
	if out == nil {
		return nil, nil
	}
	owned, err := s.dir.OwnedCharacterIDs(ctx, campaignID, v.UserID)
	if err != nil {
		return nil, errInternal(err)
	}
	out.Mine = owned[e.ID]
	return out, nil
}

// benchName is the campaign's first bench of a kind, "" when it has none.
func (s *service) benchName(ctx context.Context, campaignID, kind string) string {
	benches, err := s.repo.ListBenches(ctx, campaignID)
	if err != nil {
		slog.Warn("crafting: the benches didn't load", slog.String("campaign_id", campaignID), slog.Any("error", err))
		return ""
	}
	for _, b := range benches {
		if b.Kind == kind {
			return b.Name
		}
	}
	return ""
}

// Benches is the DM Screen's board, nil when there is nothing to follow.
func (s *service) Benches(ctx context.Context, campaignID string, v Viewer) (*BenchBoard, error) {
	if err := directorOnly(v); err != nil {
		return nil, err
	}
	if err := s.projectsReady(); err != nil {
		return nil, err
	}
	last, err := s.projects.Store.LastRespite(ctx, campaignID)
	if err != nil {
		return nil, errInternal(err)
	}
	if last == nil {
		return nil, nil
	}
	rid, err := s.projects.Store.RespiteID(ctx, campaignID)
	if err != nil {
		return nil, errInternal(err)
	}
	passed, err := s.projects.Store.TurnsPassed(ctx, campaignID, rid)
	if err != nil {
		return nil, errInternal(err)
	}
	active, err := s.projects.Store.ListProjects(ctx, campaignID, "", ProjectActive, 0)
	if err != nil {
		return nil, errInternal(err)
	}
	rolled, err := s.projects.Store.RolledSince(ctx, campaignID, last.At)
	if err != nil {
		return nil, errInternal(err)
	}
	recipes, err := s.recipesByID(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	day := s.today(ctx, campaignID)
	now := s.now()
	out := &BenchBoard{CampaignID: campaignID, Respite: last.DayLabel}
	seen := map[string]bool{}
	newest := last.At
	add := func(r BenchRow) {
		e, err := s.dir.Entity(ctx, campaignID, r.HeroID)
		if err != nil || e == nil {
			return
		}
		seen[r.HeroID] = true
		r.Hero = e.Name
		if r.State == BenchWaiting || r.State == BenchWorking {
			out.Waiting++
		}
		out.Rows = append(out.Rows, r)
	}
	for _, p := range active {
		if seen[p.CharacterID] || p.RollsReady < 1 {
			continue
		}
		if r := recipes[p.RecipeID]; r != nil && hold(day, r.Rules, nil, true) != "" {
			continue
		}
		row := BenchRow{HeroID: p.CharacterID, Project: p.RecipeName, State: BenchWaiting, Words: "Hasn’t rolled yet"}
		switch {
		case passed[p.CharacterID]:
			row.State, row.Words = BenchPassed, "You moved on. The roll is kept."
		case s.bench.working(p.CharacterID, now):
			row.State, row.Words = BenchWorking, "Working the steps"
		}
		add(row)
	}
	// Newest first, so a hero's latest roll is the one said.
	for _, r := range rolled {
		if r.At.After(newest) {
			newest = r.At
		}
		if !seen[r.CharacterID] {
			add(BenchRow{HeroID: r.CharacterID, Project: r.Project, State: BenchRolled, Words: rolledWords(r)})
		}
	}
	if len(out.Rows) == 0 || (out.Waiting == 0 && now.Sub(newest) > benchesFor) {
		return nil, nil
	}
	return out, nil
}

func rolledWords(r RolledTurn) string {
	sign := "+"
	if r.Total < 0 {
		sign = "−"
		r.Total = -r.Total
	}
	w := fmt.Sprintf("Rolled %s%d, %d of %d.", sign, r.Total, r.To, r.Goal)
	if r.Breakthrough {
		w = "Breakthrough! " + w
	}
	switch r.Status {
	case ProjectMade:
		w += " Finished."
	case ProjectCancelled:
		w += " The work was lost."
	}
	return w
}

// Working notes that the hero's player opened the bench, or put it away.
func (s *service) Working(ctx context.Context, campaignID, projectID string, v Viewer, on bool) error {
	if err := s.projectsReady(); err != nil {
		return err
	}
	_, e, err := s.loadProject(ctx, campaignID, projectID, v)
	if err != nil {
		return err
	}
	if s.bench.working(e.ID, s.now()) == on {
		return nil
	}
	if on {
		s.bench.set(e.ID, s.now())
	} else {
		s.bench.clear(e.ID)
	}
	s.tellTurn(ctx, campaignID, e.ID)
	return nil
}

// MoveOn puts one hero's turn away, or every open one when characterID is "".
// With back, it opens the hero's turn again. The ready roll is never touched:
// it can still be made from the hero's projects.
func (s *service) MoveOn(ctx context.Context, campaignID, characterID string, v Viewer, back bool) error {
	if err := directorOnly(v); err != nil {
		return err
	}
	if err := s.projectsReady(); err != nil {
		return err
	}
	rid, err := s.projects.Store.RespiteID(ctx, campaignID)
	if err != nil {
		return errInternal(err)
	}
	if rid == 0 {
		return errConflictMsg("no respite has been logged yet")
	}
	var ids []string
	if characterID = strings.TrimSpace(characterID); characterID != "" {
		e, err := s.hero(ctx, campaignID, characterID, v)
		if err != nil {
			return err
		}
		ids = []string{e.ID}
	} else if !back {
		b, err := s.Benches(ctx, campaignID, v)
		if err != nil {
			return err
		}
		if b != nil {
			for _, r := range b.Rows {
				if r.State == BenchWaiting || r.State == BenchWorking {
					ids = append(ids, r.HeroID)
				}
			}
		}
	}
	for _, id := range ids {
		if back {
			err = s.projects.Store.ReturnTurn(ctx, campaignID, id, TurnPass, "", rid)
		} else {
			_, err = s.projects.Store.TakeTurn(ctx, campaignID, id, TurnPass, "", rid)
		}
		if err != nil {
			return errInternal(err)
		}
		s.tellTurn(ctx, campaignID, id)
	}
	return nil
}

func (s *service) tellTurn(ctx context.Context, campaignID, heroID string) {
	if s.projects.Turns != nil {
		s.projects.Turns.TurnChanged(ctx, campaignID, heroID)
	}
}

// tellTurnsReady tells the players whose heroes just got a roll they can make.
// The respite is logged by then, so a failure here only costs the notice.
func (s *service) tellTurnsReady(ctx context.Context, campaignID string, v Viewer, leave []string, day *Day) {
	if s.projects.Turns == nil {
		return
	}
	active, err := s.projects.Store.ListProjects(ctx, campaignID, "", ProjectActive, 0)
	if err != nil {
		slog.Warn("crafting: nobody was told of their crafting turn", slog.String("campaign_id", campaignID), slog.Any("error", err))
		return
	}
	recipes, err := s.recipesByID(ctx, campaignID)
	if err != nil {
		slog.Warn("crafting: nobody was told of their crafting turn", slog.String("campaign_id", campaignID), slog.Any("error", err))
		return
	}
	away := map[string]bool{}
	for _, id := range leave {
		away[id] = true
	}
	var order []string
	by := map[string]*TurnNotice{}
	for _, p := range active {
		if away[p.CharacterID] || p.RollsReady < 1 {
			continue
		}
		if r := recipes[p.RecipeID]; r != nil && hold(day, r.Rules, nil, false) != "" {
			continue
		}
		if n := by[p.CharacterID]; n != nil {
			n.Projects++
			n.Project = ""
			continue
		}
		e, err := s.dir.Entity(ctx, campaignID, p.CharacterID)
		if err != nil || e == nil {
			continue
		}
		n := &TurnNotice{HeroID: e.ID, Hero: e.Name, Project: p.RecipeName, Projects: 1}
		by[e.ID] = n
		order = append(order, e.ID)
	}
	out := make([]TurnNotice, 0, len(order))
	for _, id := range order {
		out = append(out, *by[id])
	}
	if len(out) > 0 {
		s.projects.Turns.TurnsReady(ctx, campaignID, v.UserID, out)
	}
}
