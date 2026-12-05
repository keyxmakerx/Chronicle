package campaigns

import (
	"encoding/json"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// maxPlayerGroupBody caps a group request: a name and a list of user ids is
// well under a kilobyte per member.
const maxPlayerGroupBody = 64 << 10

func (h *Handler) playerGroupsReady() error {
	if h.playerGroups == nil {
		return apperror.NewInternalMessage("player groups are not available right now", nil)
	}
	return nil
}

func decodePlayerGroupBody(c *echo.Context, dst any) error {
	body := http.MaxBytesReader(c.Response(), c.Request().Body, maxPlayerGroupBody)
	if err := json.NewDecoder(body).Decode(dst); err != nil {
		return apperror.NewBadRequest("invalid JSON body")
	}
	return nil
}

// ListPlayerGroupsAPI handles GET /campaigns/:id/player-groups.
func (h *Handler) ListPlayerGroupsAPI(c *echo.Context) error {
	cc := GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	if err := h.playerGroupsReady(); err != nil {
		return err
	}
	groups, err := h.playerGroups.List(c.Request().Context(), cc.Campaign.ID, cc.CanAuthorDmOnly())
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"groups": groups})
}

// CreatePlayerGroupAPI handles POST /campaigns/:id/player-groups.
func (h *Handler) CreatePlayerGroupAPI(c *echo.Context) error {
	cc := GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	if err := h.playerGroupsReady(); err != nil {
		return err
	}
	var in CreatePlayerGroupInput
	if err := decodePlayerGroupBody(c, &in); err != nil {
		return err
	}
	g, err := h.playerGroups.Create(c.Request().Context(), cc.Campaign.ID, cc.CanAuthorDmOnly(), in)
	if err != nil {
		return err
	}
	h.logAudit(c, cc.Campaign.ID, "player_group.created", map[string]any{"group_id": g.ID, "group_name": g.Name})
	return c.JSON(http.StatusCreated, g)
}

// UpdatePlayerGroupAPI handles PUT /campaigns/:id/player-groups/:gid. It is a
// partial update: only the keys the body carries change.
func (h *Handler) UpdatePlayerGroupAPI(c *echo.Context) error {
	cc := GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	if err := h.playerGroupsReady(); err != nil {
		return err
	}
	var in UpdatePlayerGroupInput
	if err := decodePlayerGroupBody(c, &in); err != nil {
		return err
	}
	g, err := h.playerGroups.Update(c.Request().Context(), cc.Campaign.ID, cc.CanAuthorDmOnly(), c.Param("gid"), in)
	if err != nil {
		return err
	}
	h.logAudit(c, cc.Campaign.ID, "player_group.updated", map[string]any{"group_id": g.ID, "group_name": g.Name})
	return c.JSON(http.StatusOK, g)
}

// DeletePlayerGroupAPI handles DELETE /campaigns/:id/player-groups/:gid.
func (h *Handler) DeletePlayerGroupAPI(c *echo.Context) error {
	cc := GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	if err := h.playerGroupsReady(); err != nil {
		return err
	}
	gid := c.Param("gid")
	if err := h.playerGroups.Delete(c.Request().Context(), cc.Campaign.ID, cc.CanAuthorDmOnly(), gid); err != nil {
		return err
	}
	h.logAudit(c, cc.Campaign.ID, "player_group.deleted", map[string]any{"group_id": gid})
	return c.NoContent(http.StatusNoContent)
}
