// The browser HTTP surface for the Homebrew Workshop. Handlers bind, call the
// service and shape the response; the service owns every rule.
package homebrew

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// Handler serves the Workshop routes.
type Handler struct{ svc Service }

// NewHandler builds the handler.
func NewHandler(svc Service) *Handler { return &Handler{svc: svc} }

func viewerFrom(c *echo.Context) (string, Viewer, error) {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return "", Viewer{}, apperror.NewMissingContext()
	}
	return cc.Campaign.ID, Viewer{UserID: auth.GetUserID(c), Director: cc.CanAuthorDmOnly(), VisibilityRole: int(cc.VisibilityRole())}, nil
}

// bind reads a JSON body of at most MaxBodyBytes into dst.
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

// Page handles GET /campaigns/:id/homebrew: the Workshop itself. The
// catalog call is the service's Director check, so the page and its API
// keep everyone else out by the same rule.
func (h *Handler) Page(c *echo.Context) error {
	_, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	if _, err := h.svc.Catalog(v); err != nil {
		return err
	}
	return middleware.Render(c, http.StatusOK, WorkshopPage(campaigns.GetCampaignContext(c), middleware.GetCSRFToken(c)))
}

// Catalog handles GET /campaigns/:id/homebrew/catalog.
func (h *Handler) Catalog(c *echo.Context) error {
	_, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	out, err := h.svc.Catalog(v)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// Choices handles GET /campaigns/:id/homebrew/choices/:name.
func (h *Handler) Choices(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	out, err := h.svc.Choices(c.Request().Context(), cid, c.Param("name"), v)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"data": out})
}

// List handles GET /campaigns/:id/homebrew/recipes.
func (h *Handler) List(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	out, err := h.svc.List(c.Request().Context(), cid, v)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"data": out, "total": len(out)})
}

// Get handles GET /campaigns/:id/homebrew/recipes/:rid.
func (h *Handler) Get(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	out, err := h.svc.Get(c.Request().Context(), cid, c.Param("rid"), v)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// Placements handles GET /campaigns/:id/homebrew/recipes/:rid/placements.
func (h *Handler) Placements(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	out, err := h.svc.Placements(c.Request().Context(), cid, c.Param("rid"), v)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// Drawer handles GET /campaigns/:id/homebrew/drawer.
func (h *Handler) Drawer(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	out, err := h.svc.Drawer(c.Request().Context(), cid, v)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// Press handles POST /campaigns/:id/homebrew/press/:event[?button=name].
func (h *Handler) Press(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	out, err := h.svc.Press(c.Request().Context(), cid, c.Param("event"), c.QueryParam("button"), v)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// RunHeld handles POST /campaigns/:id/homebrew/runs/:run/run.
func (h *Handler) RunHeld(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	out, err := h.svc.RunHeld(c.Request().Context(), cid, c.Param("run"), v)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// Undo handles POST /campaigns/:id/homebrew/runs/:run/undo.
func (h *Handler) Undo(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	out, err := h.svc.Undo(c.Request().Context(), cid, c.Param("run"), v)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out.Body())
}

// SheetChanges handles GET /campaigns/:id/homebrew/sheet-changes?hero=<id>.
func (h *Handler) SheetChanges(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	out, err := h.svc.SheetChanges(c.Request().Context(), cid, c.QueryParam("hero"), v)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// Dismiss handles POST /campaigns/:id/homebrew/runs/:run/dismiss.
func (h *Handler) Dismiss(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	out, err := h.svc.Dismiss(c.Request().Context(), cid, c.Param("run"), v)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// Create handles POST /campaigns/:id/homebrew/recipes.
func (h *Handler) Create(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	var in RecipeInput
	if err := bind(c, &in); err != nil {
		return err
	}
	out, err := h.svc.Create(c.Request().Context(), cid, v, in)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, out)
}

// Update handles PUT /campaigns/:id/homebrew/recipes/:rid.
func (h *Handler) Update(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	var in RecipeInput
	if err := bind(c, &in); err != nil {
		return err
	}
	out, err := h.svc.Update(c.Request().Context(), cid, c.Param("rid"), v, in)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// SwitchOff handles POST /campaigns/:id/homebrew/recipes/:rid/off.
func (h *Handler) SwitchOff(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	var in struct {
		Version int `json:"version"`
	}
	if err := bind(c, &in); err != nil {
		return err
	}
	out, err := h.svc.SwitchOff(c.Request().Context(), cid, c.Param("rid"), v, in.Version)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// Delete handles DELETE /campaigns/:id/homebrew/recipes/:rid.
func (h *Handler) Delete(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	if err := h.svc.Delete(c.Request().Context(), cid, c.Param("rid"), v); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// Answer handles POST /campaigns/:id/homebrew/runs/:run/answer: a Director
// answers an ask with yes (and any changes to the steps after it), no, or a
// written reply.
func (h *Handler) Answer(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	var in AnswerInput
	if err := bind(c, &in); err != nil {
		return err
	}
	out, err := h.svc.Answer(c.Request().Context(), cid, c.Param("run"), v, in)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// MyAsks handles GET /campaigns/:id/homebrew/asks/mine: the viewer's own
// asks, as {data, total}.
func (h *Handler) MyAsks(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	out, err := h.svc.MyAsks(c.Request().Context(), cid, v)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"data": out, "total": len(out)})
}

// TakeBack handles POST /campaigns/:id/homebrew/asks/:run/take-back.
func (h *Handler) TakeBack(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	out, err := h.svc.TakeBack(c.Request().Context(), cid, c.Param("run"), v)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// Roll handles POST /campaigns/:id/homebrew/asks/:run/roll: the player a
// "rolls first" step waits on makes the roll. The body is ignored: the
// server rolls, and no result a client sends is read.
func (h *Handler) Roll(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	out, err := h.svc.Roll(c.Request().Context(), cid, c.Param("run"), v)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// AllowRetry handles POST /campaigns/:id/homebrew/runs/:run/allow-retry.
func (h *Handler) AllowRetry(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	out, err := h.svc.AllowRetry(c.Request().Context(), cid, c.Param("run"), v)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// ActionKit handles GET /campaigns/:id/homebrew/actions/:name/kit: what this
// campaign's game system offers one step.
func (h *Handler) ActionKit(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	out, err := h.svc.ActionKit(c.Request().Context(), cid, c.Param("name"), v)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// AsksPage handles GET /campaigns/:id/homebrew/asks: the viewer's own asks
// to the Director, where the bell's answers lead.
func (h *Handler) AsksPage(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	asks, err := h.svc.MyAsks(c.Request().Context(), cid, v)
	if err != nil {
		return err
	}
	return middleware.Render(c, http.StatusOK, AsksPage(cid, len(asks) == 0, middleware.GetCSRFToken(c)))
}
