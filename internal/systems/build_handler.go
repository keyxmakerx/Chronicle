package systems

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/plugins/addons"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// WidgetMakesCreature is the WidgetDef.Makes value for the widget that makes
// and edits creature pages.
const WidgetMakesCreature = "creature"

// makerWidget is the slug of the package's widget that makes kind, "" without
// one.
func (m *SystemManifest) makerWidget(kind string) string {
	if m == nil {
		return ""
	}
	for i := range m.Widgets {
		if m.Widgets[i].Makes == kind {
			return m.Widgets[i].Slug
		}
	}
	return ""
}

// RegisterBuildAppRoutes mounts what a builder in an outside app's frame reads
// from the game system: the same handlers as the site, each at its site gate,
// behind the grant's mark (notes.RequireBuildGrant).
func RegisterBuildAppRoutes(g *echo.Group, h *SystemHandler, addonSvc addons.AddonService, mayBuild echo.MiddlewareFunc) {
	view := campaigns.RequireViewAccess()
	on, gz := requireSystemAddon(addonSvc, h.campaignSystems), middleware.RulesGzip()
	g.GET("/build/scripts", h.BuildScripts, mayBuild, view)
	g.GET("/build/monster/embed", h.MonsterEmbed, mayBuild, campaigns.RequireCapability(func(cc *campaigns.CampaignContext) bool {
		return cc.CanAuthorDmOnly()
	}, "only the campaign owner or a Co-DM can build monsters"))
	g.GET("/systems/:mod/widgets/:slug", h.WidgetScriptAPI, mayBuild, view, on, gz)
	g.GET("/systems/:mod/rules-glossary", h.RulesGlossaryAPI, mayBuild, view, on, gz)
	g.GET("/systems/:mod/data/:file", h.SystemDataAPI, mayBuild, view, on, gz)
	g.GET("/systems/:mod/hero-pictures/:name", h.HeroPictureAPI, mayBuild, view, on)
	g.GET("/systems/:mod/told", h.ToldAPI, mayBuild, view, on)
}

// BuildScripts lists the game system's scripts for a frame, whose page was
// served before anyone knew the campaign.
//
// GET /api/notes-app/campaigns/:id/build/scripts
func (h *SystemHandler) BuildScripts(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	out := map[string]any{"every": []string{}, "onSight": map[string][]string{}, "with": map[string][]string{}}
	if s := h.GetSystemWidgetScripts(c.Request().Context(), cc.Campaign.ID); s != nil {
		if s.Every != nil {
			out["every"] = s.Every
		}
		out["onSight"], out["with"] = s.OnSight, s.With
	}
	return c.JSON(http.StatusOK, out)
}

// MonsterEmbed is the element that mounts the game system's monster maker, on
// ?entity='s page when one is given. ?view=pieces is its list of parts alone, to
// drag onto the app's own page. The page itself is read, and checked, by
// the maker's own routes.
//
// GET /api/notes-app/campaigns/:id/build/monster/embed
func (h *SystemHandler) MonsterEmbed(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	var widget string
	if s := h.resolveEnabledSystem(c.Request().Context(), cc.Campaign.ID); s != nil && Dir(s.Info().ID) != "" {
		widget = s.Info().makerWidget(WidgetMakesCreature)
	}
	if widget == "" {
		return apperror.NewNotFound("this campaign's game system can't build monsters from here yet; its package may need an update")
	}
	view := ""
	if c.QueryParam("view") == "pieces" {
		view = "pieces"
	}
	return middleware.Render(c, http.StatusOK, monsterEmbedMount(cc.Campaign.ID, c.QueryParam("entity"), view, widget))
}
