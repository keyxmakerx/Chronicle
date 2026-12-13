package entities

import "testing"

func handout(mapID, marker string) *Entity {
	e := &Entity{FieldsData: map[string]any{}}
	if mapID != "" {
		e.MapID = &mapID
	}
	if marker != "" {
		e.FieldsData[MapHandoutField] = marker
	}
	return e
}

// A map handout's page shows the map preview under its text without the
// category's stored layout changing; every other page is drawn as stored.
func TestWithHandoutMap(t *testing.T) {
	stored := DefaultLayout()
	et := &EntityType{ID: 7, Layout: stored}

	cases := []struct {
		name string
		e    *Entity
		et   *EntityType
		adds bool
	}{
		{"handout", handout("m1", "m1"), et, true},
		{"marker for another map", handout("m1", "m2"), et, false},
		{"map but no marker", handout("m1", ""), et, false},
		{"marker but no map", handout("", "m1"), et, false},
		{"layout already places the map", handout("m1", "m1"), &EntityType{Layout: insertAfterTitle(DefaultLayout(), TemplateBlock{ID: "x", Type: blockMapEditor})}, false},
		{"no stored layout", handout("m1", "m1"), &EntityType{}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := withHandoutMap(tc.e, tc.et)
			added := got != tc.et
			if added != tc.adds {
				t.Fatalf("added = %v, want %v", added, tc.adds)
			}
			if !tc.adds {
				return
			}
			blocks := got.Layout.Rows[0].Columns[0].Blocks
			for _, b := range blocks {
				if b.Type == blockMapEditor && b.Config[BlockConfigOpenOnArrival] != true {
					t.Fatal("the handout's map does not open on arrival")
				}
			}
			var types []string
			for _, b := range blocks {
				types = append(types, b.Type)
			}
			if len(types) != 3 || types[1] != blockMapEditor || types[2] != "entry" {
				t.Fatalf("blocks = %v, want the map right before the entry", types)
			}
		})
	}
	if layoutPlacesBlock(et.Layout, blockMapEditor) || len(et.Layout.Rows[0].Columns[0].Blocks) != 2 {
		t.Fatal("the category's own layout was changed")
	}
}

// With no rich-text block the map goes in its own row under the layout.
func TestInsertBeforeEntryNoEntry(t *testing.T) {
	l := EntityTypeLayout{Rows: []TemplateRow{fullWidthRow("r", TemplateBlock{ID: "t", Type: "title"})}}
	got := insertBeforeEntry(l, TemplateBlock{ID: "m", Type: blockMapEditor})
	if len(got.Rows) != 2 || got.Rows[1].Columns[0].Blocks[0].Type != blockMapEditor || len(l.Rows) != 1 {
		t.Fatalf("rows = %+v", got.Rows)
	}
}
