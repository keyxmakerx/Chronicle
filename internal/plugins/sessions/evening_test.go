package sessions

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

type fakeEveningRepo struct{ rows map[string]EveningRow }

func (f *fakeEveningRepo) Get(_ context.Context, sid, date string) (EveningRow, error) {
	return f.rows[sid+date], nil
}
func (f *fakeEveningRepo) Change(_ context.Context, sid, date string, fn func(*EveningRow)) error {
	r := f.rows[sid+date]
	fn(&r)
	f.rows[sid+date] = r
	return nil
}

type fakeEveningSource struct {
	moments  []EveningMoment
	from, to time.Time
	answered []string
}

func (f *fakeEveningSource) Moments(_ context.Context, _ string, _ permissions.Viewer, from, to time.Time) ([]EveningMoment, int, error) {
	f.from, f.to = from, to
	return append([]EveningMoment(nil), f.moments...), 7, nil
}
func (f *fakeEveningSource) Answer(_ context.Context, _ string, _ permissions.Viewer, key, answer string) error {
	f.answered = append(f.answered, key+"="+answer)
	for i := range f.moments {
		if f.moments[i].Key == key {
			f.moments[i].Answer = answer
		}
	}
	return nil
}

// fakeEveningSessions marks a session played the way the real update does:
// only a planned one changes.
type fakeEveningSessions struct {
	SessionService
	sess  Session
	moves int
}

func (f *fakeEveningSessions) GetSession(context.Context, string) (*Session, error) {
	s := f.sess
	return &s, nil
}
func (f *fakeEveningSessions) ListSessions(context.Context, string) ([]Session, error) {
	before, called := "2026-10-03", "2026-10-04"
	return []Session{{ID: "s0", ScheduledDate: &before, Status: StatusCompleted}, {ID: "sx", ScheduledDate: &called, Status: StatusCancelled}, f.sess}, nil
}
func (f *fakeEveningSessions) MoveSession(_ context.Context, _ string, in UpdateSessionInput) (*Session, []string, error) {
	f.moves++
	if f.sess.Status != StatusPlanned {
		return nil, nil, nil
	}
	f.sess.Status = in.Status.Val(f.sess.Status)
	return &Session{ID: "next"}, nil, nil
}

var (
	eveningDirector = permissions.RequestViewer(permissions.RoleOwner, "gm")
	eveningAt       = func(h, m int) time.Time { return time.Date(2026, 10, 10, h, m, 0, 0, time.UTC) }
)

func eveningRig(sess Session) (*EveningService, *fakeEveningSessions, *fakeEveningSource, *fakeEveningRepo, *fakeLineRepo) {
	nights, lines := tonightRig([]Session{sess}, nil)
	svc := &fakeEveningSessions{sess: sess}
	src := &fakeEveningSource{moments: []EveningMoment{
		{Key: "test:t1", Kind: MomentTest, At: eveningAt(21, 0), Choices: []string{"Found", "Lost"}},
		{Key: "fight:f1", Kind: MomentFight, At: eveningAt(20, 0), Choices: []string{"The heroes won"}},
	}}
	repo := &fakeEveningRepo{rows: map[string]EveningRow{}}
	s := NewEveningService(nights, svc, lines, repo, src)
	s.now = func() time.Time { return eveningAt(23, 0) }
	return s, svc, src, repo, lines
}

func plannedNight() Session {
	date, hhmm, tz := "2026-10-10", "19:00", "UTC"
	return Session{ID: "s1", CampaignID: "c1", Name: "Weekly", Status: StatusPlanned, ScheduledDate: &date, ScheduledTime: &hhmm, ScheduledTZ: &tz}
}

func TestEveningRead(t *testing.T) {
	ctx := context.Background()
	sess := plannedNight()
	s, _, _, _, lines := eveningRig(sess)
	lines.lines = []NightLineRow{
		{SessionID: "s1", Date: "2026-10-10", Audience: AudienceMe, CreatedAt: eveningAt(19, 30)},
		{SessionID: "s1", Date: "2026-10-10", Audience: AudienceParty, CreatedAt: eveningAt(20, 30)},
		{SessionID: "s1", Date: "2026-10-10", Audience: AudienceParty, CreatedAt: eveningAt(22, 0)},
	}
	ev, err := s.Tonight(ctx, "c1", eveningDirector)
	if err != nil || ev == nil {
		t.Fatalf("tonight = %+v, %v", ev, err)
	}
	if len(ev.Moments) != 3 || ev.Moments[0].Kind != MomentFight || ev.Moments[1].Kind != MomentLines || ev.Moments[2].Kind != MomentTest {
		t.Fatalf("moments out of order: %+v", ev.Moments)
	}
	if ev.Moments[1].Count != 2 {
		t.Errorf("lines counted = %d, want the two shared with the party", ev.Moments[1].Count)
	}
	if ev.Number != 2 {
		t.Errorf("number = %d, want the second night, a cancelled one not counted", ev.Number)
	}
	if ev.Open != 2 || ev.Rolls != 7 {
		t.Errorf("open = %d, rolls = %d", ev.Open, ev.Rolls)
	}
	for _, role := range []int{permissions.RolePlayer, permissions.RoleScribe} {
		v := permissions.RequestViewer(role, "p")
		if _, err := s.Tonight(ctx, "c1", v); err == nil {
			t.Errorf("role %d read the evening", role)
		}
		if _, err := s.End(ctx, &sess, "2026-10-10", v); err == nil {
			t.Errorf("role %d ended the evening", role)
		}
	}
	if _, err := s.Read(ctx, &sess, "2026-10-11", eveningDirector); err == nil {
		t.Error("read a date the game night is not on")
	}
}

func TestEveningWindow(t *testing.T) {
	for _, tc := range []struct{ name, hhmm, tz, from string }{
		{"an evening game", "19:00", "UTC", "2026-10-10T12:00:00Z"},
		{"a morning game", "10:00", "UTC", "2026-10-10T08:00:00Z"},
		{"no time", "", "UTC", "2026-10-10T12:00:00Z"},
		{"the table's own zone", "19:00", "America/Chicago", "2026-10-10T17:00:00Z"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			from, to, ok := eveningWindow(&Session{ScheduledTime: &tc.hhmm, ScheduledTZ: &tc.tz}, "2026-10-10")
			if !ok || from.Format(time.RFC3339) != tc.from || to.Sub(from) != eveningSpan {
				t.Errorf("window = %v to %v, %v", from, to, ok)
			}
		})
	}
}

func TestEveningAnswer(t *testing.T) {
	ctx := context.Background()
	sess := plannedNight()
	s, _, src, repo, _ := eveningRig(sess)
	answer := func(key, a string) (*Evening, error) {
		return s.Answer(ctx, &sess, "2026-10-10", eveningDirector, key, a)
	}
	if ev, err := answer("fight:f1", "The heroes won"); err != nil || ev.Open != 1 {
		t.Fatalf("fight answer: %+v, %v", ev, err)
	}
	if _, err := answer("fight:f1", "Everyone died"); err == nil {
		t.Error("took an end the moment does not offer")
	}
	if _, err := answer("fight:another-night", "The heroes won"); err == nil {
		t.Error("answered a moment that is not this night's")
	}
	// Not played never reaches the test, and a later result takes its place.
	before := len(src.answered)
	ev, err := answer("test:t1", NotPlayed)
	if err != nil || ev.Open != 0 || ev.Moments[1].Answer != NotPlayed {
		t.Fatalf("not played: %+v, %v", ev, err)
	}
	for _, a := range src.answered[before:] {
		if a != "test:t1=" {
			t.Errorf("the test was given %q", a)
		}
	}
	if ev, err = answer("test:t1", "Found"); err != nil || ev.Moments[1].Answer != "Found" {
		t.Fatalf("after a result: %+v, %v", ev, err)
	}
	if n := repo.rows["s12026-10-10"].Notes.NotPlayed; len(n) != 0 {
		t.Errorf("still marked not played: %v", n)
	}
}

func TestEveningSave(t *testing.T) {
	ctx := context.Background()
	sess := plannedNight()
	s, _, _, _, _ := eveningRig(sess)
	ev, err := s.Save(ctx, &sess, "2026-10-10", eveningDirector, EveningInput{Where: patch.Of("Hollow Ferry"), LeftOut: patch.Of([]string{"test:t1"}), ForNextTime: patch.Of("  The gate \n opens ")})
	if err != nil || !ev.Moments[1].LeftOut || ev.ForNextTime != "The gate opens" {
		t.Fatalf("saved = %+v, %v", ev, err)
	}
	ev, err = s.Save(ctx, &sess, "2026-10-10", eveningDirector, EveningInput{LeftOut: patch.Of([]string{})})
	if err != nil || ev.Moments[1].LeftOut || ev.Where != "Hollow Ferry" || ev.ForNextTime != "The gate opens" {
		t.Errorf("a partial save changed more than it named: %+v, %v", ev, err)
	}
}

func TestEveningEnd(t *testing.T) {
	ctx := context.Background()
	const date = "2026-10-10"
	t.Run("ends once, and keep playing leaves the night played", func(t *testing.T) {
		sess := plannedNight()
		s, svc, _, _, _ := eveningRig(sess)
		out, err := s.End(ctx, &sess, date, eveningDirector)
		if err != nil || out.Already || out.Next == nil || out.Evening.EndedAt == nil || svc.sess.Status != StatusCompleted {
			t.Fatalf("first end = %+v, %v", out, err)
		}
		// The second press still holds the session as it was before the first.
		again, err := s.End(ctx, &sess, date, eveningDirector)
		if err != nil || !again.Already || again.Next != nil || !again.Evening.EndedAt.Equal(*out.Evening.EndedAt) {
			t.Fatalf("second end = %+v, %v", again, err)
		}
		ev, err := s.KeepPlaying(ctx, &svc.sess, date, eveningDirector)
		if err != nil || ev.EndedAt != nil || svc.sess.Status != StatusCompleted {
			t.Errorf("keep playing = %+v, status %s, %v", ev, svc.sess.Status, err)
		}
	})
	t.Run("not before its day, and not when called off", func(t *testing.T) {
		sess := plannedNight()
		s, svc, _, _, _ := eveningRig(sess)
		s.now = func() time.Time { return eveningAt(0, 0).AddDate(0, 0, -2) }
		if _, err := s.End(ctx, &sess, date, eveningDirector); err == nil || svc.moves != 0 {
			t.Errorf("ended a night still ahead: %v", err)
		}
		sess.Status = StatusCancelled
		s.now = func() time.Time { return eveningAt(23, 0) }
		if _, err := s.End(ctx, &sess, date, eveningDirector); err == nil || svc.moves != 0 {
			t.Errorf("ended a night that was called off: %v", err)
		}
	})
	t.Run("a later date of a series leaves the row alone", func(t *testing.T) {
		sess := plannedNight()
		first, weekly := "2026-10-03", RecurrenceWeekly
		sess.ScheduledDate, sess.IsRecurring, sess.RecurrenceType, sess.RecurrenceInterval = &first, true, &weekly, 1
		s, svc, _, _, _ := eveningRig(sess)
		out, err := s.End(ctx, &sess, date, eveningDirector)
		if err != nil || out.Evening.EndedAt == nil || svc.moves != 0 {
			t.Errorf("end = %+v, moves %d, %v", out, svc.moves, err)
		}
	})
}

// The recap is offered what was kept, as sentences, and nothing else of the
// Director's.
func TestEveningRecapLines(t *testing.T) {
	ev := &Evening{Where: "The gatehouse", ForNextTime: "The traitor wakes", Moments: []EveningMoment{
		{Kind: MomentFight, Name: "Ambush at the gate", Answer: "They got away"},
		{Kind: MomentTest, Name: "Who goes there?"},
		{Kind: MomentLines, Count: 3},
		{Kind: MomentTest, Name: "The climb", Answer: NotPlayed},
		{Kind: MomentFight, Name: "The secret duel", Answer: "Lost", LeftOut: true},
	}}
	want := []string{"Ambush at the gate. They got away.", "Who goes there?", "Where the party stopped: The gatehouse."}
	if got := ev.recapLines(); !slices.Equal(got, want) {
		t.Errorf("recapLines = %q, want %q", got, want)
	}
}

// The sentences stand beside the editor while a Director writes, and in no one
// else's page or answer.
func TestLogbookNight_KeptBesideTheRecap(t *testing.T) {
	sess := plannedNight()
	s, _, src, _, _ := eveningRig(sess)
	src.moments[1].Name, src.moments[1].Answer = "Ambush <b>at</b> the gate", "The heroes won"
	sess.CampaignID = "camp-1"
	h := nightHandler(&sess)
	h.SetEveningService(s)
	const line = "Ambush &lt;b&gt;at&lt;/b&gt; the gate. The heroes won."
	for name, tt := range map[string]struct {
		who  reader
		want bool
	}{
		"owner writing":  {reader{role: campaigns.RoleOwner, user: "gm", write: true}, true},
		"owner reading":  {reader{role: campaigns.RoleOwner, user: "gm"}, false},
		"scribe writing": {reader{role: campaigns.RoleScribe, user: "s", write: true}, false},
		"player":         {reader{role: campaigns.RolePlayer, user: "p", write: true}, false},
	} {
		tt.who.date = "2026-10-10"
		if out := nightFragment(t, h, "s1", tt.who); strings.Contains(out, line) != tt.want {
			t.Errorf("%s: shown = %v, want %v", name, !tt.want, tt.want)
		}
	}
}
