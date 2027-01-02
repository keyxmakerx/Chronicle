package dmscreen

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// maxHandBody bounds a raised hand's request; it holds two booleans.
const maxHandBody = 256

// HandsHandler serves the raised hands.
type HandsHandler struct{ hands *Hands }

// NewHandsHandler returns a handler over hands.
func NewHandsHandler(hands *Hands) *HandsHandler { return &HandsHandler{hands: hands} }

// handInput is a PUT body: up for a player's own hand, go for the Director's
// answer.
type handInput struct {
	Up bool `json:"up"`
	Go bool `json:"go"`
}

func bindHand(c *echo.Context) (handInput, error) {
	var in handInput
	raw, err := io.ReadAll(io.LimitReader(c.Request().Body, maxHandBody+1))
	if err != nil || len(raw) > maxHandBody || json.Unmarshal(raw, &in) != nil {
		return in, apperror.NewBadRequest("say whether the hand is up")
	}
	return in, nil
}

// List handles GET /campaigns/:id/dm-screen/hands.
func (h *HandsHandler) List(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	list, err := h.hands.List(c.Request().Context(), cc.Campaign.ID, viewerOf(c, cc))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"hands": list})
}

// Answer handles PUT /campaigns/:id/dm-screen/hands/:uid: the Director lowers
// a hand, with go to tell its player to go ahead.
func (h *HandsHandler) Answer(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	in, err := bindHand(c)
	if err != nil {
		return err
	}
	if err := h.hands.Set(c.Request().Context(), cc.Campaign.ID, viewerOf(c, cc), c.Param("uid"), false, in.Go); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// Mine handles GET /campaigns/:id/player-screen/hand.
func (h *HandsHandler) Mine(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	return c.JSON(http.StatusOK, map[string]bool{"up": h.hands.Mine(cc.Campaign.ID, playerViewerOf(c, cc))})
}

// SetMine handles PUT /campaigns/:id/player-screen/hand. It moves the
// caller's own hand; no route takes another player's id from a player.
func (h *HandsHandler) SetMine(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	in, err := bindHand(c)
	if err != nil {
		return err
	}
	if err := h.hands.SetMine(c.Request().Context(), cc.Campaign.ID, playerViewerOf(c, cc), in.Up); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]bool{"up": in.Up})
}

// RegisterHandRoutes mounts the raised hands behind the same two gates as the
// screens: the Director's list and answers behind CanOpen, a player's own hand
// behind CanOpenPlayers.
func RegisterHandRoutes(e *echo.Echo, h *HandsHandler, campaignSvc campaigns.CampaignService, authSvc auth.AuthService) {
	cg := e.Group("/campaigns/:id",
		auth.RequireAuth(authSvc),
		campaigns.RequireCampaignAccess(campaignSvc),
	)
	open := campaigns.RequireCapability(CanOpen, dmOnlyMsg)
	cg.GET("/dm-screen/hands", h.List, open)
	cg.PUT("/dm-screen/hands/:uid", h.Answer, open)
	cg.GET("/player-screen/hand", h.Mine, requirePlayers)
	cg.PUT("/player-screen/hand", h.SetMine, requirePlayers)
}
