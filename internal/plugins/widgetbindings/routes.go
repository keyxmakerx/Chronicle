// The binding UI routes. Campaign-scoped; all are Scribe+ at the route, and
// the handler narrows writes further. Generic across widget types (the handler
// validates host_type/widget_type against the registry). No addon gate — the
// affordance only appears on already-rendered, addon-gated widget blocks.
package widgetbindings

import (
	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// RegisterRoutes mounts the binding picker + bind/create/unbind endpoints under
// the campaign group. The handler holds a Scribe to pages they may edit and
// instances their picker lists, and keeps creating to the DM team. CSRF is
// enforced by the global middleware (boot.js attaches the token to HTMX
// requests).
func RegisterRoutes(e *echo.Echo, h *Handler, campaignSvc campaigns.CampaignService, authSvc auth.AuthService) {
	cg := e.Group("/campaigns/:id",
		auth.RequireAuth(authSvc),
		campaigns.RequireCampaignAccess(campaignSvc),
	)

	cg.GET("/bindings/picker", h.PickerAPI, campaigns.RequireRole(campaigns.RoleScribe))
	cg.POST("/bindings", h.BindAPI, campaigns.RequireRole(campaigns.RoleScribe))
	cg.POST("/bindings/create", h.CreateBindAPI, campaigns.RequireRole(campaigns.RoleScribe))
	cg.DELETE("/bindings", h.UnbindAPI, campaigns.RequireRole(campaigns.RoleScribe))
}
