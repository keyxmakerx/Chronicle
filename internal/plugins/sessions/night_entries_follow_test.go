package sessions

import (
	"context"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/patch"
)

// moveRecorder stands in for the night entries behind a moving night.
type moveRecorder struct {
	moves  [][2]NightRef
	handed [][3]string
}

func (m *moveRecorder) FollowNight(_ context.Context, _ string, from, to NightRef) error {
	m.moves = append(m.moves, [2]NightRef{from, to})
	return nil
}
func (m *moveRecorder) HandOnSeries(_ context.Context, from, to, date string) error {
	m.handed = append(m.handed, [3]string{from, to, date})
	return nil
}

func oneOffNight(date string) Session {
	return Session{ID: "s1", CampaignID: "c1", Name: "Game night", Status: StatusPlanned, ScheduledDate: &date}
}

func TestUpdateSession_EntriesFollowADateChange(t *testing.T) {
	tests := []struct {
		name  string
		start Session
		in    UpdateSessionInput
		want  [][2]NightRef
	}{
		{"a one-off night's date changes", oneOffNight("2026-12-10"),
			UpdateSessionInput{ScheduledDate: patch.Of("2026-12-12")},
			[][2]NightRef{{{"s1", "2026-12-10", "Game night"}, {"s1", "2026-12-12", "Game night"}}}},
		{"the same date is no move", oneOffNight("2026-12-10"),
			UpdateSessionInput{ScheduledDate: patch.Of("2026-12-10")}, nil},
		{"an edit that leaves the date alone", oneOffNight("2026-12-10"),
			UpdateSessionInput{Summary: patch.Of("About the mill")}, nil},
		{"a rename with a move names both", oneOffNight("2026-12-10"),
			UpdateSessionInput{ScheduledDate: patch.Of("2026-12-12"), Name: patch.Of("The Mill")},
			[][2]NightRef{{{"s1", "2026-12-10", "Game night"}, {"s1", "2026-12-12", "The Mill"}}}},
		{"a series moving its start moves no entry", weeklySeries("2026-12-10"),
			UpdateSessionInput{ScheduledDate: patch.Of("2026-12-12")}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := &moveRecorder{}
			repo := &mockSessionRepo{findByIDFn: func(context.Context, string) (*Session, error) {
				s := tt.start
				return &s, nil
			}}
			svc := newTestSessionService(repo)
			ConfigureNightEntryFollower(svc, rec)
			if _, err := svc.UpdateSession(context.Background(), "s1", tt.in); err != nil {
				t.Fatal(err)
			}
			if len(rec.moves) != len(tt.want) || (len(tt.want) == 1 && rec.moves[0] != tt.want[0]) {
				t.Errorf("moves = %+v, want %+v", rec.moves, tt.want)
			}
		})
	}
}

func TestMoveOccurrence_EntriesFollowTheNight(t *testing.T) {
	rec := &moveRecorder{}
	var created *Session
	repo := &mockSessionRepo{
		findByIDFn: func(_ context.Context, id string) (*Session, error) {
			if created != nil && id == created.ID {
				return created, nil
			}
			s := weeklySeries("2026-11-26")
			return &s, nil
		},
		createFn: func(_ context.Context, _ string, s *Session) error {
			s.ID = "new1"
			created = s
			return nil
		},
	}
	svc := newTestSessionService(repo).(*sessionService)
	svc.clock = func() time.Time { return time.Date(2026, 12, 4, 18, 0, 0, 0, time.UTC) }
	ConfigureNightEntryFollower(svc, rec)
	if _, err := svc.MoveOccurrence(context.Background(), "c1", "s1",
		MoveOccurrenceInput{OccurrenceDate: "2026-12-24", NewDate: "2026-12-26", MovedBy: "u1"}); err != nil {
		t.Fatal(err)
	}
	want := [2]NightRef{{"s1", "2026-12-24", "Thursday game"}, {"new1", "2026-12-26", "Thursday game"}}
	if len(rec.moves) != 1 || rec.moves[0] != want {
		t.Errorf("moves = %+v, want %+v", rec.moves, want)
	}

	t.Run("a refused move moves nothing", func(t *testing.T) {
		rec := &moveRecorder{}
		svc := newTestSessionService(repo).(*sessionService)
		svc.clock = func() time.Time { return time.Date(2026, 12, 4, 18, 0, 0, 0, time.UTC) }
		ConfigureNightEntryFollower(svc, rec)
		if _, err := svc.MoveOccurrence(context.Background(), "c1", "s1",
			MoveOccurrenceInput{OccurrenceDate: "2026-12-25", NewDate: "2026-12-26"}); err == nil {
			t.Fatal("want an error")
		}
		if len(rec.moves) != 0 {
			t.Errorf("moves = %+v", rec.moves)
		}
	})
}

func TestGenerateNextOccurrence_HandsEntriesOn(t *testing.T) {
	rec := &moveRecorder{}
	svc := newTestSessionService(&mockSessionRepo{}).(*sessionService)
	ConfigureNightEntryFollower(svc, rec)
	series := weeklySeries("2026-12-10")
	next, _ := svc.generateNextOccurrence(context.Background(), &series)
	if next == nil || len(rec.handed) != 1 || rec.handed[0] != [3]string{"s1", next.ID, "2026-12-17"} {
		t.Errorf("next = %+v, handed = %+v", next, rec.handed)
	}
}
