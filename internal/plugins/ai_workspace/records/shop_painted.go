package records

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// paintedDoc is the part of the storefront kind's guide about painted
// buildings and dealers.
const paintedDoc = "The street is painted: a shop shows its `building`, a painted building put together from squares, before any `facade`, `shape` or `style`; one that has none of these gets a building worked out from its name and wares. " +
	"`building` is a map, or none to take the building down. Its keys: `street` (1 to 5 squares from left to right: bottle-window, curio-window, map-window, armour-window, bread-window, tool-window, plank-door, arched-door, panel-door, studded-door, double-doors, plaster-wall, brick-wall, stone-wall), " +
	"`floors` (up to 3 floors above it, the lowest first, each a list as wide as `street`: low-timber, tall-timber, wide-window, leaded-window, barred-window, stone-slit, round-window, plaster-wall, brick-wall, stone-wall), " +
	"`roof` (slate, battlements, flat), `top` (what stands on the roof over each square: nothing, pointed-gable, stepped-gable, turret, chimney), `paint` (the woodwork) and `wall` (the plaster), each `#rrggbb` or none for as painted, `name_board` (true or false), " +
	"and `squares` (colours one square sets for itself, by its place: `g0` is the first at street level, `u1-2` two floors up in the third, `t0` on the roof; each a map of `paint` and `wall`, and none clears one). A key left out keeps what the building has; a new `street` of another width starts its floors, top and squares again. " +
	"The awning, sign, wares, lamp and closed look are drawn on the building too. " +
	"`dealer` makes the shop a person on the street in place of the building, which is kept: a map of `figure` (pedlar, coat, goblin), `by` (the shop they stand beside, or none for on their own) and `when` (always, night, some for one calendar day in three, away), or none to give the building back. Only people who can open the shop's page see them. "

// The painted squares' words are the labels of the Shops street designer. The
// lists mirror armory.ShopFrontBuilding, which this package may not import; a
// test in internal/app proves the armory takes every one.
var (
	frontWalls  = map[string]string{"plaster-wall": "w_plaster", "brick-wall": "w_brick", "stone-wall": "w_stone"}
	frontStreet = withAll(frontWalls, map[string]string{
		"bottle-window": "g_bottles", "curio-window": "g_curios", "map-window": "g_maps", "armour-window": "g_arms",
		"bread-window": "g_bread", "tool-window": "g_tools", "plank-door": "g_doorplain", "arched-door": "g_doorgreen",
		"panel-door": "g_doorblue", "studded-door": "g_armsdoor", "double-doors": "g_forge"})
	frontUpper = withAll(frontWalls, map[string]string{
		"low-timber": "u_timber", "tall-timber": "u_timberlow", "wide-window": "u_ochre", "leaded-window": "u_white",
		"barred-window": "u_bars", "stone-slit": "u_slit", "round-window": "u_round"})
	frontRoof     = map[string]string{"slate": "r_slate", "battlements": "r_battle", "flat": ""}
	frontTop      = map[string]string{"nothing": "", "pointed-gable": "r_gable", "stepped-gable": "r_step", "turret": "r_turret", "chimney": "x_chimney"}
	buildingKeys  = []string{"street", "floors", "roof", "top", "paint", "wall", "name_board", "squares"}
	dealerFigures = wordsOf("pedlar", "coat", "goblin")
	dealerWhen    = wordsOf("always", "night", "some", "away")
	dealerKeys    = []string{"figure", "by", "when"}
)

// frontBuilding and frontDealer mirror the armory's JSON.
type frontBuilding struct {
	Street []string               `json:"street"`
	Upper  [][]string             `json:"upper"`
	Roof   string                 `json:"roof"`
	Top    []string               `json:"top"`
	Paint  string                 `json:"paint,omitempty"`
	Wall   string                 `json:"wall,omitempty"`
	Own    map[string]frontSquare `json:"own,omitempty"`
	NoSign bool                   `json:"noSign,omitempty"`
}

type frontSquare struct {
	Paint string `json:"paint,omitempty"`
	Wall  string `json:"wall,omitempty"`
}

type frontDealer struct {
	Figure string `json:"figure"`
	By     string `json:"by,omitempty"`
	When   string `json:"when"`
}

func withAll(ms ...map[string]string) map[string]string {
	out := map[string]string{}
	for _, m := range ms {
		for k, v := range m {
			out[k] = v
		}
	}
	return out
}

// pieceWord reads a painted square, or anything else whose saved name is not
// its word, and lists the words when it is not one.
func pieceWord(key string, v any, words map[string]string) (string, error) {
	w := strings.NewReplacer(" ", "-", "_", "-").Replace(strings.ToLower(strings.TrimSpace(fmt.Sprint(v))))
	if p, ok := words[w]; ok {
		return p, nil
	}
	list := make([]string, 0, len(words))
	for k := range words {
		list = append(list, k)
	}
	sort.Strings(list)
	return "", badRequestf("%s: %q is not one of %s", key, fmt.Sprint(v), strings.Join(list, ", "))
}

func pieceWords(key string, v any, words map[string]string) ([]string, error) {
	list, ok := v.([]any)
	if !ok {
		return nil, badRequestf("%s: write a list, like [%s]", key, wordFor(words, ""))
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		p, err := pieceWord(key, item, words)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

// wordFor is the word for a saved piece; for a piece it doesn't know, the
// first word of the list.
func wordFor(words map[string]string, piece string) string {
	first := ""
	for w, p := range words {
		if p == piece {
			return w
		}
		if first == "" || w < first {
			first = w
		}
	}
	return first
}

func wordsFor(words map[string]string, pieces []string) string {
	out := make([]string, len(pieces))
	for i, p := range pieces {
		out[i] = wordFor(words, p)
	}
	return "[" + strings.Join(out, ", ") + "]"
}

// mapOf reads a map whose keys are all in keys.
func mapOf(key string, v any, keys []string) (map[string]any, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, badRequestf("%s: write it as a map; its keys are %s", key, strings.Join(keys, ", "))
	}
	for k := range m {
		if !oneOf(keys, k) {
			return nil, badRequestf("%s: %q is not one of its keys, which are %s", key, k, strings.Join(keys, ", "))
		}
	}
	return m, nil
}

// optionalColour reads `#rrggbb`, or none as "".
func optionalColour(key string, v any) (string, error) {
	c := strings.ToLower(strings.TrimSpace(fmt.Sprint(v)))
	if v == nil || c == "" || isNone(c) {
		return "", nil
	}
	if !hexColor(c) {
		return "", badRequestf("%s: write a colour as #rrggbb, like #6b4f3a, or none", key)
	}
	return c, nil
}

// planBuilding applies `building` to front and returns what to say of it, ""
// for no change.
func planBuilding(front map[string]any, v any) (string, error) {
	cur := decodeInto[frontBuilding](front["building"])
	if s, ok := v.(string); ok && isNone(s) {
		if cur == nil {
			return "", nil
		}
		delete(front, "building")
		return "building none", nil
	}
	m, err := mapOf("building", v, buildingKeys)
	if err != nil {
		return "", err
	}
	next := frontBuilding{Roof: "r_slate"}
	if cur != nil {
		next = *decodeInto[frontBuilding](cur)
	}
	if v, ok := m["street"]; ok {
		street, err := pieceWords("building.street", v, frontStreet)
		if err != nil {
			return "", err
		}
		if len(street) != len(next.Street) {
			next.Upper, next.Top, next.Own = nil, make([]string, len(street)), nil
		}
		next.Street = street
	}
	if len(next.Street) == 0 {
		return "", badRequestf("building: give `street`, the squares at street level, like [plank-door, bottle-window]")
	}
	if v, ok := m["floors"]; ok {
		list, isList := v.([]any)
		if !isList {
			return "", badRequestf("building.floors: write a list of floors, each a list of squares; [] is none")
		}
		next.Upper = nil
		for _, f := range list {
			floor, err := pieceWords("building.floors", f, frontUpper)
			if err != nil {
				return "", err
			}
			next.Upper = append(next.Upper, floor)
		}
	}
	if next.Upper == nil {
		next.Upper = [][]string{}
	}
	if v, ok := m["roof"]; ok {
		if next.Roof, err = pieceWord("building.roof", v, frontRoof); err != nil {
			return "", err
		}
	}
	if v, ok := m["top"]; ok {
		if next.Top, err = pieceWords("building.top", v, frontTop); err != nil {
			return "", err
		}
	}
	for k, field := range map[string]*string{"paint": &next.Paint, "wall": &next.Wall} {
		if v, ok := m[k]; ok {
			if *field, err = optionalColour("building."+k, v); err != nil {
				return "", err
			}
		}
	}
	if v, ok := m["name_board"]; ok {
		on, isBool := v.(bool)
		if !isBool {
			return "", badRequestf("building.name_board: true or false")
		}
		next.NoSign = !on
	}
	if v, ok := m["squares"]; ok {
		if err := next.squares(v); err != nil {
			return "", err
		}
	}
	if cur != nil && reflect.DeepEqual(*cur, *decodeInto[frontBuilding](next)) {
		return "", nil
	}
	front["building"] = next
	return "building " + next.words(), nil
}

func (b *frontBuilding) squares(v any) error {
	if s, ok := v.(string); ok && isNone(s) {
		b.Own = nil
		return nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return badRequestf("building.squares: write a map of places, like `g0: {paint: \"#2f5d50\"}`")
	}
	if b.Own == nil {
		b.Own = map[string]frontSquare{}
	}
	for place, v := range m {
		if s, ok := v.(string); v == nil || (ok && isNone(s)) {
			delete(b.Own, place)
			continue
		}
		key := "building.squares." + place
		c, err := mapOf(key, v, []string{"paint", "wall"})
		if err != nil {
			return err
		}
		sq := b.Own[place]
		for k, field := range map[string]*string{"paint": &sq.Paint, "wall": &sq.Wall} {
			if v, ok := c[k]; ok {
				if *field, err = optionalColour(key+"."+k, v); err != nil {
					return err
				}
			}
		}
		b.Own[place] = sq
	}
	return nil
}

// words says the whole building, which the owner reads before saying yes.
func (b frontBuilding) words() string {
	out := wordsFor(frontStreet, b.Street)
	switch n := len(b.Upper); n {
	case 0:
		out += " with no floor above"
	default:
		out += " with " + plural(n, "floor", "floors") + " above"
	}
	out += ", " + wordFor(frontRoof, b.Roof) + " roof"
	var top []string
	for _, t := range b.Top {
		if t != "" {
			top = append(top, wordFor(frontTop, t))
		}
	}
	if len(top) > 0 {
		out += " with " + joinAnd(top)
	}
	for _, c := range [][2]string{{"paint", b.Paint}, {"wall", b.Wall}} {
		if c[1] != "" {
			out += ", " + c[0] + " " + c[1]
		}
	}
	if n := len(b.Own); n > 0 {
		out += ", " + plural(n, "square", "squares") + " with their own colours"
	}
	if b.NoSign {
		out += ", no name board"
	}
	return out
}

// block writes the building as the map `building` reads.
func (b frontBuilding) block() string {
	var s strings.Builder
	s.WriteString("building:\n  street: " + wordsFor(frontStreet, b.Street) + "\n")
	floors := make([]string, len(b.Upper))
	for i, f := range b.Upper {
		floors[i] = wordsFor(frontUpper, f)
	}
	s.WriteString("  floors: [" + strings.Join(floors, ", ") + "]\n  roof: " + wordFor(frontRoof, b.Roof) + "\n  top: " + wordsFor(frontTop, b.Top) + "\n")
	for _, c := range [][2]string{{"paint", b.Paint}, {"wall", b.Wall}} {
		if c[1] != "" {
			s.WriteString("  " + c[0] + ": " + quote(c[1]) + "\n")
		}
	}
	if b.NoSign {
		s.WriteString("  name_board: false\n")
	}
	if len(b.Own) > 0 {
		places := make([]string, 0, len(b.Own))
		for p := range b.Own {
			places = append(places, p)
		}
		sort.Strings(places)
		s.WriteString("  squares:\n")
		for _, p := range places {
			var c []string
			if v := b.Own[p].Paint; v != "" {
				c = append(c, "paint: "+quote(v))
			}
			if v := b.Own[p].Wall; v != "" {
				c = append(c, "wall: "+quote(v))
			}
			s.WriteString("    " + p + ": {" + strings.Join(c, ", ") + "}\n")
		}
	}
	return s.String()
}

// planDealer applies `dealer` to the front of the shop with id self.
func (s shopLook) planDealer(ctx context.Context, campaignID, self string, front map[string]any, v any) (string, error) {
	cur := decodeInto[frontDealer](front["dealer"])
	if s, ok := v.(string); ok && isNone(s) {
		if cur == nil {
			return "", nil
		}
		delete(front, "dealer")
		return "a building again, not a dealer", nil
	}
	m, err := mapOf("dealer", v, dealerKeys)
	if err != nil {
		return "", err
	}
	next := frontDealer{Figure: "pedlar", When: "always"}
	if cur != nil {
		next = *cur
	}
	if v, ok := m["figure"]; ok {
		if next.Figure, err = pickWord("dealer.figure", fmt.Sprint(v), dealerFigures); err != nil {
			return "", err
		}
	}
	if v, ok := m["when"]; ok {
		if next.When, err = pickWord("dealer.when", fmt.Sprint(v), dealerWhen); err != nil {
			return "", err
		}
	}
	beside := ""
	if v, ok := m["by"]; ok {
		name := strings.TrimSpace(fmt.Sprint(v))
		next.By = ""
		if v != nil && name != "" && !isNone(name) {
			e, err := s.Entities.GetBySlug(ctx, campaignID, entities.Slugify(name))
			if err != nil || e == nil || e.CampaignID != campaignID || e.TypeSlug != "shop" {
				return "", badRequestf("dealer.by: there is no shop called %s", quote(name))
			}
			if e.ID == self {
				return "", badRequestf("dealer.by: name another shop; a dealer can't stand beside themselves")
			}
			next.By, beside = e.ID, " beside "+e.Name
		}
	}
	if cur != nil && *cur == next {
		return "", nil
	}
	front["dealer"] = next
	return "a dealer (" + next.Figure + ")" + beside + ", here " + dealerWhenWords[next.When], nil
}

var dealerWhenWords = map[string]string{"always": "always", "night": "at night", "some": "one day in three", "away": "not for now"}

// dealerBlock writes a dealer as the map `dealer` reads. nameOf gives the page
// name of the shop they stand beside, "" when no name leads back to it; the
// block then leaves `by` out, so sending it back moves nobody.
func dealerBlock(d frontDealer, nameOf func(id string) string) string {
	by := "  by: none\n"
	if d.By != "" {
		by = "  # by: a shop this block can't name; leave `by` out to keep it\n"
		if n := nameOf(d.By); n != "" {
			by = "  by: " + quote(n) + "\n"
		}
	}
	return "dealer:\n  figure: " + d.Figure + "\n" + by + "  when: " + d.When + "\n"
}

// decodeInto reads v through JSON, nil when there is none or it does not fit.
func decodeInto[T any](v any) *T {
	if v == nil {
		return nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var out *T
	if json.Unmarshal(raw, &out) != nil {
		return nil
	}
	return out
}

// ShopLookPieces is every saved value the painted building, the dealer and the
// long room can be given, by the armory list it comes from, so a test can hold
// the two together.
func ShopLookPieces() map[string][]string {
	out := map[string][]string{}
	for list, words := range map[string]map[string]string{
		"shopFrontStreet": frontStreet, "shopFrontUpper": frontUpper, "shopFrontRoofed": frontRoof, "shopFrontTops": frontTop,
		"shopDealerFigures": dealerFigures, "shopDealerWhen": dealerWhen,
		"shopRoomBayKinds": bayKinds, "shopRoomFloors": bayFloors, "shopRoomAirs": bayAirs, "shopRoomLife": bayLife,
		"shopRoomPlaces": bayPlaces, "shopRoomWorldWeather": bayWeather, "shopRoomHours": bayHours,
	} {
		seen := map[string]bool{}
		for _, piece := range words {
			if !seen[piece] {
				seen[piece] = true
				out[list] = append(out[list], piece)
			}
		}
		sort.Strings(out[list])
	}
	return out
}
