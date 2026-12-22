package entities

import (
	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// RegisterLayoutPresetRoutes adds layout preset API routes.
// All of them are the owner's: only the owner's editors load a preset, and a
// saved layout carries the text of its DM-only blocks.
func RegisterLayoutPresetRoutes(e *echo.Echo, h *LayoutPresetHandler, campaignSvc campaigns.CampaignService, authSvc auth.AuthService) {
	cg := e.Group("/campaigns/:id",
		auth.RequireAuth(authSvc),
		campaigns.RequireCampaignAccess(campaignSvc),
	)

	// Read: the template editor's Load Preset dropdown.
	cg.GET("/layout-presets", h.ListAPI, campaigns.RequireRole(campaigns.RoleOwner))
	cg.GET("/layout-presets/:pid", h.GetAPI, campaigns.RequireRole(campaigns.RoleOwner))

	// Write: manage presets via Customization Hub / template editor.
	cg.POST("/layout-presets", h.CreateAPI, campaigns.RequireRole(campaigns.RoleOwner))
	cg.PUT("/layout-presets/:pid", h.UpdateAPI, campaigns.RequireRole(campaigns.RoleOwner))
	cg.DELETE("/layout-presets/:pid", h.DeleteAPI, campaigns.RequireRole(campaigns.RoleOwner))
}
