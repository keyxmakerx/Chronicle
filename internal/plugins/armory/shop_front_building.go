package armory

import (
	"regexp"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// ShopFrontBuilding is a storefront put together from painted squares: a row
// at street level, up to three floors above it, a roof, and what stands on it.
// The lists are mirrored in static/js/widgets/shop_front_painted.js;
// test/js/shop_front_painted.test.mjs fails when the two drift.
type ShopFrontBuilding struct {
	Street []string `json:"street"`
	// Upper is the floors above, the lowest first, each as wide as Street.
	Upper [][]string `json:"upper"`
	Roof  string     `json:"roof"`
	// Top is what stands on the roof above each bay; "" is nothing.
	Top []string `json:"top"`
	// Paint colours the woodwork and Wall the plaster; "" is as painted.
	Paint string `json:"paint,omitempty"`
	Wall  string `json:"wall,omitempty"`
	// Own is the colours one square sets for itself, by its place: "g0" at
	// street level, "u1-2" two floors up in the third bay, "t0" on the roof.
	Own map[string]ShopFrontSquare `json:"own,omitempty"`
	// NoSign takes the name board down.
	NoSign bool `json:"noSign,omitempty"`
}

// ShopFrontSquare is one square's own colours; "" follows the building.
type ShopFrontSquare struct {
	Paint string `json:"paint,omitempty"`
	Wall  string `json:"wall,omitempty"`
}

const (
	maxShopFrontBays   = 5
	maxShopFrontFloors = 3
)

var (
	shopFrontStreet = setOf("g_bottles", "g_curios", "g_maps", "g_arms", "g_bread", "g_tools", "g_doorplain", "g_doorgreen", "g_doorblue", "g_armsdoor", "g_forge", "w_plaster", "w_brick", "w_stone")
	shopFrontUpper  = setOf("u_timber", "u_timberlow", "u_ochre", "u_white", "u_bars", "u_slit", "u_round", "w_plaster", "w_brick", "w_stone")
	shopFrontRoofed = setOf("", "r_slate", "r_battle")
	shopFrontTops   = setOf("", "r_gable", "r_step", "r_turret", "x_chimney")
	shopFrontSquare = regexp.MustCompile(`^(g[0-4]|u[0-2]-[0-4]|t[0-4])$`)
)

func (b *ShopFrontBuilding) validate() error {
	bad := apperror.NewBadRequest
	n := len(b.Street)
	if n < 1 || n > maxShopFrontBays || len(b.Top) != n || len(b.Upper) > maxShopFrontFloors {
		return bad("the building is not a size the street can hold")
	}
	if !shopFrontRoofed[b.Roof] {
		return bad("unknown roof")
	}
	for i := range b.Street {
		if !shopFrontStreet[b.Street[i]] || !shopFrontTops[b.Top[i]] {
			return bad("unknown building piece")
		}
	}
	if b.Upper == nil {
		b.Upper = [][]string{}
	}
	for _, floor := range b.Upper {
		if len(floor) != n {
			return bad("every floor must be as wide as the building")
		}
		for _, p := range floor {
			if !shopFrontUpper[p] {
				return bad("unknown building piece")
			}
		}
	}
	colour := func(c *string) bool {
		*c = strings.ToLower(*c)
		return *c == "" || hexColour.MatchString(*c)
	}
	if !colour(&b.Paint) || !colour(&b.Wall) {
		return bad("invalid colour")
	}
	for k, o := range b.Own {
		if !shopFrontSquare.MatchString(k) {
			return bad("unknown square")
		}
		if !colour(&o.Paint) || !colour(&o.Wall) {
			return bad("invalid colour")
		}
		if o == (ShopFrontSquare{}) {
			delete(b.Own, k)
			continue
		}
		b.Own[k] = o
	}
	return nil
}

// StreetLook is what lies behind one town's street. The words are the long
// shop room's own places, weathers and hours.
type StreetLook struct {
	Place   string `json:"place"`
	Weather string `json:"weather"`
	Hour    string `json:"hour"`
	// Follow takes the weather and hour from the campaign's calendar while it
	// has one; the two above are used until then.
	Follow bool `json:"follow"`
}

// DefaultStreetLook is a street its owner has not changed.
func DefaultStreetLook() StreetLook {
	return StreetLook{Place: "city", Weather: "clear", Hour: "dusk", Follow: true}
}

func (l *StreetLook) validate() error {
	// A street always has a painted place behind it, never the room's drawn view.
	if l.Place == "drawn" || !shopRoomPlaces[l.Place] || !shopRoomWorldWeather[l.Weather] || !shopRoomHours[l.Hour] {
		return apperror.NewBadRequest("unknown place, weather or hour")
	}
	return nil
}
