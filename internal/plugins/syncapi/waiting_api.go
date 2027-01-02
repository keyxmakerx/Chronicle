package syncapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// WaitingProvider serves "Waiting for you" to the Foundry module. The provider
// checks again that userID runs the campaign: this list names every hero.
type WaitingProvider interface {
	Lines(ctx context.Context, campaignID, userID string) (any, error)
	Hide(ctx context.Context, campaignID, userID, key string) error
	Remind(ctx context.Context, campaignID, userID, key string) error
	PutBackPreview(ctx context.Context, campaignID, userID, entityID string, row int64) (any, error)
	PutBack(ctx context.Context, campaignID, userID, entityID string, row int64) error
}

// SetWaiting wires the list; without it the routes answer 404.
func (h *APIHandler) SetWaiting(p WaitingProvider) { h.waiting = p }

// waitingCaller lets in only a key, or a signed-in person, with the Director's
// view. Nobody else learns whether anything waits.
func (h *APIHandler) waitingCaller(c *echo.Context) (string, error) {
	if h.waiting == nil {
		return "", apperror.NewNotFound("this Chronicle has no waiting list")
	}
	key := GetAPIKey(c)
	if key == nil {
		return "", apperror.NewUnauthorized("authentication required")
	}
	if h.resolveRole(c) < int(campaigns.RoleOwner) {
		return "", apperror.NewForbidden("this list is for the people running this campaign")
	}
	return key.UserID, nil
}

// GetWaiting handles GET /api/v1/campaigns/:id/waiting.
func (h *APIHandler) GetWaiting(c *echo.Context) error {
	userID, err := h.waitingCaller(c)
	if err != nil {
		return err
	}
	lines, err := h.waiting.Lines(c.Request().Context(), c.Param("id"), userID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, lines)
}

func (h *APIHandler) onWaitingLine(c *echo.Context, fn func(ctx context.Context, campaignID, userID, key string) error) error {
	var in struct {
		Key string `json:"key"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(c.Response(), c.Request().Body, 1024)).Decode(&in); err != nil || in.Key == "" || len(in.Key) > 120 {
		return apperror.NewBadRequest("which line is missing")
	}
	userID, err := h.waitingCaller(c)
	if err != nil {
		return err
	}
	if err := fn(c.Request().Context(), c.Param("id"), userID, in.Key); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// HideWaiting handles POST /api/v1/campaigns/:id/waiting/hide, "Not now".
func (h *APIHandler) HideWaiting(c *echo.Context) error {
	return h.onWaitingLine(c, func(ctx context.Context, cid, uid, key string) error { return h.waiting.Hide(ctx, cid, uid, key) })
}

// RemindWaiting handles POST /api/v1/campaigns/:id/waiting/remind.
func (h *APIHandler) RemindWaiting(c *echo.Context) error {
	return h.onWaitingLine(c, func(ctx context.Context, cid, uid, key string) error { return h.waiting.Remind(ctx, cid, uid, key) })
}

func (h *APIHandler) waitingRow(c *echo.Context) (userID string, row int64, err error) {
	if userID, err = h.waitingCaller(c); err != nil {
		return "", 0, err
	}
	if row, err = strconv.ParseInt(c.Param("row"), 10, 64); err != nil || row <= 0 {
		return "", 0, apperror.NewBadRequest("which change is missing")
	}
	return userID, row, nil
}

// PreviewWaitingPutBack handles GET
// /api/v1/campaigns/:id/waiting/put-back/:entityID/:row: what a put-back would
// write, so the module can show it first.
func (h *APIHandler) PreviewWaitingPutBack(c *echo.Context) error {
	userID, row, err := h.waitingRow(c)
	if err != nil {
		return err
	}
	view, err := h.waiting.PutBackPreview(c.Request().Context(), c.Param("id"), userID, c.Param("entityID"), row)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, view)
}

// WaitingPutBack handles POST to the same path.
func (h *APIHandler) WaitingPutBack(c *echo.Context) error {
	userID, row, err := h.waitingRow(c)
	if err != nil {
		return err
	}
	if err := h.waiting.PutBack(c.Request().Context(), c.Param("id"), userID, c.Param("entityID"), row); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}
