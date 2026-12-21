package maps

import (
	"context"
	"testing"
)

// The pin touches only named hexes on Mix that have pieces, and leaves the
// rest of the row alone.
func TestNamedHexStore_Integration(t *testing.T) {
	db := newMapsScratchDB(t)
	ctx := context.Background()
	repo := NewHexRepository(db)
	userID, campaignID, mapID := newMapsDBID(t), newMapsDBID(t), newMapsDBID(t)
	mustExecMaps(t, db, `INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, ?, ?)`,
		userID, userID+"@example.test", "Named Hex Test", "x")
	mustExecMaps(t, db, `INSERT INTO campaigns (id, name, slug, created_by) VALUES (?, ?, ?, ?)`,
		campaignID, "Named Hex Test", campaignID, userID)
	mustExecMaps(t, db, `INSERT INTO maps (id, campaign_id, name) VALUES (?, ?, ?)`, mapID, campaignID, "Isle")
	set := func(row int, terrain, name string, piece *int) HexCellWrite {
		w := HexCellWrite{Col: 4, Row: row, NameSet: name != "", Name: name, PieceSet: piece != nil, Piece: piece}
		if terrain != "" {
			w.TerrainSet, w.Terrain = true, strp(terrain)
		}
		return w
	}
	if _, err := repo.ApplyCells(ctx, mapID, userID, []HexCellWrite{
		set(7, "forest", "Elm Hollow", nil), set(8, "forest", "", nil), set(9, "hills", "Barrow", intp(5)),
		set(10, "town", "Saltwick", nil), set(11, "", "The gap", nil),
	}); err != nil {
		t.Fatal(err)
	}
	store := NewNamedHexStore(db)
	if ids, err := store.ListMapIDsWithNamedMix(ctx); err != nil || len(ids) != 1 || ids[0] != mapID {
		t.Fatalf("maps to pin = %v, %v", ids, err)
	}
	if n, err := store.PinMap(ctx, mapID, scatteredPiece); err != nil || n != 1 {
		t.Fatalf("pinned %d, %v; want 1", n, err)
	}
	cells, err := repo.ListCells(ctx, mapID)
	if err != nil {
		t.Fatal(err)
	}
	want := map[int]int{7: 11, 8: -1, 9: 5, 10: -1, 11: -1}
	for _, c := range cells {
		got := -1
		if c.Piece != nil {
			got = *c.Piece
		}
		if got != want[c.Row] {
			t.Errorf("hex 4,%d (%q): piece %d, want %d", c.Row, c.Name, got, want[c.Row])
		}
	}
	if len(cells) != len(want) || cells[0].Name != "Elm Hollow" {
		t.Errorf("cells = %+v", cells)
	}
	if ids, _ := store.ListMapIDsWithNamedMix(ctx); len(ids) != 0 {
		t.Errorf("still to pin: %v", ids)
	}
}
