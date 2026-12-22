package armory

import (
	"encoding/json"
	"regexp"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// ShopFrontDealer makes a shop a person on the street instead of a building:
// a black market. Its stock and its room are its own page's, and so is who
// sees it: only viewers who can open that page are ever told of it.
type ShopFrontDealer struct {
	// Figure is the painting; the list is mirrored in
	// static/js/widgets/shop_street.js.
	Figure string `json:"figure"`
	// By is the page id of the shop they stand beside; "" is on their own.
	By string `json:"by,omitempty"`
	// When is "always", "night" (while it is night on the street), "some" (one
	// calendar day in three) or "away" (not here for now).
	When string `json:"when"`
}

var (
	shopDealerFigures = setOf("pedlar", "coat", "goblin")
	shopDealerWhen    = setOf("always", "night", "some", "away")
	shopPageID        = regexp.MustCompile(`^[0-9A-Za-z-]{1,36}$`)
)

func (d *ShopFrontDealer) validate() error {
	switch {
	case !shopDealerFigures[d.Figure]:
		return apperror.NewBadRequest("unknown dealer")
	case !shopDealerWhen[d.When]:
		return apperror.NewBadRequest("unknown time for the dealer")
	case d.By != "" && !shopPageID.MatchString(d.By):
		return apperror.NewBadRequest("invalid shop for the dealer to stand by")
	}
	return nil
}

// dealerOf is the dealer a saved storefront describes, nil for a building.
func dealerOf(front json.RawMessage) *ShopFrontDealer {
	var f struct {
		Dealer *ShopFrontDealer `json:"dealer"`
	}
	if json.Unmarshal(front, &f) != nil {
		return nil
	}
	return f.Dealer
}

// placeDealers settles the dealers of a street for its viewer. One who is away
// is left out for everyone but the Owner, and a dealer beside a shop the viewer
// isn't shown stands alone, so nothing tells of that shop.
func (v *StreetView) placeDealers(role int) error {
	listed := make(map[string]bool, len(v.Shops))
	for _, sh := range v.Shops {
		listed[sh.ID] = true
	}
	kept := v.Shops[:0]
	for _, sh := range v.Shops {
		if d := dealerOf(sh.Front); d != nil {
			if d.When == "away" && role < permissions.RoleOwner {
				continue
			}
			if d.By != "" && !listed[d.By] {
				var f ShopFront
				if err := json.Unmarshal(sh.Front, &f); err != nil {
					return apperror.NewInternal(err)
				}
				f.Dealer.By = ""
				out, err := json.Marshal(f)
				if err != nil {
					return apperror.NewInternal(err)
				}
				sh.Front = out
			}
		}
		kept = append(kept, sh)
	}
	v.Shops = kept
	return nil
}
