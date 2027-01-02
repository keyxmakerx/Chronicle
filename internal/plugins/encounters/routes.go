// Route registration for encounters.
package encounters

import (
	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// RegisterRoutes mounts the routes under the campaign group. Every route
// needs a signed-in member; the service then refuses anyone below Owner
// visibility, so the gate here is not the only one. CSRF is enforced by the
// global middleware.
func RegisterRoutes(e *echo.Echo, h *Handler, campaignSvc campaigns.CampaignService, authSvc auth.AuthService) {
	cg := e.Group("/campaigns/:id",
		auth.RequireAuth(authSvc),
		campaigns.RequireCampaignAccess(campaignSvc),
	)
	cg.GET("/pages/:eid/encounters", h.List)
	cg.POST("/pages/:eid/encounters", h.Create)
	cg.GET("/encounters/:encid", h.Get)
	cg.PUT("/encounters/:encid", h.Update)
	cg.DELETE("/encounters/:encid", h.Delete)
	cg.GET("/encounter-monsters", h.Monsters)
}

// RegisterRunRoutes mounts the Fight tab's routes, with the same gates as
// RegisterRoutes; the run service refuses anyone below Owner visibility on
// every route but the Table's shown list.
func RegisterRunRoutes(e *echo.Echo, h *RunHandler, campaignSvc campaigns.CampaignService, authSvc auth.AuthService) {
	runRoutes(e.Group("/campaigns/:id",
		auth.RequireAuth(authSvc),
		campaigns.RequireCampaignAccess(campaignSvc),
	), h)
}

// RegisterRunAppRoutes mounts the same routes on an outside app's grant group
// (the Foundry frame's DM Screen), which already authenticates the grant and
// checks live membership; the run service applies the same role rule.
func RegisterRunAppRoutes(g *echo.Group, h *RunHandler) {
	runRoutes(g, h)
}

// runRoutes is the one list both doors share, so they can't drift apart.
func runRoutes(cg *echo.Group, h *RunHandler) {
	cg.GET("/encounter-run", h.Current)
	cg.POST("/encounter-run", h.Start)
	cg.PUT("/encounter-run", h.Save)
	cg.DELETE("/encounter-run", h.End)
	cg.POST("/encounter-run/show", h.Show)
	// Showing a page from its own page, with no scene running.
	cg.GET("/table/show", h.PlayersHere)
	cg.POST("/table/show", h.ShowPage)
	// Any member reads what was shown to them; the service filters rows.
	cg.GET("/table/shown", h.Shown)
}

// RegisterPracticeRoutes mounts the practice fight routes. They sit on the
// campaign's own door only: the Foundry frame has its own practice, so an
// outside app's grant never reads a Chronicle practice.
func RegisterPracticeRoutes(e *echo.Echo, h *PracticeHandler, campaignSvc campaigns.CampaignService, authSvc auth.AuthService) {
	cg := e.Group("/campaigns/:id",
		auth.RequireAuth(authSvc),
		campaigns.RequireCampaignAccess(campaignSvc),
	)
	cg.GET("/encounter-practice", h.Current)
	cg.POST("/encounter-practice", h.Start)
	cg.PUT("/encounter-practice", h.Save)
	cg.DELETE("/encounter-practice", h.End)
}
