// The browser HTTP surface for questions. Handlers bind, call the service
// and shape the response; the service owns every rule, so a mis-wired route
// cannot widen access.
package questions

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// Handler serves the question routes.
type Handler struct{ svc Service }

// NewHandler builds the handler.
func NewHandler(svc Service) *Handler { return &Handler{svc: svc} }

// ViewerOf is who is asking, from the campaign context. VisibilityRole is
// used as on the page itself, so a granted co-DM is the DM here.
func ViewerOf(cc *campaigns.CampaignContext, userID string) Viewer {
	return Viewer{UserID: userID, VisibilityRole: cc.VisibilityRole()}
}

func viewerFrom(c *echo.Context) (campaignID string, v Viewer, err error) {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return "", Viewer{}, apperror.NewMissingContext()
	}
	return cc.Campaign.ID, ViewerOf(cc, auth.GetUserID(c)), nil
}

func bind(c *echo.Context, into any) error {
	// One byte past the cap so an oversize body is refused, not truncated.
	raw, err := io.ReadAll(io.LimitReader(c.Request().Body, MaxBodyBytes+1))
	if err != nil || len(raw) == 0 || len(raw) > MaxBodyBytes {
		return apperror.NewBadRequest("request body is missing or too large")
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return apperror.NewBadRequest("request body is not valid JSON")
	}
	return nil
}

// List handles GET /campaigns/:id/pages/:eid/questions.
func (h *Handler) List(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	out, err := h.svc.ListForPage(c.Request().Context(), cid, c.Param("eid"), v)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// Create handles POST /campaigns/:id/pages/:eid/questions.
func (h *Handler) Create(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	var in SaveInput
	if err := bind(c, &in); err != nil {
		return err
	}
	out, err := h.svc.Create(c.Request().Context(), cid, c.Param("eid"), v, in)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, out)
}

// act binds a body of type T, calls fn and answers 200 with its result: the
// shape of every write on an existing question.
func act[T any, R any](h *Handler, c *echo.Context, fn func(cid, id string, v Viewer, in T) (R, error)) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	var in T
	if err := bind(c, &in); err != nil {
		return err
	}
	out, err := fn(cid, c.Param("qid"), v, in)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// Update handles PUT /campaigns/:id/questions/:qid.
func (h *Handler) Update(c *echo.Context) error {
	return act(h, c, func(cid, id string, v Viewer, in SaveInput) (*Question, error) {
		return h.svc.Update(c.Request().Context(), cid, id, v, in)
	})
}

// Try handles POST /campaigns/:id/questions/:qid/try.
func (h *Handler) Try(c *echo.Context) error {
	return act(h, c, func(cid, id string, v Viewer, in TryInput) (*TryResult, error) {
		return h.svc.Try(c.Request().Context(), cid, id, v, in)
	})
}

// Suggest handles POST /campaigns/:id/questions/:qid/suggest.
func (h *Handler) Suggest(c *echo.Context) error {
	return act(h, c, func(cid, id string, v Viewer, in SuggestInput) (*PlayerQuestion, error) {
		return h.svc.Suggest(c.Request().Context(), cid, id, v, in)
	})
}

// Resolve handles POST /campaigns/:id/questions/:qid/suggestion.
func (h *Handler) Resolve(c *echo.Context) error {
	return act(h, c, func(cid, id string, v Viewer, in ResolveInput) (*Question, error) {
		return h.svc.Resolve(c.Request().Context(), cid, id, v, in)
	})
}

// Reveal handles POST /campaigns/:id/questions/:qid/reveal.
func (h *Handler) Reveal(c *echo.Context) error {
	return act(h, c, func(cid, id string, v Viewer, in RevealInput) (*Question, error) {
		return h.svc.Reveal(c.Request().Context(), cid, id, v, in)
	})
}

// Reset handles POST /campaigns/:id/questions/:qid/reset.
func (h *Handler) Reset(c *echo.Context) error {
	return act(h, c, func(cid, id string, v Viewer, in ResetInput) (*Question, error) {
		return h.svc.Reset(c.Request().Context(), cid, id, v, in)
	})
}

// Delete handles DELETE /campaigns/:id/questions/:qid.
func (h *Handler) Delete(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	if err := h.svc.Delete(c.Request().Context(), cid, c.Param("qid"), v); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}
