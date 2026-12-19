package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/plugins/sessions"
)

type fakeTidier struct {
	runs int
	err  error
}

func (f *fakeTidier) TidyBlankEntries(context.Context, time.Time) (sessions.TidyResult, error) {
	f.runs++
	return sessions.TidyResult{Removed: 2}, f.err
}

// The tidy runs once per site: a later boot leaves blank entries members
// started themselves alone, and a failed pass is tried again.
func TestTidyNightEntriesOnce(t *testing.T) {
	st := &fakeExtrasSettings{vals: map[string]string{}}
	failing := &fakeTidier{err: errors.New("db down")}
	if _, ran, err := tidyNightEntriesOnce(context.Background(), st, failing, time.Now()); err == nil || !ran {
		t.Fatalf("failed pass: ran=%v err=%v", ran, err)
	}
	if st.vals[nightEntriesTidyKey] != "" {
		t.Fatal("a failed pass must not be recorded as done")
	}
	ok := &fakeTidier{}
	if res, ran, err := tidyNightEntriesOnce(context.Background(), st, ok, time.Now()); err != nil || !ran || res.Removed != 2 {
		t.Fatalf("first pass: res=%v ran=%v err=%v", res, ran, err)
	}
	if _, ran, _ := tidyNightEntriesOnce(context.Background(), st, ok, time.Now()); ran || ok.runs != 1 {
		t.Fatalf("second boot ran the tidy again (runs=%d)", ok.runs)
	}
}
