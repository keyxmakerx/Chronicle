package syncapi

import (
	"context"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// LevelUpHoldAPIService is the level-up hold as the sync API needs it. The
// implementation lives behind internal/app so this plugin names no other
// plugin's types. Like the stash calls, each names the key holder and,
// optionally, the member it is made for; naming a member only narrows the
// key's power.
type LevelUpHoldAPIService interface {
	// Status is the hold standing on the hero now (held false when free).
	Status(ctx context.Context, campaignID, keyUserID, actingUserID, entityID string) (LevelUpHoldState, error)
	// Hold takes the hold, or renews the caller's own. A hold someone else
	// has is a conflict; takeover is honoured only for a Director.
	Hold(ctx context.Context, campaignID, keyUserID, actingUserID, entityID, side string, takeover bool) (LevelUpHoldState, error)
	// Release ends the hold; only its holder or a Director may.
	Release(ctx context.Context, campaignID, keyUserID, actingUserID, entityID string) error
}

// LevelUpHoldState is the wire shape of one hero's hold.
type LevelUpHoldState struct {
	Held       bool   `json:"held"`
	Side       string `json:"side,omitempty"`
	UserID     string `json:"userId,omitempty"`
	ExpiresAt  string `json:"expiresAt,omitempty"`
	Mine       bool   `json:"mine"`
	TTLSeconds int    `json:"ttlSeconds"`
}

// LevelUpGuard says which keys of a write the other side holds back while a
// hero is being levelled up.
type LevelUpGuard interface {
	GuardKeys(ctx context.Context, e *entities.Entity, writerSide string, patch map[string]any) (map[string]string, error)
}

// SetLevelUpGuard wires the guard on the fields route; unset, no write is held.
func (h *APIHandler) SetLevelUpGuard(g LevelUpGuard) { h.levelUpGuard = g }

// SetLevelUpHold wires the hold. Unwired, its routes answer 404.
func (h *APIHandler) SetLevelUpHold(s LevelUpHoldAPIService) { h.levelUpHold = s }

type levelUpHoldBody struct {
	ActingUserID string `json:"actingUserId"`
	Side         string `json:"side"`
	Takeover     bool   `json:"takeover"`
}

// GetLevelUpHold says who, if anyone, is levelling the hero up.
// GET /api/v1/campaigns/:id/entities/:entityID/levelup-hold?actingUserId=
func (h *APIHandler) GetLevelUpHold(c *echo.Context) error {
	if h.levelUpHold == nil {
		return apperror.NewNotFound("level-up hold")
	}
	uid, err := keyUser(c)
	if err != nil {
		return err
	}
	st, err := h.levelUpHold.Status(c.Request().Context(), c.Param("id"), uid, c.QueryParam("actingUserId"), c.Param("entityID"))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, st)
}

// TakeLevelUpHold takes the hold. POST, and PUT to renew it (the renewal is a
// separate route so a heartbeat every 30 seconds stays out of the history).
// POST|PUT /api/v1/campaigns/:id/entities/:entityID/levelup-hold
// Body: {"actingUserId"?, "side": "chronicle"|"foundry", "takeover"?}
func (h *APIHandler) TakeLevelUpHold(c *echo.Context) error {
	if h.levelUpHold == nil {
		return apperror.NewNotFound("level-up hold")
	}
	uid, err := keyUser(c)
	if err != nil {
		return err
	}
	var body levelUpHoldBody
	if err := decodeOptional(c, &body); err != nil {
		return err
	}
	st, err := h.levelUpHold.Hold(c.Request().Context(), c.Param("id"), uid, body.ActingUserID, c.Param("entityID"), body.Side, body.Takeover)
	if err != nil {
		return err
	}
	noteSyncActor(c, body.ActingUserID)
	return c.JSON(http.StatusOK, st)
}

// ReleaseLevelUpHold ends the hold.
// DELETE /api/v1/campaigns/:id/entities/:entityID/levelup-hold
// Body: {"actingUserId"?}
func (h *APIHandler) ReleaseLevelUpHold(c *echo.Context) error {
	if h.levelUpHold == nil {
		return apperror.NewNotFound("level-up hold")
	}
	uid, err := keyUser(c)
	if err != nil {
		return err
	}
	var body levelUpHoldBody
	if err := decodeOptional(c, &body); err != nil {
		return err
	}
	if err := h.levelUpHold.Release(c.Request().Context(), c.Param("id"), uid, body.ActingUserID, c.Param("entityID")); err != nil {
		return err
	}
	noteSyncActor(c, body.ActingUserID)
	return c.NoContent(http.StatusNoContent)
}
