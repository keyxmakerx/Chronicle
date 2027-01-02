package entities

import (
	"context"
	"fmt"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// FieldTypeTerrain is the look of the land at a place, one of a fixed set by
// id. The sky pane paints the party's land from it, overriding the land its
// climate would give (a town page set to City, say). A page's own value is
// never copied to pages inside it, so a page with none shows nothing; the
// calendar alone looks at the party's place, then its region, then the
// climate's land.
const FieldTypeTerrain = "terrain"

// TerrainChoice is one terrain or sky a place can take.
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

// FieldTypeSky is the sky a place always has (an endless night, northern
// lights), one of a fixed set by id. Everywhere inside the place has it too,
// unless a nearer page sets its own. A page with none has the world's sky.
const FieldTypeSky = "sky"

// Skies are the choices, in the picker's order. What each one looks like is
// the calendar's; a test in internal/app pins the two lists together.
var Skies = []TerrainChoice{
	{ID: "endless-day", Name: "Endless day"},
	{ID: "endless-dusk", Name: "Endless dusk"},
	{ID: "endless-night", Name: "Endless night"},
	{ID: "northern-lights", Name: "Northern lights"},
	{ID: "arcane-lights", Name: "Arcane lights"},
	{ID: "falling-stars", Name: "Falling stars"},
	{ID: "endless-storm", Name: "Endless storm"},
	{ID: "endless-mist", Name: "Endless mist"},
	{ID: "burning-sky", Name: "Burning sky"},
	{ID: "sunless-gloom", Name: "Sunless gloom"},
}

// PlaceSky is a page with a sky of its own.
type PlaceSky struct{ PageID, Sky string }

// placeLook is the list a terrain or sky field picks from, nil for any other
// type.
func placeLook(fieldType string) []TerrainChoice {
	switch fieldType {
	case FieldTypeTerrain:
		return Terrains
	case FieldTypeSky:
		return Skies
	}
	return nil
}

// lookKey is the key of a definition list's first field of type t, "" for
// none. Only the first counts, so a page has one terrain and one sky.
func lookKey(defs []FieldDefinition, t string) (key string, private bool) {
	for _, d := range defs {
		if d.Type == t {
			return d.Key, d.GMOnly || d.OwnerOnly
		}
	}
	return "", false
}

// lookChoice finds id among the choices of field type t.
func lookChoice(t, id string) (TerrainChoice, bool) {
	for _, c := range placeLook(t) {
		if c.ID == id {
			return c, true
		}
	}
	return TerrainChoice{}, false
}

// checkLookValue refuses a terrain or sky that is not one of the choices.
// Empty is always fine: it means "none of its own".
func checkLookValue(d FieldDefinition, v any) error {
	id := strings.TrimSpace(fieldText(v))
	if id == "" {
		return nil
	}
	if _, ok := lookChoice(d.Type, id); ok {
		return nil
	}
	list := placeLook(d.Type)
	ids := make([]string, len(list))
	for i, c := range list {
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
	return s.ownLook(ctx, e, FieldTypeTerrain, director)
}

// SkiesOver is the page's own sky and those of the places it lies in,
// nearest first. Who may open each page is the caller's question; a sky field
// kept from players is left out unless director is set.
func (s *entityService) SkiesOver(ctx context.Context, e *Entity, director bool) ([]PlaceSky, error) {
	var out []PlaceSky
	if sky := s.ownLook(ctx, e, FieldTypeSky, director); sky != "" {
		out = append(out, PlaceSky{e.ID, sky})
	}
	parents, err := s.entities.FindAncestors(ctx, e.ID, permissions.RoleOwner, "")
	if err != nil {
		return nil, fmt.Errorf("finding the skies over a place: %w", err)
	}
	for i := range parents {
		p := &parents[i]
		if p.CampaignID != e.CampaignID {
			continue
		}
		if sky := s.ownLook(ctx, p, FieldTypeSky, director); sky != "" {
			out = append(out, PlaceSky{p.ID, sky})
		}
	}
	return out, nil
}

// ownLook is the terrain or sky (by field type) a page holds itself.
func (s *entityService) ownLook(ctx context.Context, e *Entity, fieldType string, director bool) string {
	et, _ := s.types.FindByID(ctx, e.EntityTypeID)
	if et == nil {
		return ""
	}
	key, private := lookKey(et.Fields, fieldType)
	if key == "" && e.FieldOverrides != nil {
		key, private = lookKey(e.FieldOverrides.Added, fieldType)
	}
	if key == "" || (private && !director) {
		return ""
	}
	id := strings.TrimSpace(fieldText(e.FieldsData[key]))
	if _, ok := lookChoice(fieldType, id); !ok {
		return ""
	}
	// A layout can keep the fields too, and the sky must not tell what it hides.
	if !director && s.KeptFromPlayers(ctx, fieldsBlock, e)[e.ID] {
		return ""
	}
	return id
}

// looksShown names each terrain or sky field's value for the read view; without
// this the page would show the stored id. A field with no value shows nothing.
func looksShown(defs []FieldDefinition, data map[string]any, out map[string]FieldShown) {
	for _, d := range defs {
		if c, ok := lookChoice(d.Type, strings.TrimSpace(fieldText(data[d.Key]))); ok {
			out[d.Key] = FieldShown{Text: c.Name}
		}
	}
}
