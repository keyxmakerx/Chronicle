package tablelimits

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// fakeRepo keeps limits per user, and records every user id it is asked for.
type fakeRepo struct {
	rows    map[string][]Row
	asked   []string
	members []string
	pauseAt time.Time
	err     error
}

func (f *fakeRepo) ListOwn(_ context.Context, _, user string) ([]Row, error) {
	f.asked = append(f.asked, user)
	return append([]Row(nil), f.rows[user]...), f.err
}

func (f *fakeRepo) Set(_ context.Context, _, user string, r Row) error {
	f.asked = append(f.asked, user)
	var kept []Row
	for _, b := range f.rows[user] {
		if b.Own != r.Own || !strings.EqualFold(b.Topic, r.Topic) {
			kept = append(kept, b)
		}
	}
	if r.Level != Fine {
		kept = append(kept, r)
	}
	f.rows[user] = kept
	return f.err
}

func (f *fakeRepo) Combined(context.Context, string) ([]Row, error) {
	var out []Row
	for _, rows := range f.rows {
		out = append(out, rows...)
	}
	return out, f.err
}

func (f *fakeRepo) OtherMembers(context.Context, string) ([]string, error)     { return f.members, f.err }
func (f *fakeRepo) CopyToMember(context.Context, string, string, string) error { return f.err }
func (f *fakeRepo) AskPause(_ context.Context, _ string, at time.Time) error {
	f.pauseAt = at
	return f.err
}

func (f *fakeRepo) PauseWaiting(_ context.Context, _ string, since time.Time) (bool, error) {
	return f.pauseAt.After(since), f.err
}

func (f *fakeRepo) SettlePause(context.Context, string) error {
	f.pauseAt = time.Time{}
	return f.err
}

type fakePub struct{ sent []string }

func (p *fakePub) PauseChanged(campaignID string) { p.sent = append(p.sent, campaignID) }

var (
	owner  = Viewer{UserID: "u-own", Member: true, Owner: true, Director: true}
	coDM   = Viewer{UserID: "u-co", Member: true, Director: true}
	player = Viewer{UserID: "u-pat", Member: true}
	quinn  = Viewer{UserID: "u-quinn", Member: true}
	// A site admin looking in has a role but no membership.
	visitor = Viewer{UserID: "u-vis", Director: true}
)

func newSvc() (*service, *fakeRepo, *fakePub) {
	repo, pub := &fakeRepo{rows: map[string][]Row{}}, &fakePub{}
	return NewService(repo, pub).(*service), repo, pub
}

func status(err error) int {
	if err == nil {
		return 0
	}
	var ae *apperror.AppError
	if errors.As(err, &ae) {
		return ae.Code
	}
	return -1
}

// TestWhoMay is the access matrix: each action for each kind of viewer.
func TestWhoMay(t *testing.T) {
	ctx := context.Background()
	acts := []struct {
		name string
		do   func(s *service, v Viewer) error
		want map[string]int
	}{
		{"read own", func(s *service, v Viewer) error { _, err := s.Mine(ctx, "c1", v); return err },
			map[string]int{"owner": 403, "coDM": 0, "player": 0, "visitor": 403}},
		{"set own", func(s *service, v Viewer) error {
			_, err := s.Set(ctx, "c1", v, SetInput{Topic: "torture", Level: "no"})
			return err
		}, map[string]int{"owner": 403, "coDM": 0, "player": 0, "visitor": 403}},
		{"read the table's", func(s *service, v Viewer) error { _, err := s.Table(ctx, "c1", v); return err },
			map[string]int{"owner": 0, "coDM": 0, "player": 404, "visitor": 404}},
		{"ask to pause", func(s *service, v Viewer) error { _, err := s.AskPause(ctx, "c1", v); return err },
			map[string]int{"owner": 403, "coDM": 403, "player": 0, "visitor": 403}},
		{"read the pause", func(s *service, v Viewer) error { _, err := s.PauseWaiting(ctx, "c1", v); return err },
			map[string]int{"owner": 0, "coDM": 0, "player": 404, "visitor": 404}},
		{"settle the pause", func(s *service, v Viewer) error { return s.SettlePause(ctx, "c1", v) },
			map[string]int{"owner": 0, "coDM": 0, "player": 404, "visitor": 404}},
	}
	viewers := map[string]Viewer{"owner": owner, "coDM": coDM, "player": player, "visitor": visitor}
	for _, a := range acts {
		for name, v := range viewers {
			s, _, _ := newSvc()
			if got := status(a.do(s, v)); got != a.want[name] {
				t.Errorf("%s as %s = %d, want %d", a.name, name, got, a.want[name])
			}
		}
	}
}

func TestOwnLimitsStayOwn(t *testing.T) {
	ctx := context.Background()
	s, repo, _ := newSvc()
	if _, err := s.Set(ctx, "c1", player, SetInput{Own: "  Teeth\u200b\n coming   loose ", Level: "no"}); err != nil {
		t.Fatal(err)
	}
	res, err := s.Set(ctx, "c1", quinn, SetInput{Topic: "spiders", Level: "fade"})
	if err != nil {
		t.Fatal(err)
	}
	if want := (Listing{No: []string{}, Fade: []string{"Spiders and insects"}}); !reflect.DeepEqual(res.Sees, want) {
		t.Errorf("Quinn's answer = %+v, want only their own %+v", res.Sees, want)
	}
	repo.asked = nil
	mine, err := s.Mine(ctx, "c1", quinn)
	if err != nil || len(mine.Own) != 0 {
		t.Errorf("Quinn's page = %+v, %v", mine, err)
	}
	if !reflect.DeepEqual(repo.asked, []string{quinn.UserID}) {
		t.Errorf("read the limits of %v", repo.asked)
	}
	l, err := s.Table(ctx, "c1", owner)
	if err != nil || !reflect.DeepEqual(l.No, []string{"Teeth coming loose"}) || !reflect.DeepEqual(l.Fade, []string{"Spiders and insects"}) {
		t.Errorf("table = %+v, %v", l, err)
	}
}

func TestSetChecks(t *testing.T) {
	ctx := context.Background()
	for name, tt := range map[string]struct {
		in   SetInput
		want int
	}{
		"unknown topic":    {SetInput{Topic: "nope", Level: "no"}, 422},
		"unknown level":    {SetInput{Topic: "torture", Level: "x"}, 422},
		"both":             {SetInput{Topic: "torture", Own: "x", Level: "no"}, 422},
		"neither":          {SetInput{Own: " \u200b ", Level: "no"}, 422},
		"too long":         {SetInput{Own: strings.Repeat("é", MaxTopic+1), Level: "no"}, 422},
		"as long as it is": {SetInput{Own: strings.Repeat("é", MaxTopic), Level: "no"}, 0},
	} {
		s, _, _ := newSvc()
		if _, err := s.Set(ctx, "c1", player, tt.in); status(err) != tt.want {
			t.Errorf("%s = %v, want %d", name, err, tt.want)
		}
	}
	s, repo, _ := newSvc()
	if res, err := s.Set(ctx, "c1", player, SetInput{Own: "TORTURE", Level: "no"}); err != nil || res.Key != "torture" || repo.rows[player.UserID][0].Own {
		t.Errorf("typing a listed topic = %+v, %v", res, err)
	}
	for i := range MaxOwn {
		if _, err := s.Set(ctx, "c1", player, SetInput{Own: "own " + strings.Repeat("x", i+1), Level: "no"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Set(ctx, "c1", player, SetInput{Own: "one more", Level: "no"}); status(err) != 422 {
		t.Errorf("past the most = %v", err)
	}
	if _, err := s.Set(ctx, "c1", player, SetInput{Own: "own x", Level: "fade"}); err != nil {
		t.Errorf("changing one while full = %v", err)
	}
}

// TestPause: the publisher is told the campaign and nothing else, repeats are
// limited per person without holding up anyone else, and an old ask lapses.
func TestPause(t *testing.T) {
	ctx := context.Background()
	s, _, pub := newSvc()
	now := time.Date(2026, 1, 1, 20, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	for range askBurst {
		if _, err := s.AskPause(ctx, "c1", player); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.AskPause(ctx, "c1", player); status(err) != http.StatusTooManyRequests {
		t.Errorf("one more = %v", err)
	}
	if _, err := s.AskPause(ctx, "c1", quinn); err != nil {
		t.Errorf("someone else was held up: %v", err)
	}
	if len(pub.sent) != askBurst+1 {
		t.Errorf("told %d times", len(pub.sent))
	}
	if yes, _ := s.PauseWaiting(ctx, "c1", coDM); !yes {
		t.Error("the co-DM is not told a pause waits")
	}
	now = now.Add(PauseWindow + time.Second)
	if yes, _ := s.PauseWaiting(ctx, "c1", owner); yes {
		t.Error("an old ask still waits")
	}
	if _, err := s.AskPause(ctx, "c1", player); err != nil {
		t.Errorf("after the wait = %v", err)
	}
	if len(s.asks.seen) != 1 {
		t.Errorf("the limiter still remembers %d people", len(s.asks.seen))
	}
	if err := s.SettlePause(ctx, "c1", coDM); err != nil {
		t.Fatal(err)
	}
	if yes, _ := s.PauseWaiting(ctx, "c1", owner); yes {
		t.Error("Got it did not clear it for the owner")
	}
}

// TestAlone: who has nobody to be mistaken for.
func TestAlone(t *testing.T) {
	ctx := context.Background()
	for _, tt := range []struct {
		name    string
		v       Viewer
		members []string
		want    bool
	}{
		{"one player", player, []string{"u-pat"}, true},
		{"two players", player, []string{"u-pat", "u-quinn"}, false},
		{"a player and a co-DM", Viewer{UserID: "u-pat", Member: true, CoDMs: []string{"u-co"}}, []string{"u-pat", "u-co"}, true},
		{"a co-DM and a player", Viewer{UserID: "u-co", Member: true, Director: true, CoDMs: []string{"u-co"}}, []string{"u-pat", "u-co"}, false},
	} {
		s, repo, _ := newSvc()
		repo.members = tt.members
		if got, err := s.OnlyPlayer(ctx, "c1", tt.v); err != nil || got != tt.want {
			t.Errorf("%s = %v, %v, want %v", tt.name, got, err, tt.want)
		}
	}
}

// TestCapitals: the same words in other capitals are one limit, for a member
// and in the list, and two emoji are two.
func TestCapitals(t *testing.T) {
	ctx := context.Background()
	s, repo, _ := newSvc()
	for _, in := range []SetInput{{Own: "Clowns", Level: "fade"}, {Own: "clowns", Level: "no"}, {Own: "🕷", Level: "no"}, {Own: "🐍", Level: "no"}} {
		if _, err := s.Set(ctx, "c1", player, in); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Set(ctx, "c1", quinn, SetInput{Own: "CLOWNS", Level: "fade"}); err != nil {
		t.Fatal(err)
	}
	if len(repo.rows[player.UserID]) != 3 {
		t.Errorf("rows = %+v", repo.rows[player.UserID])
	}
	l, err := s.Table(ctx, "c1", owner)
	if err != nil || len(l.No) != 3 || len(l.Fade) != 0 {
		t.Errorf("table = %+v, %v", l, err)
	}
}
