package entities

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/tilegrid"
)

func TestTypeForViewer(t *testing.T) {
	home := `{"rows":[{"text":"HOMESECRET"}]}`
	et := &EntityType{ID: 4, Name: "Place", DashboardLayout: &home, PinnedEntityIDs: []string{"PINSECRET"},
		Fields: []FieldDefinition{{Key: "size"}, {Key: "FIELDSECRET", GMOnly: true}},
		Layout: dmBlockLayout("b", "dm_only")}
	raw, err := json.Marshal(TypeForViewer(et, 2))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "SECRET") {
		t.Errorf("a scribe receives GM-only text: %s", raw)
	}
	if !strings.Contains(string(raw), `"size"`) || !strings.Contains(string(raw), `"Place"`) {
		t.Errorf("the category's public parts are gone: %s", raw)
	}
	if TypeForViewer(et, 3) != et || len(et.Fields) != 2 {
		t.Error("the owner's view changed")
	}
}

func dmBlockLayout(id, vis string) EntityTypeLayout {
	return EntityTypeLayout{Rows: []TemplateRow{{ID: "r", Columns: []TemplateColumn{{ID: "c", Width: 12, Blocks: []TemplateBlock{
		{ID: id, Type: "read_aloud", Config: map[string]any{"visibility": vis, "content": "SECRET"}},
	}}}}}}
}

func TestBlockHiddenFromPlayers(t *testing.T) {
	nested := EntityTypeLayout{Rows: []TemplateRow{
		{ID: "r", Columns: []TemplateColumn{{ID: "c", Width: 12, Blocks: []TemplateBlock{
			{ID: "box", Type: "tabs", Config: map[string]any{"visibility": "dm_only", "tabs": []any{
				map[string]any{"label": "One", "blocks": []any{map[string]any{"id": "in", "type": "page_table"}}},
			}}},
			{ID: "open", Type: "read_aloud"},
		}}}},
		{ID: "t", Kind: "tiles", Tiles: []tilegrid.Tile{{ID: "tile", Type: "page_map", Size: "1x1", Config: map[string]any{"visibility": "dm_only"}}}},
	}}
	et := &EntityType{Layout: nested}
	pl := PageLayouts{Extra: []PageLayout{{Key: "alt", Name: "Alt", Layout: dmBlockLayout("open", "dm_only")}}}
	for _, tt := range []struct {
		key, id string
		want    bool
	}{
		{MainLayoutKey, "in", true}, {MainLayoutKey, "tile", true}, {MainLayoutKey, "open", false},
		{MainLayoutKey, "nowhere", false}, {"alt", "open", true}, {"alt", "in", true},
	} {
		if got := pl.BlockHiddenFromPlayers(et, tt.key, tt.id); got != tt.want {
			t.Errorf("%s/%s hidden = %v, want %v", tt.key, tt.id, got, tt.want)
		}
	}
}
