package syncapi

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// What a call does to an evening.
const (
	EveningRead        = "read"
	EveningSave        = "save"
	EveningAnswer      = "answer"
	EveningEnd         = "end"
	EveningKeepPlaying = "keep-playing"
)

// maxEveningBody bounds a change to an evening.
const maxEveningBody = 32 << 10

// EveningSyncService ends a game night from Foundry, implemented in
// internal/app over the sessions service, whose rules decide everything.
// Bodies and answers are that service's own, passed through unread.
type EveningSyncService interface {
	Tonight(ctx context.Context, campaignID string, v BoardViewer) (any, error)
	Evening(ctx context.Context, campaignID, sessionID, do string, v BoardViewer, body json.RawMessage) (any, error)
}

// EveningAPIHandler lets the Director end the night from Foundry. Only the
// owner's or a co-DM's key may call it, always as the key's own user.
type EveningAPIHandler struct {
	svc         EveningSyncService
	campaignSvc campaigns.CampaignService
	addonSlug   string
}

// NewEveningAPIHandler creates the handler; addonSlug is Game nights'.
func NewEveningAPIHandler(svc EveningSyncService, campaignSvc campaigns.CampaignService, addonSlug string) *EveningAPIHandler {
	return &EveningAPIHandler{svc: svc, campaignSvc: campaignSvc, addonSlug: addonSlug}
}

// WithEvening mounts the evening endpoints.
func WithEvening(h *EveningAPIHandler) func(*APIHandler) {
	return func(api *APIHandler) { api.evening = h }
}

func (h *EveningAPIHandler) viewer(c *echo.Context) (BoardViewer, error) {
	user, err := directorKeyUser(c, h.campaignSvc, "game nights")
	if err != nil {
		return BoardViewer{}, err
	}
	return memberViewer(c.Request().Context(), h.campaignSvc, c.Param("id"), user)
}

// Tonight is the night under way, {"evening": null} when there is none.
// GET /api/v1/campaigns/:id/evening
func (h *EveningAPIHandler) Tonight(c *echo.Context) error {
	v, err := h.viewer(c)
	if err != nil {
		return err
	}
	out, err := h.svc.Tonight(c.Request().Context(), c.Param("id"), v)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// Call reads or changes one night. Every body names its night's "date", and
// a read takes it as ?date=.
func (h *EveningAPIHandler) Call(do string) echo.HandlerFunc {
	return func(c *echo.Context) error {
		v, err := h.viewer(c)
		if err != nil {
			return err
		}
		var body json.RawMessage
		if do == EveningRead {
			body, err = json.Marshal(map[string]string{"date": c.QueryParam("date")})
		} else {
			c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, maxEveningBody)
			err = json.NewDecoder(c.Request().Body).Decode(&body)
		}
		if err != nil {
			return apperror.NewBadRequest("invalid request body")
		}
		out, err := h.svc.Evening(c.Request().Context(), c.Param("id"), c.Param("sessionID"), do, v, body)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, out)
	}
}
