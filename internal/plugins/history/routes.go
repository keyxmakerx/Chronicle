package history

import (
	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// RegisterRoutes mounts Campaign settings › History. Every route needs a
// signed-in member; the handler then lets in only the Director team and the
// members they gave the history to, keeps renaming and access to the
// Director team, and going back and deleting to the owner.
func RegisterRoutes(e *echo.Echo, h *Handler, campaignSvc campaigns.CampaignService, authSvc auth.AuthService) {
	cg := e.Group("/campaigns/:id/history",
		auth.RequireAuth(authSvc),
		campaigns.RequireCampaignAccess(campaignSvc),
	)
	cg.GET("", h.Page)
	cg.GET("/status", h.Status)
	cg.POST("/save-points", h.Make)
	cg.POST("/save-points/:sid/rename", h.Rename)
	cg.POST("/save-points/:sid/delete", h.Delete)
	cg.POST("/save-points/:sid/back", h.Back)
	cg.POST("/access", h.Grant)
	cg.POST("/access/:uid/remove", h.Ungrant)
}

// DataSection is History's part of Campaign settings › Data, which only the
// owner opens.
func DataSection(cc *campaigns.CampaignContext) campaigns.SettingsTab {
	return campaigns.SettingsTab{
		ID: "history", Label: "History", MinRole: campaigns.RoleOwner, SortOrder: 50,
		Content: dataSection(cc.Campaign.ID),
	}
}
