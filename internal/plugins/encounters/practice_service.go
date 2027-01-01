package encounters

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// PracticeService runs practice fights: a fight a Director plays on their own
// to try things out. It shares the Fight tab's rules but none of its effects.
// It never touches the real fight, writes no pool, sheet or fight log, tells
// no listener and sends no event, so nothing anyone else sees changes. Each
// person has their own practice and only they can read it, while they still
// hold DM access.
type PracticeService interface {
	// Current returns the viewer's practice, or no run when they have none.
	Current(ctx context.Context, campaignID string, v Viewer) (*RunView, error)
	// Start lays out a practice from an encounter (ready or still being
	// planned) or from one creature against the campaign's heroes. It
	// refuses while the viewer has a practice open unless in.Replace is set.
	Start(ctx context.Context, campaignID string, v Viewer, in PracticeStart) (*RunView, error)
	// Save replaces the practice; in.Version must be the stored version.
	Save(ctx context.Context, campaignID string, v Viewer, in RunSave) (*RunView, error)
	// End deletes the practice. Nothing it did is kept.
	End(ctx context.Context, campaignID string, v Viewer) (*EndReport, error)
}

// PracticeStart is a practice start body: exactly one of EncounterID and
// CreatureID.
type PracticeStart struct {
	EncounterID string `json:"encounterId"`
	CreatureID  string `json:"creatureId"`
	// Replace ends a practice the viewer already has open.
	Replace bool `json:"replace"`
}

// PracticeOverLine is what ending a practice says, in the words Foundry's
// practice uses.
const PracticeOverLine = "Practice over. Everyone is back as they were."

type practiceService struct {
	repo  PracticeRepository
	pools poolReader
	enc   Service
	pages PageDirectory
	now   func() time.Time
}

// NewPracticeService builds the practice service. pools is read only: a
// practice starts from the pools as they stand and never writes them.
func NewPracticeService(repo PracticeRepository, pools poolReader, enc Service, pages PageDirectory) PracticeService {
	return &practiceService{repo: repo, pools: pools, enc: enc, pages: pages, now: time.Now}
}

func errPracticeChanged() error {
	return apperror.NewConflict("this practice was changed elsewhere; reload it")
}

// errPracticeOpen is what a second start gets; the Fight tab asks before it
// sends Replace.
func errPracticeOpen() error {
	return apperror.NewConflict("you already have a practice open; end it or replace it")
}

func (s *practiceService) Current(ctx context.Context, campaignID string, v Viewer) (*RunView, error) {
	if err := requireDM(v); err != nil {
		return nil, err
	}
	out := &RunView{Ready: []Summary{}, Planned: []Summary{}, StatBlocks: []StatBlock{}}
	row, found, err := s.repo.GetPractice(ctx, campaignID, v.UserID)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	if found {
		run, err := decodeRun(row)
		if err != nil {
			return nil, err
		}
		if err := unlinkHidden(ctx, s.pages, campaignID, run, v); err != nil {
			return nil, err
		}
		out.Run, out.Version = run, row.Version
	}
	out.Practice = true
	if pt, err := s.pages.PickerTypes(ctx, campaignID); err != nil {
		slog.Warn("encounters: stat blocks unavailable for the practice", slog.String("campaign_id", campaignID), slog.Any("error", err))
	} else {
		out.StatBlocks, out.HeroView = practiceBlocks(pt)
		out.Conditions = pt.Conditions
	}
	return out, nil
}

// practiceBlocks keeps only the stat blocks the game system says roll
// privately, marked for a practice, so a fold in a practice can never mount a
// widget that would roll for the table. Without the system's word there are
// none and the fold shows the page's numbers instead.
func practiceBlocks(pt PickerTypes) ([]StatBlock, *StatBlock) {
	out := []StatBlock{}
	if pt.Practice == nil {
		return out, nil
	}
	for _, b := range pt.StatBlocks {
		if slices.Contains(pt.Practice.PrivateRolls, b.Widget) {
			b.Practice = true
			out = append(out, b)
		}
	}
	var hero *StatBlock
	if pt.Practice.HeroView != "" && len(pt.Practice.HeroTypes) > 0 {
		hero = &StatBlock{Widget: pt.Practice.HeroView, SystemID: pt.Practice.SystemID,
			TypeIDs: append([]int{}, pt.Practice.HeroTypes...), Practice: true}
	}
	return out, hero
}

// fillHeroStamina sets each hero line's Stamina from the hero's page, read
// only, when the game system names the fields. A line whose page has no
// number keeps the box empty for the Director to type.
func fillHeroStamina(ctx context.Context, pages PageDirectory, campaignID string, v Viewer, pr *PracticeRules, run *Run) {
	if pr == nil || pr.HeroStamina == "" {
		return
	}
	var ids []string
	for _, l := range run.Lines {
		if l.Kind == LineHero && l.EntityID != "" {
			ids = append(ids, l.EntityID)
		}
	}
	if len(ids) == 0 {
		return
	}
	keys := []string{pr.HeroStamina}
	if pr.HeroStaminaNow != "" {
		keys = append(keys, pr.HeroStaminaNow)
	}
	read := pages.Fields
	if lp, ok := pages.(layeredPages); ok {
		read = lp.LayeredFields
	}
	fields, err := read(ctx, campaignID, ids, keys, v)
	if err != nil {
		slog.Warn("encounters: hero Stamina unavailable for the practice", slog.String("campaign_id", campaignID), slog.Any("error", err))
		return
	}
	for i, l := range run.Lines {
		if l.Kind != LineHero || len(l.HP) == 0 {
			continue
		}
		most, ok := staminaOf(fields[l.EntityID][pr.HeroStamina])
		if !ok || most < 1 {
			continue
		}
		run.Lines[i].Max = &most
		// Nil is full; a hero below full, or dying, starts where the sheet is.
		if now, ok := staminaOf(fields[l.EntityID][pr.HeroStaminaNow]); ok && now < most {
			run.Lines[i].HP[0] = &now
		}
	}
}

// layeredPages is a PageDirectory that can read fields as a hero's
// transformations leave them, so a practice starts from the Stamina the
// hero sheet shows.
type layeredPages interface {
	LayeredFields(ctx context.Context, campaignID string, ids, keys []string, v Viewer) (map[string]map[string]string, error)
}

// staminaOf reads a Stamina field within the fight's own limits.
func staminaOf(s string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < -MaxHitPoints || n > MaxHitPoints {
		return 0, false
	}
	return n, true
}

func (s *practiceService) Start(ctx context.Context, campaignID string, v Viewer, in PracticeStart) (*RunView, error) {
	if err := requireDM(v); err != nil {
		return nil, err
	}
	encID, creatureID := strings.TrimSpace(in.EncounterID), strings.TrimSpace(in.CreatureID)
	if (encID == "") == (creatureID == "") {
		return nil, errInvalid("name one encounter or one creature to practise")
	}
	var e *Encounter
	var err error
	if encID != "" {
		// Get refuses an encounter of another campaign, or on a page the
		// viewer may not open, as not found. Unlike a real start it takes one
		// still being planned: trying it out is the point.
		if e, err = s.enc.Get(ctx, campaignID, encID, v); err != nil {
			return nil, err
		}
		if e.Kind == KindScene {
			return nil, errInvalid("a scene shows things to players, so it can't be practised")
		}
	} else if e, err = s.tryOut(ctx, campaignID, creatureID, v); err != nil {
		return nil, err
	}
	run := newRun(e)
	started := s.now().UTC()
	run.StartedAt = &started
	layOutFight(ctx, s.pages, s.pools, s.now, campaignID, v, run)
	if pt, err := s.pages.PickerTypes(ctx, campaignID); err == nil {
		fillHeroStamina(ctx, s.pages, campaignID, v, pt.Practice, run)
	}
	raw, err := json.Marshal(run)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	if in.Replace {
		if err := s.repo.ReplacePractice(ctx, campaignID, v.UserID, raw); err != nil {
			return nil, apperrorInternal(err)
		}
	} else {
		ok, err := s.repo.CreatePractice(ctx, campaignID, v.UserID, raw)
		if err != nil {
			return nil, apperrorInternal(err)
		}
		if !ok {
			return nil, errPracticeOpen()
		}
	}
	return s.Current(ctx, campaignID, v)
}

// tryOut builds a fight in memory, never saved as an encounter: the
// campaign's heroes the viewer may see against one creature.
func (s *practiceService) tryOut(ctx context.Context, campaignID, creatureID string, v Viewer) (*Encounter, error) {
	acc, err := s.pages.Access(ctx, campaignID, creatureID, v)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	if !acc.Exists || !acc.CanView {
		return nil, errNotFound("creature not found")
	}
	names, err := s.pages.Names(ctx, campaignID, []string{creatureID}, v)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	name, ok := names[creatureID]
	if !ok {
		return nil, errNotFound("creature not found")
	}
	e := &Encounter{Name: name + ", tried out", Heroes: []Hero{},
		Creatures: []Creature{{ID: "c-" + creatureID, EntityID: creatureID, Name: name, Count: 1}}}
	pt, err := s.pages.PickerTypes(ctx, campaignID)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	if len(pt.Heroes) > 0 {
		heroes, err := s.pages.Heroes(ctx, campaignID, pt.Heroes, v)
		if err != nil {
			return nil, apperrorInternal(err)
		}
		for _, h := range heroes {
			e.Heroes = append(e.Heroes, Hero(h))
		}
	}
	return e, nil
}

func (s *practiceService) Save(ctx context.Context, campaignID string, v Viewer, in RunSave) (*RunView, error) {
	if err := requireDM(v); err != nil {
		return nil, err
	}
	run, err := validateRun(in.Run)
	if err != nil {
		return nil, err
	}
	row, found, err := s.repo.GetPractice(ctx, campaignID, v.UserID)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	if !found || in.Version != row.Version {
		return nil, errPracticeChanged()
	}
	stored, err := decodeRun(row)
	if err != nil {
		return nil, err
	}
	// What the practice is and which pages its lines are come from the
	// stored practice, never from the save.
	pages := make(map[string]string, len(stored.Lines))
	for _, l := range stored.Lines {
		pages[l.ID] = l.EntityID
	}
	run.EncounterID, run.Name = stored.EncounterID, stored.Name
	run.Kind, run.Shows, run.StartedAt, run.PlayedAt = stored.Kind, nil, stored.StartedAt, nil
	keepRules(run, stored)
	for i := range run.Lines {
		run.Lines[i].EntityID = pages[run.Lines[i].ID]
	}
	raw, err := json.Marshal(run)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	ok, err := s.repo.UpdatePractice(ctx, campaignID, v.UserID, raw, row.Version)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	if !ok {
		return nil, errPracticeChanged()
	}
	return s.Current(ctx, campaignID, v)
}

func (s *practiceService) End(ctx context.Context, campaignID string, v Viewer) (*EndReport, error) {
	if err := requireDM(v); err != nil {
		return nil, err
	}
	row, ended, err := s.repo.EndPractice(ctx, campaignID, v.UserID)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	out := &EndReport{Lines: []string{}}
	if !ended {
		return out, nil
	}
	if run, err := decodeRun(row); err == nil {
		out.Name = run.Name
	}
	out.Note = PracticeOverLine
	return out, nil
}
