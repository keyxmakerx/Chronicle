package dmscreen

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// maxLevelUpBody caps a start request. The extras' text is the bulk: twelve
// descriptions of 2000 characters at four bytes each is 96 KB, JSON escaping
// can double that, so 256 KB leaves room for names and the heroes.
const maxLevelUpBody = 256 << 10

// StartLevelUp handles POST /campaigns/:id/dm-screen/level-ups. The panel
// redraws on the dms-refresh trigger, so nothing is swapped in by this reply.
func (h *Handler) StartLevelUp(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	var in StartLevelUpInput
	if err := decodeLimited(c, &in, maxLevelUpBody); err != nil {
		return err
	}
	if _, err := h.svc.StartLevelUp(c.Request().Context(), cc.Campaign.ID, viewerOf(c, cc), in); err != nil {
		return err
	}
	return refreshReply(c)
}

// WithdrawLevelUp handles POST /campaigns/:id/dm-screen/level-ups/:lid/withdraw.
func (h *Handler) WithdrawLevelUp(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	if err := h.svc.WithdrawLevelUp(c.Request().Context(), cc.Campaign.ID, viewerOf(c, cc), c.Param("lid")); err != nil {
		return err
	}
	return refreshReply(c)
}

func refreshReply(c *echo.Context) error {
	c.Response().Header().Set("HX-Trigger", "dms-refresh")
	c.Response().Header().Set("HX-Reswap", "none")
	return c.NoContent(http.StatusNoContent)
}

// AllowLevelUp handles POST /campaigns/:id/dm-screen/level-ups/:lid/allow.
func (h *Handler) AllowLevelUp(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	if err := h.svc.AllowLevelUp(c.Request().Context(), cc.Campaign.ID, viewerOf(c, cc), c.Param("lid")); err != nil {
		return err
	}
	return refreshReply(c)
}

// changeLevelUpBody is the Director's note.
type changeLevelUpBody struct {
	Note string `json:"note"`
}

// ChangeLevelUp handles POST /campaigns/:id/dm-screen/level-ups/:lid/change.
func (h *Handler) ChangeLevelUp(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	var in changeLevelUpBody
	if err := decodeLimited(c, &in, maxReviewBody); err != nil {
		return err
	}
	if err := h.svc.ChangeLevelUp(c.Request().Context(), cc.Campaign.ID, viewerOf(c, cc), c.Param("lid"), in.Note); err != nil {
		return err
	}
	return refreshReply(c)
}
