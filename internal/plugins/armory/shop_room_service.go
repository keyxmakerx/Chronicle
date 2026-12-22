package armory

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strconv"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// ShopEntityChecker reports whether an entity is a shop in the given
// campaign. Implemented in internal/app over the entities service so this
// plugin never touches the entities repository. A missing entity, one in
// another campaign, or one of another type is a clean false, not an error.
type ShopEntityChecker interface {
	IsShopInCampaign(ctx context.Context, campaignID, entityID string) (bool, error)
}

// ShopRoomPictureChecker reports whether a media file is a picture of this
// campaign that a room may show: an image, owned by the campaign, not in the
// Trash and not bound to a note or page. Implemented in internal/app over the
// media service. A missing file is a clean false, not an error.
type ShopRoomPictureChecker interface {
	IsCampaignPicture(ctx context.Context, campaignID, mediaID string) (bool, error)
}

// ShopRoomService reads and saves shop room layouts.
type ShopRoomService interface {
	// GetRoom returns the stored layout for a shop the viewer can see, or
	// (nil, nil) when none is saved yet. A shop that is missing, not a shop,
	// or hidden from the viewer is NotFound, so a hidden shop is not confirmed.
	GetRoom(ctx context.Context, campaignID, shopEntityID string, role int, userID string) (json.RawMessage, error)
	// SaveRoom validates raw, stores the normalized layout and returns it.
	// Who may save is decided by the route (Owner); the service only checks
	// the shop belongs to the campaign.
	SaveRoom(ctx context.Context, campaignID, shopEntityID, userID string, raw []byte) (json.RawMessage, error)
}

type shopRoomService struct {
	repo       ShopRoomRepository
	shops      ShopEntityChecker
	visibility EntityVisibilityFilter
	pictures   ShopRoomPictureChecker
	listings   ShopListingLister
}

// SetShopRoomPictures wires the check a room's own picture must pass. Without
// it a layout naming a picture is refused (fail closed).
func SetShopRoomPictures(svc ShopRoomService, pictures ShopRoomPictureChecker) {
	if s, ok := svc.(*shopRoomService); ok {
		s.pictures = pictures
	}
}

// SetShopRoomListings wires the shop's own listings, which GetRoom needs to
// keep hidden goods out of a player's layout. Without it a player's layout
// names no goods at all (fail closed).
func SetShopRoomListings(svc ShopRoomService, listings ShopListingLister) {
	if s, ok := svc.(*shopRoomService); ok {
		s.listings = listings
	}
}

// NewShopRoomService creates the service. With a nil visibility filter every
// non-Owner viewer is treated as unable to see the shop (fail closed).
func NewShopRoomService(repo ShopRoomRepository, shops ShopEntityChecker, visibility EntityVisibilityFilter) ShopRoomService {
	return &shopRoomService{repo: repo, shops: shops, visibility: visibility}
}

func (s *shopRoomService) requireShop(ctx context.Context, campaignID, shopEntityID string) error {
	return requireShopInCampaign(ctx, s.shops, campaignID, shopEntityID)
}

func requireShopInCampaign(ctx context.Context, shops ShopEntityChecker, campaignID, shopEntityID string) error {
	ok, err := shops.IsShopInCampaign(ctx, campaignID, shopEntityID)
	if err != nil {
		return apperror.NewInternal(err)
	}
	if !ok {
		return apperror.NewNotFound("shop")
	}
	return nil
}

// requireViewableShop is the one gate for every read or purchase of a shop:
// the shop must be in the campaign and visible to the viewer, and a hidden
// shop is reported exactly like a missing one.
func requireViewableShop(ctx context.Context, shops ShopEntityChecker, visibility EntityVisibilityFilter, campaignID, shopEntityID string, role int, userID string) error {
	if err := requireShopInCampaign(ctx, shops, campaignID, shopEntityID); err != nil {
		return err
	}
	// Owner visibility sees every entity, as in the transaction reader.
	if role >= permissions.RoleOwner {
		return nil
	}
	if visibility == nil {
		return apperror.NewNotFound("shop")
	}
	viewable, err := visibility.FilterViewableEntityIDs(ctx, campaignID, []string{shopEntityID}, role, userID)
	if err != nil {
		return apperror.NewInternal(err)
	}
	if !viewable[shopEntityID] {
		return apperror.NewNotFound("shop")
	}
	return nil
}

func (s *shopRoomService) GetRoom(ctx context.Context, campaignID, shopEntityID string, role int, userID string) (json.RawMessage, error) {
	if err := requireViewableShop(ctx, s.shops, s.visibility, campaignID, shopEntityID, role, userID); err != nil {
		return nil, err
	}
	layout, err := s.repo.Get(ctx, campaignID, shopEntityID)
	if err != nil || role >= permissions.RoleOwner {
		return layout, err
	}
	return s.withoutHiddenGoods(ctx, campaignID, shopEntityID, role, userID, layout)
}

// withoutHiddenGoods drops what a layout says about goods the viewer isn't
// shown: the bay a good is kept in, and how it looks. A layout that names no
// goods is returned as it was stored.
func (s *shopRoomService) withoutHiddenGoods(ctx context.Context, campaignID, shopEntityID string, role int, userID string, layout json.RawMessage) (json.RawMessage, error) {
	if len(layout) == 0 {
		return layout, nil
	}
	var l ShopRoomLayout
	if err := json.Unmarshal(layout, &l); err != nil {
		return nil, apperror.NewInternal(err)
	}
	named := len(l.Items) > 0
	if l.Bays != nil {
		for _, b := range l.Bays.List {
			named = named || len(b.Goods) > 0
		}
	}
	if !named {
		return layout, nil
	}
	shown, err := s.shownGoods(ctx, campaignID, shopEntityID, role, userID)
	if err != nil {
		return nil, err
	}
	maps.DeleteFunc(l.Items, func(id string, _ ShopRoomItemLook) bool { return !shown[id] })
	if l.Bays != nil {
		for i := range l.Bays.List {
			l.Bays.List[i].Goods = slices.DeleteFunc(l.Bays.List[i].Goods, func(id string) bool { return !shown[id] })
		}
	}
	out, err := json.Marshal(l)
	if err != nil {
		return nil, apperror.NewInternal(err)
	}
	return out, nil
}

// shownGoods is the shop's listings the viewer may see, by relation id.
func (s *shopRoomService) shownGoods(ctx context.Context, campaignID, shopEntityID string, role int, userID string) (map[string]bool, error) {
	shown := map[string]bool{}
	if s.listings == nil || s.visibility == nil {
		return shown, nil
	}
	sells, err := s.listings.ListSells(ctx, campaignID, shopEntityID)
	if err != nil {
		return nil, apperror.NewInternal(err)
	}
	pages := make([]string, 0, len(sells))
	for _, l := range sells {
		if !l.DmOnly {
			pages = append(pages, l.TargetEntityID)
		}
	}
	seen, err := s.visibility.FilterViewableEntityIDs(ctx, campaignID, pages, role, userID)
	if err != nil {
		return nil, apperror.NewInternal(err)
	}
	for _, l := range sells {
		if !l.DmOnly && seen[l.TargetEntityID] {
			shown[strconv.Itoa(l.RelationID)] = true
		}
	}
	return shown, nil
}

// SaveRoom replaces the whole layout by design: the document is one unit the
// widget always sends complete, so it is not a partial-update endpoint.
func (s *shopRoomService) SaveRoom(ctx context.Context, campaignID, shopEntityID, userID string, raw []byte) (json.RawMessage, error) {
	if err := s.requireShop(ctx, campaignID, shopEntityID); err != nil {
		return nil, err
	}
	layout, err := NormalizeShopRoomLayout(raw)
	if err != nil {
		return nil, err
	}
	if err := s.checkPicture(ctx, campaignID, layout); err != nil {
		return nil, err
	}
	if err := s.repo.Upsert(ctx, campaignID, shopEntityID, userID, layout); err != nil {
		return nil, err
	}
	return layout, nil
}

// checkPicture refuses a layout whose own picture is not one of this
// campaign's pictures, so a room can never be pointed at another campaign's
// file, a note's picture or a page file.
func (s *shopRoomService) checkPicture(ctx context.Context, campaignID string, layout json.RawMessage) error {
	var l struct {
		Counter *struct {
			Theme struct {
				Picture *ShopRoomCounterPicture `json:"picture"`
			} `json:"theme"`
		} `json:"counter"`
	}
	if err := json.Unmarshal(layout, &l); err != nil {
		return apperror.NewInternal(err)
	}
	if l.Counter == nil || l.Counter.Theme.Picture == nil {
		return nil
	}
	if s.pictures == nil {
		return apperror.NewBadRequest("the room's picture can't be checked right now")
	}
	ok, err := s.pictures.IsCampaignPicture(ctx, campaignID, l.Counter.Theme.Picture.ID)
	if err != nil {
		return err
	}
	if !ok {
		return apperror.NewBadRequest("the room's picture is not one of this campaign's pictures")
	}
	return nil
}
