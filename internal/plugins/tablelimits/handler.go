package tablelimits

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// maxBodyBytes bounds a request body: one topic and its level.
const maxBodyBytes = 2 << 10

// Handler serves the limits page and the pause.
type Handler struct{ svc Service }

// NewHandler creates the handler.
func NewHandler(svc Service) *Handler { return &Handler{svc: svc} }

// viewerOf is who is asking, by their real membership: the route middleware
// never applies "view as player", so a preview neither opens nor changes
// anyone's limits.
func viewerOf(c *echo.Context) (*campaigns.CampaignContext, Viewer, error) {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return nil, Viewer{}, apperror.NewMissingContext()
	}
	return cc, Viewer{UserID: auth.GetUserID(c), Member: cc.IsMember,
		Owner: cc.MemberRole >= campaigns.RoleOwner, Director: cc.CanAuthorDmOnly(),
		CoDMs: cc.Campaign.ParseSettings().DmGrantIDs}, nil
}

// PageView is what the limits page shows. Table is set for a Director only,
// Mine for a member with limits of their own.
type PageView struct {
	CampaignID string
	Table      *Listing
	Mine       *Mine
	// OnlyPlayer: a list without names still says whose these are.
	OnlyPlayer bool
	// Preview is a Director looking as a player: the offered topics, all at
	// Fine and inert, and nobody's limits.
	Preview  bool
	Archived bool
}

// Page handles GET /campaigns/:id/table-limits.
func (h *Handler) Page(c *echo.Context) error {
	cc, v, err := viewerOf(c)
	if err != nil {
		return err
	}
	ctx, cid := c.Request().Context(), cc.Campaign.ID
	view := PageView{CampaignID: cid, Archived: cc.Campaign.IsArchived()}
	if campaigns.ViewingAsPlayer(c, cc) {
		view.Preview, view.Mine = true, mineOf(nil)
	} else {
		if v.Director {
			if view.Table, err = h.svc.Table(ctx, cid, v); err != nil {
				return err
			}
		}
		if !v.Owner {
			if view.Mine, err = h.svc.Mine(ctx, cid, v); err != nil {
				return err
			}
			if view.OnlyPlayer, err = h.svc.OnlyPlayer(ctx, cid, v); err != nil {
				return err
			}
		}
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return middleware.Render(c, http.StatusOK, LimitsPage(view))
}

// Set handles PUT /campaigns/:id/table-limits. The topic travels in the body,
// never the address, because addresses are logged.
func (h *Handler) Set(c *echo.Context) error {
	cc, v, err := viewerOf(c)
	if err != nil {
		return err
	}
	raw, err := io.ReadAll(io.LimitReader(c.Request().Body, maxBodyBytes+1))
	if err != nil || len(raw) == 0 || len(raw) > maxBodyBytes {
		return apperror.NewBadRequest("request body is missing or too large")
	}
	var in SetInput
	if err := json.Unmarshal(raw, &in); err != nil {
		return apperror.NewBadRequest("request body is not valid JSON")
	}
	out, err := h.svc.Set(c.Request().Context(), cc.Campaign.ID, v, in)
	if err != nil {
		return err
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.JSON(http.StatusOK, out)
}

// AskPause handles POST /campaigns/:id/table-pause.
func (h *Handler) AskPause(c *echo.Context) error {
	cc, v, err := viewerOf(c)
	if err != nil {
		return err
	}
	only, err := h.svc.AskPause(c.Request().Context(), cc.Campaign.ID, v)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]bool{"onlyPlayer": only})
}

// PauseWaiting handles GET /campaigns/:id/table-pause.
func (h *Handler) PauseWaiting(c *echo.Context) error {
	cc, v, err := viewerOf(c)
	if err != nil {
		return err
	}
	waiting, err := h.svc.PauseWaiting(c.Request().Context(), cc.Campaign.ID, v)
	if err != nil {
		return err
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.JSON(http.StatusOK, map[string]bool{"waiting": waiting})
}

// SettlePause handles DELETE /campaigns/:id/table-pause.
func (h *Handler) SettlePause(c *echo.Context) error {
	cc, v, err := viewerOf(c)
	if err != nil {
		return err
	}
	if err := h.svc.SettlePause(c.Request().Context(), cc.Campaign.ID, v); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// RegisterRoutes mounts the routes for signed-in members. They are not mounted
// for API keys or an outside app's grant. The request log leaves the visitor's
// address out for both paths (middleware.RequestLogger), so a new route here
// must stay under one of them.
func RegisterRoutes(e *echo.Echo, h *Handler, campaignSvc campaigns.CampaignService, authSvc auth.AuthService) {
	cg := e.Group("/campaigns/:id", auth.RequireAuth(authSvc), campaigns.RequireCampaignAccess(campaignSvc))
	member := campaigns.RequireRole(campaigns.RolePlayer)
	cg.GET("/table-limits", h.Page, member)
	cg.PUT("/table-limits", h.Set, member)
	cg.GET("/table-pause", h.PauseWaiting, member)
	cg.POST("/table-pause", h.AskPause, member)
	cg.DELETE("/table-pause", h.SettlePause, member)
}
