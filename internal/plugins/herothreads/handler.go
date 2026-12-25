// The browser HTTP surface. Handlers bind, call the service and shape the
// response; the service owns every rule.
package herothreads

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

// Handler serves the hero thread routes.
type Handler struct{ svc Service }

// NewHandler builds the handler.
func NewHandler(svc Service) *Handler { return &Handler{svc: svc} }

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

// change runs one write on the thread in the path. T is the request's body.
func change[T any](fn func(c *echo.Context, campaign string, v Viewer, id int64, in T) error) echo.HandlerFunc {
	return func(c *echo.Context) error {
		cid, v, err := viewerFrom(c)
		if err != nil {
			return err
		}
		id, err := strconv.ParseInt(c.Param("tid"), 10, 64)
		if err != nil || id <= 0 {
			return notFound()
		}
		var in T
		if _, none := any(in).(struct{}); !none {
			if err := bind(c, &in); err != nil {
				return err
			}
		}
		if err := fn(c, cid, v, id, in); err != nil {
			return err
		}
		return c.NoContent(http.StatusNoContent)
	}
}

// add writes a new thread on the hero in the path.
func (h *Handler) add(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	var in ThreadInput
	if err := bind(c, &in); err != nil {
		return err
	}
	if _, err := h.svc.Add(c.Request().Context(), cid, c.Param("eid"), v, in); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

func (h *Handler) findPages(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	list, err := h.svc.FindPages(c.Request().Context(), cid, c.Param("eid"), c.QueryParam("q"), v)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"data": list})
}

// onPage redraws the page block after a change.
func (h *Handler) onPage(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	mine, dm, ok, err := h.svc.OnPage(c.Request().Context(), cid, c.Param("eid"), v)
	if err != nil {
		return err
	}
	if !ok {
		return notFound()
	}
	return middleware.Render(c, http.StatusOK, PageBlock(mine, dm))
}
