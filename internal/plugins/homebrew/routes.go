// Route registration for the Homebrew Workshop.
package homebrew

import (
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
	cg.GET("", h.Page)
	cg.GET("/catalog", h.Catalog)
	cg.GET("/recipes", h.List)
	cg.POST("/recipes", h.Create)
	cg.GET("/recipes/:rid", h.Get)
	cg.PUT("/recipes/:rid", h.Update)
	cg.DELETE("/recipes/:rid", h.Delete)
	cg.GET("/recipes/:rid/placements", h.Placements)
	cg.GET("/drawer", h.Drawer)
	cg.POST("/press/:event", h.Press)
	cg.POST("/runs/:run/run", h.RunHeld)
	cg.POST("/runs/:run/dismiss", h.Dismiss)
	cg.POST("/runs/:run/answer", h.Answer)
	cg.POST("/runs/:run/allow-retry", h.AllowRetry)
	cg.GET("/actions/:name/kit", h.ActionKit)
	// Undo and the hero's recent changes are for a Director and, within the
	// service's own check, the person whose move set the run off.
	cg.POST("/runs/:run/undo", h.Undo)
	cg.GET("/sheet-changes", h.SheetChanges)
	cg.GET("/asks", h.AsksPage)
	cg.GET("/asks/mine", h.MyAsks)
	cg.POST("/asks/:run/take-back", h.TakeBack)
	cg.POST("/asks/:run/roll", h.Roll)
}
