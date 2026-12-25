// The browser HTTP surface. Handlers bind, call the service and shape the
// response; the service owns every rule.
package worldturn

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// Handler serves the world turn routes.
type Handler struct {
	svc       Service
	placement campaigns.BlockPlacementChecker
}

// NewHandler builds the handler. placement tells the home block whether the
// owner placed it on a page a guest may open; nil means only the Guests home.
func NewHandler(svc Service, placement campaigns.BlockPlacementChecker) *Handler {
	return &Handler{svc: svc, placement: placement}
}

func viewerFrom(c *echo.Context) (string, Viewer, error) {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return "", Viewer{}, apperror.NewMissingContext()
	}
	return cc.Campaign.ID, Viewer{UserID: auth.GetUserID(c), Role: cc.VisibilityRole(), Director: cc.CanAuthorDmOnly()}, nil
}

func bind(c *echo.Context, dst any) error {
	raw, err := io.ReadAll(io.LimitReader(c.Request().Body, MaxBodyBytes+1))
	if err != nil || len(raw) == 0 || len(raw) > MaxBodyBytes {
		return apperror.NewBadRequest("request body is missing or too large")
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return apperror.NewBadRequest("request body is not valid JSON")
	}
	return nil
}

func number(c *echo.Context, name string) (int64, error) {
	id, err := strconv.ParseInt(c.Param(name), 10, 64)
	if err != nil || id <= 0 {
		return 0, apperror.NewNotFound("not found")
	}
	return id, nil
}

// act runs one write with its bound body and answers 204.
func act[T any](fn func(c *echo.Context, campaignID string, v Viewer, in T) error) echo.HandlerFunc {
	return func(c *echo.Context) error {
		cid, v, err := viewerFrom(c)
		if err != nil {
			return err
		}
		var in T
		if err := bind(c, &in); err != nil {
			return err
		}
		if err := fn(c, cid, v, in); err != nil {
			return err
		}
		return c.NoContent(http.StatusNoContent)
	}
}

// drop runs one write that has no body and answers 204.
func drop(fn func(c *echo.Context, campaignID string, v Viewer) error) echo.HandlerFunc {
	return func(c *echo.Context) error {
		cid, v, err := viewerFrom(c)
		if err != nil {
			return err
		}
		if err := fn(c, cid, v); err != nil {
			return err
		}
		return c.NoContent(http.StatusNoContent)
	}
}

// settled is Keep's and Undo's answer: the factions whose clock could not be
// changed, empty when all went through.
type settled struct {
	Missed []string `json:"missed"`
}

func (h *Handler) keep(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	id, err := number(c, "tid")
	if err != nil {
		return err
	}
	var in struct {
		Steps []StepInput `json:"steps"`
	}
	if err := bind(c, &in); err != nil {
		return err
	}
	missed, err := h.svc.Keep(c.Request().Context(), cid, v, id, in.Steps)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, settled{Missed: append([]string{}, missed...)})
}

func (h *Handler) undo(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	id, err := number(c, "tid")
	if err != nil {
		return err
	}
	missed, err := h.svc.Undo(c.Request().Context(), cid, v, id)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, settled{Missed: append([]string{}, missed...)})
}

func (h *Handler) findPages(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	list, err := h.svc.FindPages(c.Request().Context(), cid, c.QueryParam("q"), v)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"data": list})
}

// NewsBlock draws the home's "While you were away" block: posted lines only,
// the same for every reader. A guest gets it only where the owner placed it.
// GET /campaigns/:id/while-away
func (h *Handler) NewsBlock(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	ctx := c.Request().Context()
	if !campaigns.BlockVisibleTo(ctx, cc, h.placement, campaigns.BlockWhileAway, c.QueryParam("on"), auth.GetUserID(c)) {
		return c.HTML(http.StatusOK, "")
	}
	list, older, ok, err := h.svc.NewsForPlayers(ctx, cc.Campaign.ID)
	if err != nil || !ok {
		return c.HTML(http.StatusOK, "")
	}
	hint := ""
	if len(list) == 0 {
		if !cc.CanAuthorDmOnly() || campaigns.ViewingAsPlayer(c, cc) {
			return c.HTML(http.StatusOK, "")
		}
		hint = "No news yet. Lines you write for players in a world turn appear here."
	}
	return middleware.Render(c, http.StatusOK, newsBlock(list, older, hint))
}
