package records

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

// baysDoc and rollsDoc are the parts of the shop-room kind's guide about the
// long room and the rolls at its counter.
const (
	baysDoc = "The room is one long wall of bays that people walk along, each dressed from `counter` unless it says otherwise. Until `bays` is saved, the usual bays for the shop's type are laid out, with enough shelves for its goods. " +
		"`bays` is a map with these optional keys: `list` (the bays from left to right, at most 40, with exactly one keeper and at least one door), `floor` (boards, flagstones, earth), `air` (what drifts through: none, dust, embers, flies, magic, bubbles, spores), " +
		"`place` (what lies outside the windows: city, market, coast, desert, forest, mountains, swamp, far, sea, fey, clock, astral, burning, shadow, or drawn for the counter's own scene), `weather` (clear, cloudy, rain, storm, snow, fog, aurora, dust, leaves, petals, ash, magic), `hour` (day, dusk, night) and `follow_calendar` (true takes the weather and hour from the campaign's calendar). " +
		"A bay is a word (door, shelves, keeper, window, cabinet, barrels, table, rack, crates, books, plinth, bench, nook, stove, wall) or a map: `kind`, `id` (as the stock lookup prints it; it keeps the bay's goods and what the owner moved by hand, so send it back for a bay that stays), " +
		"`things` (up to 8 of the counter's props, or barrel, sack, fern, stool, bucket, canes, trunks, carpet), `life` (tent, drake, mimic, eye, jelly, moths, ghost), `view` (a `place` of its own) and, to look unlike the rest of the room, any of the counter's `shape`, `opening`, `display`, `counter`, `wall`, `light`, `outside`, `scene`, `wood`, `cloth`, `accent` and `trim`. " +
		"`list` replaces the whole wall. Once bays are saved, the counter's `props` are no longer drawn: put things in the bays."
	rollsDoc = "`rolls` is what players may roll at this shop's counter, a map: `haggle` and `look` (true or false; look tells a good's nature), `stubborn` (how hard the keeper is to move: easy, usual, hard), `haggle_stat` and `look_stat` (a sheet field's key, or none for the game system's own choice), " +
		"and what a haggle does to the price in percent: `great` and `middling` (0 to 90 off) and `poor` (0 to 200 added)."
)

// roomBays, roomBay and roomRolls mirror the armory's JSON for the long room;
// its normalizer stays the authority, and a test in internal/app proves it
// takes every word here.
type roomBays struct {
	Version int       `json:"version"`
	Floor   string    `json:"floor"`
	Air     string    `json:"air"`
	World   roomWorld `json:"world"`
	List    []roomBay `json:"list"`
}

type roomWorld struct {
	Place   string `json:"place"`
	Weather string `json:"weather"`
	Hour    string `json:"hour"`
	Follow  bool   `json:"follow"`
}

type roomBay struct {
	ID    int      `json:"id"`
	Kind  string   `json:"kind"`
	Props []string `json:"props,omitempty"`
	// Goods and Moves are the owner's own hand; the AI never sets them and
	// carries them through for a bay it names by id.
	Goods []string             `json:"goods,omitempty"`
	Moves map[string][]float64 `json:"moves,omitempty"`
	Life  []string             `json:"life,omitempty"`
	View  string               `json:"view,omitempty"`
	Own   map[string]string    `json:"own,omitempty"`
}

type roomRolls struct {
	Haggle     bool   `json:"haggle"`
	Look       bool   `json:"look"`
	Stubborn   string `json:"stubborn"`
	HaggleStat string `json:"haggleStat"`
	LookStat   string `json:"lookStat"`
	Great      int    `json:"great"`
	Middling   int    `json:"middling"`
	Poor       int    `json:"poor"`
}

var (
	bayKinds   = wordsOf("door", "shelves", "keeper", "window", "cabinet", "barrels", "table", "rack", "crates", "books", "plinth", "bench", "nook", "stove", "wall")
	bayFloors  = wordsOf("boards", "flagstones", "earth")
	bayAirs    = wordsOf("none", "dust", "embers", "flies", "magic", "bubbles", "spores")
	bayLife    = wordsOf("tent", "drake", "mimic", "eye", "jelly", "moths", "ghost")
	bayPlaces  = wordsOf("drawn", "city", "market", "coast", "desert", "forest", "mountains", "swamp", "far", "sea", "fey", "clock", "astral", "burning", "shadow")
	bayWeather = wordsOf("clear", "cloudy", "rain", "storm", "snow", "fog", "aurora", "dust", "leaves", "petals", "ash", "magic")
	bayHours   = wordsOf("day", "dusk", "night")
	bayThings  = withAll(counterProps, wordsOf("barrel", "sack", "fern", "stool", "bucket", "canes", "trunks", "carpet"))
	// bayOwn is what one bay may set for itself; a nil list is a colour.
	bayOwn = []struct {
		key   string
		words map[string]string
	}{
		{"shape", counterShapes}, {"opening", counterOpenings}, {"display", counterDisplays}, {"counter", counterCounters},
		{"wall", counterWalls}, {"light", counterLights}, {"outside", counterOutsides}, {"scene", counterScenes},
		{"wood", nil}, {"cloth", nil}, {"accent", nil}, {"trim", nil},
	}
	baysKeys  = []string{"list", "floor", "air", "place", "weather", "hour", "follow_calendar"}
	bayKeys   = append([]string{"kind", "id", "things", "life", "view"}, "shape", "opening", "display", "counter", "wall", "light", "outside", "scene", "wood", "cloth", "accent", "trim")
	rollsKeys = []string{"haggle", "look", "stubborn", "haggle_stat", "look_stat", "great", "middling", "poor"}
)

// planBays applies `bays` to the room and returns what to say of it, "" for
// no change.
func planBays(room map[string]any, v any) (string, error) {
	m, err := mapOf("bays", v, baysKeys)
	if err != nil {
		return "", err
	}
	cur := decodeInto[roomBays](room["bays"])
	next := roomBays{Version: 1, Floor: "boards", Air: "none", World: roomWorld{Place: "city", Weather: "clear", Hour: "dusk"}}
	if cur != nil {
		next = *decodeInto[roomBays](cur)
	} else if _, ok := m["list"]; !ok {
		return "", badRequestf("bays: this room still has its usual bays; give the whole wall as `list` to arrange it")
	}
	was := next
	var said []string
	for _, f := range []struct {
		key   string
		field *string
		words map[string]string
	}{
		{"floor", &next.Floor, bayFloors}, {"air", &next.Air, bayAirs}, {"place", &next.World.Place, bayPlaces},
		{"weather", &next.World.Weather, bayWeather}, {"hour", &next.World.Hour, bayHours},
	} {
		v, ok := m[f.key]
		if !ok {
			continue
		}
		w, err := pickWord("bays."+f.key, fmt.Sprint(v), f.words)
		if err != nil {
			return "", err
		}
		if *f.field != w {
			*f.field = w
			said = append(said, f.key+" "+w)
		}
	}
	if v, ok := m["follow_calendar"]; ok {
		on, isBool := v.(bool)
		if !isBool {
			return "", badRequestf("bays.follow_calendar: true or false")
		}
		if on != next.World.Follow {
			next.World.Follow = on
			said = append(said, fmt.Sprintf("follow the calendar %v", on))
		}
	}
	if v, ok := m["list"]; ok {
		list, isList := v.([]any)
		if !isList {
			return "", badRequestf("bays.list: write a list, like [door, shelves, keeper, window]")
		}
		if next.List, err = readBays(list, was.List); err != nil {
			return "", err
		}
		if s := bayChanges(was.List, next.List); s != "" {
			said = append(said, s)
		}
	}
	if len(said) == 0 {
		return "", nil
	}
	room["bays"] = next
	return "the long room: " + strings.Join(said, ", "), nil
}

// readBays reads the wall. A bay with the id of one that stands there now
// keeps its goods, and the moves of the things still in it.
func readBays(list []any, was []roomBay) ([]roomBay, error) {
	old, last := map[int]roomBay{}, 0
	for _, b := range was {
		old[b.ID] = b
		last = max(last, b.ID)
	}
	out, used := make([]roomBay, 0, len(list)), map[int]bool{}
	for i, item := range list {
		key := fmt.Sprintf("bays.list, bay %d", i+1)
		m, ok := item.(map[string]any)
		if !ok {
			m = map[string]any{"kind": item}
		}
		if _, err := mapOf(key, m, bayKeys); err != nil {
			return nil, err
		}
		b, err := readBay(key, m)
		if err != nil {
			return nil, err
		}
		if v, ok := m["id"]; ok {
			id, err := strconv.Atoi(fmt.Sprint(v))
			prev, stands := old[id]
			if err != nil || !stands || used[id] {
				return nil, badRequestf("%s: id %v is not a bay of this room that is free to use; leave `id` out for a new bay", key, v)
			}
			b.ID, b.Goods = id, prev.Goods
			for thing, mv := range prev.Moves {
				if oneOf(b.Props, thing) {
					if b.Moves == nil {
						b.Moves = map[string][]float64{}
					}
					b.Moves[thing] = mv
				}
			}
		} else {
			last++
			b.ID = last
		}
		used[b.ID] = true
		out = append(out, b)
	}
	return out, nil
}

func readBay(key string, m map[string]any) (roomBay, error) {
	var b roomBay
	var err error
	if b.Kind, err = pickWord(key, fmt.Sprint(m["kind"]), bayKinds); err != nil {
		return b, err
	}
	for _, f := range []struct {
		key   string
		field *[]string
		words map[string]string
	}{{"things", &b.Props, bayThings}, {"life", &b.Life, bayLife}} {
		if _, ok := m[f.key]; !ok {
			continue
		}
		ws, err := lines(key+", "+f.key, m[f.key])
		if err != nil {
			return b, err
		}
		for _, w := range ws {
			p, err := pieceWord(key+", "+f.key, w, f.words)
			if err != nil {
				return b, err
			}
			*f.field = append(*f.field, p)
		}
		*f.field = dedupe(*f.field)
	}
	if v, ok := m["view"]; ok && !isNone(fmt.Sprint(v)) {
		if b.View, err = pickWord(key+", view", fmt.Sprint(v), bayPlaces); err != nil {
			return b, err
		}
	}
	for _, o := range bayOwn {
		v, ok := m[o.key]
		if !ok {
			continue
		}
		var w string
		if o.words == nil {
			w, err = optionalColour(key+", "+o.key, v)
		} else {
			w, err = pieceWord(key+", "+o.key, v, o.words)
		}
		if err != nil {
			return b, err
		}
		if w == "" {
			continue
		}
		if b.Own == nil {
			b.Own = map[string]string{}
		}
		b.Own[o.key] = w
	}
	return b, nil
}

// bayChanges says how the wall differs, by its bays when they changed and
// else by how many are dressed differently.
func bayChanges(was, next []roomBay) string {
	kinds := func(l []roomBay) []string {
		out := make([]string, len(l))
		for i, b := range l {
			out[i] = b.Kind
		}
		return out
	}
	old := map[int]roomBay{}
	for _, b := range was {
		old[b.ID] = b
	}
	dressed := 0
	for _, b := range next {
		// A new bay counts when it is more than its kind.
		o, stood := old[b.ID]
		if !stood {
			o = roomBay{ID: b.ID, Kind: b.Kind}
		}
		if !reflect.DeepEqual(o, b) {
			dressed++
		}
	}
	var said []string
	if n := kinds(next); !reflect.DeepEqual(kinds(was), n) {
		said = append(said, "the wall is now "+joinAnd(n))
	}
	if dressed > 0 {
		said = append(said, plural(dressed, "bay", "bays")+" dressed anew")
	}
	return strings.Join(said, ", ")
}

// baysBlock writes a saved long room as the map `bays` reads.
func baysBlock(b *roomBays) string {
	var s strings.Builder
	fmt.Fprintf(&s, "bays:\n  floor: %s\n  air: %s\n  place: %s\n  weather: %s\n  hour: %s\n  follow_calendar: %v\n  list:\n",
		b.Floor, b.Air, b.World.Place, b.World.Weather, b.World.Hour, b.World.Follow)
	for _, bay := range b.List {
		parts := []string{"kind: " + bay.Kind, "id: " + strconv.Itoa(bay.ID)}
		if len(bay.Props) > 0 {
			parts = append(parts, "things: ["+strings.Join(bay.Props, ", ")+"]")
		}
		if len(bay.Life) > 0 {
			parts = append(parts, "life: ["+strings.Join(bay.Life, ", ")+"]")
		}
		if bay.View != "" {
			parts = append(parts, "view: "+bay.View)
		}
		own := make([]string, 0, len(bay.Own))
		for k := range bay.Own {
			own = append(own, k)
		}
		sort.Strings(own)
		for _, k := range own {
			parts = append(parts, k+": "+quote(bay.Own[k]))
		}
		s.WriteString("    - {" + strings.Join(parts, ", ") + "}\n")
	}
	return s.String()
}

// defaultRolls is where a shop starts that has never let anyone roll; it
// matches the armory's own defaults.
func defaultRolls() roomRolls {
	return roomRolls{Stubborn: "usual", Great: 20, Middling: 10, Poor: 10}
}

// planRolls applies `rolls` to the room and returns what to say of it.
func planRolls(room map[string]any, v any) (string, error) {
	m, err := mapOf("rolls", v, rollsKeys)
	if err != nil {
		return "", err
	}
	cur := defaultRolls()
	if saved := decodeInto[roomRolls](room["rolls"]); saved != nil {
		cur = *saved
	}
	next := cur
	var said []string
	for _, f := range []struct {
		key   string
		field *bool
	}{{"haggle", &next.Haggle}, {"look", &next.Look}} {
		if v, ok := m[f.key]; ok {
			on, isBool := v.(bool)
			if !isBool {
				return "", badRequestf("rolls.%s: true or false", f.key)
			}
			if *f.field != on {
				*f.field = on
				said = append(said, map[bool]string{true: "players may ", false: "players may not "}[on]+f.key)
			}
		}
	}
	if v, ok := m["stubborn"]; ok {
		w, err := pickWord("rolls.stubborn", fmt.Sprint(v), wordsOf("easy", "usual", "hard"))
		if err != nil {
			return "", err
		}
		if next.Stubborn != w {
			next.Stubborn = w
			said = append(said, "the keeper is "+map[string]string{"easy": "easy", "usual": "as usual", "hard": "hard"}[w]+" to move")
		}
	}
	for _, f := range []struct {
		key   string
		field *string
	}{{"haggle_stat", &next.HaggleStat}, {"look_stat", &next.LookStat}} {
		if v, ok := m[f.key]; ok {
			w := strings.TrimSpace(fmt.Sprint(v))
			if v == nil || isNone(w) {
				w = ""
			}
			if *f.field != w {
				*f.field = w
				if w == "" {
					w = "the game system's own"
				}
				said = append(said, strings.ReplaceAll(f.key, "_", " ")+" "+w)
			}
		}
	}
	for _, f := range []struct {
		key   string
		field *int
	}{{"great", &next.Great}, {"middling", &next.Middling}, {"poor", &next.Poor}} {
		if v, ok := m[f.key]; ok {
			n, err := strconv.Atoi(strings.TrimSpace(fmt.Sprint(v)))
			if err != nil {
				return "", badRequestf("rolls.%s: write a whole percentage", f.key)
			}
			if *f.field != n {
				*f.field = n
				said = append(said, fmt.Sprintf("%s haggle %d%%", f.key, n))
			}
		}
	}
	if len(said) == 0 {
		return "", nil
	}
	room["rolls"] = next
	return "rolls at the counter: " + strings.Join(said, ", "), nil
}

// rollsBlock writes saved roll settings as the map `rolls` reads.
func rollsBlock(raw json.RawMessage) string {
	r := decodeInto[roomRolls](raw)
	if r == nil {
		return ""
	}
	stat := func(s string) string {
		if s == "" {
			return "none"
		}
		return quote(s)
	}
	return fmt.Sprintf("rolls:\n  haggle: %v\n  look: %v\n  stubborn: %s\n  haggle_stat: %s\n  look_stat: %s\n  great: %d\n  middling: %d\n  poor: %d\n",
		r.Haggle, r.Look, r.Stubborn, stat(r.HaggleStat), stat(r.LookStat), r.Great, r.Middling, r.Poor)
}
