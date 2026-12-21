package maps

import (
	"context"
	"errors"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// The figures are what pieceOf in static/js/map_hex_art.js gives, so a pinned
// hex shows the picture it had. test/js/map_hexes.test.mjs checks the same.
func TestScatteredPiece_MatchesTheViewer(t *testing.T) {
	for _, w := range [][3]int{{0, 0, 8}, {4, 7, 11}, {12, 3, 7}, {39, 25, 0}, {103, 88, 5}, {7, 120, 8}} {
		if got := scatteredPiece(w[0], w[1]); got != w[2] {
			t.Errorf("scatteredPiece(%d, %d) = %d, want %d", w[0], w[1], got, w[2])
		}
	}
}

type fakeOnce map[string]string

func (f fakeOnce) Get(_ context.Context, key string) (string, error) {
	if v, ok := f[key]; ok {
		return v, nil
	}
	return "", apperror.NewNotFound("setting not found")
}
func (f fakeOnce) Set(_ context.Context, key, value string) error { f[key] = value; return nil }

type fakeNamedHexes struct {
	ids  []string
	fail string
	runs int
}

func (f *fakeNamedHexes) ListMapIDsWithNamedMix(context.Context) ([]string, error) { return f.ids, nil }
func (f *fakeNamedHexes) PinMap(_ context.Context, id string, _ func(int, int) int) (int, error) {
	f.runs++
	if id == f.fail {
		return 0, errors.New("db down")
	}
	return 2, nil
}

func TestPinNamedHexes_RunsOnceAndRetriesAfterAFailure(t *testing.T) {
	ctx := context.Background()
	once, store := fakeOnce{}, &fakeNamedHexes{ids: []string{"a", "b"}, fail: "a"}
	if n, err := PinNamedHexes(ctx, store, once); err == nil || n != 2 || once[NamedHexesPinnedKey] != "" {
		t.Fatalf("a failed map: n=%d err=%v marker=%q; want the other map pinned and no marker", n, err, once[NamedHexesPinnedKey])
	}
	store.fail = ""
	if n, err := PinNamedHexes(ctx, store, once); err != nil || n != 4 || once[NamedHexesPinnedKey] == "" {
		t.Fatalf("retry: n=%d err=%v; want both pinned and the marker set", n, err)
	}
	store.runs = 0
	if n, err := PinNamedHexes(ctx, store, once); err != nil || n != 0 || store.runs != 0 {
		t.Errorf("a later boot pinned %d in %d runs, %v; want nothing", n, store.runs, err)
	}
}
