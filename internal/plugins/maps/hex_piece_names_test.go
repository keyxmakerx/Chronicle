package maps

import (
	"testing"

	"github.com/keyxmakerx/chronicle/internal/hexsketch"
)

// The AI paints a tile by name, as an index into hexsketch.Pieces, so every
// land must have exactly as many names as the hex layer has pieces.
func TestPieceCountMatchesTileNames(t *testing.T) {
	for _, l := range hexsketch.Lands {
		if got, want := len(hexsketch.Pieces[l]), PieceCount(l); got != want {
			t.Errorf("%s: %d tile names, PieceCount %d", l, got, want)
		}
	}
}
