package dmscreen

import (
	"fmt"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// maxPicksBody caps a pick: at most a few asks of 40 names of 80 characters.
const maxPicksBody = 64 << 10

// ShowLevelUp handles GET /campaigns/:id/level-ups/:lid, the story page.
// "Back" and "Later" return to the hero's own page.
func (h *Handler) ShowLevelUp(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	st, err := h.svc.LevelUpStory(c.Request().Context(), cc.Campaign.ID, playerViewerOf(c, cc), c.Param("lid"))
	if err != nil {
		return err
	}
	back := fmt.Sprintf("/campaigns/%s/entities/%s", cc.Campaign.ID, st.HeroID)
	return middleware.Render(c, http.StatusOK, LevelUpStoryPage(cc.Campaign.ID, st, back))
}

// OpenLevelUp handles POST /campaigns/:id/level-ups/:lid/open: it takes (or
// renews) the hold and says whether the story can be edited here.
func (h *Handler) OpenLevelUp(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	o, err := h.svc.OpenLevelUp(c.Request().Context(), cc.Campaign.ID, playerViewerOf(c, cc), c.Param("lid"))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"held": o.Held, "heldSide": o.HeldSide})
}

// PickLevelUp handles POST /campaigns/:id/level-ups/:lid/picks.
func (h *Handler) PickLevelUp(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	var in LevelUpPicksInput
	if err := decodeLimited(c, &in, maxPicksBody); err != nil {
		return err
	}
	res, err := h.svc.PickLevelUp(c.Request().Context(), cc.Campaign.ID, playerViewerOf(c, cc), c.Param("lid"), in)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, res)
}

// LaterLevelUp handles POST /campaigns/:id/level-ups/:lid/later.
func (h *Handler) LaterLevelUp(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	if err := h.svc.LaterLevelUp(c.Request().Context(), cc.Campaign.ID, playerViewerOf(c, cc), c.Param("lid")); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// LevelUpCard handles GET /campaigns/:id/level-ups/card?hero=<id>, the away
// card the hero's page loads lazily. Anyone but the hero's own player, and a
// hero with no live level-up, gets an empty body so the slot disappears.
func (h *Handler) LevelUpCard(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	card, err := h.svc.LevelUpCard(c.Request().Context(), cc.Campaign.ID, playerViewerOf(c, cc), c.QueryParam("hero"))
	if err != nil {
		return err
	}
	if card == nil {
		return c.NoContent(http.StatusOK)
	}
	return middleware.Render(c, http.StatusOK, LevelUpAwayCard(cc.Campaign.ID, card))
}

// MyLevelUps handles GET /campaigns/:id/level-ups/mine: the viewer's own open
// level-ups, which a page that opened after one arrived asks for. Anyone with
// none, including the campaign's owner, gets an empty list.
func (h *Handler) MyLevelUps(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	rows, err := h.svc.MyLevelUps(c.Request().Context(), cc.Campaign.ID, playerViewerOf(c, cc))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"data": rows})
}
