package armory

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// StreetShop is one shop page as the street lists it: its town is the page
// it sits under, if the viewer can see that page.
type StreetShop struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	URL      string `json:"url"`
	TownID   string `json:"townId,omitempty"`
	TownName string `json:"townName,omitempty"`
}

// ShopLister lists the shop pages a viewer can see. Implemented in
// internal/app over the entities service, which applies page visibility, so
// a hidden shop is never listed. truncated is true when the campaign has more
// shops than one street shows.
type ShopLister interface {
	ListShops(ctx context.Context, campaignID string, role int, userID string) (shops []StreetShop, truncated bool, err error)
}

// DowntimeReader reports whether the campaign's shops are open (downtime).
type DowntimeReader interface {
	IsDowntimeOpen(ctx context.Context, campaignID string) (bool, error)
}

// StreetFront is a listed shop with the storefront it is drawn with.
type StreetFront struct {
	StreetShop
	Front json.RawMessage `json:"front"`
	// Saved is false while the shop still shows the default storefront.
	Saved bool `json:"saved"`
}

// StreetView is everything the Shops street draws.
type StreetView struct {
	// Open is the campaign's downtime switch: closed shops draw their
	// closed look, and buying needs the GM's OK.
	Open      bool          `json:"open"`
	Shops     []StreetFront `json:"shops"`
	Truncated bool          `json:"truncated"`
	// Looks is what lies behind each listed town's street, keyed by townId
	// ("" for shops of no town); one without an entry shows DefaultStreetLook.
	Looks map[string]json.RawMessage `json:"looks"`
}

// Only keeps one listed shop, the dealers who stand beside it and its town's
// look, for the shop's own page and its window in Foundry. A shop the viewer can't see was never listed,
// so it leaves an empty view.
func (v *StreetView) Only(shopID string) *StreetView {
	out := &StreetView{Open: v.Open, Shops: []StreetFront{}, Looks: map[string]json.RawMessage{}}
	var beside []StreetFront
	for _, sh := range v.Shops {
		if sh.ID != shopID {
			if d := dealerOf(sh.Front); d != nil && d.By == shopID {
				beside = append(beside, sh)
			}
			continue
		}
		out.Shops = append(out.Shops, sh)
		if l, ok := v.Looks[sh.TownID]; ok {
			out.Looks[sh.TownID] = l
		}
	}
	if len(out.Shops) > 0 {
		out.Shops = append(out.Shops, beside...)
	}
	return out
}

// ShopStreetService reads the street and saves storefronts.
type ShopStreetService interface {
	Street(ctx context.Context, campaignID string, role int, userID string) (*StreetView, error)
	// SaveFront validates raw and stores it as the shop's storefront. Who may
	// save is decided by the route (Owner).
	SaveFront(ctx context.Context, campaignID, shopEntityID, userID string, raw []byte) (json.RawMessage, error)
	// SaveLook validates raw and stores it as the look of a town's street.
	// The town must have a shop its owner can see; "" is the shops of no town.
	SaveLook(ctx context.Context, campaignID, townID string, role int, userID string, raw []byte) (*StreetLook, error)
	// Front is one shop's storefront, or DefaultShopFront with saved false
	// while it has none. A page that is not a shop of the campaign is
	// NotFound. Callers check who may read it, as the AI connection does.
	Front(ctx context.Context, campaignID, shopEntityID string) (front json.RawMessage, saved bool, err error)
}

type shopStreetService struct {
	repo     ShopFrontRepository
	shops    ShopEntityChecker
	lister   ShopLister
	downtime DowntimeReader
}

// NewShopStreetService creates the service.
func NewShopStreetService(repo ShopFrontRepository, shops ShopEntityChecker, lister ShopLister, downtime DowntimeReader) ShopStreetService {
	return &shopStreetService{repo: repo, shops: shops, lister: lister, downtime: downtime}
}

func (s *shopStreetService) Street(ctx context.Context, campaignID string, role int, userID string) (*StreetView, error) {
	list, truncated, err := s.lister.ListShops(ctx, campaignID, role, userID)
	if err != nil {
		return nil, apperror.NewInternal(err)
	}
	open := true
	if s.downtime != nil {
		if open, err = s.downtime.IsDowntimeOpen(ctx, campaignID); err != nil {
			return nil, err
		}
	}
	ids := make([]string, len(list))
	for i, sh := range list {
		ids[i] = sh.ID
	}
	fronts, err := s.repo.ListFor(ctx, campaignID, ids)
	if err != nil {
		return nil, err
	}
	def, err := json.Marshal(DefaultShopFront())
	if err != nil {
		return nil, apperror.NewInternal(err)
	}
	v := &StreetView{Open: open, Shops: make([]StreetFront, 0, len(list)), Truncated: truncated}
	for _, sh := range list {
		f, ok := fronts[sh.ID]
		if !ok {
			f = def
		}
		v.Shops = append(v.Shops, StreetFront{StreetShop: sh, Front: f, Saved: ok})
	}
	if err := v.placeDealers(role); err != nil {
		return nil, err
	}
	saved, err := s.repo.Looks(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	// Only the listed towns, so a town page the viewer can't see gives nothing away.
	v.Looks = map[string]json.RawMessage{}
	for _, sh := range list {
		if l, ok := saved[sh.TownID]; ok {
			v.Looks[sh.TownID] = l
		}
	}
	return v, nil
}

func (s *shopStreetService) SaveLook(ctx context.Context, campaignID, townID string, role int, userID string, raw []byte) (*StreetLook, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var l StreetLook
	if err := dec.Decode(&l); err != nil || dec.More() {
		return nil, apperror.NewBadRequest("invalid street")
	}
	if err := l.validate(); err != nil {
		return nil, err
	}
	list, _, err := s.lister.ListShops(ctx, campaignID, role, userID)
	if err != nil {
		return nil, apperror.NewInternal(err)
	}
	if !slices.ContainsFunc(list, func(sh StreetShop) bool { return sh.TownID == townID }) {
		return nil, apperror.NewNotFound("no shops in that town")
	}
	out, err := json.Marshal(l)
	if err != nil {
		return nil, apperror.NewInternal(err)
	}
	if err := s.repo.SaveLook(ctx, campaignID, townID, userID, out); err != nil {
		return nil, err
	}
	return &l, nil
}

func (s *shopStreetService) Front(ctx context.Context, campaignID, shopEntityID string) (json.RawMessage, bool, error) {
	if err := requireShopInCampaign(ctx, s.shops, campaignID, shopEntityID); err != nil {
		return nil, false, err
	}
	f, err := s.repo.Get(ctx, campaignID, shopEntityID)
	if err != nil {
		return nil, false, err
	}
	if f != nil {
		return f, true, nil
	}
	def, err := json.Marshal(DefaultShopFront())
	if err != nil {
		return nil, false, apperror.NewInternal(err)
	}
	return def, false, nil
}

func (s *shopStreetService) SaveFront(ctx context.Context, campaignID, shopEntityID, userID string, raw []byte) (json.RawMessage, error) {
	if err := requireShopInCampaign(ctx, s.shops, campaignID, shopEntityID); err != nil {
		return nil, err
	}
	front, err := NormalizeShopFront(raw)
	if err != nil {
		return nil, err
	}
	if err := s.repo.Upsert(ctx, campaignID, shopEntityID, userID, front); err != nil {
		return nil, err
	}
	return front, nil
}
