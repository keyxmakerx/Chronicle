package rolltables

import (
	"errors"
	"net/http"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

func fixed(f float64) Source { return func() float64 { return f } }

func TestPick(t *testing.T) {
	three := []Entry{{Name: "a", Weight: 1}, {Name: "b", Weight: 2}, {Name: "c", Weight: 1}}
	tests := []struct {
		name    string
		entries []Entry
		r       float64
		want    int
		ok      bool
	}{
		{name: "low roll takes the first", entries: three, r: 0, want: 0, ok: true},
		{name: "just under the first weight", entries: three, r: 0.2499, want: 0, ok: true},
		{name: "the heavy line takes the middle band", entries: three, r: 0.25, want: 1, ok: true},
		{name: "end of the middle band", entries: three, r: 0.7499, want: 1, ok: true},
		{name: "top of the range takes the last", entries: three, r: 0.9999999, want: 2, ok: true},
		{name: "zero weights are skipped", entries: []Entry{{Weight: 0}, {Weight: 3}, {Weight: 0}}, r: 0.5, want: 1, ok: true},
		{name: "negative and NaN weights are skipped", entries: []Entry{{Weight: -4}, {Weight: nan()}, {Weight: 1}}, r: 0.9, want: 2, ok: true},
		{name: "a source of exactly 1 still lands on a line", entries: three, r: 1, want: 2, ok: true},
		{name: "an empty table", entries: nil, ok: false},
		{name: "only zero weights", entries: []Entry{{Weight: 0}, {Weight: 0}}, ok: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := Pick(tt.entries, fixed(tt.r))
			if ok != tt.ok || (ok && got != tt.want) {
				t.Fatalf("Pick = %d, %v; want %d, %v", got, ok, tt.want, tt.ok)
			}
		})
	}
}

func nan() float64 { z := 0.0; return z / z }

func TestCryptoSourceRange(t *testing.T) {
	for i := 0; i < 1000; i++ {
		if v := CryptoSource(); v < 0 || v >= 1 {
			t.Fatalf("out of range: %v", v)
		}
	}
}

func TestRollAndSummaries(t *testing.T) {
	doc := Document{Tables: []Table{
		{ID: "t1", Name: "Omens", Entries: []Entry{{Name: "Crow", Brief: "A crow watches", Weight: 1}, {Name: "Rain", Brief: "It rains", Weight: 1}}},
		{ID: "t2", Name: "Empty", Visibility: "dm_only", Entries: []Entry{{Name: "x", Weight: 0}}},
	}}

	sums := Summaries(doc)
	if len(sums) != 2 || sums[0].Visibility != "everyone" || sums[0].Lines != 2 || sums[1].Visibility != "dm_only" {
		t.Fatalf("summaries = %+v", sums)
	}

	got, err := Roll(doc, "t1", fixed(0.9))
	if err != nil || got.Entry.Name != "Rain" || got.Index != 1 || got.Of != 2 || got.Table.Name != "Omens" {
		t.Fatalf("roll = %+v, %v", got, err)
	}

	for id, want := range map[string]int{"nope": http.StatusNotFound, "t2": http.StatusConflict} {
		_, err := Roll(doc, id, fixed(0))
		var ae *apperror.AppError
		if !errors.As(err, &ae) || ae.Code != want {
			t.Errorf("roll %q: err = %v, want %d", id, err, want)
		}
	}
}
