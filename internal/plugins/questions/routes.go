// Route registration for questions.
package questions

import (
	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// RegisterRoutes mounts the routes under the campaign group. Every route
// needs a signed-in member; the service then decides what each viewer is
// told and may do, so the gate here is not the only one. CSRF is enforced by
// the global middleware.
func RegisterRoutes(e *echo.Echo, h *Handler, campaignSvc campaigns.CampaignService, authSvc auth.AuthService) {
	cg := e.Group("/campaigns/:id",
		auth.RequireAuth(authSvc),
		campaigns.RequireCampaignAccess(campaignSvc),
	)
	cg.GET("/pages/:eid/questions", h.List)
	cg.POST("/pages/:eid/questions", h.Create)
	cg.PUT("/questions/:qid", h.Update)
	cg.POST("/questions/:qid/try", h.Try)
	cg.POST("/questions/:qid/suggest", h.Suggest)
	cg.POST("/questions/:qid/suggestion", h.Resolve)
	cg.POST("/questions/:qid/reveal", h.Reveal)
	cg.POST("/questions/:qid/reset", h.Reset)
	cg.DELETE("/questions/:qid", h.Delete)
}
