// Route registration for decks.
package decks

import (
	"net/http"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/plugins/addons"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// moveRateLimit is how many moves one user may make a minute.
const moveRateLimit = 120

// RegisterRoutes mounts the routes under the campaign group. Every route needs
// a signed-in member of at least Player role and the Card decks add-on on; the
// service then decides who may see and do what (the co-Director grant and the
// per-deck player rules cannot be expressed by a role middleware), so the gate
// here is not the only one. CSRF is enforced by the global middleware.
func RegisterRoutes(e *echo.Echo, h *Handler, campaignSvc campaigns.CampaignService, authSvc auth.AuthService, addonSvc addons.AddonService) {
	cg := e.Group("/campaigns/:id",
		auth.RequireAuth(authSvc),
		campaigns.RequireCampaignAccess(campaignSvc),
		campaigns.RequireRole(campaigns.RolePlayer),
		addons.RequireAddon(addonSvc, AddonSlug),
	)
	decksRoutes(func(method, path string, fn echo.HandlerFunc, m ...echo.MiddlewareFunc) {
		cg.Add(method, path, fn, m...)
	}, h)
}

// RegisterAppRoutes mounts the same routes on an outside app's grant group
// (the Foundry frame's screens), which already authenticates the grant and
// checks live membership. Each route carries the role and add-on gates the
// site's group has, and the service decides the rest as it does on the site.
func RegisterAppRoutes(g *echo.Group, h *Handler, addonSvc addons.AddonService) {
	gates := []echo.MiddlewareFunc{campaigns.RequireRole(campaigns.RolePlayer), addons.RequireAddon(addonSvc, AddonSlug)}
	decksRoutes(func(method, path string, fn echo.HandlerFunc, m ...echo.MiddlewareFunc) {
		g.Add(method, path, fn, append(append([]echo.MiddlewareFunc{}, gates...), m...)...)
	}, h)
}

// decksRoutes is the one list both doors share, so they can't drift apart.
func decksRoutes(add func(method, path string, fn echo.HandlerFunc, m ...echo.MiddlewareFunc), h *Handler) {
	add(http.MethodGet, "/decks", h.List)
	add(http.MethodPost, "/decks", h.Create)
	// A deck made from another deck or a rolling table; Director only, 404
	// for anyone else. Static, so it is never read as a deck id.
	add(http.MethodPost, "/decks/from", h.CreateFrom)
	// Registered before /decks/:did so "table" is never read as a deck id.
	add(http.MethodGet, "/decks/table", h.Table)
	// The Director's moments and the card editor's options; static paths win
	// over :did, so neither is read as a deck id.
	add(http.MethodGet, "/decks/moments", h.Moments)
	add(http.MethodGet, "/decks/moments/panel", h.MomentsPanel)
	add(http.MethodGet, "/decks/when-options", h.WhenOptions)
	// What the card editor may offer for a card's effects; Director only.
	add(http.MethodGet, "/decks/effect-fields", h.EffectFields)
	// The workshop pages sit beside the JSON routes under /workshop, as the
	// rolling tables page sits beside its JSON; static paths win over :did.
	add(http.MethodGet, "/decks/workshop", h.WorkshopList)
	add(http.MethodGet, "/decks/workshop/new", h.WorkshopNew)
	add(http.MethodGet, "/decks/workshop/:did", h.WorkshopDeck)
	add(http.MethodGet, "/decks/workshop/:did/table", h.WorkshopTable)
	for _, t := range workshopTabs {
		add(http.MethodGet, "/decks/workshop/:did/"+t.Key, h.WorkshopTab(t.Key))
	}
	// The player's fragments: the Hand leaf, a hero's Cards part, an opened card
	// and the turn-over request that brings a face. Static paths win over :did.
	add(http.MethodGet, "/decks/hand", h.HandFragment)
	// The Card decks section and the draw overlay's reads. Static paths win
	// over :did, so neither "screen" nor "fresh" is read as an id.
	add(http.MethodGet, "/decks/screen", h.ScreenFragment)
	add(http.MethodGet, "/decks/hand/fresh", h.FreshCards)
	// The viewer's own face-up fate cards, for the Table's line under a roll.
	add(http.MethodGet, "/decks/hand/bends", h.FateHand)
	add(http.MethodGet, "/decks/:did/draw-view", h.DrawView)
	add(http.MethodGet, "/decks/:did/chooser", h.ChooserFragment)
	add(http.MethodGet, "/decks/:did/preview-face", h.PreviewFaceFragment)
	add(http.MethodGet, "/decks/:did/copies/:copy/face", h.ShownFaceFragment)
	add(http.MethodGet, "/decks/hand/hero/:eid", h.HeroStripFragment)
	add(http.MethodGet, "/decks/hand/:did/copies/:copy", h.OpenCardFragment)
	add(http.MethodGet, "/decks/:did", h.Get)
	add(http.MethodPut, "/decks/:did", h.Update)
	add(http.MethodDelete, "/decks/:did", h.Delete)
	add(http.MethodPut, "/decks/:did/players", h.SetPlayers)
	add(http.MethodPost, "/decks/:did/cards", h.CreateCard)
	add(http.MethodPut, "/decks/:did/cards/:cid", h.UpdateCard)
	add(http.MethodDelete, "/decks/:did/cards/:cid", h.DeleteCard)
	// The moves share one per-user limit, far above honest play, so flipping
	// or drawing in a loop cannot flood the log or the database.
	moves := middleware.UserRateLimit(func(c *echo.Context) string { return auth.GetUserID(c) }, moveRateLimit, time.Minute)
	add(http.MethodPost, "/decks/hand/:did/copies/:copy/turn", h.TurnFaceFragment, moves)
	add(http.MethodPost, "/decks/hand/:did/copies/:copy/peek", h.PeekFragment, moves)
	add(http.MethodPut, "/decks/screen/room", h.SetSameRoom, moves)
	add(http.MethodPut, "/decks/screen/picks", h.SetScreenPicks, moves)
	add(http.MethodPost, "/decks/hand/fresh/:copy/seen", h.FreshSeen, moves)
	add(http.MethodPost, "/decks/:did/draw", h.Draw, moves)
	// A Director asking one player to draw on their own screen, and taking
	// the ask back.
	add(http.MethodPost, "/decks/:did/ask", h.AskToDraw, moves)
	add(http.MethodDelete, "/decks/:did/ask/:uid", h.TakeBackAsk, moves)
	// A fate card played on a roll; static "bend" wins over :verb.
	add(http.MethodPost, "/decks/:did/copies/:copy/bend", h.Bend, moves)
	add(http.MethodPost, "/decks/:did/copies/:copy/:verb", h.Act, moves)
	add(http.MethodPost, "/decks/:did/deal-card", h.DealCard, moves)
	add(http.MethodPost, "/decks/:did/shuffle", h.Shuffle, moves)
	add(http.MethodPost, "/decks/:did/gather", h.Gather, moves)
	add(http.MethodPost, "/decks/moments/:mid/deal", h.MomentDeal, moves)
	add(http.MethodPost, "/decks/moments/:mid/another", h.MomentAnother, moves)
	add(http.MethodPost, "/decks/moments/:mid/invite", h.MomentInvite, moves)
	add(http.MethodPost, "/decks/moments/:mid/dismiss", h.MomentDismiss, moves)
	add(http.MethodPost, "/decks/:did/cards/:cid/say", h.Say, moves)
}
