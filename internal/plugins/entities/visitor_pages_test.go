package entities

import (
	"context"
	"errors"
	"testing"
	"time"
)

type countingVisitorRepo struct {
	reads int
	err   error
}

func (r *countingVisitorRepo) LastChanged(_ context.Context, ids []string) (map[string]time.Time, error) {
	r.reads++
	return map[string]time.Time{ids[0]: time.Unix(int64(r.reads), 0)}, r.err
}

// Anybody may load the front page as often as they like, so the read behind
// its order runs once for all of them, until it is old or the public
// campaigns are different ones. A failed read is not kept.
func TestVisitorPages_LastChangedIsReadOnce(t *testing.T) {
	ctx, repo := context.Background(), &countingVisitorRepo{err: errors.New("down")}
	v := &VisitorPages{repo: repo}
	if _, err := v.LastChanged(ctx, []string{"a", "b"}); err == nil {
		t.Fatal("a failed read should say so")
	}
	repo.err = nil
	steps := []struct {
		name string
		ids  []string
		age  time.Duration
		want int
	}{
		{"after a failure it reads again", []string{"a", "b"}, 0, 2},
		{"the next visitor gets the same answer", []string{"a", "b"}, 0, 2},
		{"the campaigns in another order are the same ones", []string{"b", "a"}, 0, 2},
		{"a campaign made private is a new question", []string{"a"}, 0, 3},
		{"an old answer is read again", []string{"a"}, visitorOrderAge, 4},
	}
	for _, s := range steps {
		v.orderAt = v.orderAt.Add(-s.age)
		got, err := v.LastChanged(ctx, s.ids)
		if err != nil || repo.reads != s.want || got["a"].Unix() != int64(s.want) {
			t.Errorf("%s: %d reads, %v, %v; want %d", s.name, repo.reads, got, err, s.want)
		}
	}
}
