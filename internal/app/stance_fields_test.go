package app

import (
	"context"
	"errors"
	"testing"
)

type fakeStanceEnsurer struct {
	has  map[int]bool
	runs int
	err  error
}

func (f *fakeStanceEnsurer) EnsureStanceFields(context.Context) (int, error) {
	f.runs++
	if f.err != nil {
		return 0, f.err
	}
	n := 0
	for id, ok := range f.has {
		if !ok {
			f.has[id] = true
			n++
		}
	}
	return n, nil
}

func TestAddStanceFieldsOnce(t *testing.T) {
	tests := []struct {
		name      string
		settings  pageExtrasSettings
		ensureErr error
		wantN     int
		wantErr   bool
		wantRuns  int
		recorded  bool
	}{
		{name: "first boot adds and records", settings: &fakeExtrasSettings{vals: map[string]string{}}, wantN: 2, wantRuns: 1, recorded: true},
		{name: "already ran", settings: &fakeExtrasSettings{vals: map[string]string{stanceFieldsKey: "1"}}, wantRuns: 0, recorded: true},
		{name: "sweep fails, not recorded so it repeats", settings: &fakeExtrasSettings{vals: map[string]string{}}, ensureErr: errors.New("boom"), wantErr: true, wantRuns: 1},
		{name: "settings unreadable, sweep skipped", settings: failingSettings{}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ents := &fakeStanceEnsurer{has: map[int]bool{1: false, 2: false, 3: true}, err: tt.ensureErr}
			n, err := addStanceFieldsOnce(context.Background(), tt.settings, ents)
			if (err != nil) != tt.wantErr || n != tt.wantN || ents.runs != tt.wantRuns {
				t.Fatalf("n=%d err=%v runs=%d; want n=%d err=%v runs=%d", n, err, ents.runs, tt.wantN, tt.wantErr, tt.wantRuns)
			}
			if fs, ok := tt.settings.(*fakeExtrasSettings); ok && (fs.vals[stanceFieldsKey] == "1") != tt.recorded {
				t.Errorf("recorded = %v, want %v", fs.vals[stanceFieldsKey] == "1", tt.recorded)
			}
		})
	}
}
