package hexsketch

import (
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// TestPiecesMatchArt pins Pieces to the art's PIECES: same lands, same names,
// same order, since a hex stores its tile as an index into that list.
func TestPiecesMatchArt(t *testing.T) {
	src, err := os.ReadFile("../plugins/maps/static/js/map_hex_art.js")
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	start := strings.Index(s, "var PIECES={")
	if start < 0 {
		t.Fatal("PIECES not found in map_hex_art.js")
	}
	end := strings.Index(s[start:], "};")
	body := s[start : start+end]
	land := regexp.MustCompile(`(\w+):\[([^\]]*)\]`)
	name := regexp.MustCompile(`'([^']*)'`)
	art := map[string][]string{}
	for _, m := range land.FindAllStringSubmatch(body, -1) {
		var names []string
		for _, n := range name.FindAllStringSubmatch(m[2], -1) {
			names = append(names, n[1])
		}
		art[m[1]] = names
	}
	if len(art) == 0 {
		t.Fatal("read no lands from PIECES")
	}
	if !reflect.DeepEqual(art, Pieces) {
		for l, names := range art {
			if !reflect.DeepEqual(names, Pieces[l]) {
				t.Errorf("%s: art has %d tiles %v, Pieces has %d %v", l, len(names), names, len(Pieces[l]), Pieces[l])
			}
		}
		for l := range Pieces {
			if _, ok := art[l]; !ok {
				t.Errorf("Pieces has %s, the art does not", l)
			}
		}
	}
}

func TestLandLineNamesATile(t *testing.T) {
	res := Parse("fill plains \"Meadow\"\nforest \"Fey ring\" 2,2\nforest \"the old wood\" 3,3\ndesert \"woodcutter's camp\" 4,4\nforest \"WOODCUTTER’S  CAMP\" 5,5\nclear land 6,6\nforest \"Fey ring\" 6,6\nclear land 6,6", 8, 8)
	if len(res.Problems) > 0 {
		t.Fatalf("problems: %v", res.Problems)
	}
	at := map[Hex]Cell{}
	for _, c := range res.Cells {
		at[Hex{c.Col, c.Row}] = c
	}
	want := map[Hex]struct {
		terrain string
		piece   int // -1 for the mix
	}{
		{2, 2}: {"forest", 16}, // Fey ring
		{3, 3}: {"forest", -1}, // a name that is no tile is only a label
		{4, 4}: {"desert", -1}, // a forest tile's name on desert picks nothing
		{5, 5}: {"forest", 7},  // case, spacing and apostrophe are read loosely
		{0, 0}: {"plains", 0},  // fill takes a tile too
		{6, 6}: {"", -1},       // a clear after the tile takes the tile too
	}
	for h, w := range want {
		c := at[h]
		got := -1
		if c.Piece != nil {
			got = *c.Piece
		}
		if c.Terrain != w.terrain || got != w.piece {
			t.Errorf("%v: got %q piece %d, want %q piece %d", h, c.Terrain, got, w.terrain, w.piece)
		}
	}
}
