// Package calendar - moon_reveals_handler.go serves the Director's writes to
// a hidden moon's reveals over JSON. The rules are in moon_reveals.go and
// moon_reveals_service.go; these only bind, call and answer with the moon as
// the Director now sees it.
package calendar

import (
	"net/http"
	"strconv"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// revealService returns the moon reveal half of the service, or an error
// when the service in use does not have one (a test fake).
func (h *Handler) revealService() (MoonRevealService, error) {
	rs, ok := h.svc.(MoonRevealService)
	if !ok {
		return nil, apperror.NewInternalMessage("moon reveals are not available", nil)
	}
	return rs, nil
}

// AddMoonRevealAPI adds a reveal to a hidden moon.
// POST /campaigns/:id/calendars/:calid/moons/:moonID/reveals
// {"kind":"days","start":{"year":1043,"month":3,"day":2},"end":{"year":1043,"month":3,"day":5}}
// or {"kind":"event","event_id":"..."}
func (h *Handler) AddMoonRevealAPI(c *echo.Context) error {
	rs, err := h.revealService()
	if err != nil {
		return err
	}
	moonID, err := moonIDParam(c)
	if err != nil {
		return err
	}
	var req MoonReveal
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	cc := campaigns.GetCampaignContext(c)
	out, err := rs.AddMoonReveal(c.Request().Context(), c.Param("calid"), cc.Campaign.ID, moonID, req, viewerFrom(c, cc))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// RemoveMoonRevealAPI removes one reveal of a moon.
// DELETE /campaigns/:id/calendars/:calid/moons/:moonID/reveals/:revealID
func (h *Handler) RemoveMoonRevealAPI(c *echo.Context) error {
	rs, err := h.revealService()
	if err != nil {
		return err
	}
	moonID, err := moonIDParam(c)
	if err != nil {
		return err
	}
	revealID, err := strconv.Atoi(c.Param("revealID"))
	if err != nil {
		return apperror.NewBadRequest("invalid reveal id")
	}
	cc := campaigns.GetCampaignContext(c)
	out, err := rs.RemoveMoonReveal(c.Request().Context(), c.Param("calid"), cc.Campaign.ID, moonID, revealID, viewerFrom(c, cc))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}
