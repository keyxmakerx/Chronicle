package entities

// A page's glimpse: its picture, name and first line, as the slip on a
// player's screen shows them when the Director shows the page.

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/templates/layouts"
)

type glimpseDTO struct {
	Name  string `json:"name"`
	Image string `json:"image,omitempty"`
	Line  string `json:"line,omitempty"`
}

// GlimpseAPI answers for the reader who asks and never for the one who showed
// the page: the page's own access check first, then the picture and the line
// only where its layout and hover settings let this reader have them.
// GET /campaigns/:id/entities/:eid/glimpse
func (h *Handler) GlimpseAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	ctx, userID := c.Request().Context(), auth.GetUserID(c)
	e, err := h.service.GetByID(ctx, c.Param("eid"))
	if err != nil {
		return err
	}
	if e.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity not found")
	}
	access, err := h.service.CheckEntityAccess(ctx, e.ID, cc.VisibilityRole(), userID)
	if err != nil || access == nil || !access.CanView {
		return apperror.NewNotFound("entity not found")
	}
	l := h.newPageLiner(ctx, cc, userID)
	now := l.asNow(ctx, e)
	out := glimpseDTO{Name: now.Name, Line: l.line(ctx, e)}
	if e.EffectivePopupConfig().ShowImage && !l.keptFromReader(ctx, e, "image") && now.ImagePath != nil && *now.ImagePath != "" {
		out.Image = layouts.MediaURL(ctx, *now.ImagePath)
	}
	c.Response().Header().Set("Cache-Control", "private, no-store")
	return c.JSON(http.StatusOK, out)
}
