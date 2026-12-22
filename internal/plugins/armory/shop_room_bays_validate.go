package armory

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

const (
	// Enough bays for several hundred goods; more would only make a room
	// nobody walks to the end of.
	maxShopRoomBays     = 40
	maxShopRoomBayID    = 100_000
	maxShopRoomBayProps = 8
	// The fullest furniture (shelves) holds twelve.
	maxShopRoomBayGoods = 12
)

// The long room's choices; must match the tables in
// static/js/widgets/shop_room_long.js.
var (
	shopRoomBayKinds     = setOf("door", "shelves", "keeper", "window", "cabinet", "barrels", "table", "rack", "crates", "books", "plinth", "bench", "nook", "stove", "wall")
	shopRoomFloors       = setOf("boards", "flagstones", "earth")
	shopRoomAirs         = setOf("none", "dust", "embers", "flies", "magic", "bubbles", "spores")
	shopRoomLife         = setOf("tent", "drake", "mimic", "eye", "jelly", "moths", "ghost")
	shopRoomPlaces       = setOf("drawn", "city", "market", "coast", "desert", "forest", "mountains", "swamp", "far", "sea", "fey", "clock", "astral", "burning", "shadow")
	shopRoomWorldWeather = setOf("clear", "cloudy", "rain", "storm", "snow", "fog", "aurora", "dust", "leaves", "petals", "ash", "magic")
	shopRoomHours        = setOf("day", "dusk", "night")
	// What stands on a bay's floor; the counter room has nowhere to put these.
	shopRoomFloorProps = setOf("barrel", "sack", "fern", "stool", "bucket", "canes", "trunks", "carpet")
	shopRoomBayThings  = unionOf(shopRoomCounterProps, shopRoomFloorProps)
	// What one bay may set for itself; colours are checked apart.
	shopRoomBayOwn = map[string]map[string]bool{
		"shape": shopRoomCounterShapes, "opening": shopRoomCounterOpenings, "display": shopRoomCounterDisplays,
		"counter": shopRoomCounterCounters, "wall": shopRoomCounterWalls, "light": shopRoomCounterLights,
		"outside": shopRoomCounterOutsides, "scene": shopRoomCounterScenes,
	}
	shopRoomBayColours = setOf("wood", "cloth", "accent", "trim")
)

// validate checks the long room and rewrites it canonical: each prop and
// creature once per bay, lowercase colours, empty collections left out. A room
// has exactly one keeper's counter and at least one door, because without them
// nobody could buy or leave.
func (b *ShopRoomBays) validate() error {
	if b.Version != 1 {
		return fmt.Errorf("unsupported bays version")
	}
	for _, e := range []struct {
		name, val string
		set       map[string]bool
	}{
		{"floor", b.Floor, shopRoomFloors},
		{"air", b.Air, shopRoomAirs},
		{"place", b.World.Place, shopRoomPlaces},
		{"weather outside", b.World.Weather, shopRoomWorldWeather},
		{"hour outside", b.World.Hour, shopRoomHours},
	} {
		if !e.set[e.val] {
			return fmt.Errorf("invalid %s", e.name)
		}
	}
	if len(b.List) > maxShopRoomBays {
		return fmt.Errorf("too many bays")
	}
	ids, kinds, kept := make(map[int]bool, len(b.List)), map[string]int{}, map[string]bool{}
	for i := range b.List {
		bay := &b.List[i]
		if bay.ID < 1 || bay.ID > maxShopRoomBayID || ids[bay.ID] {
			return fmt.Errorf("invalid bay id")
		}
		ids[bay.ID] = true
		if err := bay.validate(); err != nil {
			return err
		}
		if len(bay.Goods) > maxShopRoomBayGoods {
			return fmt.Errorf("too many goods kept in one bay")
		}
		for _, g := range bay.Goods {
			if !validRelationKey(g) || kept[g] {
				return fmt.Errorf("invalid good kept in a bay")
			}
			kept[g] = true
		}
		kinds[bay.Kind]++
	}
	if kinds["keeper"] != 1 {
		return fmt.Errorf("a room needs one keeper's counter")
	}
	if kinds["door"] < 1 {
		return fmt.Errorf("a room needs a door")
	}
	return nil
}

func (b *ShopRoomBay) validate() error {
	if !shopRoomBayKinds[b.Kind] {
		return fmt.Errorf("invalid bay kind")
	}
	if b.View != "" && !shopRoomPlaces[b.View] {
		return fmt.Errorf("invalid bay view")
	}
	var err error
	if b.Props, err = onceEach(b.Props, shopRoomBayThings, maxShopRoomBayProps, "bay prop"); err != nil {
		return err
	}
	if b.Moves, err = normalizeShopRoomMoves(b.Moves, maxShopRoomBayProps, func(k string) bool { return slices.Contains(b.Props, k) }); err != nil {
		return err
	}
	if b.Life, err = onceEach(b.Life, shopRoomLife, len(shopRoomLife), "creature"); err != nil {
		return err
	}
	for k, v := range b.Own {
		if shopRoomBayColours[k] {
			if !validHexColor(v) {
				return fmt.Errorf("invalid bay %s colour", k)
			}
			b.Own[k] = strings.ToLower(v)
			continue
		}
		if set, ok := shopRoomBayOwn[k]; !ok || !set[v] {
			return fmt.Errorf("invalid bay choice")
		}
	}
	return nil
}

// unionOf is every value of either set.
func unionOf(a, b map[string]bool) map[string]bool {
	out := make(map[string]bool, len(a)+len(b))
	maps.Copy(out, a)
	maps.Copy(out, b)
	return out
}

// onceEach keeps the first of each value, in order, and refuses unknown ones.
func onceEach(in []string, allowed map[string]bool, limit int, name string) ([]string, error) {
	if len(in) > limit {
		return nil, fmt.Errorf("too many %ss in one bay", name)
	}
	var out []string
	seen := make(map[string]bool, len(in))
	for _, v := range in {
		if !allowed[v] {
			return nil, fmt.Errorf("invalid %s", name)
		}
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out, nil
}
