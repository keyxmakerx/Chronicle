package dmscreen

import (
	"encoding/json"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// Handler serves the DM Screen, the players' screen and level-ups.
type Handler struct {
	svc Service
}

// NewHandler returns a Handler backed by svc.
func NewHandler(svc Service) *Handler {
	return &Handler{svc: svc}
}

func viewerOf(c *echo.Context, cc *campaigns.CampaignContext) Viewer {
	return Viewer{UserID: auth.GetUserID(c), Role: cc.VisibilityRole(), Layouts: cc.MemberRole >= campaigns.RoleOwner}
}

// Show handles GET /campaigns/:id/dm-screen and returns the panel fragment
// the top-bar widget mounts.
func (h *Handler) Show(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	view, err := h.svc.Build(c.Request().Context(), cc.Campaign.ID, viewerOf(c, cc))
	if err != nil {
		return err
	}
	return middleware.Render(c, http.StatusOK, Panel(view, middleware.GetCSRFToken(c)))
}

// StepTime handles POST /campaigns/:id/dm-screen/time. The panel listens for
// the dms-refresh trigger and redraws itself with the new date.
func (h *Handler) StepTime(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	if err := h.svc.StepTime(c.Request().Context(), cc.Campaign.ID, viewerOf(c, cc), c.FormValue("step")); err != nil {
		return err
	}
	c.Response().Header().Set("HX-Trigger", "dms-refresh")
	c.Response().Header().Set("HX-Reswap", "none")
	return c.NoContent(http.StatusNoContent)
}

// ShowNote handles GET /campaigns/:id/dm-screen/notes.
func (h *Handler) ShowNote(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	nv, err := h.svc.Note(c.Request().Context(), cc.Campaign.ID, viewerOf(c, cc))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, nv)
}

// saveNoteRequest is the PUT body: the whole note text.
type saveNoteRequest struct {
	Text    string `json:"text"`
	Version string `json:"version"`
}

// SaveNote handles PUT /campaigns/:id/dm-screen/notes.
func (h *Handler) SaveNote(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	var req saveNoteRequest
	if err := json.NewDecoder(http.MaxBytesReader(c.Response(), c.Request().Body, 256<<10)).Decode(&req); err != nil {
		return apperror.NewBadRequest("invalid JSON body")
	}
	nv, err := h.svc.SaveNote(c.Request().Context(), cc.Campaign.ID, viewerOf(c, cc), req.Text, req.Version)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, nv)
}

// Reveal handles POST /campaigns/:id/dm-screen/reveal/:eid and returns the
// row redrawn as revealed.
func (h *Handler) Reveal(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	entityID := c.Param("eid")
	name, err := h.svc.Reveal(c.Request().Context(), entityID, cc.Campaign.ID, viewerOf(c, cc))
	if err != nil {
		return err
	}
	return middleware.Render(c, http.StatusOK, HiddenRow(cc.Campaign.ID, HiddenView{ID: entityID, Name: name, Revealed: true, CanUndo: cc.CanAuthorDmOnly()}, middleware.GetCSRFToken(c)))
}

// UndoReveal handles POST /campaigns/:id/dm-screen/hide/:eid and returns the
// row redrawn hidden, with its Reveal button back.
func (h *Handler) UndoReveal(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	entityID := c.Param("eid")
	name, err := h.svc.UndoReveal(c.Request().Context(), entityID, cc.Campaign.ID, viewerOf(c, cc))
	if err != nil {
		return err
	}
	return middleware.Render(c, http.StatusOK, HiddenRow(cc.Campaign.ID, HiddenView{ID: entityID, Name: name}, middleware.GetCSRFToken(c)))
}

// pinRequest is the POST body that pins a page.
type pinRequest struct {
	EntityID string `json:"entity_id"`
}

// noteRequest is the POST body that adds a loose note.
type noteRequest struct {
	Text string `json:"text"`
}

// maxBoardBody caps a board request body; a note is 500 characters.
const maxBoardBody = 8 << 10

func decodeBoardBody(c *echo.Context, into any) error {
	return decodeLimited(c, into, maxBoardBody)
}

// decodeLimited reads a JSON body of at most limit bytes into into.
func decodeLimited(c *echo.Context, into any, limit int64) error {
	if err := json.NewDecoder(http.MaxBytesReader(c.Response(), c.Request().Body, limit)).Decode(into); err != nil {
		return apperror.NewBadRequest("invalid JSON body")
	}
	return nil
}

// PinPage handles POST /campaigns/:id/dm-screen/adventures/pins.
func (h *Handler) PinPage(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	var req pinRequest
	if err := decodeBoardBody(c, &req); err != nil {
		return err
	}
	if err := h.svc.PinPage(c.Request().Context(), cc.Campaign.ID, viewerOf(c, cc), req.EntityID); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// AddBoardNote handles POST /campaigns/:id/dm-screen/adventures/notes.
func (h *Handler) AddBoardNote(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	var req noteRequest
	if err := decodeBoardBody(c, &req); err != nil {
		return err
	}
	if err := h.svc.AddNote(c.Request().Context(), cc.Campaign.ID, viewerOf(c, cc), req.Text); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// RemoveBoardItem handles DELETE /campaigns/:id/dm-screen/adventures/items/:itemID.
func (h *Handler) RemoveBoardItem(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	if err := h.svc.RemoveItem(c.Request().Context(), cc.Campaign.ID, viewerOf(c, cc), c.Param("itemID")); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// PickPages handles GET /campaigns/:id/dm-screen/adventures/pages?q=.
func (h *Handler) PickPages(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	res, err := h.svc.PickPages(c.Request().Context(), cc.Campaign.ID, viewerOf(c, cc), c.QueryParam("q"))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, res)
}

// maxRespiteBody bounds a respite or undo request, well past a full party.
const maxRespiteBody = 64 << 10

// TakeRespite handles POST /campaigns/:id/dm-screen/respite. The body is the
// heroes left out and whether the date moves; the answer carries the Undo.
func (h *Handler) TakeRespite(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	var in RespiteInput
	if err := json.NewDecoder(http.MaxBytesReader(c.Response(), c.Request().Body, maxRespiteBody)).Decode(&in); err != nil {
		return apperror.NewBadRequest("invalid JSON body")
	}
	out, err := h.svc.TakeRespite(c.Request().Context(), cc.Campaign.ID, viewerOf(c, cc), in)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// UndoRespite handles POST /campaigns/:id/dm-screen/respite/undo with the
// undo list TakeRespite answered.
func (h *Handler) UndoRespite(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	var body struct {
		Undo []RespiteUndo `json:"undo"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(c.Response(), c.Request().Body, maxRespiteBody)).Decode(&body); err != nil {
		return apperror.NewBadRequest("invalid JSON body")
	}
	out, err := h.svc.UndoRespite(c.Request().Context(), cc.Campaign.ID, viewerOf(c, cc), body.Undo)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// AwardVictory handles POST /campaigns/:id/dm-screen/award with the hero
// pages of a fight just ended; the answer carries the Undo.
func (h *Handler) AwardVictory(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	var body struct {
		Heroes []string `json:"heroes"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(c.Response(), c.Request().Body, maxRespiteBody)).Decode(&body); err != nil {
		return apperror.NewBadRequest("invalid JSON body")
	}
	out, err := h.svc.AwardVictory(c.Request().Context(), cc.Campaign.ID, viewerOf(c, cc), body.Heroes)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// UndoAward handles POST /campaigns/:id/dm-screen/award/undo.
func (h *Handler) UndoAward(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	var body struct {
		Undo []RespiteUndo `json:"undo"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(c.Response(), c.Request().Body, maxRespiteBody)).Decode(&body); err != nil {
		return apperror.NewBadRequest("invalid JSON body")
	}
	out, err := h.svc.UndoAward(c.Request().Context(), cc.Campaign.ID, viewerOf(c, cc), body.Undo)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}
