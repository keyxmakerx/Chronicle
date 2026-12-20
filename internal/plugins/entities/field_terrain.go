package entities

import (
	"context"
	"fmt"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// FieldTypeTerrain is the look of the land at a place, one of a fixed set by
// id. The sky pane paints the party's land from it, overriding the land its
// climate would give (a town page set to City, say). A page's own value is
// never copied to pages inside it, so a page with none shows nothing; the
// calendar alone looks at the party's place, then its region, then the
// climate's land.
const FieldTypeTerrain = "terrain"

// TerrainChoice is one terrain a place can take.
type TerrainChoice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Terrains are the choices, in the picker's order. The ids are the six
// painted lands the sky pane has; the calendar keeps its own copy of the ids
// (plugins never import each other) and a test in internal/app pins the two
// together.
var Terrains = []TerrainChoice{
	{ID: "mountains", Name: "Mountains"},
	{ID: "coast", Name: "Coast"},
	{ID: "desert", Name: "Desert"},
	{ID: "forest", Name: "Forest"},
	{ID: "city", Name: "City"},
	{ID: "swamp", Name: "Swamp"},
}

// terrainKey is the key of a definition list's terrain field, "" for none.
// Only the first counts, so a page has one terrain.
func terrainKey(defs []FieldDefinition) (key string, private bool) {
	for _, d := range defs {
		if d.Type == FieldTypeTerrain {
			return d.Key, d.GMOnly || d.OwnerOnly
		}
	}
	return "", false
}

// terrainChoice finds id among the choices.
func terrainChoice(id string) (TerrainChoice, bool) {
	for _, c := range Terrains {
		if c.ID == id {
			return c, true
		}
	}
	return TerrainChoice{}, false
}

// checkTerrainValue refuses a terrain that is not one of the choices. Empty
// is always fine: it means "no terrain of its own".
func checkTerrainValue(d FieldDefinition, v any) error {
	id := strings.TrimSpace(fieldText(v))
	if id == "" {
		return nil
	}
	if _, ok := terrainChoice(id); ok {
		return nil
	}
	ids := make([]string, len(Terrains))
	for i, c := range Terrains {
		ids[i] = c.ID
	}
	return apperror.NewBadRequest(fmt.Sprintf("%s must be one of: %s", d.Label, strings.Join(ids, ", ")))
}

// OwnTerrain is the terrain a page holds itself, "" for none or for an id
// that is no longer a choice. It reads the page's own value only: the
// calendar asks for the place and its region separately. A terrain field
// kept from players (Director-only or owner-only) counts only when director
// is set, so the sky players see never shows a value their page hides.
func (s *entityService) OwnTerrain(ctx context.Context, e *Entity, director bool) string {
	et, _ := s.types.FindByID(ctx, e.EntityTypeID)
	if et == nil {
		return ""
	}
	key, private := terrainKey(et.Fields)
	if key == "" && e.FieldOverrides != nil {
		key, private = terrainKey(e.FieldOverrides.Added)
	}
	if key == "" || (private && !director) {
		return ""
	}
	id := strings.TrimSpace(fieldText(e.FieldsData[key]))
	if _, ok := terrainChoice(id); !ok {
		return ""
	}
	return id
}

// terrainShown names each terrain field's value for the read view; without
// this the page would show the stored id. A field with no value shows nothing.
func terrainShown(defs []FieldDefinition, data map[string]any, out map[string]FieldShown) {
	for _, d := range defs {
		if d.Type != FieldTypeTerrain {
			continue
		}
		if c, ok := terrainChoice(strings.TrimSpace(fieldText(data[d.Key]))); ok {
			out[d.Key] = FieldShown{Text: c.Name}
		}
	}
}
