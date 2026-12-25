package talks

import (
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// writeRateLimit is per member, far above what a table does in a minute.
const writeRateLimit = 90

// RegisterRoutes mounts the talk under the campaign. Every route needs a
// signed-in member; the service answers a non-Director's Director request with
// a 404 (a co-DM's grant can't be expressed by a role middleware).
func RegisterRoutes(e *echo.Echo, h *Handler, campaignSvc campaigns.CampaignService, authSvc auth.AuthService) {
	g := e.Group("/campaigns/:id/talk", auth.RequireAuth(authSvc), campaigns.RequireCampaignAccess(campaignSvc), campaigns.RequireRole(campaigns.RolePlayer))
	writes := middleware.UserRateLimit(func(c *echo.Context) string { return auth.GetUserID(c) }, writeRateLimit, time.Minute)
	g.GET("", h.Mine)
	g.GET("/picture", h.Picture)
	g.POST("/roll", h.Roll, writes)
	g.POST("/hand", h.Hand, writes)
	g.POST("/end", h.End, writes)
	g.GET("/npc/:eid", h.Director)
	g.GET("/npc/:eid/picture", h.DirectorPicture)
	g.POST("/npc/:eid", h.Do, writes)
	g.POST("/npc/:eid/start", h.Start, writes)
}
