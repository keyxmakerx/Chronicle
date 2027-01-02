// Route registration for the Homebrew Workshop.
package homebrew

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// RegisterRoutes mounts the routes under the campaign group. Everything here
// is the Director's, which the service checks (a role middleware cannot
// express the co-Director grant), except the asks routes, which are for
// whoever set an ask off or the player a roll waits on, and undo and a hero's
// sheet changes, which a player may use on their own run or hero. CSRF is enforced by the global middleware.
func RegisterRoutes(e *echo.Echo, h *Handler, campaignSvc campaigns.CampaignService, authSvc auth.AuthService) {
	cg := e.Group("/campaigns/:id/homebrew",
		auth.RequireAuth(authSvc),
		campaigns.RequireCampaignAccess(campaignSvc),
		campaigns.RequireRole(campaigns.RolePlayer),
	)
	homebrewRoutes(func(method, path string, fn echo.HandlerFunc) { cg.Add(method, path, fn) }, h)
}

// RegisterAppRoutes mounts the same routes on an outside app's grant group
// (the Foundry frame's DM Screen and its Homebrew drawer), which already
// authenticates the grant and checks live membership. Each route carries the
// Player role the site's group has; the service decides the rest as it does
// on the site.
func RegisterAppRoutes(g *echo.Group, h *Handler) {
	player := campaigns.RequireRole(campaigns.RolePlayer)
	homebrewRoutes(func(method, path string, fn echo.HandlerFunc) { g.Add(method, "/homebrew"+path, fn, player) }, h)
}

// homebrewRoutes is the one list both doors share, so they can't drift apart.
// Paths are under /homebrew.
func homebrewRoutes(add func(method, path string, fn echo.HandlerFunc), h *Handler) {
	add(http.MethodGet, "", h.Page)
	add(http.MethodGet, "/catalog", h.Catalog)
	add(http.MethodGet, "/choices/:name", h.Choices)
	add(http.MethodGet, "/recipes", h.List)
	add(http.MethodPost, "/recipes", h.Create)
	add(http.MethodGet, "/recipes/:rid", h.Get)
	add(http.MethodPut, "/recipes/:rid", h.Update)
	add(http.MethodDelete, "/recipes/:rid", h.Delete)
	add(http.MethodPost, "/recipes/:rid/off", h.SwitchOff)
	add(http.MethodGet, "/recipes/:rid/placements", h.Placements)
	add(http.MethodGet, "/drawer", h.Drawer)
	add(http.MethodPost, "/press/:event", h.Press)
	add(http.MethodPost, "/runs/:run/run", h.RunHeld)
	add(http.MethodPost, "/runs/:run/dismiss", h.Dismiss)
	add(http.MethodPost, "/runs/:run/answer", h.Answer)
	add(http.MethodPost, "/runs/:run/allow-retry", h.AllowRetry)
	add(http.MethodGet, "/actions/:name/kit", h.ActionKit)
	// Undo and the hero's recent changes are for a Director and, within the
	// service's own check, the person whose move set the run off.
	add(http.MethodPost, "/runs/:run/undo", h.Undo)
	add(http.MethodGet, "/sheet-changes", h.SheetChanges)
	add(http.MethodGet, "/asks", h.AsksPage)
	add(http.MethodGet, "/asks/mine", h.MyAsks)
	add(http.MethodPost, "/asks/:run/take-back", h.TakeBack)
	add(http.MethodPost, "/asks/:run/roll", h.Roll)
}
