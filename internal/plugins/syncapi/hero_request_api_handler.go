package syncapi

import (
	"context"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// HeroRequestAPIService is the "Ask first" hero picks waiting on a Director
// as the sync API needs them, implemented in internal/app. Items are opaque
// here and serialised as the service returns them.
type HeroRequestAPIService interface {
	// Waiting lists the picks waiting for a Director.
	Waiting(ctx context.Context, campaignID, userID string) (items any, total int, err error)
	// Allow says yes: the player may have the entry and their hero gets it.
	Allow(ctx context.Context, campaignID, userID string, requestID int64) (any, error)
	// Suggest closes the pick with a note asking for another.
	Suggest(ctx context.Context, campaignID, userID string, requestID int64, message string) error
}

// HeroRequestAPIHandler serves the waiting hero picks to the Foundry module's
// GM client. Only the campaign owner or a co-DM may call it, as on the site.
type HeroRequestAPIHandler struct {
	svc         HeroRequestAPIService
	campaignSvc campaigns.CampaignService
}

// NewHeroRequestAPIHandler creates the handler.
func NewHeroRequestAPIHandler(svc HeroRequestAPIService, campaignSvc campaigns.CampaignService) *HeroRequestAPIHandler {
	return &HeroRequestAPIHandler{svc: svc, campaignSvc: campaignSvc}
}

// WithHeroRequests mounts the waiting hero pick endpoints.
func WithHeroRequests(h *HeroRequestAPIHandler) func(*APIHandler) {
	return func(api *APIHandler) { api.heroRequests = h }
}

func heroRequestID(c *echo.Context) (int64, error) {
	id, err := strconv.ParseInt(c.Param("requestID"), 10, 64)
	if err != nil || id <= 0 {
		return 0, apperror.NewBadRequest("invalid request id")
	}
	return id, nil
}

// Waiting lists the waiting picks.
// GET /api/v1/campaigns/:id/hero-requests
// Response: {"data": [{"id", "playerName", "entryName", "entityName", "fieldLabel", …}], "total": N}
func (h *HeroRequestAPIHandler) Waiting(c *echo.Context) error {
	uid, err := directorOfKey(c, h.campaignSvc)
	if err != nil {
		return err
	}
	items, total, err := h.svc.Waiting(c.Request().Context(), c.Param("id"), uid)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"data": items, "total": total})
}

// Allow says yes to one pick; 409 when it was already answered.
// POST /api/v1/campaigns/:id/hero-requests/:requestID/allow
// Response: {"heroUpdated": bool}
func (h *HeroRequestAPIHandler) Allow(c *echo.Context) error {
	uid, err := directorOfKey(c, h.campaignSvc)
	if err != nil {
		return err
	}
	id, err := heroRequestID(c)
	if err != nil {
		return err
	}
	out, err := h.svc.Allow(c.Request().Context(), c.Param("id"), uid, id)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// Suggest asks the player for another pick; 409 when it was already answered.
// POST /api/v1/campaigns/:id/hero-requests/:requestID/suggest
// Body: {"message"?: "..."}
func (h *HeroRequestAPIHandler) Suggest(c *echo.Context) error {
	uid, err := directorOfKey(c, h.campaignSvc)
	if err != nil {
		return err
	}
	id, err := heroRequestID(c)
	if err != nil {
		return err
	}
	var in struct {
		Message string `json:"message"`
	}
	if err := c.Bind(&in); err != nil {
		return apperror.NewBadRequest("send the note as JSON")
	}
	if err := h.svc.Suggest(c.Request().Context(), c.Param("id"), uid, id, in.Message); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}
