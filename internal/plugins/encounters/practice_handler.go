package encounters

import (
	"net/http"

	"github.com/labstack/echo/v5"
)

// PracticeHandler serves the practice fight routes.
type PracticeHandler struct{ svc PracticeService }

// NewPracticeHandler builds the practice handler.
func NewPracticeHandler(svc PracticeService) *PracticeHandler { return &PracticeHandler{svc: svc} }

// Current handles GET /campaigns/:id/encounter-practice.
func (h *PracticeHandler) Current(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	out, err := h.svc.Current(c.Request().Context(), cid, v)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// Start handles POST /campaigns/:id/encounter-practice.
func (h *PracticeHandler) Start(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	var in PracticeStart
	if err := bindJSON(c, 1<<10, &in); err != nil {
		return err
	}
	out, err := h.svc.Start(c.Request().Context(), cid, v, in)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, out)
}

// Save handles PUT /campaigns/:id/encounter-practice, capped like the real
// fight's save.
func (h *PracticeHandler) Save(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	var in RunSave
	if err := bindJSON(c, MaxRunBodyBytes, &in); err != nil {
		return err
	}
	out, err := h.svc.Save(c.Request().Context(), cid, v, in)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// End handles DELETE /campaigns/:id/encounter-practice.
func (h *PracticeHandler) End(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	out, err := h.svc.End(c.Request().Context(), cid, v)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}
