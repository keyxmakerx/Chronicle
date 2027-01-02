package app

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/encounters"
	"github.com/keyxmakerx/chronicle/internal/plugins/pagetests"
	"github.com/keyxmakerx/chronicle/internal/plugins/rolls"
	"github.com/keyxmakerx/chronicle/internal/plugins/sessions"
)

// eveningSource reads a night's fights, tests and rolls for ending it. Any of
// the three may be nil while its plugin is degraded; the night then ends
// without it.
type eveningSource struct {
	fights encounters.FightRecordService
	tests  pagetests.Service
	rolls  rolls.Service
}

var _ sessions.EveningSource = eveningSource{}

func (s eveningSource) Moments(ctx context.Context, campaignID string, v permissions.Viewer, from, to time.Time) ([]sessions.EveningMoment, int, error) {
	var out []sessions.EveningMoment
	if s.fights != nil {
		recs, err := s.fights.Find(ctx, campaignID, encounters.FightFilter{From: from, To: to}, encounters.MaxFightRecords)
		if err != nil {
			return nil, 0, err
		}
		for _, r := range recs {
			out = append(out, fightMoment(r))
		}
	}
	if s.tests != nil {
		list, _, err := s.tests.ListAll(ctx, campaignID, eveningTestViewer(v))
		if err != nil {
			return nil, 0, err
		}
		for _, t := range list {
			if m, ok := testMoment(t, from, to); ok {
				out = append(out, m)
			}
		}
	}
	count := 0
	if s.rolls != nil {
		page, err := s.rolls.Search(ctx, campaignID, rolls.Viewer{UserID: v.UserID(), Director: true}, rolls.Filter{From: from, To: to}, rolls.MaxSearch)
		if err != nil {
			return nil, 0, err
		}
		count = len(page.Rolls)
	}
	return out, count, nil
}

func fightMoment(r encounters.FightRecord) sessions.EveningMoment {
	m := sessions.EveningMoment{Key: sessions.MomentFight + ":" + r.ID, Kind: sessions.MomentFight, Name: r.Name,
		At: r.StartedAt, To: r.EndedAt, Answer: r.Outcome, Choices: encounters.FightOutcomes}
	// Foundry may have said it in words of its own.
	if r.Outcome != "" && !slices.Contains(m.Choices, r.Outcome) {
		m.Choices = append([]string{r.Outcome}, m.Choices...)
	}
	return m
}

// testMoment is a test the table worked on that night: one rolled for or given
// its result inside the night. A test only edited or counted by hand before
// the game has neither, and is not part of the evening.
func testMoment(t pagetests.Test, from, to time.Time) (sessions.EveningMoment, bool) {
	in := func(at time.Time) bool { return !at.Before(from) && at.Before(to) }
	var first, last time.Time
	add := func(at time.Time) {
		if !in(at) {
			return
		}
		if first.IsZero() || at.Before(first) {
			first = at
		}
		if at.After(last) {
			last = at
		}
	}
	for _, r := range t.Rolls {
		add(r.At)
	}
	if t.Recorded != nil {
		add(t.Recorded.At)
	}
	if first.IsZero() {
		return sessions.EveningMoment{}, false
	}
	m := sessions.EveningMoment{Key: sessions.MomentTest + ":" + t.ID, Kind: sessions.MomentTest, Name: t.Name, At: first}
	if last.After(first) {
		m.To = &last
	}
	for _, r := range t.Results {
		m.Choices = append(m.Choices, r.Label)
	}
	if t.Recorded != nil {
		m.Answer = t.Recorded.Label
		if !slices.Contains(m.Choices, m.Answer) {
			m.Choices = append(m.Choices, m.Answer)
		}
	}
	return m, true
}

func eveningTestViewer(v permissions.Viewer) pagetests.Viewer {
	return pagetests.Viewer{UserID: v.UserID(), VisibilityRole: int(v.Role())}
}

func (s eveningSource) Answer(ctx context.Context, campaignID string, v permissions.Viewer, key, answer string) error {
	kind, id, _ := strings.Cut(key, ":")
	switch {
	case kind == sessions.MomentFight && s.fights != nil:
		return s.fights.SetOutcome(ctx, campaignID, id, answer)
	case kind == sessions.MomentTest && s.tests != nil:
		t, err := s.tests.Get(ctx, campaignID, id, eveningTestViewer(v))
		if err != nil {
			return err
		}
		in := pagetests.RecordInput{Version: &t.Version}
		if answer != "" {
			i := slices.IndexFunc(t.Results, func(r pagetests.Result) bool { return r.Label == answer })
			if i < 0 {
				return apperror.NewBadRequest("that is no longer one of this test's results")
			}
			in.Result = t.Results[i].ID
		}
		_, err = s.tests.Record(ctx, campaignID, id, eveningTestViewer(v), in)
		return err
	}
	return apperror.NewBadRequest("there is nothing to answer there")
}
