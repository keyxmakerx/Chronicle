package armory

import (
	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/addons"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// RegisterScreenAppRoutes mounts the routes the DM Screen's armory parts call
// (the downtime switch and the waiting requests) on an outside app's grant
// group, which already authenticates the grant and checks live membership.
// Each route keeps the add-on gate and role it has on the site, and the
// handlers check the Director rule themselves, so a grant is worth no more
// than its holder's own session.
func RegisterScreenAppRoutes(g *echo.Group, sh *StashHandler, bh *ShopBuyHandler, addonSvc addons.AddonService) {
	on := addons.RequireAddon(addonSvc, AddonSlug)
	player := campaigns.RequireRole(campaigns.RolePlayer)
	g.POST("/armory/downtime", sh.SetDowntime, on, player)
	g.POST("/armory/moves/:mid/approve", sh.Approve, on, player)
	g.POST("/armory/moves/:mid/decline", sh.Decline, on, player)
	g.POST("/armory/purchase-requests/:rid/approve", bh.ApproveRequest, on, player)
	g.POST("/armory/purchase-requests/:rid/decline", bh.DeclineRequest, on, player)
}
