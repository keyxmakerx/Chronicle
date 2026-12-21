// Route registration for trackers.
package trackers

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// RegisterRoutes mounts the routes under the campaign group. Reading a page's
// trackers follows the page: anyone who can view it may read, and the service
// hides what the viewer must not see. Every write, and everything about kinds,
// needs a Director, which the service checks (a role middleware cannot express
// the co-Director grant). CSRF is enforced by the global middleware.
func RegisterRoutes(e *echo.Echo, h *Handler, campaignSvc campaigns.CampaignService, authSvc auth.AuthService) {
	pub := e.Group("/campaigns/:id",
		auth.OptionalAuth(authSvc),
		campaigns.AllowPublicCampaignAccess(campaignSvc),
	)
	pub.GET("/trackers/page/:eid", h.Page, campaigns.RequireViewAccess())
	// The home's "The world's clocks": a guest gets it only where the owner
	// placed it on the Guests home, and the service reads as a plain player.
	pub.GET("/world-clocks", h.WorldClocksBlock, campaigns.RequireViewAccess())

	cg := e.Group("/campaigns/:id",
		auth.RequireAuth(authSvc),
		campaigns.RequireCampaignAccess(campaignSvc),
	)
	trackerRoutes(func(method, path string, fn echo.HandlerFunc, m ...echo.MiddlewareFunc) {
		cg.Add(method, path, fn, m...)
	}, h)
}

// RegisterAppRoutes mounts the signed-in routes, and a page's trackers read,
// on an outside app's grant group (the Foundry frame's Homebrew drawer), which
// already authenticates the grant and checks live membership. Each keeps the
// gate it has on the site; the service checks the Director rule itself.
func RegisterAppRoutes(g *echo.Group, h *Handler) {
	g.GET("/trackers/page/:eid", h.Page, campaigns.RequireViewAccess())
	trackerRoutes(func(method, path string, fn echo.HandlerFunc, m ...echo.MiddlewareFunc) {
		g.Add(method, path, fn, m...)
	}, h)
}

// trackerRoutes is the signed-in list both doors share, so they can't drift apart.
func trackerRoutes(add func(method, path string, fn echo.HandlerFunc, m ...echo.MiddlewareFunc), h *Handler) {
	add(http.MethodGet, "/trackers/pages", h.Pages, campaigns.RequireRole(campaigns.RolePlayer))
	add(http.MethodPost, "/trackers/page/:eid", h.Place, campaigns.RequireRole(campaigns.RolePlayer))
	add(http.MethodPost, "/trackers/page/:eid/log", h.Log, campaigns.RequireRole(campaigns.RolePlayer))
	add(http.MethodPost, "/trackers/entries/:entry/strike", h.Strike, campaigns.RequireRole(campaigns.RolePlayer))
	add(http.MethodPatch, "/trackers/:tid", h.Patch, campaigns.RequireRole(campaigns.RolePlayer))
	add(http.MethodDelete, "/trackers/:tid", h.Remove, campaigns.RequireRole(campaigns.RolePlayer))

	add(http.MethodGet, "/tracker-kinds", h.ListKinds, campaigns.RequireRole(campaigns.RolePlayer))
	add(http.MethodPost, "/tracker-kinds", h.CreateKind, campaigns.RequireRole(campaigns.RolePlayer))
	add(http.MethodPut, "/tracker-kinds/:kid", h.UpdateKind, campaigns.RequireRole(campaigns.RolePlayer))
	add(http.MethodDelete, "/tracker-kinds/:kid", h.DeleteKind, campaigns.RequireRole(campaigns.RolePlayer))
}
