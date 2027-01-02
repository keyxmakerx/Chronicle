package sessions

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/patch"
)

// racingRepo runs `between` after the first read of a row, standing for
// another request that lands while this one is still editing its copy.
type racingRepo struct {
	SessionRepository
	between func()
}

func (r *racingRepo) FindByID(ctx context.Context, id string) (*Session, error) {
	s, err := r.SessionRepository.FindByID(ctx, id)
	if err == nil && r.between != nil {
		run := r.between
		r.between = nil
		run()
	}
	return s, err
}

func (f *recapFixture) racing(between func()) SessionService {
	svc := NewSessionService(&racingRepo{SessionRepository: NewSessionRepository(f.db), between: between}, nil, nil)
	svc.(*sessionService).clock = f.svc.(*sessionService).clock
	return svc
}

// An edit that began before a recap was saved must not put the old one back.
func TestDB_NightRecaps_OverlappingEdit(t *testing.T) {
	for _, tt := range []struct {
		name    string
		between func(f *recapFixture)
		edit    UpdateSessionInput
		date    string
		own     string
		dated   map[string]string
	}{
		{"a recap saved meanwhile stays",
			func(f *recapFixture) { f.write(f.id, "", "new") },
			UpdateSessionInput{Name: patch.Of("Renamed")},
			"2026-10-03", "<p>new</p>", map[string]string{}},
		{"a date moved meanwhile stays",
			func(f *recapFixture) {
				f.write(f.id, "", "one")
				if _, err := f.update(UpdateSessionInput{ScheduledDate: patch.Of("2026-10-10")}); err != nil {
					f.t.Fatal(err)
				}
			},
			UpdateSessionInput{Name: patch.Of("Renamed")},
			"2026-10-10", "", map[string]string{"2026-10-03": "<p>one</p>"}},
		{"a second move files recaps from the date the row really has",
			func(f *recapFixture) {
				f.write(f.id, "", "one")
				if _, err := f.update(UpdateSessionInput{ScheduledDate: patch.Of("2026-10-10")}); err != nil {
					f.t.Fatal(err)
				}
				f.write(f.id, "", "ten")
			},
			UpdateSessionInput{ScheduledDate: patch.Of("2026-10-15")},
			"2026-10-15", "", map[string]string{"2026-10-03": "<p>one</p>", "2026-10-10": "<p>ten</p>"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newRecapFixture(t)
			if _, err := f.racing(func() { tt.between(f) }).UpdateSession(context.Background(), f.id, tt.edit); err != nil {
				t.Fatal(err)
			}
			f.expect(f.id, tt.own, tt.dated)
			s, err := f.svc.GetSession(context.Background(), f.id)
			if err != nil {
				t.Fatal(err)
			}
			if got := strPtrVal(s.ScheduledDate); got != tt.date {
				t.Errorf("date = %s, want %s", got, tt.date)
			}
		})
	}
}

type handOnFails struct{ SessionRepository }

func (handOnFails) HandOnNightRecaps(context.Context, string, string, string) error {
	return errors.New("boom")
}

// The night is marked played and the next one made even when recaps cannot be
// handed on; they stay readable on the played night.
func TestDB_NightRecaps_HandOnFails(t *testing.T) {
	f := newRecapFixture(t)
	ctx := context.Background()
	f.write(f.id, "2026-10-10", "two")
	svc := NewSessionService(handOnFails{NewSessionRepository(f.db)}, nil, nil)
	next, err := svc.UpdateSession(ctx, f.id, UpdateSessionInput{Status: patch.Of(StatusCompleted)})
	if err != nil || next == nil {
		t.Fatalf("complete: %v, %v", next, err)
	}
	f.expect(f.id, "", map[string]string{"2026-10-10": "<p>two</p>"})
}

// A recap whose text was deleted in the editor is no recap, so it does not
// block a move.
func TestDB_NightRecaps_ClearedRecapDoesNotClash(t *testing.T) {
	f := newRecapFixture(t)
	ctx := context.Background()
	f.write(f.id, "2026-10-10", "two")
	if _, err := f.update(UpdateSessionInput{IsRecurring: patch.Of(false)}); err != nil {
		t.Fatal(err)
	}
	f.write(f.id, "", "one")
	doc, blank := `{"type":"doc","content":[{"type":"paragraph"}]}`, "<p></p>"
	if err := f.svc.UpdateNightRecap(ctx, f.id, "2026-10-10", &doc, &blank); err != nil {
		t.Fatal(err)
	}
	if _, err := f.update(UpdateSessionInput{ScheduledDate: patch.Of("2026-10-10")}); err != nil {
		t.Fatal(err)
	}
	f.expect(f.id, "<p>one</p>", map[string]string{})
}

// The series' own date, moved to another day, is not a night waiting to be
// written up.
func TestDB_NightRecaps_OwnDateMovedAway(t *testing.T) {
	f := newRecapFixture(t)
	ctx := context.Background()
	clock := func(day int) {
		f.svc.(*sessionService).clock = func() time.Time { return time.Date(2026, 10, day, 12, 0, 0, 0, time.UTC) }
	}
	clock(3)
	if _, err := f.svc.MoveOccurrence(ctx, f.camp, f.id, MoveOccurrenceInput{OccurrenceDate: "2026-10-03", NewDate: "2026-10-26", MovedBy: f.user}); err != nil {
		t.Fatal(err)
	}
	bare, err := f.svc.UnwrittenNights(ctx, f.camp, map[string]bool{}, "", "2026-10-05")
	if err != nil || len(bare) != 0 {
		t.Errorf("unwritten = %+v, %v", bare, err)
	}
	last, err := f.svc.LastNightToWriteUp(ctx, f.camp, "2026-10-05")
	if err != nil || last != nil {
		t.Errorf("write-up card = %+v, %v", last, err)
	}
}
