package entity_notes

import (
	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/addons"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// AddonSlug is the add-on that switches Player Notes on for a campaign.
const AddonSlug = "player-notes"

// RegisterRoutes mounts the entity_notes REST endpoints. All routes
// require campaign membership at minimum (RolePlayer); audience checks
// further restrict what each viewer can see/write inside the service.
//
// Reads (GET): RolePlayer — the audience filter handles per-row visibility.
// Writes (POST/PUT/DELETE): RolePlayer; checkAudienceWrite handles the role
// gate per write (a player can author any audience but dm_scribe).
//
// Gated on the "player-notes" addon (ADR-056): a feature toggle, so off means
// off for every caller, with no first-party exception.
func RegisterRoutes(e *echo.Echo, h *Handler, campaignSvc campaigns.CampaignService, authSvc auth.AuthService, addonSvc addons.AddonService) {
	g := e.Group("/campaigns/:id",
		auth.RequireAuth(authSvc),
		campaigns.RequireCampaignAccess(campaignSvc),
		addons.RequireAddon(addonSvc, AddonSlug),
		campaigns.RequireRole(campaigns.RolePlayer),
	)
	registerNoteRoutes(g, h)
}

// RegisterAppRoutes mounts the same routes for an app a player allowed (the
// Foundry notebook). g already carries the notes grant and campaign access.
func RegisterAppRoutes(g *echo.Group, h *Handler, addonSvc addons.AddonService) {
	registerNoteRoutes(g, h, addons.RequireAddon(addonSvc, AddonSlug), campaigns.RequireRole(campaigns.RolePlayer))
}

// registerNoteRoutes is the one list of routes, so the site and an allowed
// app can't drift apart.
func registerNoteRoutes(g *echo.Group, h *Handler, gates ...echo.MiddlewareFunc) {
	g.GET("/player-notes/own", h.Own, gates...)
	g.GET("/entities/:eid/notes", h.List, gates...)
	g.POST("/entities/:eid/notes", h.Create, gates...)
	g.GET("/entities/:eid/notes/:nid", h.Get, gates...)
	g.PUT("/entities/:eid/notes/:nid", h.Update, gates...)
	g.DELETE("/entities/:eid/notes/:nid", h.Delete, gates...)
}
