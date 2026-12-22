package maps

import (
	"context"
	"reflect"
	"testing"
)

// storingHexRepo is the fake repo with the two writes a restore needs to be
// read back.
type storingHexRepo struct{ *fakeHexRepo }

func (r storingHexRepo) SetAnchor(_ context.Context, mapID string, anchor *string) (uint64, error) {
	r.ensureLayer(mapID)
	r.layer.AnchorDrawingID = anchor
	return 1, nil
}

func (r storingHexRepo) ApplyCells(_ context.Context, _, _ string, writes []HexCellWrite) (uint64, error) {
	for _, w := range writes {
		c := HexCell{Col: w.Col, Row: w.Row, Terrain: w.Terrain, Piece: w.Piece,
			Road: w.Road, River: w.River, Trail: w.Trail, Name: w.Name, Notes: w.Notes}
		r.cells[HexKey{w.Col, w.Row}] = c
	}
	return 1, nil
}

func TestHexLayerBackupRestore(t *testing.T) {
	ctx := context.Background()
	str := func(s string) *string { return &s }
	num := func(n int) *int { return &n }
	in := HexBackup{
		Layer: HexLayer{AnchorDrawingID: str("pic"), FogEnabled: true, PartyCol: num(1), PartyRow: num(2),
			MilesPerHex: 3, MilesPerDay: 18, StormRegionID: str("region")},
		Cells: []HexCell{
			{Col: 1, Row: 2, Terrain: str(TerrainForest), Piece: num(2), Road: num(5), River: num(0), Trail: num(3),
				Name: "Wood", Notes: str("a den"), Explored: true},
			{Col: 4, Row: 4, Explored: true},
			{Col: 5, Row: 5, Terrain: str(TerrainHills)},
			{Col: 6, Row: 6, Terrain: str("lava lake")},
		},
	}
	repo := storingHexRepo{newFakeHexRepo()}
	svc := NewHexService(repo)
	svc.SetMapLookup(func(context.Context, string) (string, error) { return "c1", nil })

	if _, err := svc.RestoreLayer(ctx, "other", "m1", "u1", in); err == nil {
		t.Fatal("restored onto another campaign's map")
	}
	refused, err := svc.RestoreLayer(ctx, "c1", "m1", "u1", in)
	if err != nil || refused != 1 {
		t.Fatalf("restore: refused %d, err %v; want 1 refused", refused, err)
	}
	got, err := svc.BackupLayer(ctx, "c1", "m1")
	if err != nil {
		t.Fatal(err)
	}
	l := got.Layer
	l.MapID, l.Version, l.UpdatedAt = "", 0, in.Layer.UpdatedAt
	if !reflect.DeepEqual(l, in.Layer) {
		t.Errorf("layer = %+v, want %+v", l, in.Layer)
	}
	cells := map[HexKey]HexCell{}
	for _, c := range got.Cells {
		c.UpdatedBy, c.UpdatedAt = nil, in.Layer.UpdatedAt
		cells[HexKey{c.Col, c.Row}] = c
	}
	for _, want := range in.Cells[:3] {
		if !reflect.DeepEqual(cells[HexKey{want.Col, want.Row}], want) {
			t.Errorf("cell = %+v, want %+v", cells[HexKey{want.Col, want.Row}], want)
		}
	}
	if len(cells) != 3 {
		t.Errorf("cells = %d, want 3", len(cells))
	}
}

// An import's new fields must reach the stored rows.
func TestImportedMapFieldsAreStored(t *testing.T) {
	var made *Map
	svc := NewMapService(&mockMapRepo{createMapFn: func(_ context.Context, m *Map) error { made = m; return nil }})
	if _, err := svc.CreateMap(context.Background(), CreateMapInput{CampaignID: "c1", Name: "A", SortOrder: 3}); err != nil || made.SortOrder != 3 {
		t.Errorf("sort order = %d, err %v", made.SortOrder, err)
	}

	repo := &shadowRepo{}
	in := annotationInput("text")
	in.Points = pts(`[{"x":1,"y":1}]`)
	rules := `{"denied_users":["u1"]}`
	in.VisibilityRules = &rules
	if _, err := NewDrawingService(repo).CreateDrawing(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	if repo.created.VisibilityRules != &rules {
		t.Error("a drawing's player rules were not stored")
	}
}
