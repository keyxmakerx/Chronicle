package encounters

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// RunService owns the Fight tab's rules. Like the encounter service it is
// for the DM only, except Shown and PlayerFight, which answer members with
// what a player may see: anyone else below Owner visibility is refused before
// anything is read.
type RunService interface {
	// Current returns the fight that is on, or the Ready encounters that can
	// be started when none is.
	Current(ctx context.Context, campaignID string, v Viewer) (*RunView, error)
	// Start lays out a fight from an encounter. It refuses while a fight is on.
	Start(ctx context.Context, campaignID string, v Viewer, in RunStart) (*RunView, error)
	// Save replaces the fight; in.Version must be the stored version.
	Save(ctx context.Context, campaignID string, v Viewer, in RunSave) (*RunView, error)
	// End ends the fight and says what it left, as the fight listener
	// tells it; ending no fight reports nothing.
	End(ctx context.Context, campaignID string, v Viewer) (*EndReport, error)
	// Show shows one row of the running scene to its players.
	Show(ctx context.Context, campaignID string, v Viewer, in RunShowInput) (*RunView, error)
	// ShowPage shows every player a page they may open, scene or no scene.
	ShowPage(ctx context.Context, campaignID string, v Viewer, entityID string) error
	// PlayersHere counts the players whose screens a shown page reaches now.
	PlayersHere(ctx context.Context, campaignID string, v Viewer) (int, error)
	// Shown lists what was shown since, as this viewer may see it: the DM
	// team sees every row, a player the rows for everyone or for them whose
	// page they may still open. Unlike every other method it answers any
	// member.
	Shown(ctx context.Context, campaignID string, v Viewer, since time.Time) ([]ShownItem, error)
	// PlayerFight is the running fight as a player may see it, for any
	// member; nil when no fight is on, and for a scene. The viewer is read
	// as a player whatever their role.
	PlayerFight(ctx context.Context, campaignID string, v Viewer) (*PlayerFight, error)
}

// RunShowInput names the scene row to show.
type RunShowInput struct {
	ShowID string `json:"showId"`
}

// MaxShownList bounds one read of the shown log.
const MaxShownList = 200

type runService struct {
	repo   RunRepository
	enc    Service
	pages  PageDirectory
	listen FightListener
	// over hears that a fight is over; nil tells no one.
	over OverListener
	// started hears that a fight has begun; nil tells no one.
	started StartListener
	// spawn runs the start listener off the request; tests run it inline.
	spawn  func(func())
	scenes SceneDirectory
	shown  ShownRepository
	pub    ShowPublisher
	// fights keeps the log of played fights; nil keeps none.
	fights  FightRecordService
	now     func() time.Time
	newID   func() string
	changed func(campaignID string)
}

// SetShowing wires what running scenes need: the scene directory, the shown
// log and the publisher. Until it is called a scene starts but every Show is
// refused. It is set once while the app is wired, before any request.
func (s *runService) SetShowing(d SceneDirectory, shown ShownRepository, pub ShowPublisher) {
	s.scenes, s.shown, s.pub = d, shown, pub
}

// SetFightRecords sets the log an ended fight is saved to; nil keeps none. It
// is set once while the app is wired, before any request.
func (s *runService) SetFightRecords(f FightRecordService) { s.fights = f }

// SetChangeListener sets who hears that the running fight or scene changed;
// nil for nobody. It is set once while the app is wired, before any request.
func (s *runService) SetChangeListener(f func(campaignID string)) { s.changed = f }

func (s *runService) tellChanged(campaignID string) {
	if s.changed != nil {
		s.changed(campaignID)
	}
}

// SetStartListener sets who hears that a fight has started; nil for nobody. It
// is set once while the app is wired, before any request.
func (s *runService) SetStartListener(l StartListener) { s.started = l }

// SetFightListener sets who hears about fights; nil for nobody. It is set
// once while the app is wired, before any request.
func (s *runService) SetFightListener(l FightListener) { s.listen = l }

// SetOverListener sets who hears that a fight is over; nil for nobody. Unlike
// the fight listener it reports nothing back, so it can never hold up the end.
// It is set once while the app is wired, before any request.
func (s *runService) SetOverListener(l OverListener) { s.over = l }

// NewRunService builds the run service over the encounter service, which
// decides which encounters the viewer may start.
func NewRunService(repo RunRepository, enc Service, pages PageDirectory) RunService {
	return &runService{repo: repo, enc: enc, pages: pages, now: time.Now, newID: uuid.NewString, spawn: func(f func()) { go f() }}
}

func errRunChanged() error {
	return apperror.NewConflict("this fight was changed elsewhere; reload it")
}

func decodeRun(r RunRow) (*Run, error) {
	var run Run
	if err := json.Unmarshal(r.Data, &run); err != nil {
		return nil, apperrorInternal(err)
	}
	return &run, nil
}

func (s *runService) Current(ctx context.Context, campaignID string, v Viewer) (*RunView, error) {
	if err := requireDM(v); err != nil {
		return nil, err
	}
	out := &RunView{Ready: []Summary{}, Planned: []Summary{}, StatBlocks: []StatBlock{}}
	row, found, err := s.repo.GetRun(ctx, campaignID)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	if found {
		run, err := decodeRun(row)
		if err != nil {
			return nil, err
		}
		if err := s.unlinkGone(ctx, campaignID, run, v); err != nil {
			return nil, err
		}
		out.Run, out.Version = run, row.Version
		out.Leaves = s.leaves(ctx, campaignID, run, v)
		if run.Kind == KindScene && s.scenes != nil {
			if ps, err := s.scenes.Players(ctx, campaignID); err == nil {
				out.Players = ps
			}
		}
	} else {
		list, total, err := s.enc.Search(ctx, campaignID, "", MaxSearchLimit, v)
		if err != nil {
			return nil, err
		}
		// Search lists ready encounters first, then the rest by latest change.
		for _, e := range list {
			if e.Ready {
				out.Ready = append(out.Ready, e)
			} else {
				out.Planned = append(out.Planned, e)
			}
		}
		out.PlannedTotal = total - len(out.Ready)
	}
	// Best effort, as in the builder: without them a name folds out the
	// page's fields instead of the system's stat block.
	if pt, err := s.pages.PickerTypes(ctx, campaignID); err != nil {
		slog.Warn("encounters: stat blocks unavailable for the fight", slog.String("campaign_id", campaignID), slog.Any("error", err))
	} else if pt.StatBlocks != nil {
		out.StatBlocks = pt.StatBlocks
	}
	return out, nil
}

// unlinkGone clears a line's page when the page has gone or the viewer may
// no longer see it, the way an encounter row keeps its name.
func (s *runService) unlinkGone(ctx context.Context, campaignID string, run *Run, v Viewer) error {
	return unlinkHidden(ctx, s.pages, campaignID, run, v)
}

// unlinkHidden is unlinkGone for any fight, the real one or a practice.
func unlinkHidden(ctx context.Context, pages PageDirectory, campaignID string, run *Run, v Viewer) error {
	var ids []string
	for _, l := range run.Lines {
		if l.EntityID != "" {
			ids = append(ids, l.EntityID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	names, err := pages.Names(ctx, campaignID, ids, v)
	if err != nil {
		return apperrorInternal(err)
	}
	for i, l := range run.Lines {
		if _, ok := names[l.EntityID]; l.EntityID != "" && !ok {
			run.Lines[i].EntityID = ""
		}
	}
	return nil
}

func (s *runService) Start(ctx context.Context, campaignID string, v Viewer, in RunStart) (*RunView, error) {
	if err := requireDM(v); err != nil {
		return nil, err
	}
	// Get refuses an encounter on a page the viewer may not open.
	e, err := s.enc.Get(ctx, campaignID, in.EncounterID, v)
	if err != nil {
		return nil, err
	}
	run := newRun(e)
	if run.Kind != KindScene {
		started := s.now().UTC()
		run.StartedAt, run.PlayedAt = &started, &started
	}
	s.layOut(ctx, campaignID, v, run)
	raw, err := json.Marshal(run)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	ok, err := s.repo.CreateRun(ctx, campaignID, raw, v.UserID)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	if !ok {
		return nil, apperror.NewConflict("a fight is already on; end it before starting another")
	}
	s.tellChanged(campaignID)
	s.keepPools(ctx, campaignID, run)
	s.tellStarted(ctx, campaignID, v, run)
	return s.Current(ctx, campaignID, v)
}

// layOut applies the game system's fight rules to a new fight.
func (s *runService) layOut(ctx context.Context, campaignID string, v Viewer, run *Run) {
	layOutFight(ctx, s.pages, s.repo, s.now, campaignID, v, run)
}

// poolReader reads the pools a fight starts from. A practice reads them the
// same way but never writes them, so it is given only this.
type poolReader interface {
	LastParty(ctx context.Context, campaignID string) (PartyLeft, bool, error)
	LastDirector(ctx context.Context, campaignID string) (DirectorLeft, bool, error)
}

// layOutFight applies the game system's fight rules to a new fight, best
// effort: when the rules or the pages' fields can't be read the fight still
// starts, the typed-initiative way or with numbers left for the DM to type.
// It only reads, so the real fight and a practice share it.
func layOutFight(ctx context.Context, pages PageDirectory, pools poolReader, now func() time.Time, campaignID string, v Viewer, run *Run) {
	if run.Kind == KindScene {
		return
	}
	pt, err := pages.PickerTypes(ctx, campaignID)
	if err != nil {
		slog.Warn("encounters: fight rules unavailable; starting with initiative", slog.String("campaign_id", campaignID), slog.Any("error", err))
		return
	}
	if pt.Fight == nil {
		return
	}
	heroKeys, creatureKeys := fightFieldKeys(pt.Fight)
	var ids []string
	keys := append(append([]string{}, heroKeys...), creatureKeys...)
	for _, l := range run.Lines {
		if l.EntityID != "" {
			ids = append(ids, l.EntityID)
		}
	}
	var fields map[string]map[string]string
	if len(ids) > 0 && len(keys) > 0 {
		if fields, err = pages.Fields(ctx, campaignID, ids, keys, v); err != nil {
			slog.Warn("encounters: page fields unavailable for the fight", slog.String("campaign_id", campaignID), slog.Any("error", err))
			fields = nil
		}
	}
	applyRules(run, pt.Fight, fields)
	if run.DirectorLasts {
		last, found, err := pools.LastDirector(ctx, campaignID)
		if err != nil {
			slog.Warn("encounters: the Director's pool from the last fight is unavailable; starting it afresh", slog.String("campaign_id", campaignID), slog.Any("error", err))
		} else if found {
			carryDirector(run, pt.Fight, last)
		}
	}
	if run.Party == nil {
		return
	}
	last, found, err := pools.LastParty(ctx, campaignID)
	if err != nil {
		slog.Warn("encounters: the heroes' pool from the last fight is unavailable; starting it full", slog.String("campaign_id", campaignID), slog.Any("error", err))
		return
	}
	if found {
		carryParty(run, pt.Fight, last, now())
	}
}

// startedBudget bounds what the start listener may do after a fight is stored.
const startedBudget = 2 * time.Minute

// tellStarted tells the start listener which hero pages are in the fight that
// was just stored. The fight has started whatever the listener does, so it
// runs on its own goroutine, on a context cut loose from the request, and a
// panic in it is caught and logged: Start never waits on it and never fails
// because of it. A scene has no heroes and tells no one.
func (s *runService) tellStarted(ctx context.Context, campaignID string, v Viewer, run *Run) {
	if s.started == nil || run.Kind == KindScene {
		return
	}
	var heroes []string
	for _, l := range run.Lines {
		if l.Kind == LineHero && l.EntityID != "" {
			heroes = append(heroes, l.EntityID)
		}
	}
	if len(heroes) == 0 {
		return
	}
	listener, encounterID := s.started, run.EncounterID
	bg, cancel := context.WithTimeout(context.WithoutCancel(ctx), startedBudget)
	spawn := s.spawn
	if spawn == nil {
		spawn = func(f func()) { go f() }
	}
	spawn(func() {
		defer cancel()
		defer func() {
			if p := recover(); p != nil {
				slog.Error("encounters: the fight's start listener panicked", slog.Any("panic", p), slog.String("campaign_id", campaignID))
			}
		}()
		listener.RunStarted(bg, campaignID, encounterID, v, heroes)
	})
}

func (s *runService) Save(ctx context.Context, campaignID string, v Viewer, in RunSave) (*RunView, error) {
	if err := requireDM(v); err != nil {
		return nil, err
	}
	run, err := validateRun(in.Run)
	if err != nil {
		return nil, err
	}
	row, found, err := s.repo.GetRun(ctx, campaignID)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	if !found || in.Version != row.Version {
		return nil, errRunChanged()
	}
	stored, err := decodeRun(row)
	if err != nil {
		return nil, err
	}
	// What the fight is and which pages its lines are come from the stored
	// run, never from the save.
	pages := make(map[string]string, len(stored.Lines))
	for _, l := range stored.Lines {
		pages[l.ID] = l.EntityID
	}
	run.EncounterID, run.Name = stored.EncounterID, stored.Name
	run.Kind, run.Shows, run.StartedAt = stored.Kind, stored.Shows, stored.StartedAt
	run.PlayedAt = nil
	if run.Kind != KindScene {
		played := s.now().UTC()
		run.PlayedAt = &played
	}
	keepRules(run, stored)
	for i := range run.Lines {
		run.Lines[i].EntityID = pages[run.Lines[i].ID]
	}
	raw, err := json.Marshal(run)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	ok, err := s.repo.UpdateRun(ctx, campaignID, raw, row.Version, v.UserID)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	if !ok {
		return nil, errRunChanged()
	}
	s.tellChanged(campaignID)
	s.keepPools(ctx, campaignID, run)
	return s.Current(ctx, campaignID, v)
}

// End ends the fight, then tells the listener which creatures were down.
// The fight is over whatever the listener answers, so its failure is
// logged and reported as a line rather than undoing the end.
func (s *runService) End(ctx context.Context, campaignID string, v Viewer) (*EndReport, error) {
	if err := requireDM(v); err != nil {
		return nil, err
	}
	row, ended, err := s.repo.EndRun(ctx, campaignID)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	out := &EndReport{Lines: []string{}}
	if !ended {
		return out, nil
	}
	s.tellChanged(campaignID)
	run, err := decodeRun(row)
	if err != nil {
		slog.Warn("encounters: an ended fight could not be read", slog.String("campaign_id", campaignID), slog.Any("error", err))
		return out, nil
	}
	out.Name = run.Name
	s.keepPools(ctx, campaignID, run)
	endedAt := s.now().UTC()
	s.keepRecord(ctx, campaignID, run, endedAt)
	if s.over != nil && run.Kind != KindScene {
		f := endedFight(run)
		f.Key = fightName(FightOriginChronicle, runFightKey(run, endedAt))
		if s.fights != nil {
			f.Also = s.fights.OtherReports(context.WithoutCancel(ctx), campaignID, FightOriginChronicle, fightFromRun(run, endedAt))
		}
		s.over.FightOver(campaignID, f)
	}
	if s.listen == nil || run.Kind == KindScene {
		return out, nil
	}
	rep, err := s.listen.FightEnded(context.WithoutCancel(ctx), campaignID, v, endedFight(run))
	if err != nil {
		slog.Error("encounters: the fight ended but its listener failed", slog.String("campaign_id", campaignID), slog.Any("error", err))
		out.Lines = append(out.Lines, "The fight is over, but what it left couldn’t be worked out. Check the tray before handing anything out.")
		return out, nil
	}
	if rep != nil {
		out.Lines, out.Link, out.LinkText, out.Note = rep.Lines, rep.Link, rep.LinkText, rep.Note
		if out.Lines == nil {
			out.Lines = []string{}
		}
	}
	return out, nil
}

// keepPools stores the pools that outlive the fight.
func (s *runService) keepPools(ctx context.Context, campaignID string, run *Run) {
	s.keepParty(ctx, campaignID, run)
	if run.Kind == KindScene || run.Director == nil || !run.DirectorLasts {
		return
	}
	if err := s.repo.KeepDirector(context.WithoutCancel(ctx), campaignID, DirectorLeft{Label: run.DirectorLabel, Amount: *run.Director}); err != nil {
		slog.Warn("encounters: the Director's pool was not kept for the next fight", slog.String("campaign_id", campaignID), slog.Any("error", err))
	}
}

// keepParty stores what the heroes' pool stands at for the next fight, best
// effort like keepRecord: without it the next fight fills the pool. It runs on
// every change, not only at the end, because going back to a save point can
// take a running fight away without ending it.
func (s *runService) keepParty(ctx context.Context, campaignID string, run *Run) {
	if run.Kind == KindScene || run.Party == nil {
		return
	}
	played := s.now().UTC()
	if run.PlayedAt != nil {
		played = *run.PlayedAt
	}
	if err := s.repo.KeepParty(context.WithoutCancel(ctx), campaignID, PartyLeft{Label: run.PartyLabel, Amount: *run.Party, PlayedAt: played}); err != nil {
		slog.Warn("encounters: the heroes' pool was not kept for the next fight", slog.String("campaign_id", campaignID), slog.Any("error", err))
	}
}

// keepRecord saves the ended fight to the log, best effort: the fight is
// over whatever happens here, so a failure is logged and never reaches End's
// reply. A scene is not a fight and keeps nothing.
func (s *runService) keepRecord(ctx context.Context, campaignID string, run *Run, endedAt time.Time) {
	if s.fights == nil || run.Kind == KindScene {
		return
	}
	if err := s.fights.SaveRun(context.WithoutCancel(ctx), campaignID, run, endedAt); err != nil {
		slog.Warn("encounters: an ended fight was not kept in the fight log", slog.String("campaign_id", campaignID), slog.Any("error", err))
	}
}

// leaves asks the listener what each creature's page will leave, best
// effort: the fight shows without it.
func (s *runService) leaves(ctx context.Context, campaignID string, run *Run, v Viewer) map[string]string {
	if s.listen == nil {
		return nil
	}
	var ids []string
	for _, l := range run.Lines {
		if l.Kind == LineCreature && l.EntityID != "" {
			ids = append(ids, l.EntityID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	out, err := s.listen.Leaves(ctx, campaignID, v, ids)
	if err != nil {
		slog.Warn("encounters: what creatures leave is unavailable", slog.String("campaign_id", campaignID), slog.Any("error", err))
		return nil
	}
	return out
}

// Show shows one scene row. A page row needs a page every player it goes to
// may already open; a reveal row un-hides its NPC or creature page first. The
// item is logged before it is sent, and the row's time is saved last, so a
// lost race on the run never loses what players were shown.
func (s *runService) Show(ctx context.Context, campaignID string, v Viewer, in RunShowInput) (*RunView, error) {
	if err := requireDM(v); err != nil {
		return nil, err
	}
	if s.shown == nil || s.pub == nil {
		return nil, apperror.NewConflict("showing things to players isn’t available right now")
	}
	row, found, err := s.repo.GetRun(ctx, campaignID)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	if !found {
		return nil, apperror.NewConflict("no scene is running; start one first")
	}
	run, err := decodeRun(row)
	if err != nil {
		return nil, err
	}
	if run.Kind != KindScene {
		return nil, apperror.NewConflict("a fight is running, not a scene")
	}
	at := -1
	for i, sh := range run.Shows {
		if sh.ID == in.ShowID {
			at = i
		}
	}
	if at < 0 {
		return nil, errNotFound("thing to show")
	}
	sh := run.Shows[at].Show
	item := ShownItem{ID: s.newID(), Kind: sh.Kind, Label: sh.Label, Text: sh.Text, To: sh.To, Scene: run.Name, ShownAt: s.now().UTC()}
	switch sh.Kind {
	case ShowPage, ShowReveal:
		if sh.EntityID == "" || s.scenes == nil {
			return nil, errInvalid("this row's page has gone; pick another in the builder")
		}
		names, err := s.pages.Names(ctx, campaignID, []string{sh.EntityID}, v)
		if err != nil {
			return nil, apperrorInternal(err)
		}
		name, ok := names[sh.EntityID]
		if !ok {
			return nil, errInvalid("this row's page has gone; pick another in the builder")
		}
		if sh.Kind == ShowReveal {
			if name, err = s.scenes.Reveal(ctx, campaignID, sh.EntityID); err != nil {
				return nil, err
			}
		}
		can, err := s.scenes.PlayerCanView(ctx, campaignID, sh.EntityID, sh.To)
		if err != nil {
			return nil, apperrorInternal(err)
		}
		if !can {
			return nil, errInvalid(name + " is hidden from the players. Show it to them on the page first, or make this a reveal row.")
		}
		item.EntityID = sh.EntityID
		if item.Label == "" {
			item.Label = name
		}
	}
	if err := s.shown.AddShown(ctx, campaignID, item, v.UserID); err != nil {
		return nil, apperrorInternal(err)
	}
	s.pub.Shown(campaignID, item)
	shownAt := item.ShownAt
	run.Shows[at].ShownAt = &shownAt
	if raw, err := json.Marshal(run); err == nil {
		if _, err := s.repo.UpdateRun(ctx, campaignID, raw, row.Version, v.UserID); err != nil {
			slog.Warn("encounters: a shown row's time wasn't saved", slog.String("campaign_id", campaignID), slog.Any("error", err))
		}
	}
	s.tellChanged(campaignID)
	return s.Current(ctx, campaignID, v)
}

// ShowPage refuses a page some player can't open, so its name never leaves
// before the page does.
func (s *runService) ShowPage(ctx context.Context, campaignID string, v Viewer, entityID string) error {
	if err := requireDM(v); err != nil {
		return err
	}
	if s.shown == nil || s.pub == nil || s.scenes == nil {
		return apperror.NewConflict("showing things to players isn’t available right now")
	}
	names, err := s.pages.Names(ctx, campaignID, []string{entityID}, v)
	if err != nil {
		return apperrorInternal(err)
	}
	name, ok := names[entityID]
	if entityID == "" || !ok {
		return errNotFound("page")
	}
	can, err := s.scenes.PlayerCanView(ctx, campaignID, entityID, "")
	if err != nil {
		return apperrorInternal(err)
	}
	if !can {
		return errInvalid(name + " is hidden from some players, so nobody was told.")
	}
	item := ShownItem{ID: s.newID(), Kind: ShowPage, Label: name, EntityID: entityID, ShownAt: s.now().UTC()}
	if err := s.shown.AddShown(ctx, campaignID, item, v.UserID); err != nil {
		return apperrorInternal(err)
	}
	s.pub.Shown(campaignID, item)
	return nil
}

func (s *runService) PlayersHere(ctx context.Context, campaignID string, v Viewer) (int, error) {
	if err := requireDM(v); err != nil {
		return 0, err
	}
	if s.scenes == nil {
		return 0, nil
	}
	n, err := s.scenes.PlayersHere(ctx, campaignID)
	if err != nil {
		return 0, apperrorInternal(err)
	}
	return n, nil
}

func (s *runService) Shown(ctx context.Context, campaignID string, v Viewer, since time.Time) ([]ShownItem, error) {
	if s.shown == nil {
		return []ShownItem{}, nil
	}
	all, err := s.shown.ListShown(ctx, campaignID, since, MaxShownList)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	if isDM(v) {
		return all, nil
	}
	out := make([]ShownItem, 0, len(all))
	// A page hidden again leaves the list whole, name and all.
	open := map[string]bool{}
	for _, it := range all {
		if it.To != "" && it.To != v.UserID {
			continue
		}
		if it.EntityID != "" {
			can, asked := open[it.EntityID]
			if !asked {
				if s.scenes != nil {
					if can, err = s.scenes.PlayerCanView(ctx, campaignID, it.EntityID, v.UserID); err != nil {
						slog.Warn("encounters: a shown page's access wasn't read; it is left out", slog.String("campaign_id", campaignID), slog.Any("error", err))
						can = false
					}
				}
				open[it.EntityID] = can
			}
			if !can {
				continue
			}
		}
		out = append(out, it)
	}
	return out, nil
}
