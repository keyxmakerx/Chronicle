package records

import "github.com/keyxmakerx/chronicle/internal/aiplug"

// kindKeys is every front-matter key each kind here reads, aliases included,
// beyond the ones the engine reads itself. A key added to a kind belongs
// here too; TestKnownKeys fails when a documented one is missing.
// system-entry is absent: it stores any other key as a detail of the entry.
var kindKeys = map[string][]string{
	"bench":              {"kind_of_bench", "bench_kind", "rename_to"},
	"campaign-default":   {"new_pages"},
	"carried-item":       {"character", "item", "quantity", "notes"},
	"category":           {"category", "move_pages_to"},
	"category-field":     {"category", "key", "type", "section", "director", "options", "links_to", "rule", "ago", "countdowns", "rename_to"},
	"category-home":      {"category", "rows"},
	"category-new-pages": {"category", "new_pages"},
	"category-switch":    {"category", "use"},
	"design":             {"type", "note", "data", "rename"},
	"drops":              {"page", "lines", "also"},
	"encounter":          {"page", "heroes", "ready", "creatures", "versions", "rename_to"},
	"field-rule":         {"follows", "rows", "adjust"},
	"folder":             {"category", "parent", "rename_to"},
	"hero-choice-rule":   {"entry", "mark", "source"},
	"hex-map":            {"map", "size", "hex_size", "grid_strength", "miles_per_hex", "miles_per_day", "fog", "art", "party_movers"},
	"home":               {"audience", "rows"},
	"house-rule":         {"intro", "director", "pages", "rename_to"},
	"item-look":          {"page", "look", "color", "sound", "words", "spots", "made_from"},
	"layout":             {"category", "layout", "rows"},
	"local-word":         {"local", "place", "era", "director"},
	"map":                {"map", "grid", "visibility"},
	"map-settings":       {"drawers"},
	"material":           {"item", "kinds", "tags"},
	"member":             {"role"},
	"menu-order":         {"categories"},
	"note":               {"page", "night", "by", "share", "rename_to", "folder", "pick", "add", "move_to", "archive"},
	"notice-board":       {"page", "category", "who", "fills_with", "quests", "notes", "rename_to"},
	"page-map":           {"page"},
	"page-template":      {"category", "description", "icon", "rename_to"},
	"pin":                {"map", "x", "y", "icon", "color", "category", "page", "visibility", "rename_to"},
	"player-note":        {"page", "share", "rename_to"},
	"quest":              {"status", "title", "kicker", "blurb", "reward", "due", "steps"},
	"recipe": {"rename_to", "makes", "materials", "method", "goal", "characteristic", "draws_from",
		"prerequisite", "source", "cost", "who", "known_by", "enchant", "rules"},
	"relation":     {"page", "to", "type", "reverse", "directors_only"},
	"road":         {"map", "kind_of_road", "style", "visibility", "rename_to"},
	"saved-layout": {"rows", "description", "icon", "rename_to"},
	"shop-room": {"shop", "type", "look", "setting", "size", "furniture", "decorations", "palette", "mood",
		"manner", "says", "chatter", "counter", "bays", "rolls"},
	"shop-stock": {"shop", "item", "price", "currency", "quantity", "today"},
	"storefront": {"shop", "facade", "style", "colour", "color", "trim", "shape", "roof", "windows", "door", "walls",
		"on_the_roof", "awning", "awning_colour", "awning_color", "sign", "sign_words", "sign_picture", "wares",
		"lamp", "closed", "shutter_colour", "shutter_color", "curtain_colour", "curtain_color", "closed_note", "building", "dealer"},
	"table":   {"visibility", "entries", "rename_to"},
	"tag":     {"color", "dm_only", "rename_to"},
	"test":    {"page", "type", "successes", "failures", "players_see", "results", "rename_to"},
	"token":   {"page", "picture", "frame", "colour", "shape"},
	"tracker": {"shape", "min", "max", "steps", "bands", "players_see", "every", "pages", "page", "add", "set", "start", "note", "shown_to", "may_change", "rename_to"},
}

// keyWarnings warns about each key of rec that its kind here does not read.
// A kind from another package is not listed and warns for itself.
func keyWarnings(kind string, rec Record) []string {
	own, ok := kindKeys[kind]
	if !ok {
		return nil
	}
	return aiplug.UnknownKeyWarnings(rec, aiplug.KeySet(own...), kind)
}
