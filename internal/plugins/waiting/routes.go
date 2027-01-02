package waiting

import (
	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// RegisterRoutes mounts the list. Members reach the same paths and the handler
// gives each the list that is theirs; only what a Director alone may do is
// gated here as well. CSRF is the global middleware's.
func RegisterRoutes(e *echo.Echo, h *Handler, campaignSvc campaigns.CampaignService, authSvc auth.AuthService) {
	g := e.Group("/campaigns/:id", auth.RequireAuth(authSvc), campaigns.RequireCampaignAccess(campaignSvc))
	player := campaigns.RequireRole(campaigns.RolePlayer)
	director := campaigns.RequireCapability(func(cc *campaigns.CampaignContext) bool { return cc.CanAuthorDmOnly() },
		"this is for the people running this campaign")
	g.GET("/waiting", h.Page, player)
	g.GET("/waiting/list", h.List, player)
	g.GET("/waiting/badge", h.Badge, player)
	g.POST("/waiting/hide", h.Hide, player)
	g.POST("/waiting/remind", h.Remind, director)
	g.GET("/waiting/put-back/:eid/:row", h.PutBackPreview, director)
	g.POST("/waiting/put-back/:eid/:row", h.PutBack, director)

	// The bell outside a campaign: the reader's own campaigns only.
	u := e.Group("", auth.RequireAuth(authSvc))
	u.GET("/waiting/list", h.List)
	u.GET("/waiting/badge", h.Badge)
}
