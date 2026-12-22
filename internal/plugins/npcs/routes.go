// routes.go registers NPC gallery endpoints on the Echo router.
// Reads follow campaign view access; the reveal toggle is the owner's and
// Co-DMs'.
package npcs

import (
	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/addons"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// RegisterRoutes sets up NPC gallery routes on the Echo instance.
// Public-capable routes use AllowPublicCampaignAccess so public campaigns
// show NPCs to unauthenticated visitors. All routes are gated behind the
// "npcs" addon — campaign owners can enable/disable via the Plugin Hub.
func RegisterRoutes(e *echo.Echo, h *Handler, campaignSvc campaigns.CampaignService, authSvc auth.AuthService, addonSvc addons.AddonService) {
	// Authenticated routes: reveal toggle (owner and Co-DMs).
	cg := e.Group("/campaigns/:id",
		auth.RequireAuth(authSvc),
		campaigns.RequireCampaignAccess(campaignSvc),
		addons.RequireAddon(addonSvc, "npcs"),
	)
	cg.POST("/npcs/:eid/reveal", h.ToggleReveal, campaigns.RequireCapability((*campaigns.CampaignContext).CanAuthorDmOnly, "only the owner or a Co-DM can reveal or hide characters"))

	// Public-capable routes: a guest of a public campaign may read.
	pub := e.Group("/campaigns/:id",
		auth.OptionalAuth(authSvc),
		campaigns.AllowPublicCampaignAccess(campaignSvc),
		addons.RequireAddon(addonSvc, "npcs"),
	)
	pub.GET("/npcs", h.Index, campaigns.RequireViewAccess())
	pub.GET("/npcs/count", h.CountAPI, campaigns.RequireViewAccess())
	pub.GET("/npcs/section", h.SectionFragment, campaigns.RequireViewAccess())
}
