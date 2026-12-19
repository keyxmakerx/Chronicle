package records

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/hexsketch"
)

// HexMapAPI is what a hex map needs from the maps plugin, in this package's
// own types (adapted in app wiring).
type HexMapAPI interface {
	// CreateHexMap makes a blank map, with no picture, whose hex field holds at
	// least cols by rows hexes, and returns its id.
	CreateHexMap(ctx context.Context, campaignID, name string, cols, rows int) (string, error)
	// UsesHexGrid reports whether the map's grid is hexes.
	UsesHexGrid(ctx context.Context, mapID string) (bool, error)
	// Read reads the hexes stored on the map, and the field they sit in, as the
	// actor sees them; the import's actor is the owner, who sees every hex.
	Read(ctx context.Context, campaignID, mapID string, a Actor) (HexMapState, error)
	// PaintCells writes one batch through the hex layer's own checks.
	PaintCells(ctx context.Context, campaignID, mapID string, a Actor, cells []HexWrite) error
	// SetSettings changes the settings that are set, through the same checks
	// as the map settings and the Hexes tool.
	SetSettings(ctx context.Context, campaignID, mapID string, a Actor, s HexSettings) error
	// SetFog hides every hex first when hideAll, then reveals or hides each
	// hex in fog, in batches the layer accepts.
	SetFog(ctx context.Context, campaignID, mapID string, a Actor, hideAll bool, fog []hexsketch.FogHex) error
	// MoveParty walks the party to a hex the way the Party mode does, which
	// reveals the hexes along its way.
	MoveParty(ctx context.Context, campaignID, mapID string, a Actor, to hexsketch.Hex) error
}

// HexSettings are a hex map's settings, as a record sets them; nil leaves a
// setting as it is. Across is how many hexes span the map (or the picture the
// hexes cover), which is the map settings' grid size put in words people use.
type HexSettings struct {
	Across       *int
	GridStrength *int
	MilesPerHex  *int
	MilesPerDay  *int
	Fog          *bool
	Art          *string
	PartyWho     *string
}

// any reports whether a record sets any setting.
func (s HexSettings) any() bool {
	return s.Across != nil || s.GridStrength != nil || s.MilesPerHex != nil || s.MilesPerDay != nil ||
		s.Fog != nil || s.Art != nil || s.PartyWho != nil
}

// HexCellState is a stored hex, as far as an update needs it: that it exists,
// its land, the exits of its lines, and its name and notes.
type HexCellState struct {
	Col, Row           int
	Terrain            string
	Road, River, Trail *int
	Name, Notes        string
	// Explored is whether players see the hex while the fog is on.
	Explored bool
}

// HexMapState is what a map holds now. Cols and Rows are the map's own hex
// field; both are 0 when it cannot be worked out here (a layer pinned to a
// picture), and then nothing is said about hexes outside it. Art is the map's
// terrain art: "simple", "detailed" or "real".
type HexMapState struct {
	Cells      []HexCellState
	Cols, Rows int
	Art        string
	// Settings are the map's settings as they are now, every field set;
	// Across is 0 when the grid size reads as no whole number of hexes.
	Settings HexSettings
	// Party is where the party stands, nil when it has not been placed.
	Party *hexsketch.Hex
}

// HexWrite is one hex a block paints. Unset fields leave what is stored: an
// empty Terrain, a nil line mask, and Place false. A place writes Name, and
// Notes only when it has some, so stored notes survive a rename.
type HexWrite struct {
	Col, Row int
	Terrain  string
	// Piece is the tile chosen by name with the land, nil to leave the stored one.
	Piece              *int
	Road, River, Trail *int
	Place              bool
	Name, Notes        string
	// The Clear flags remove what is stored when the matching value is unset:
	// the land, a line, or the name and notes.
	ClearLand, ClearRoad, ClearRiver, ClearTrail, ClearPlace bool
}

// HexBatch is how many hexes go to the maps plugin in one call; it is the hex
// layer's own cap on a batch, pinned by a test in app wiring.
const HexBatch = 500

// HexMapKind makes a new blank hex map and paints it, or paints onto a map
// that already uses a hex grid: land, roads, rivers, trails and named places,
// each an ordinary hex the map page's Paint tools can change afterwards.
type HexMapKind struct {
	Svc  HexMapAPI
	Maps MapsAPI
}

var _ aiplug.Staged = HexMapKind{}

func (HexMapKind) Name() string  { return "hex-map" }
func (HexMapKind) Label() string { return "Hex map" }
func (HexMapKind) Doc() string {
	return "A hex map painted hex by hex: a new blank map (`action: create`), or paint added onto a map that already uses a hex grid (`action: update`, the map named in `name` or `map`; a map on a square grid is refused). Keys: `name`, `size` (hexes across x down, 4 to 100 each way, like `30 x 20`). On an update `size` is only the bounds for the lines in this block: hexes it does not mention are left alone, a road, river or trail is added to the ones already on a hex, land replaces land, and a `place` renames the hex and, when it carries notes, replaces its notes. Before an update, look the map up (`what: pins` with `map`) to read its hexes as they are now.\n\n" +
		"Hexes are written `col,row`, 0,0 at the top-left. They are pointy-top and odd rows sit half a hex to the right, so neighbours differ by row: 4,2 touches 3,2 5,2 3,1 4,1 3,3 4,3 but 4,3 touches 3,3 5,3 4,2 5,2 4,4 5,4; lean on `to`, `around` and `along` instead of counting. One thing per line, `#` lines are skipped, later lines paint over earlier ones:\n\n" +
		"- `fill <land>`: every hex\n" +
		"- `<land> [\"Name\"] c,r`: one hex; `<land> c,r to c,r`: a box between two corners; `<land> around c,r radius n` (n 0 to 30); `<land> along c,r c,r c,r …`: the hexes on the straight runs between the points, such as a mountain range\n" +
		"- `road|river|trail [\"Name\"] c,r c,r …`: a line through the straight runs between the points. It does not change the land; on the Realistic look it is painted into the tiles it passes (a rutted track, or running water), with a bridge where a road or trail crosses water, a canyon or a chasm, and a road drawn on a tile that has its own painted road takes its place. `clear road …` takes it off again\n" +
		"- `place \"Name\" c,r[: notes]`: names a hex\n\n" +
		"`<land>` is plains, forest, hills, mountain, water, swamp, desert, snow, town, jungle, farmland, scrub, badlands, waste, volcanic, coast, deep, ice or cavern (also mountains, deep sea, caverns, sea, lake, city, village). `road` is a line, never land. A \"Name\" on a line is only a label at review and is not saved. On land, a \"Name\" that is one of that land's tiles paints the hexes with that tile, like `forest \"Fey ring\" 6,4` or `desert \"Oasis town\" around 3,3 radius 1`; any other name is only a label, and land with no tile named gets the map's own mix. A lookup with `what: hex-tiles` lists each land's tiles. A box or `around` is clipped to the size; a single hex, line point or place outside it leaves that line out. A line that cannot be read is shown at review and left out; the rest is still made.\n\n" +
		"```\n---\nkind: hex-map\nname: The Ashen Coast\nsize: 16 x 10\n---\nfill water\nplains 2,1 to 12,7\nforest around 6,4 radius 2\nmountain along 12,1 14,3 14,6\nriver \"Slow Run\" 6,4 4,7 3,9\nroad 2,3 6,4 11,5\ntown 2,3\nplace \"Harbor\" 2,3: The only deep-water port.\n```\n\n" +
		"To paint onto a hex map that already exists:\n\n```\n---\nkind: hex-map\naction: update\nname: Imix\nsize: 30 x 20\n---\ntrail 4,4 9,6\nplace \"Old Shrine\" 9,6: Candles still burn.\n```\n\n" +
		"Taking things off, the fog and the party (any of these lines, on a new map or an update):\n\n" +
		"- `clear <hexes>`: takes everything off those hexes (land with its stamp, lines, name and notes; what players have seen stays); `clear land|road|river|trail|place <hexes>` takes only that. `<hexes>` is written as for land (one hex, a box, `around`, `along`) or `all`\n" +
		"- `reveal <hexes>` shows those hexes to players while the fog is on; `hide <hexes>` covers them again; `reveal all`, `hide all` do the whole map\n" +
		"- `party c,r`: walks the party there, as the map page's Party mode does, revealing the hexes on its way\n\n" +
		"Settings, as keys beside `name` (an update needs no `size` or body to change only these): `hex_size` (about how many hexes across the map, or the picture the hexes cover, 4 to 100; not on a new map, where `size` decides it), `grid_strength` (how strong the hex lines are, 5 to 80), `miles_per_hex` and `miles_per_day` (1 to 1000; the map's travel figures), `fog` (on or off), `art` (realistic, detailed or simple), `party_movers` (owners, or scribes for owners and scribes). Painted hexes keep their column and row when `hex_size` changes, so they grow or shrink with the grid.\n\n" +
		"```\n---\nkind: hex-map\naction: update\nname: Imix\nsize: 30 x 20\nhex_size: 40\nmiles_per_hex: 3\nfog: on\n---\nclear road 4,4 to 6,6\nreveal around 9,6 radius 2\nparty 9,6\n```"
}

// hexArtWords are the spellings `art` takes, to the stored style.
var hexArtWords = map[string]string{"realistic": "real", "real": "real", "detailed": "detailed", "simple": "simple"}

// readSettings reads the settings a record sets. A value that cannot be
// used blocks the row, since a setting is one change the owner asked for.
func readSettings(r Record) (HexSettings, string) {
	var out HexSettings
	ints := []struct {
		key    string
		lo, hi int
		to     **int
		what   string
	}{
		{"hex_size", 4, 100, &out.Across, "hex_size is about how many hexes across, 4 to 100"},
		{"grid_strength", 5, 80, &out.GridStrength, "grid_strength is 5 to 80"},
		{"miles_per_hex", 1, 1000, &out.MilesPerHex, "miles_per_hex is a whole number from 1 to 1000"},
		{"miles_per_day", 1, 1000, &out.MilesPerDay, "miles_per_day is a whole number from 1 to 1000"},
	}
	for _, f := range ints {
		n, ok, err := r.Int(f.key)
		if !ok {
			continue
		}
		if err != nil || n < f.lo || n > f.hi {
			return out, f.what
		}
		v := n
		*f.to = &v
	}
	if r.Has("fog") {
		switch strings.ToLower(r.Str("fog")) {
		case "on", "yes", "true":
			v := true
			out.Fog = &v
		case "off", "no", "false":
			v := false
			out.Fog = &v
		default:
			return out, "fog is on or off"
		}
	}
	if r.Has("art") {
		a, ok := hexArtWords[strings.ToLower(r.Str("art"))]
		if !ok {
			return out, "art is realistic, detailed or simple"
		}
		out.Art = &a
	}
	if r.Has("party_movers") {
		var w string
		switch strings.ToLower(r.Str("party_movers")) {
		case "owners", "owner":
			w = "owners"
		case "scribes", "owners and scribes":
			w = "scribes"
		default:
			return out, "party_movers is owners, or scribes for owners and scribes"
		}
		out.PartyWho = &w
	}
	if out.Across != nil && r.Action == ActionCreate {
		return out, "on a new map `size` decides the hexes; set hex_size with `action: update` afterwards"
	}
	return out, ""
}

// changedSettings drops the settings already as the map has them, so the
// review lists only real changes and sending a read block back changes nothing.
func changedSettings(want, have HexSettings) HexSettings {
	same := func(a, b *int) bool { return a != nil && b != nil && *a == *b }
	if same(want.Across, have.Across) {
		want.Across = nil
	}
	if same(want.GridStrength, have.GridStrength) {
		want.GridStrength = nil
	}
	if same(want.MilesPerHex, have.MilesPerHex) {
		want.MilesPerHex = nil
	}
	if same(want.MilesPerDay, have.MilesPerDay) {
		want.MilesPerDay = nil
	}
	if want.Fog != nil && have.Fog != nil && *want.Fog == *have.Fog {
		want.Fog = nil
	}
	if want.Art != nil && have.Art != nil && *want.Art == *have.Art {
		want.Art = nil
	}
	if want.PartyWho != nil && have.PartyWho != nil && *want.PartyWho == *have.PartyWho {
		want.PartyWho = nil
	}
	return want
}

// settingsItems says each setting a record changes, in plain words.
func settingsItems(s HexSettings) []string {
	var out []string
	if s.Across != nil {
		out = append(out, fmt.Sprintf("hexes about %d across", *s.Across))
	}
	if s.GridStrength != nil {
		out = append(out, fmt.Sprintf("hex lines at strength %d", *s.GridStrength))
	}
	if s.MilesPerHex != nil {
		out = append(out, plural(*s.MilesPerHex, "mile", "miles")+" a hex")
	}
	if s.MilesPerDay != nil {
		out = append(out, plural(*s.MilesPerDay, "mile", "miles")+" a day")
	}
	if s.Fog != nil {
		if *s.Fog {
			out = append(out, "fog of war on")
		} else {
			out = append(out, "fog of war off")
		}
	}
	if s.Art != nil {
		out = append(out, map[string]string{"real": "realistic", "detailed": "detailed", "simple": "simple"}[*s.Art]+" art")
	}
	if s.PartyWho != nil {
		if *s.PartyWho == "owners" {
			out = append(out, "only owners move the party")
		} else {
			out = append(out, "owners and scribes move the party")
		}
	}
	return out
}

// fogItems says what a block does to the fog and the party.
func fogItems(res hexsketch.Result) []string {
	var out []string
	if res.HideAll {
		out = append(out, "hides every hex from players")
	}
	shown, hidden := 0, 0
	for _, f := range res.Fog {
		if f.Explored {
			shown++
		} else {
			hidden++
		}
	}
	if shown > 0 {
		out = append(out, "reveals "+plural(shown, "hex", "hexes")+" to players")
	}
	if hidden > 0 {
		out = append(out, "hides "+plural(hidden, "hex", "hexes"))
	}
	if res.Party != nil {
		out = append(out, fmt.Sprintf("walks the party to %d,%d, revealing the hexes on its way", res.Party.Col, res.Party.Row))
	}
	return out
}

// hexName is the map a record names: `map:` on an update, else `name`.
func hexName(r Record) string {
	if m := r.Str("map"); m != "" && r.Action == ActionUpdate {
		return m
	}
	return r.Name
}

// plan parses the record and checks what blocks it. Bad lines are only
// warnings, so a mostly good block still makes its map.
func (k HexMapKind) plan(r Record) (hexsketch.Result, string) {
	if r.Action != ActionCreate && r.Action != ActionUpdate {
		return hexsketch.Result{}, "a hex map can only be made (`action: create`) or painted onto with `action: update`; delete a map on its map page"
	}
	if hexName(r) == "" {
		return hexsketch.Result{}, "a hex map needs `name`"
	}
	set, bad := readSettings(r)
	if bad != "" {
		return hexsketch.Result{}, bad
	}
	if r.Str("size") == "" {
		// An update that only changes settings has no hexes to bound.
		if r.Action == ActionUpdate && set.any() && len(hexsketch.Parse(r.Body, hexsketch.MaxSide, hexsketch.MaxSide).Parts) == 0 {
			return hexsketch.Result{}, ""
		}
		return hexsketch.Result{}, "a hex map needs `size`, like 30 x 20"
	}
	cols, rows, err := hexsketch.ParseSize(r.Str("size"))
	if err != nil {
		return hexsketch.Result{}, err.Error()
	}
	res := hexsketch.Parse(r.Body, cols, rows)
	if len(res.Parts) == 0 && !set.any() {
		return res, "there is nothing on this hex map that can be drawn"
	}
	return res, ""
}

func problemTexts(res hexsketch.Result) []string {
	var out []string
	for _, p := range res.Problems {
		out = append(out, p.String())
	}
	return out
}

// findTarget finds the named map in this campaign and checks it is a hex map;
// a map that is not there is a plain refusal, never a new map.
func (k HexMapKind) findTarget(ctx context.Context, campaignID string, r Record) (MapRef, error) {
	name := hexName(r)
	ms, err := k.Maps.ListMaps(ctx, campaignID)
	if err != nil {
		return MapRef{}, badRequestf("could not read the maps")
	}
	var hits []MapRef
	for _, m := range ms {
		if m.CampaignID == campaignID && sameName(m.Name, name) {
			hits = append(hits, m)
		}
	}
	switch len(hits) {
	case 0:
		return MapRef{}, badRequestf("no map called %s to paint onto", quote(name))
	case 1:
	default:
		return MapRef{}, badRequestf("more than one map is called %s", quote(name))
	}
	hex, err := k.Svc.UsesHexGrid(ctx, hits[0].ID)
	if err != nil {
		return MapRef{}, badRequestf("could not read the map %s", quote(name))
	}
	if !hex {
		return MapRef{}, badRequestf("the %s map does not use a hex grid; switch the map's grid to hexes on its map page first, then paint onto it", hits[0].Name)
	}
	return hits[0], nil
}

// stored reads the hexes already on the map, by position, and the map's field.
func (k HexMapKind) stored(ctx context.Context, campaignID string, m MapRef, a Actor) (map[hexsketch.Hex]HexCellState, HexMapState, error) {
	st, err := k.Svc.Read(ctx, campaignID, m.ID, a)
	if err != nil {
		return nil, HexMapState{}, badRequestf("could not read the hexes on the %s map", m.Name)
	}
	out := make(map[hexsketch.Hex]HexCellState, len(st.Cells))
	for _, c := range st.Cells {
		out[hexsketch.Hex{Col: c.Col, Row: c.Row}] = c
	}
	return out, st, nil
}

// Stage notes a map this row creates, so a pin after it may name it.
func (HexMapKind) Stage(ctx context.Context, _ string, _ Actor, r Record) context.Context {
	if r.Action != ActionCreate {
		return ctx
	}
	return withPendingMap(ctx, mapKey(hexName(r)))
}

func (k HexMapKind) Plan(ctx context.Context, campaignID string, a Actor, r Record) Plan {
	res, blocked := k.plan(r)
	if blocked != "" {
		return Plan{Error: blocked, Warnings: problemTexts(res)}
	}
	warnings := problemTexts(res)
	if r.Action == ActionUpdate {
		m, err := k.findTarget(ctx, campaignID, r)
		if err != nil {
			return Plan{Error: planError(err), Warnings: warnings}
		}
		have, state, err := k.stored(ctx, campaignID, m, a)
		if err != nil {
			return Plan{Error: planError(err), Warnings: warnings}
		}
		over, change := 0, 0
		for _, c := range res.Cells {
			if old, ok := have[hexsketch.Hex{Col: c.Col, Row: c.Row}]; ok {
				over++
				if wouldChange(old, c) {
					change++
				}
			}
		}
		var sum string
		if len(res.Cells) > 0 {
			sum = fmt.Sprintf("paints %s on the %s map: %d new, %d painted over",
				plural(len(res.Cells), "hex", "hexes"), m.Name, len(res.Cells)-over, over)
			if over > 0 {
				sum += fmt.Sprintf(", of which %d would change", change)
			}
		} else {
			sum = "changes the " + m.Name + " map"
		}
		if l := lineSummary(res); l != "" {
			sum += "; adds " + l
		}
		if n := namedPlaces(res); n > 0 {
			sum += "; names " + plural(n, "place", "places")
		}
		if n := clearedHexes(res); n > 0 {
			sum += "; clears " + plural(n, "hex", "hexes")
		}
		set, _ := readSettings(r)
		set = changedSettings(set, state.Settings)
		if it := settingsItems(set); len(it) > 0 {
			sum += "; sets " + joinAnd(it)
		}
		if it := fogItems(res); len(it) > 0 {
			sum += "; " + joinAnd(it)
		}
		if len(res.Cells) == 0 && !set.any() && len(res.Fog) == 0 && !res.HideAll && res.Party == nil {
			sum = "changes nothing on the " + m.Name + " map: every setting is already as written"
		}
		if set.Across != nil && len(state.Cells) > 0 {
			warnings = append(warnings, "Painted hexes keep their column and row, so they grow or shrink with the new hex size and may land on different spots of the picture")
		}
		if change > 0 {
			warnings = append(warnings, ringedLine(change))
		}
		if w := outsideField(res, state); w != "" {
			warnings = append(warnings, w)
		}
		out := Plan{Summary: sum, Warnings: warnings}
		if len(res.Cells) > 0 {
			out.HexMap = updatePreview(res, have, state)
		}
		return out
	}

	items := []string{}
	if land := landSummary(res); land != "" {
		items = append(items, land)
	}
	items = append(items, lineItems(res)...)
	if n := namedPlaces(res); n > 0 {
		items = append(items, plural(n, "named place", "named places"))
	}
	sum := fmt.Sprintf("makes a hex map %d by %d", res.Cols, res.Rows)
	if len(items) > 0 {
		sum += " with " + joinAnd(items)
	}
	set, _ := readSettings(r)
	if it := settingsItems(set); len(it) > 0 {
		sum += "; sets " + joinAnd(it)
	}
	if it := fogItems(res); len(it) > 0 {
		sum += "; " + joinAnd(it)
	}
	out := Plan{Summary: sum, Warnings: warnings, HexMap: createPreview(res)}
	if ms, err := k.Maps.ListMaps(ctx, campaignID); err == nil {
		for _, m := range ms {
			if m.CampaignID == campaignID && sameName(m.Name, r.Name) {
				out.Warnings = append(out.Warnings, "A map with this name already exists; this makes another")
				break
			}
		}
	}
	return out
}

// landSummary is "412 hexes of land (plains 200, forest 120, …)", the kinds by
// how many hexes each holds.
func landSummary(res hexsketch.Result) string {
	counts := map[string]int{}
	total := 0
	for _, c := range res.Cells {
		if c.Terrain != "" {
			counts[c.Terrain]++
			total++
		}
	}
	if total == 0 {
		return ""
	}
	kinds := make([]string, 0, len(counts))
	for k := range counts {
		kinds = append(kinds, k)
	}
	sort.Slice(kinds, func(i, j int) bool {
		if counts[kinds[i]] != counts[kinds[j]] {
			return counts[kinds[i]] > counts[kinds[j]]
		}
		return kinds[i] < kinds[j]
	})
	const shown = 5
	var parts []string
	for i, k := range kinds {
		if i == shown {
			parts = append(parts, "…")
			break
		}
		parts = append(parts, fmt.Sprintf("%s %d", k, counts[k]))
	}
	return fmt.Sprintf("%s (%s)", plural(total, "hex of land", "hexes of land"), strings.Join(parts, ", "))
}

// lineItems counts the lines written, one item per kind of line, rivers first
// as they are what shapes a map most.
func lineItems(res hexsketch.Result) []string {
	var out []string
	for _, w := range []string{"river", "road", "trail"} {
		n := 0
		for _, p := range res.Parts {
			if p.Kind == hexsketch.PartLine && p.Word == w {
				n++
			}
		}
		if n > 0 {
			out = append(out, plural(n, w, w+"s"))
		}
	}
	return out
}

func lineSummary(res hexsketch.Result) string { return joinAnd(lineItems(res)) }

// clearedHexes counts the hexes a clear line reaches.
func clearedHexes(res hexsketch.Result) int {
	n := 0
	for _, c := range res.Cells {
		if c.ClearLand || c.ClearRoad || c.ClearRiver || c.ClearTrail || c.ClearPlace {
			n++
		}
	}
	return n
}

func namedPlaces(res hexsketch.Result) int {
	n := 0
	for _, c := range res.Cells {
		if c.Name != "" {
			n++
		}
	}
	return n
}

// orMask adds the exits already stored on a hex to the ones the block draws,
// so a new line never takes an old one away.
func orMask(added, have *int) *int {
	if added == nil {
		return nil
	}
	v := *added
	if have != nil {
		v |= *have
	}
	return &v
}

// writesFor turns the block's final cells into hexes to write. have is empty
// for a new map.
func writesFor(cells []hexsketch.Cell, have map[hexsketch.Hex]HexCellState) []HexWrite {
	out := make([]HexWrite, 0, len(cells))
	for _, c := range cells {
		old := have[hexsketch.Hex{Col: c.Col, Row: c.Row}]
		// A cleared line starts again from the block's own exits.
		keep := func(cleared bool, stored *int) *int {
			if cleared {
				return nil
			}
			return stored
		}
		w := HexWrite{
			Col: c.Col, Row: c.Row, Terrain: c.Terrain, Piece: c.Piece,
			Road: orMask(c.Road, keep(c.ClearRoad, old.Road)), River: orMask(c.River, keep(c.ClearRiver, old.River)),
			Trail: orMask(c.Trail, keep(c.ClearTrail, old.Trail)),
			Place: c.Name != "", Name: c.Name, Notes: c.Notes,
			ClearLand: c.ClearLand, ClearRoad: c.ClearRoad, ClearRiver: c.ClearRiver, ClearTrail: c.ClearTrail, ClearPlace: c.ClearPlace,
		}
		// A clear on a hex that holds nothing stored and gets nothing new
		// has nothing to write; skipping it keeps a big clear box cheap.
		if _, stored := have[hexsketch.Hex{Col: c.Col, Row: c.Row}]; !stored && c.Terrain == "" && c.Road == nil && c.River == nil && c.Trail == nil && c.Name == "" {
			continue
		}
		out = append(out, w)
	}
	return out
}

// Apply re-reads the block, makes the map (or finds the one to paint onto),
// and writes the hexes in batches. Batches before a failed one stay written,
// so the error says how many hexes were not painted.
func (k HexMapKind) Apply(ctx context.Context, campaignID string, a Actor, r Record) error {
	res, blocked := k.plan(r)
	if blocked != "" {
		return apperror.NewBadRequest(blocked)
	}
	var (
		mapID  string
		have   map[hexsketch.Hex]HexCellState
		update = r.Action == ActionUpdate
		name   = hexName(r)
	)
	if update {
		m, err := k.findTarget(ctx, campaignID, r)
		if err != nil {
			return err
		}
		if have, _, err = k.stored(ctx, campaignID, m, a); err != nil {
			return err
		}
		mapID, name = m.ID, m.Name
	} else {
		id, err := k.Svc.CreateHexMap(ctx, campaignID, r.Name, res.Cols, res.Rows)
		if err != nil {
			return err
		}
		mapID = id
	}
	writes := writesFor(res.Cells, have)
	painted := 0
	for painted < len(writes) {
		batch := writes[painted:min(painted+HexBatch, len(writes))]
		if err := k.Svc.PaintCells(ctx, campaignID, mapID, a, batch); err != nil {
			left := len(writes) - painted
			if update {
				return badRequestf("painted only %d of the %d hexes onto the %s map: the other %d were not painted (%s)",
					painted, len(writes), name, left, planError(err))
			}
			return badRequestf("made the %s map, but painted only %d of its %d hexes: the other %d were not painted (%s)",
				name, painted, len(writes), left, planError(err))
		}
		painted += len(batch)
	}
	set, _ := readSettings(r)
	fog := res.HideAll || len(res.Fog) > 0 || res.Party != nil
	if update && (set.any() || fog) {
		_, state, err := k.stored(ctx, campaignID, MapRef{ID: mapID, Name: name}, a)
		if err != nil {
			return err
		}
		set = changedSettings(set, state.Settings)
	}
	if set.any() {
		if err := k.Svc.SetSettings(ctx, campaignID, mapID, a, set); err != nil {
			return badRequestf("painted the %s map, but could not change its settings (%s)", name, planError(err))
		}
	}
	if res.HideAll || len(res.Fog) > 0 {
		if err := k.Svc.SetFog(ctx, campaignID, mapID, a, res.HideAll, res.Fog); err != nil {
			return badRequestf("painted the %s map, but could not change its fog (%s)", name, planError(err))
		}
	}
	if res.Party != nil {
		if err := k.Svc.MoveParty(ctx, campaignID, mapID, a, *res.Party); err != nil {
			return badRequestf("painted the %s map, but could not move the party (%s)", name, planError(err))
		}
	}
	return nil
}

// Export lists nothing: a hex map is read one at a time, through the `pins`
// lookup, since every map's hexes together would swamp the prompt.
func (HexMapKind) Export(context.Context, string, Actor) (string, error) { return "", nil }

// hexTiles answers `what: hex-tiles`: each land's tiles by name, or one
// land's, so a hex-map block can paint a chosen tile.
func (run *lookupRun) hexTiles(land string) (LookupAnswer, error) {
	ans := LookupAnswer{Chip: "Hex tiles"}
	lands := hexsketch.Lands
	if strings.TrimSpace(land) != "" {
		l, ok := hexsketch.Land(land)
		if !ok {
			return ans, badRequestf("%q isn't a kind of land; land is one of %s", land, strings.Join(hexsketch.Lands, ", "))
		}
		lands = []string{l}
	}
	var b strings.Builder
	b.WriteString("## Hex map tiles\n\nWrite a tile's name in quotes on a land line to paint it, like `forest \"Fey ring\" 6,4`. Land with no tile named gets the map's own mix.\n\n")
	n := 0
	for _, l := range lands {
		names := hexsketch.Pieces[l]
		if len(names) == 0 {
			continue
		}
		n += len(names)
		b.WriteString("- " + l + ": " + strings.Join(names, ", ") + "\n")
	}
	ans.Chip = fmt.Sprintf("Hex tiles · %d", n)
	ans.Text = b.String()
	return ans, nil
}
