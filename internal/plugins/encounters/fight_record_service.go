package encounters

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// FightRecordService keeps the log of played fights. It takes no viewer: who
// may send a report is the sync route's gate, and what a reader may see is the
// lookup's (AIFights), so no read here is shaped for a person.
type FightRecordService interface {
	// Put stores a Foundry report, a JSON body as DecodeFightInput reads it,
	// under the sender's own key for the fight. A replay updates the same
	// record, and a report of a fight already ended is ignored.
	Put(ctx context.Context, campaignID, key string, body []byte) (*FightPut, error)
	// SaveRun stores a fight the Fight tab has just ended.
	SaveRun(ctx context.Context, campaignID string, run *Run, endedAt time.Time) error
	// Find lists records newest first, up to limit.
	Find(ctx context.Context, campaignID string, f FightFilter, limit int) ([]FightRecord, error)
	// SetOutcome keeps how a fight ended, one of FightOutcomes, or "" to take
	// it back.
	SetOutcome(ctx context.Context, campaignID, id, outcome string) error
}

type fightRecordService struct {
	repo FightRecordRepository
	now  func() time.Time
}

// NewFightRecordService builds the fight log service over its repository.
func NewFightRecordService(repo FightRecordRepository) FightRecordService {
	return &fightRecordService{repo: repo, now: time.Now}
}

func (s *fightRecordService) Put(ctx context.Context, campaignID, key string, body []byte) (*FightPut, error) {
	if !ValidFightKey(key) {
		return nil, errFightInput("the fight key must be letters and digits, 1 to 40 characters")
	}
	in, err := DecodeFightInput(body)
	if err != nil {
		return nil, err
	}
	return s.store(ctx, campaignID, FightOriginFoundry, key, in)
}

// store validates a report and writes it.
func (s *fightRecordService) store(ctx context.Context, campaignID, origin, key string, in FightInput) (*FightPut, error) {
	in, err := validateFight(in)
	if err != nil {
		return nil, err
	}
	// A fight said to be over with no end time ended when it was told.
	if in.Status == FightEnded && in.EndedAt == nil {
		t := s.now().UTC()
		in.EndedAt = &t
	}
	if in.Status == FightRunning {
		in.EndedAt = nil
	}
	doc, err := json.Marshal(fightDoc{Scene: in.Scene, Outcome: in.Outcome, Combatants: in.Combatants, Events: in.Events})
	if err != nil {
		return nil, apperrorInternal(err)
	}
	id, status, err := s.repo.Upsert(ctx, campaignID, FightRow{
		Origin: origin, OriginKey: key, EncounterID: in.EncounterID, Name: in.Name, Status: in.Status,
		Rounds: in.Round, StartedAt: in.StartedAt, EndedAt: in.EndedAt, Data: doc,
	}, MaxFightRecords)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	return &FightPut{ID: id, Status: status}, nil
}

func (s *fightRecordService) SaveRun(ctx context.Context, campaignID string, run *Run, endedAt time.Time) error {
	in := fightFromRun(run, endedAt)
	// The key is the encounter plus the end time, so ending the same
	// encounter again later is a new record.
	enc := run.EncounterID
	if enc == "" {
		enc = "run"
	}
	_, err := s.store(ctx, campaignID, FightOriginChronicle, enc+"-"+strconv.FormatInt(endedAt.UnixMilli(), 10), in)
	return err
}

func (s *fightRecordService) Find(ctx context.Context, campaignID string, f FightFilter, limit int) ([]FightRecord, error) {
	rows, err := s.repo.Find(ctx, campaignID, f, limit)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	out := make([]FightRecord, 0, len(rows))
	for _, r := range rows {
		rec := FightRecord{
			ID: r.ID, CampaignID: campaignID, Origin: r.Origin, OriginKey: r.OriginKey, EncounterID: r.EncounterID,
			Name: r.Name, Status: r.Status, Rounds: r.Rounds, StartedAt: r.StartedAt, EndedAt: r.EndedAt, UpdatedAt: r.UpdatedAt,
		}
		var d fightDoc
		// A document that cannot be read still lists the fight by its columns.
		if json.Unmarshal(r.Data, &d) == nil {
			rec.Scene, rec.Outcome, rec.Combatants, rec.Events = d.Scene, d.Outcome, d.Combatants, d.Events
		}
		out = append(out, rec)
	}
	return out, nil
}

func (s *fightRecordService) SetOutcome(ctx context.Context, campaignID, id, outcome string) error {
	if outcome != "" && !slices.Contains(FightOutcomes, outcome) {
		return errFightInput("that is not one of the ways a fight can end")
	}
	found, err := s.repo.SetOutcome(ctx, campaignID, id, outcome)
	if err != nil {
		return apperrorInternal(err)
	}
	if !found {
		return apperror.NewNotFound("that fight is no longer in the log")
	}
	return nil
}

// fightFromRun reads a fight the Fight tab ran as a record: the heroes and
// creatures as combatants, a creature never brought in as hidden (the table
// never saw it), and each line's conditions as events in the last round. The
// Fight tab does not log turns or damage, so there is nothing else to say.
// Text a line carries is made to fit the record's limits here, so one odd
// name or condition cannot make validation refuse the whole fight.
func fightFromRun(run *Run, endedAt time.Time) FightInput {
	started := endedAt
	if run.StartedAt != nil {
		started = *run.StartedAt
	}
	ended := endedAt
	in := FightInput{
		Name: fitFightText(run.Name, "", MaxFightName, "Unnamed fight"), EncounterID: run.EncounterID, Status: FightEnded,
		StartedAt: started, EndedAt: &ended, Round: run.Round,
		Combatants: []FightCombatant{}, Events: []FightEvent{},
	}
	for i, l := range run.Lines {
		key := "c" + strconv.Itoa(i+1)
		side := SideHeroes
		if l.Kind == LineCreature {
			side = SideEnemies
		}
		suffix := ""
		if n := len(l.HP); l.Kind == LineCreature && n > 1 {
			suffix = " ×" + strconv.Itoa(n)
		}
		in.Combatants = append(in.Combatants, FightCombatant{
			Key: key, Name: fitFightText(l.Name, suffix, MaxFightCombName, "Unnamed"), Side: side,
			Hidden: l.Kind == LineCreature && l.Waiting,
			PageID: l.EntityID, Down: lineDown(l),
		})
		for _, c := range l.Conds {
			// A label validation would refuse is left out; the rest of the
			// fight is still worth keeping.
			label, err := plainFightText("a condition", c, MaxFightLabel)
			if err != nil || label == "" {
				continue
			}
			in.Events = append(in.Events, FightEvent{Round: run.Round, Kind: EventCondition, Who: key, Label: label})
		}
	}
	return in
}

// fitFightText returns name as plain text, cut on a rune boundary so that
// name plus suffix is at most max runes, or fallback when nothing is left once
// markup is stripped. The suffix is never cut.
func fitFightText(name, suffix string, max int, fallback string) string {
	name = strings.ToValidUTF8(name, "")
	// Strip first, with room for any length: cutting first could leave half a
	// tag behind that validation then reads differently.
	clean, err := plainFightText("name", name, utf8.RuneCountInString(name)+1)
	if err != nil || clean == "" {
		clean = fallback
	}
	if room := max - utf8.RuneCountInString(suffix); utf8.RuneCountInString(clean) > room {
		clean = strings.TrimSpace(string([]rune(clean)[:room]))
		if clean == "" {
			clean = fallback
		}
	}
	return clean + suffix
}
