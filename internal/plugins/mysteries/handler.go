// The browser HTTP surface. Handlers bind, call the service and shape the
// response; the service owns every rule.
package mysteries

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

// Handler serves the mysteries routes.
type Handler struct {
	svc       Service
	placement campaigns.BlockPlacementChecker
}

// NewHandler builds the handler. placement tells the players' block whether
// the owner placed it on a page a guest may open; nil means only the Guests
// home.
func NewHandler(svc Service, placement campaigns.BlockPlacementChecker) *Handler {
	return &Handler{svc: svc, placement: placement}
}

// ViewerOf is the viewer a campaign context stands for.
func ViewerOf(cc *campaigns.CampaignContext, userID string) Viewer {
	return Viewer{UserID: userID, Role: cc.VisibilityRole(), Director: cc.CanAuthorDmOnly()}
}

func viewerFrom(c *echo.Context) (string, Viewer, error) {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return "", Viewer{}, apperror.NewMissingContext()
	}
	return cc.Campaign.ID, ViewerOf(cc, auth.GetUserID(c)), nil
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

// req is one Director's request, unpacked.
type req struct {
	c        *echo.Context
	campaign string
	v        Viewer
	id       int64 // the :mid, :aid or :wid in the path, 0 without one
}

// made is what adding something answers, so the card can open it.
type made struct {
	ID int64 `json:"id"`
}

// act runs one write. in is nil for a write with no body. A write that made
// something answers its id, any other 204.
func act(in func() any, fn func(r req, in any) (int64, error)) echo.HandlerFunc {
	return func(c *echo.Context) error {
		cid, v, err := viewerFrom(c)
		if err != nil {
			return err
		}
		r := req{c: c, campaign: cid, v: v}
		for _, name := range []string{"mid", "aid", "wid"} {
			if p := c.Param(name); p != "" {
				if r.id, err = strconv.ParseInt(p, 10, 64); err != nil || r.id <= 0 {
					return notFound()
				}
			}
		}
		var body any
		if in != nil {
			body = in()
			if err := bind(c, body); err != nil {
				return err
			}
		}
		id, err := fn(r, body)
		if err != nil {
			return err
		}
		if id != 0 {
			return c.JSON(http.StatusCreated, made{ID: id})
		}
		return c.NoContent(http.StatusNoContent)
	}
}

func (h *Handler) findPages(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	id, err := strconv.ParseInt(c.Param("aid"), 10, 64)
	if err != nil {
		return notFound()
	}
	list, err := h.svc.FindPages(c.Request().Context(), cid, v, id, c.QueryParam("q"))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"data": list})
}

// onPage redraws the page block after a change.
// GET /campaigns/:id/mysteries/on/:eid
func (h *Handler) onPage(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	view, ok, err := h.svc.OnPage(c.Request().Context(), cid, c.Param("eid"), v)
	if err != nil {
		return err
	}
	if !ok {
		return notFound()
	}
	return middleware.Render(c, http.StatusOK, PageBlock(view))
}

// WorkedOut draws the players' "What we've worked out" block: only lines the
// Director showed, with a source page named only for a reader who can open it.
// A guest gets it only where the owner placed it.
// GET /campaigns/:id/worked-out
func (h *Handler) WorkedOut(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	ctx := c.Request().Context()
	uid := auth.GetUserID(c)
	if !campaigns.BlockVisibleTo(ctx, cc, h.placement, campaigns.BlockWorkedOut, c.QueryParam("on"), uid) {
		return c.HTML(http.StatusOK, "")
	}
	groups, ok, err := h.svc.ForPlayers(ctx, cc.Campaign.ID, ViewerOf(cc, uid))
	if err != nil || !ok {
		return c.HTML(http.StatusOK, "")
	}
	hint := ""
	if len(groups) == 0 {
		if !cc.CanAuthorDmOnly() || campaigns.ViewingAsPlayer(c, cc) {
			return c.HTML(http.StatusOK, "")
		}
		hint = "Nothing yet. Answers you mark found and show to players appear here."
	}
	return middleware.Render(c, http.StatusOK, workedOutBlock(groups, hint))
}
