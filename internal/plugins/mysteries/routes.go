package mysteries

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/addons"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// RegisterRoutes mounts the routes. Everything under /mysteries is for the
// owner and co-Directors with the add-on on, and the service checks the role
// again. Players reach only the worked-out block. CSRF is the global
// middleware's.
func RegisterRoutes(e *echo.Echo, h *Handler, campaignSvc campaigns.CampaignService, authSvc auth.AuthService, addonSvc addons.AddonService) {
	pub := e.Group("/campaigns/:id",
		auth.OptionalAuth(authSvc),
		campaigns.AllowPublicCampaignAccess(campaignSvc),
	)
	pub.GET("/worked-out", h.WorkedOut, campaigns.RequireViewAccess())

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

type textBody struct {
	Body string `json:"body"`
}

// directorRoutes is the one list both doors share, so they can't drift apart.
func directorRoutes(g *echo.Group, h *Handler, addonSvc addons.AddonService) {
	add := func(method, path string, fn echo.HandlerFunc) {
		g.Add(method, "/mysteries"+path, fn,
			campaigns.RequireCapability(func(cc *campaigns.CampaignContext) bool { return cc.CanAuthorDmOnly() },
				"mysteries are for the people running this campaign"),
			addons.RequireAddon(addonSvc, AddonSlug))
	}
	s := h.svc
	text := func() any { return new(textBody) }

	add(http.MethodGet, "/on/:eid", h.onPage)
	add(http.MethodGet, "/answers/:aid/pages", h.findPages)

	add(http.MethodPost, "", act(text, func(r req, in any) (int64, error) {
		return s.AddMystery(r.c.Request().Context(), r.campaign, r.v, in.(*textBody).Body)
	}))
	add(http.MethodPut, "/:mid", act(func() any { return new(MysteryInput) }, func(r req, in any) (int64, error) {
		return 0, s.SaveMystery(r.c.Request().Context(), r.campaign, r.v, r.id, *in.(*MysteryInput))
	}))
	add(http.MethodDelete, "/:mid", act(nil, func(r req, _ any) (int64, error) {
		return 0, s.RemoveMystery(r.c.Request().Context(), r.campaign, r.v, r.id)
	}))

	add(http.MethodPost, "/:mid/answers", act(text, func(r req, in any) (int64, error) {
		return s.AddAnswer(r.c.Request().Context(), r.campaign, r.v, r.id, in.(*textBody).Body)
	}))
	add(http.MethodPut, "/answers/:aid", act(func() any { return new(AnswerInput) }, func(r req, in any) (int64, error) {
		return 0, s.SaveAnswer(r.c.Request().Context(), r.campaign, r.v, r.id, *in.(*AnswerInput))
	}))
	add(http.MethodDelete, "/answers/:aid", act(nil, func(r req, _ any) (int64, error) {
		return 0, s.RemoveAnswer(r.c.Request().Context(), r.campaign, r.v, r.id)
	}))

	way := func() any { return new(WayInput) }
	add(http.MethodPost, "/answers/:aid/ways", act(way, func(r req, in any) (int64, error) {
		return s.AddWay(r.c.Request().Context(), r.campaign, r.v, r.id, *in.(*WayInput))
	}))
	add(http.MethodPut, "/ways/:wid", act(way, func(r req, in any) (int64, error) {
		return 0, s.SaveWay(r.c.Request().Context(), r.campaign, r.v, r.id, *in.(*WayInput))
	}))
	add(http.MethodDelete, "/ways/:wid", act(nil, func(r req, _ any) (int64, error) {
		return 0, s.RemoveWay(r.c.Request().Context(), r.campaign, r.v, r.id)
	}))

	found := func() any { return new(FoundInput) }
	add(http.MethodPost, "/answers/:aid/found", act(found, func(r req, in any) (int64, error) {
		return 0, s.Find(r.c.Request().Context(), r.campaign, r.v, r.id, *in.(*FoundInput))
	}))
	add(http.MethodDelete, "/answers/:aid/found", act(nil, func(r req, _ any) (int64, error) {
		return 0, s.Unfind(r.c.Request().Context(), r.campaign, r.v, r.id)
	}))
	add(http.MethodPost, "/answers/:aid/found/undo", act(func() any { return new(UndoInput) }, func(r req, in any) (int64, error) {
		return 0, s.UndoFind(r.c.Request().Context(), r.campaign, r.v, r.id, *in.(*UndoInput))
	}))
	add(http.MethodPut, "/answers/:aid/shown", act(found, func(r req, in any) (int64, error) {
		return 0, s.Tell(r.c.Request().Context(), r.campaign, r.v, r.id, *in.(*FoundInput))
	}))
	add(http.MethodDelete, "/answers/:aid/shown", act(nil, func(r req, _ any) (int64, error) {
		return 0, s.Untell(r.c.Request().Context(), r.campaign, r.v, r.id)
	}))
}
