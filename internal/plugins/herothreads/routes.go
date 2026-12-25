package herothreads

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/addons"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// RegisterRoutes mounts the routes with the add-on on. The words are open to
// members because a hero's player writes them; the service admits only that
// player and the Directors. CSRF is the global middleware's.
func RegisterRoutes(e *echo.Echo, h *Handler, campaignSvc campaigns.CampaignService, authSvc auth.AuthService, addonSvc addons.AddonService) {
	g := e.Group("/campaigns/:id",
		auth.RequireAuth(authSvc),
		campaigns.RequireCampaignAccess(campaignSvc),
	)
	member := func(method, path string, fn echo.HandlerFunc) {
		g.Add(method, "/hero-threads"+path, fn,
			campaigns.RequireRole(campaigns.RolePlayer), addons.RequireAddon(addonSvc, AddonSlug))
	}
	s := h.svc

	member(http.MethodGet, "/on/:eid", h.onPage)
	member(http.MethodGet, "/on/:eid/pages", h.findPages)
	member(http.MethodPost, "/on/:eid", h.add)
	member(http.MethodPut, "/:tid", change(func(c *echo.Context, cid string, v Viewer, id int64, in ThreadInput) error {
		return s.Save(c.Request().Context(), cid, v, id, in)
	}))
	member(http.MethodPut, "/:tid/settled", change(func(c *echo.Context, cid string, v Viewer, id int64, in struct {
		Settled bool `json:"settled"`
	}) error {
		return s.Settle(c.Request().Context(), cid, v, id, in.Settled)
	}))
	member(http.MethodDelete, "/:tid", change(func(c *echo.Context, cid string, v Viewer, id int64, _ struct{}) error {
		return s.Remove(c.Request().Context(), cid, v, id)
	}))
	directorRoutes(g, h, addonSvc)
}

// RegisterAppRoutes mounts what the DM Screen's party card uses on the Foundry
// frame's grant group, each behind the gate it has on the site.
func RegisterAppRoutes(g *echo.Group, h *Handler, addonSvc addons.AddonService) {
	directorRoutes(g, h, addonSvc)
}

// directorRoutes is the one list both doors share, so they can't drift apart.
func directorRoutes(g *echo.Group, h *Handler, addonSvc addons.AddonService) {
	add := func(method, path string, fn echo.HandlerFunc) {
		g.Add(method, "/hero-threads/:tid"+path, fn,
			campaigns.RequireCapability(func(cc *campaigns.CampaignContext) bool { return cc.CanAuthorDmOnly() },
				"this is for the people running this campaign"),
			addons.RequireAddon(addonSvc, AddonSlug))
	}
	s := h.svc
	add(http.MethodPut, "/plan", change(func(c *echo.Context, cid string, v Viewer, id int64, in PlanInput) error {
		return s.Plan(c.Request().Context(), cid, v, id, in)
	}))
	add(http.MethodPost, "/came-up", change(func(c *echo.Context, cid string, v Viewer, id int64, _ struct{}) error {
		return s.CameUp(c.Request().Context(), cid, v, id)
	}))
	add(http.MethodPost, "/came-up/undo", change(func(c *echo.Context, cid string, v Viewer, id int64, in struct {
		Was string `json:"was"`
	}) error {
		return s.UndoCameUp(c.Request().Context(), cid, v, id, in.Was)
	}))
	add(http.MethodPost, "/follows", change(func(c *echo.Context, cid string, v Viewer, id int64, in struct {
		Page string `json:"page"`
	}) error {
		return s.Follow(c.Request().Context(), cid, v, id, in.Page)
	}))
	add(http.MethodDelete, "/follows/:eid", change(func(c *echo.Context, cid string, v Viewer, id int64, _ struct{}) error {
		return s.Unfollow(c.Request().Context(), cid, v, id, c.Param("eid"))
	}))
}
