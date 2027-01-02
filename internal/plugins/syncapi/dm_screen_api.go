package syncapi

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// DMScreenProvider serves the DM Screen to the Foundry module. It returns
// the screen as an opaque JSON-ready value so this plugin need not import
// the dmscreen plugin; the adapter in internal/app passes the same View the
// site panel draws. The provider enforces who may see and change what.
type DMScreenProvider interface {
	Screen(ctx context.Context, campaignID, userID string, role int) (any, error)
	Reveal(ctx context.Context, entityID, campaignID, userID string, role int) (string, error)
	SetDowntime(ctx context.Context, campaignID, userID string, role int, open bool) (any, error)
	// Respite is the preview of what a respite will change, TakeRespite
	// takes it and UndoRespite puts back the numbers it wrote.
	Respite(ctx context.Context, campaignID, userID string, role int) (any, error)
	TakeRespite(ctx context.Context, campaignID, userID string, role int, in DMScreenRespite) (any, error)
	UndoRespite(ctx context.Context, campaignID, userID string, role int, undo []DMScreenRespiteUndo) (any, error)
	// Hands lists the raised hands; SetHand is one the module saw go up or
	// come down in Foundry, with goAhead when the Director answered it there.
	Hands(ctx context.Context, campaignID, userID string, role int) (any, error)
	SetHand(ctx context.Context, campaignID, userID string, role int, playerID string, up, goAhead bool) error
}

// DMScreenRespite is the Director's press: the heroes left out and whether
// the calendar moves on.
type DMScreenRespite struct {
	Leave    []string `json:"leave"`
	MoveDate bool     `json:"moveDate"`
}

// DMScreenRespiteUndo is one hero's numbers before and after, as TakeRespite
// answered them.
type DMScreenRespiteUndo struct {
	Hero   string         `json:"hero"`
	Before map[string]int `json:"before"`
	After  map[string]int `json:"after"`
}

// maxDMScreenRespiteBody bounds a respite or undo request, as the site's own
// routes do.
const maxDMScreenRespiteBody = 64 << 10

// SetDMScreen wires the DM Screen. Until it is set the routes answer 404,
// which the module reads as "this Chronicle has no DM Screen".
func (h *APIHandler) SetDMScreen(p DMScreenProvider) {
	h.dmScreen = p
}

func (h *APIHandler) dmScreenCaller(c *echo.Context) (userID string, role int, err error) {
	if h.dmScreen == nil {
		return "", 0, apperror.NewNotFound("this Chronicle has no DM Screen")
	}
	key := GetAPIKey(c)
	if key == nil {
		return "", 0, apperror.NewUnauthorized("authentication required")
	}
	return key.UserID, h.resolveRole(c), nil
}

// GetDMScreen handles GET /api/v1/campaigns/:id/dm-screen.
func (h *APIHandler) GetDMScreen(c *echo.Context) error {
	userID, role, err := h.dmScreenCaller(c)
	if err != nil {
		return err
	}
	view, err := h.dmScreen.Screen(c.Request().Context(), c.Param("id"), userID, role)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, view)
}

// RevealDMScreenCharacter handles POST
// /api/v1/campaigns/:id/dm-screen/reveal/:entityID: it makes one hidden
// character from the screen's list visible to players.
func (h *APIHandler) RevealDMScreenCharacter(c *echo.Context) error {
	userID, role, err := h.dmScreenCaller(c)
	if err != nil {
		return err
	}
	entityID := c.Param("entityID")
	name, err := h.dmScreen.Reveal(c.Request().Context(), entityID, c.Param("id"), userID, role)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"id": entityID, "name": name, "revealed": true})
}

type dmScreenDowntimeRequest struct {
	Open *bool `json:"open"`
}

// maxDMScreenHandBody bounds a raised hand's request; it holds two booleans.
const maxDMScreenHandBody = 256

// SetDMScreenDowntime handles POST /api/v1/campaigns/:id/dm-screen/downtime.
// The body must say {"open": true|false}; a missing field is refused rather
// than read as "close".
func (h *APIHandler) SetDMScreenDowntime(c *echo.Context) error {
	userID, role, err := h.dmScreenCaller(c)
	if err != nil {
		return err
	}
	var req dmScreenDowntimeRequest
	if err := c.Bind(&req); err != nil || req.Open == nil {
		return apperror.NewBadRequest(`body must be {"open": true} or {"open": false}`)
	}
	res, err := h.dmScreen.SetDowntime(c.Request().Context(), c.Param("id"), userID, role, *req.Open)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, res)
}

// GetDMScreenRespite handles GET /api/v1/campaigns/:id/dm-screen/respite: what
// a respite will change for each hero, before anything changes.
func (h *APIHandler) GetDMScreenRespite(c *echo.Context) error {
	userID, role, err := h.dmScreenCaller(c)
	if err != nil {
		return err
	}
	view, err := h.dmScreen.Respite(c.Request().Context(), c.Param("id"), userID, role)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, view)
}

// TakeDMScreenRespite handles POST /api/v1/campaigns/:id/dm-screen/respite.
func (h *APIHandler) TakeDMScreenRespite(c *echo.Context) error {
	userID, role, err := h.dmScreenCaller(c)
	if err != nil {
		return err
	}
	var in DMScreenRespite
	if err := json.NewDecoder(http.MaxBytesReader(c.Response(), c.Request().Body, maxDMScreenRespiteBody)).Decode(&in); err != nil {
		return apperror.NewBadRequest("invalid JSON body")
	}
	res, err := h.dmScreen.TakeRespite(c.Request().Context(), c.Param("id"), userID, role, in)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, res)
}

// UndoDMScreenRespite handles POST
// /api/v1/campaigns/:id/dm-screen/respite/undo with the undo list
// TakeDMScreenRespite answered.
func (h *APIHandler) UndoDMScreenRespite(c *echo.Context) error {
	userID, role, err := h.dmScreenCaller(c)
	if err != nil {
		return err
	}
	var in struct {
		Undo []DMScreenRespiteUndo `json:"undo"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(c.Response(), c.Request().Body, maxDMScreenRespiteBody)).Decode(&in); err != nil {
		return apperror.NewBadRequest("invalid JSON body")
	}
	res, err := h.dmScreen.UndoRespite(c.Request().Context(), c.Param("id"), userID, role, in.Undo)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, res)
}

// GetDMScreenHands handles GET /api/v1/campaigns/:id/dm-screen/hands.
func (h *APIHandler) GetDMScreenHands(c *echo.Context) error {
	userID, role, err := h.dmScreenCaller(c)
	if err != nil {
		return err
	}
	list, err := h.dmScreen.Hands(c.Request().Context(), c.Param("id"), userID, role)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, list)
}

// SetDMScreenHand handles PUT /api/v1/campaigns/:id/dm-screen/hands/:userID
// with {"up": true|false, "go": true|false}. Saying what is already so changes
// nothing and tells nobody, so the two sides can repeat each other safely.
func (h *APIHandler) SetDMScreenHand(c *echo.Context) error {
	userID, role, err := h.dmScreenCaller(c)
	if err != nil {
		return err
	}
	var in struct {
		Up *bool `json:"up"`
		Go bool  `json:"go"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(c.Response(), c.Request().Body, maxDMScreenHandBody)).Decode(&in); err != nil || in.Up == nil {
		return apperror.NewBadRequest(`body must say {"up": true} or {"up": false}`)
	}
	if err := h.dmScreen.SetHand(c.Request().Context(), c.Param("id"), userID, role, c.Param("userID"), *in.Up, in.Go); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}
