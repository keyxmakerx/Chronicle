package worldturn

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/addons"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// RegisterRoutes mounts the routes. Everything under /world-turn is for the
// owner and co-Directors with the add-on on, and the service checks the role
// again. Players reach only the news block. CSRF is the global middleware's.
func RegisterRoutes(e *echo.Echo, h *Handler, campaignSvc campaigns.CampaignService, authSvc auth.AuthService, addonSvc addons.AddonService) {
	pub := e.Group("/campaigns/:id",
		auth.OptionalAuth(authSvc),
		campaigns.AllowPublicCampaignAccess(campaignSvc),
	)
	pub.GET("/while-away", h.NewsBlock, campaigns.RequireViewAccess())

	directorRoutes(e.Group("/campaigns/:id",
		auth.RequireAuth(authSvc),
		campaigns.RequireCampaignAccess(campaignSvc),
	), h, addonSvc)
}

// RegisterAppRoutes mounts the Director's routes on the Foundry frame's grant
// group, each behind the gate it has on the site.
func RegisterAppRoutes(g *echo.Group, h *Handler, addonSvc addons.AddonService) {
	directorRoutes(g, h, addonSvc)
}

// directorRoutes is the one list both doors share, so they can't drift apart.
func directorRoutes(g *echo.Group, h *Handler, addonSvc addons.AddonService) {
	add := func(method, path string, fn echo.HandlerFunc) {
		g.Add(method, "/world-turn"+path, fn,
			campaigns.RequireCapability(func(cc *campaigns.CampaignContext) bool { return cc.CanAuthorDmOnly() },
				"the world turn is for the people running this campaign"),
			addons.RequireAddon(addonSvc, AddonSlug))
	}
	s := h.svc
	add(http.MethodPut, "/steps", act(func(c *echo.Context, cid string, v Viewer, in StepInput) error {
		return s.SaveStep(c.Request().Context(), cid, v, in)
	}))
	add(http.MethodPost, "/turns/:tid/keep", h.keep)
	add(http.MethodPost, "/turns/:tid/undo", h.undo)
	add(http.MethodPost, "/turns/:tid/drop", drop(func(c *echo.Context, cid string, v Viewer) error {
		id, err := number(c, "tid")
		if err != nil {
			return err
		}
		return s.Drop(c.Request().Context(), cid, v, id)
	}))

	add(http.MethodGet, "/pages", h.findPages)
	add(http.MethodPost, "/factions", act(func(c *echo.Context, cid string, v Viewer, in struct {
		Page string `json:"page"`
	}) error {
		return s.AddFaction(c.Request().Context(), cid, v, in.Page)
	}))
	add(http.MethodPut, "/factions/:eid", act(func(c *echo.Context, cid string, v Viewer, in FactionInput) error {
		return s.SaveFaction(c.Request().Context(), cid, v, c.Param("eid"), in)
	}))
	add(http.MethodDelete, "/factions/:eid", drop(func(c *echo.Context, cid string, v Viewer) error {
		return s.RemoveFaction(c.Request().Context(), cid, v, c.Param("eid"))
	}))
	add(http.MethodPost, "/factions/:eid/moves", act(func(c *echo.Context, cid string, v Viewer, in MoveInput) error {
		return s.AddMove(c.Request().Context(), cid, v, c.Param("eid"), in)
	}))
	add(http.MethodPut, "/moves/:mid", act(func(c *echo.Context, cid string, v Viewer, in MoveInput) error {
		id, err := number(c, "mid")
		if err != nil {
			return err
		}
		return s.SaveMove(c.Request().Context(), cid, v, id, in)
	}))
	add(http.MethodDelete, "/moves/:mid", drop(func(c *echo.Context, cid string, v Viewer) error {
		id, err := number(c, "mid")
		if err != nil {
			return err
		}
		return s.RemoveMove(c.Request().Context(), cid, v, id)
	}))

	add(http.MethodPost, "/news", act(func(c *echo.Context, cid string, v Viewer, in newsBody) error {
		return s.AddNews(c.Request().Context(), cid, v, in.Body)
	}))
	add(http.MethodPut, "/news/:nid", act(func(c *echo.Context, cid string, v Viewer, in newsBody) error {
		id, err := number(c, "nid")
		if err != nil {
			return err
		}
		return s.SaveNews(c.Request().Context(), cid, v, id, in.Body)
	}))
	add(http.MethodDelete, "/news/:nid", drop(func(c *echo.Context, cid string, v Viewer) error {
		id, err := number(c, "nid")
		if err != nil {
			return err
		}
		return s.RemoveNews(c.Request().Context(), cid, v, id)
	}))
}

type newsBody struct {
	Body string `json:"body"`
}
