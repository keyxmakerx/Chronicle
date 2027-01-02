// Package calendar - look_back_handler.go serves the rung events waiting to
// be looked back on, and the Calendar settings that say whether and when the
// calendar asks. An event's status, line and bell themselves travel on
// PUT .../events/:eid and the batch route.
package calendar

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// LookBackAPI lists the events waiting to be looked back on. Owner only,
// like setting today.
// GET /campaigns/:id/calendars/:calid/look-back
func (h *Handler) LookBackAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	out, err := h.svc.ListLookBack(c.Request().Context(), c.Param("calid"), cc.Campaign.ID, ownViewer(c, cc))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// SetLookedBackAPI records the day looked back up to: the list's `to` once
// it is done with, or its `from` when that is undone. Owner only.
// PUT /campaigns/:id/calendars/:calid/look-back
func (h *Handler) SetLookedBackAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	var day DayDate
	if err := c.Bind(&day); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	if err := h.svc.SetLookedBack(c.Request().Context(), c.Param("calid"), cc.Campaign.ID, day); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// SetLookBackSettingsAPI saves Calendar settings' "When a day passes" part
// the moment it changes and answers with the part redrawn, saying Saved. The
// switch sends nothing when off, so ask_sent marks a submission that carried
// it. Owner only.
// PUT /campaigns/:id/calendars/:calid/day-passes
func (h *Handler) SetLookBackSettingsAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if c.FormValue("ask_sent") == "" {
		return apperror.NewBadRequest("the switch was not sent")
	}
	ask, night := c.FormValue("ask") == "on", c.FormValue("when") == "night"
	calID := c.Param("calid")
	if err := h.svc.SetLookBackSettings(c.Request().Context(), calID, cc.Campaign.ID, ask, night); err != nil {
		return err
	}
	return middleware.Render(c, http.StatusOK, dayPassesSwitch(cc.Campaign.ID, calID, ask, night, true))
}
