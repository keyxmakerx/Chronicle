package crafting

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/middleware"
)

// Turn handles GET /campaigns/:id/crafting/turn?hero=<id>, the slip a hero's
// page loads. Anyone but the hero's player and a Director, a hero with no
// open turn and a campaign without crafting all get the same empty answer.
func (h *Handler) Turn(c *echo.Context) error {
	cc, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	t, err := h.svc.BenchTurn(c.Request().Context(), cc.Campaign.ID, c.QueryParam("hero"), v)
	if err != nil && apperror.SafeCode(err) != http.StatusNotFound {
		return err
	}
	if t == nil {
		return c.HTML(http.StatusOK, "")
	}
	return middleware.Render(c, http.StatusOK, TurnSlip(t))
}

// Working handles PUT /campaigns/:id/crafting/projects/:pid/working.
func (h *Handler) Working(c *echo.Context) error {
	cc, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	var in struct {
		On bool `json:"on"`
	}
	if err := bind(c, &in); err != nil {
		return err
	}
	if err := h.svc.Working(c.Request().Context(), cc.Campaign.ID, c.Param("pid"), v, in.On); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// BenchesLive handles GET /campaigns/:id/crafting/benches/live, the DM
// Screen's "At the benches".
func (h *Handler) BenchesLive(c *echo.Context) error {
	cc, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	b, err := h.svc.Benches(c.Request().Context(), cc.Campaign.ID, v)
	if err != nil {
		return err
	}
	if b == nil {
		return middleware.Render(c, http.StatusOK, BenchesGone(cc.Campaign.ID))
	}
	return middleware.Render(c, http.StatusOK, BenchesCard(b))
}

// MoveOn handles POST /campaigns/:id/crafting/turns/move-on, a form with the
// hero ("" for every open turn) and back=true to bring a turn back.
func (h *Handler) MoveOn(c *echo.Context) error {
	cc, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	if err := h.svc.MoveOn(c.Request().Context(), cc.Campaign.ID, c.FormValue("hero"), v, c.FormValue("back") == "true"); err != nil {
		return err
	}
	return h.BenchesLive(c)
}
