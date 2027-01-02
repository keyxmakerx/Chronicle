// Route registration for crafting.
package crafting

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/addons"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// RegisterRoutes mounts the routes under the campaign group, behind the
// crafting addon. Every member reaches every route; the service lets only a
// Director (the Owner or a co-Director, which a role middleware cannot
// express) see the editors' data or change them, shows a player only the
// recipe book, and lets a player start and roll projects only for a
// character they have claimed. CSRF is enforced by the global middleware.
func RegisterRoutes(e *echo.Echo, h *Handler, campaignSvc campaigns.CampaignService, authSvc auth.AuthService, addonSvc addons.AddonService) {
	// A hero's page asks for its slip whatever add-ons are on, so this one
	// answers empty, not missing, while crafting is off.
	e.GET("/campaigns/:id/crafting/turn", h.Turn,
		auth.RequireAuth(authSvc),
		campaigns.RequireCampaignAccess(campaignSvc),
		campaigns.RequireRole(campaigns.RolePlayer),
		emptyWhenOff(addonSvc))

	cg := e.Group("/campaigns/:id",
		auth.RequireAuth(authSvc),
		campaigns.RequireCampaignAccess(campaignSvc),
		addons.RequireAddon(addonSvc, AddonSlug),
	)
	member := campaigns.RequireRole(campaigns.RolePlayer)

	cg.GET("/crafting", h.Page, member)
	cg.GET("/crafting/library", h.Library, member)
	cg.GET("/crafting/book", h.Book, member)
	cg.GET("/crafting/catalog", h.Catalog, member)
	cg.PUT("/crafting/settings", h.SaveSettings, member)

	cg.GET("/crafting/recipes", h.ListRecipes, member)
	cg.POST("/crafting/recipes", h.CreateRecipe, member)
	cg.GET("/crafting/recipes/:rid", h.GetRecipe, member)
	cg.PUT("/crafting/recipes/:rid", h.UpdateRecipe, member)
	cg.PUT("/crafting/recipes/:rid/rules", h.SaveRules, member)
	cg.POST("/crafting/recipes/:rid/approve", h.Approve, member)
	cg.DELETE("/crafting/recipes/:rid", h.DeleteRecipe, member)

	cg.POST("/crafting/materials", h.CreateMaterial, member)
	cg.PUT("/crafting/materials/:eid", h.SetTags, member)
	cg.PUT("/crafting/materials/:eid/picture", h.SetItemPicture, member)
	cg.PUT("/crafting/pictures", h.SetKindPictures, member)

	cg.GET("/crafting/items/:eid", h.ItemCrafting, member)
	cg.GET("/crafting/item-block", h.ItemBlock, member)
	cg.POST("/crafting/item-block", h.PlaceItemBlock, member)
	cg.POST("/crafting/generate", h.Generate, member)
	cg.GET("/crafting/packs", h.ListPacks, member)
	cg.POST("/crafting/packs", h.SavePack, member)
	cg.POST("/crafting/packs/file", h.UploadPack, member)
	cg.GET("/crafting/packs/:pid", h.PackDetail, member)
	cg.PUT("/crafting/packs/:pid", h.UpdatePack, member)
	cg.DELETE("/crafting/packs/:pid", h.DeletePack, member)
	cg.GET("/crafting/packs/:pid/file", h.PackFile, member)
	cg.POST("/crafting/packs/:pid/import", h.ImportPack, member)

	cg.GET("/crafting/benches", h.ListBenches, member)
	cg.POST("/crafting/benches", h.CreateBench, member)
	cg.GET("/crafting/benches/:bid", h.GetBench, member)
	cg.PUT("/crafting/benches/:bid", h.UpdateBench, member)
	cg.PUT("/crafting/benches/:bid/look/:skin", h.SaveArrangement, member)
	cg.PUT("/crafting/benches/:bid/upgrades", h.SaveUpgrades, member)
	cg.DELETE("/crafting/benches/:bid", h.DeleteBench, member)

	cg.GET("/crafting/characters/:eid", h.Character, member)
	cg.POST("/crafting/characters/:eid/projects", h.StartProject, member)
	cg.GET("/crafting/projects", h.Projects, member)
	cg.POST("/crafting/projects/:pid/roll", h.RollProject, member)
	cg.POST("/crafting/projects/:pid/help", h.Help, member)
	cg.POST("/crafting/characters/:eid/experiment", h.Experiment, member)
	cg.POST("/crafting/characters/:eid/break-down", h.BreakDown, member)
	cg.POST("/crafting/projects/:pid/rolls", h.GiveRoll, member)
	cg.PUT("/crafting/projects/:pid/points", h.SetPoints, member)
	cg.DELETE("/crafting/projects/:pid", h.CancelProject, member)
	cg.POST("/crafting/respites", h.LogRespite, member)
	cg.PUT("/crafting/projects/:pid/working", h.Working, member)
	benchesRoutes(cg, h, member)

	cg.GET("/crafting/spoils", h.Spoils, member)
	cg.POST("/crafting/spoils", h.PutSpoils, member)
	cg.POST("/crafting/spoils/carried", h.StudyCarried, member)
	cg.DELETE("/crafting/spoils", h.ClearTray, member)
	cg.DELETE("/crafting/spoils/:sid", h.ClearSpoil, member)
	cg.DELETE("/crafting/spoil-lines/:lid", h.ClearSpoilLine, member)
	cg.POST("/crafting/spoil-lines/:lid/take", h.TakeSpoil, member)
	cg.POST("/crafting/spoil-lines/:lid/study", h.StudySpoil, member)
	cg.POST("/crafting/spoil-lines/:lid/reveal", h.RevealSpoil, member)
	cg.POST("/crafting/spoil-lines/:lid/retry", h.AllowRetry, member)
	cg.GET("/crafting/drops/:eid", h.PageDrops, member)
	cg.PUT("/crafting/drops/:eid", h.SaveDrops, member)
	cg.DELETE("/crafting/drops/:eid", h.DeleteDrops, member)
}

// benchesRoutes are the DM Screen's "At the benches", on the site and in the
// Foundry frame. The service refuses anyone but a Director.
func benchesRoutes(g *echo.Group, h *Handler, mw ...echo.MiddlewareFunc) {
	g.GET("/crafting/benches/live", h.BenchesLive, mw...)
	g.POST("/crafting/turns/move-on", h.MoveOn, mw...)
}

// RegisterAppRoutes mounts "At the benches" on the Foundry frame's grant
// group, behind the gates it has on the site.
func RegisterAppRoutes(g *echo.Group, h *Handler, addonSvc addons.AddonService) {
	benchesRoutes(g, h, campaigns.RequireRole(campaigns.RolePlayer), addons.RequireAddon(addonSvc, AddonSlug))
}

// emptyWhenOff answers an empty fragment while crafting is off, or while the
// switch can't be read.
func emptyWhenOff(addonSvc addons.AddonService) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			on, err := addonSvc.IsEnabledForCampaign(c.Request().Context(), c.Param("id"), AddonSlug)
			if err != nil || !on {
				return c.HTML(http.StatusOK, "")
			}
			return next(c)
		}
	}
}
