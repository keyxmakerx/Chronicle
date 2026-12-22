// routes.go registers Armory gallery endpoints on the Echo router.
// The gallery page is readable by Players; all routes are gated behind
// the "armory" addon.
package armory

import (
	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/addons"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// AddonSlug is the addon that gates every Armory feature; other plugins
// check it through this constant rather than repeating the name.
const AddonSlug = "armory"

// RegisterRoutes sets up Armory gallery routes on the Echo instance.
// Public-capable routes use AllowPublicCampaignAccess so public campaigns
// show items to unauthenticated visitors. All routes are gated behind the
// "armory" addon — campaign owners can enable/disable via the Plugin Hub.
func RegisterRoutes(e *echo.Echo, h *Handler, th *TransactionHandler, ih *InstanceHandler, sh *StashHandler, rh *ShopRoomHandler, lh *ItemLookHandler, bh *ShopBuyHandler, campaignSvc campaigns.CampaignService, authSvc auth.AuthService, addonSvc addons.AddonService) {
	// Public-capable routes: gallery view (Player+).
	pub := e.Group("/campaigns/:id",
		auth.OptionalAuth(authSvc),
		campaigns.AllowPublicCampaignAccess(campaignSvc),
		addons.RequireAddon(addonSvc, AddonSlug),
	)
	pub.GET("/armory", h.Index, campaigns.RequireViewAccess())
	pub.GET("/armory/count", h.CountAPI, campaigns.RequireViewAccess())

	// A shop's room layout is readable wherever the shop is; the service hides
	// it from viewers who cannot see the shop entity.
	pub.GET("/armory/shops/:eid/room", rh.Get, campaigns.RequireViewAccess())
	// An item's look is readable wherever the item is, on the same terms.
	pub.GET("/armory/items/:eid/look", lh.Get, campaigns.RequireViewAccess())

	// Authenticated routes for instances and transactions.
	cg := e.Group("/campaigns/:id",
		auth.RequireAuth(authSvc),
		campaigns.RequireCampaignAccess(campaignSvc),
		addons.RequireAddon(addonSvc, AddonSlug),
	)

	// Instance management: Scribe+ (owner included) creates, renames, deletes
	// collections and edits their items; Player may only list.
	cg.GET("/armory/instances", ih.ListInstances, campaigns.RequireRole(campaigns.RolePlayer))
	cg.GET("/armory/instances/manage", h.ManageInstances, campaigns.RequireRole(campaigns.RoleScribe))
	cg.POST("/armory/instances", ih.CreateInstance, campaigns.RequireRole(campaigns.RoleScribe))
	cg.PUT("/armory/instances/:iid", ih.UpdateInstance, campaigns.RequireRole(campaigns.RoleScribe))
	cg.DELETE("/armory/instances/:iid", ih.DeleteInstance, campaigns.RequireRole(campaigns.RoleScribe))
	cg.GET("/armory/items/:eid/collections", ih.ItemCollections, campaigns.RequireRole(campaigns.RoleScribe))
	cg.POST("/armory/instances/:iid/items", ih.AddItem, campaigns.RequireRole(campaigns.RoleScribe))
	cg.DELETE("/armory/instances/:iid/items/:eid", ih.RemoveItem, campaigns.RequireRole(campaigns.RoleScribe))

	// Only the campaign Owner arranges a shop room.
	cg.PUT("/armory/shops/:eid/room", rh.Put, campaigns.RequireRole(campaigns.RoleOwner))
	// Only the campaign Owner gives an item its look.
	cg.PUT("/armory/items/:eid/look", lh.Put, campaigns.RequireRole(campaigns.RoleOwner))

	// Buying from a shop with a character's coins. The service decides who may
	// buy for which character and hides a shop the caller cannot see (404).
	cg.GET("/armory/shops/:eid/buyers", bh.Buyers, campaigns.RequireRole(campaigns.RolePlayer))
	cg.POST("/armory/shops/:eid/buy", bh.Buy, campaigns.RequireRole(campaigns.RolePlayer))
	// Answering a waiting purchase: Player+ at the route like the move answers;
	// the service lets only Owner visibility through.
	cg.POST("/armory/purchase-requests/:rid/approve", bh.ApproveRequest, campaigns.RequireRole(campaigns.RolePlayer))
	cg.POST("/armory/purchase-requests/:rid/decline", bh.DeclineRequest, campaigns.RequireRole(campaigns.RolePlayer))
	// A player takes back their own waiting request; the service allows only
	// the requester or Owner visibility.
	cg.POST("/armory/purchase-requests/:rid/withdraw", bh.WithdrawRequest, campaigns.RequireRole(campaigns.RolePlayer))

	// Transaction routes. Buying goes through the shop buy route above;
	// CreateTransaction is the GM-mediated path (gift, transfer, restock).
	cg.POST("/armory/transactions", th.CreateTransaction, campaigns.RequireRole(campaigns.RoleScribe))
	cg.GET("/armory/transactions", th.ListTransactions, campaigns.RequireRole(campaigns.RolePlayer))
	cg.GET("/armory/shops/:eid/transactions", th.ListShopTransactions, campaigns.RequireRole(campaigns.RolePlayer))

	// Stashes and moves. Player+ reaches every route; what a caller may see or
	// change is decided in the service (stash visibility, acting as a
	// character, and Owner-only answers), never by the route role alone, so a
	// DM-granted co-DM is not shut out by a raw-role gate.
	cg.GET("/armory/stashes", sh.Page, campaigns.RequireRole(campaigns.RolePlayer))
	cg.POST("/armory/stashes", sh.CreateStash, campaigns.RequireRole(campaigns.RolePlayer))
	cg.PUT("/armory/stashes/:sid", sh.UpdateStash, campaigns.RequireRole(campaigns.RolePlayer))
	cg.DELETE("/armory/stashes/:sid", sh.DeleteStash, campaigns.RequireRole(campaigns.RolePlayer))
	cg.PUT("/armory/stashes/:sid/viewers", sh.SetViewers, campaigns.RequireRole(campaigns.RolePlayer))
	cg.POST("/armory/stashes/:sid/items", sh.AddItem, campaigns.RequireRole(campaigns.RolePlayer))
	cg.GET("/armory/stashes/:sid/history", sh.StashHistory, campaigns.RequireRole(campaigns.RolePlayer))
	cg.GET("/armory/move", sh.MoveDialog, campaigns.RequireRole(campaigns.RolePlayer))
	// Giving an item or a map to a character: Player+ at the route, Owner
	// visibility enforced in the service.
	cg.GET("/armory/give", sh.GiveDialog, campaigns.RequireRole(campaigns.RolePlayer))
	cg.POST("/armory/give", sh.Give, campaigns.RequireRole(campaigns.RolePlayer))
	// The map page's Share list: Player+ at the route, Owner visibility in
	// the service; the button answers empty for anyone else.
	cg.GET("/armory/maps/:mid/share-button", sh.MapShareButton, campaigns.RequireRole(campaigns.RolePlayer))
	cg.GET("/armory/maps/:mid/share", sh.MapShare, campaigns.RequireRole(campaigns.RolePlayer))
	cg.POST("/armory/maps/:mid/share", sh.SetMapShare, campaigns.RequireRole(campaigns.RolePlayer))
	// Paying coins onto a character's sheet (quest rewards): Owner
	// visibility enforced in the service, as for a give.
	cg.POST("/armory/pay", sh.Pay, campaigns.RequireRole(campaigns.RolePlayer))
	cg.POST("/armory/moves", sh.Move, campaigns.RequireRole(campaigns.RolePlayer))
	cg.POST("/armory/moves/:mid/approve", sh.Approve, campaigns.RequireRole(campaigns.RolePlayer))
	cg.POST("/armory/moves/:mid/decline", sh.Decline, campaigns.RequireRole(campaigns.RolePlayer))
	cg.POST("/armory/downtime", sh.SetDowntime, campaigns.RequireRole(campaigns.RolePlayer))
	cg.GET("/armory/characters/:eid/panel", sh.CharacterPanel, campaigns.RequireRole(campaigns.RolePlayer))
	cg.GET("/armory/characters/:eid/history", sh.CharacterHistory, campaigns.RequireRole(campaigns.RolePlayer))
	// The hero's log: Player+ at the route; the service lets only the
	// character's player or a GM write, and only the author or Owner remove.
	cg.POST("/armory/characters/:eid/log", sh.AddLogNote, campaigns.RequireRole(campaigns.RolePlayer))
	cg.POST("/armory/characters/:eid/log/:nid/delete", sh.DeleteLogNote, campaigns.RequireRole(campaigns.RolePlayer))
	// Sharing a hidden item a character holds: Player+ at the route; the
	// service lets only the holder's player or Owner visibility through.
	cg.GET("/armory/characters/:eid/items/:iid/share", sh.ShareBox, campaigns.RequireRole(campaigns.RolePlayer))
	cg.POST("/armory/characters/:eid/items/:iid/share", sh.Share, campaigns.RequireRole(campaigns.RolePlayer))
	// Which container a hero carries an item in: Player+ at the route; the
	// service lets only the character's player or a GM through.
	cg.POST("/armory/characters/:eid/items/:iid/place", sh.SetPlace, campaigns.RequireRole(campaigns.RolePlayer))
}

// RegisterStreetRoutes sets up the Shops street: anyone who can view the
// campaign reads the street (the service lists only shops they can see),
// and only the campaign Owner dresses a storefront.
func RegisterStreetRoutes(e *echo.Echo, h *ShopStreetHandler, campaignSvc campaigns.CampaignService, authSvc auth.AuthService, addonSvc addons.AddonService) {
	pub := e.Group("/campaigns/:id",
		auth.OptionalAuth(authSvc),
		campaigns.AllowPublicCampaignAccess(campaignSvc),
		addons.RequireAddon(addonSvc, AddonSlug),
	)
	pub.GET("/armory/shops/street", h.Street, campaigns.RequireViewAccess())
	cg := e.Group("/campaigns/:id",
		auth.RequireAuth(authSvc),
		campaigns.RequireCampaignAccess(campaignSvc),
		addons.RequireAddon(addonSvc, AddonSlug),
	)
	cg.PUT("/armory/shops/:eid/front", h.PutFront, campaigns.RequireRole(campaigns.RoleOwner))
	cg.PUT("/armory/shops/street/look", h.PutLook, campaigns.RequireRole(campaigns.RoleOwner))
}

// RegisterShelfRoutes sets up today's shelf: anyone who can view the shop
// reads it (the service checks the shop is visible to them), and only the
// campaign Owner sets how many places it has.
func RegisterShelfRoutes(e *echo.Echo, h *ShopTodayHandler, campaignSvc campaigns.CampaignService, authSvc auth.AuthService, addonSvc addons.AddonService) {
	pub := e.Group("/campaigns/:id",
		auth.OptionalAuth(authSvc),
		campaigns.AllowPublicCampaignAccess(campaignSvc),
		addons.RequireAddon(addonSvc, AddonSlug),
	)
	pub.GET("/armory/shops/:eid/today", h.Get, campaigns.RequireViewAccess())
	cg := e.Group("/campaigns/:id",
		auth.RequireAuth(authSvc),
		campaigns.RequireCampaignAccess(campaignSvc),
		addons.RequireAddon(addonSvc, AddonSlug),
	)
	cg.PUT("/armory/shops/:eid/today", h.Put, campaigns.RequireRole(campaigns.RoleOwner))
}

// RegisterShopRollRoutes sets up the counter rolls and the owner's hidden
// notes. Players reach the rolls at Player+; what a caller may roll for is
// decided in the service (the buyers rule), and only the campaign Owner reads
// or writes a note, so a player can never fetch one except through a reveal.
func RegisterShopRollRoutes(e *echo.Echo, h *ShopRollHandler, campaignSvc campaigns.CampaignService, authSvc auth.AuthService, addonSvc addons.AddonService) {
	cg := e.Group("/campaigns/:id",
		auth.RequireAuth(authSvc),
		campaigns.RequireCampaignAccess(campaignSvc),
		addons.RequireAddon(addonSvc, AddonSlug),
	)
	cg.GET("/armory/shops/:eid/rolls", h.Rolls, campaigns.RequireRole(campaigns.RolePlayer))
	cg.POST("/armory/shops/:eid/rolls", h.Roll, campaigns.RequireRole(campaigns.RolePlayer))
	cg.GET("/armory/shops/:eid/secrets", h.Secrets, campaigns.RequireRole(campaigns.RoleOwner))
	cg.PUT("/armory/shops/:eid/secrets/:rel", h.PutSecret, campaigns.RequireRole(campaigns.RoleOwner))
}

// RegisterShopStockRoutes sets up Fill the shelves. Director only (the owner
// or a co-DM granted DM access): a draft is never shown to anyone else, and
// the service checks again.
func RegisterShopStockRoutes(e *echo.Echo, h *ShopStockHandler, campaignSvc campaigns.CampaignService, authSvc auth.AuthService, addonSvc addons.AddonService) {
	cg := e.Group("/campaigns/:id",
		auth.RequireAuth(authSvc),
		campaigns.RequireCampaignAccess(campaignSvc),
		addons.RequireAddon(addonSvc, AddonSlug),
	)
	director := campaigns.RequireCapability((*campaigns.CampaignContext).CanAuthorDmOnly, "Only the Director can fill a shop's shelves.")
	cg.GET("/armory/shops/:eid/fill-sources", h.Sources, director)
	cg.POST("/armory/shops/:eid/stock", h.Keep, director)
	cg.POST("/armory/shops/:eid/stock/undo", h.Undo, director)
	cg.PUT("/armory/food-price", h.PutFoodPrice, director)
}
