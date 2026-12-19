package sessions

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// The handlers of a night's log. The viewer is always the requester; the
// service decides what they may write, and each answer carries the item as
// that viewer sees it.

// nightLineRequest is the body of POST .../lines.
type nightLineRequest struct {
	Date     string `json:"date"`
	Text     string `json:"text"`
	Audience string `json:"audience"`
}

// editNightLineRequest is the body of PUT .../lines/:lid: a partial update,
// so a body naming only the audience leaves the text as it is.
type editNightLineRequest struct {
	Text     patch.Field[string] `json:"text"`
	Audience patch.Field[string] `json:"audience"`
}

// nightNoteRequest is the body of POST .../night-notes.
type nightNoteRequest struct {
	Date   string `json:"date"`
	NoteID string `json:"noteId"`
}

// nightLogSession finds the session in the request's campaign, ready for a
// night-log write.
func (h *Handler) nightLogSession(c *echo.Context) (*Session, error) {
	cc := campaigns.GetCampaignContext(c)
	sess, err := h.requireSessionInCampaign(c, c.Param("sid"), cc.Campaign.ID)
	if err != nil {
		return nil, err
	}
	if h.nightEntries == nil {
		return nil, apperror.NewNotFound("game-night lines are not available")
	}
	return sess, nil
}

// answerItem names the item's writer, who is the requester, and sends it.
func (h *Handler) answerItem(c *echo.Context, status int, it *NightItem) error {
	rows := []NightItem{*it}
	h.nameAuthors(c, rows)
	return c.JSON(status, rows[0])
}

// TonightLinesAPI answers the players' screen's Tonight card: the night that
// counts as tonight for the requester and the lines they may read on it. With
// no night tonight it answers 200 with an empty sessionId, so the card stays as
// it was without logging a failed request.
// GET /campaigns/:id/sessions/tonight/lines
func (h *Handler) TonightLinesAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if h.nightEntries == nil {
		return apperror.NewNotFound("game-night lines are not available")
	}
	out, err := h.nightEntries.TonightLog(c.Request().Context(), cc.Campaign.ID, sightingViewer(c), time.Now())
	if err != nil {
		return err
	}
	if out == nil {
		return c.JSON(http.StatusOK, TonightLog{Items: []NightItem{}})
	}
	h.nameAuthors(c, out.Items)
	return c.JSON(http.StatusOK, out)
}

// AddNightLineAPI writes a line on one night.
// POST /campaigns/:id/sessions/:sid/lines  {"date","text","audience"}
func (h *Handler) AddNightLineAPI(c *echo.Context) error {
	sess, err := h.nightLogSession(c)
	if err != nil {
		return err
	}
	var req nightLineRequest
	if err := json.NewDecoder(c.Request().Body).Decode(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	it, err := h.nightEntries.AddLine(c.Request().Context(), sess, req.Date, sightingViewer(c), NightLineInput{Text: req.Text, Audience: req.Audience})
	if err != nil {
		return err
	}
	return h.answerItem(c, http.StatusCreated, it)
}

// EditNightLineAPI changes the requester's own line.
// PUT /campaigns/:id/sessions/:sid/lines/:lid  {"text"?, "audience"?}
func (h *Handler) EditNightLineAPI(c *echo.Context) error {
	sess, err := h.nightLogSession(c)
	if err != nil {
		return err
	}
	var req editNightLineRequest
	if err := json.NewDecoder(c.Request().Body).Decode(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	it, err := h.nightEntries.EditLine(c.Request().Context(), sess, c.Param("lid"), sightingViewer(c), EditNightLineInput(req))
	if err != nil {
		return err
	}
	return h.answerItem(c, http.StatusOK, it)
}

// RemoveNightLineAPI deletes the requester's own line.
// DELETE /campaigns/:id/sessions/:sid/lines/:lid
func (h *Handler) RemoveNightLineAPI(c *echo.Context) error {
	sess, err := h.nightLogSession(c)
	if err != nil {
		return err
	}
	if err := h.nightEntries.RemoveLine(c.Request().Context(), sess, c.Param("lid"), sightingViewer(c)); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// AddNightNoteAPI puts one of the requester's own Journal notes on a night.
// POST /campaigns/:id/sessions/:sid/night-notes  {"date","noteId"}
func (h *Handler) AddNightNoteAPI(c *echo.Context) error {
	sess, err := h.nightLogSession(c)
	if err != nil {
		return err
	}
	var req nightNoteRequest
	if err := json.NewDecoder(c.Request().Body).Decode(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	it, err := h.nightEntries.AddNote(c.Request().Context(), sess, req.Date, sightingViewer(c), req.NoteID)
	if err != nil {
		return err
	}
	return h.answerItem(c, http.StatusCreated, it)
}

// RemoveNightNoteAPI takes the requester's note off a night; the note stays
// in their Journal.
// DELETE /campaigns/:id/sessions/:sid/night-notes/:noteId?date=YYYY-MM-DD
func (h *Handler) RemoveNightNoteAPI(c *echo.Context) error {
	sess, err := h.nightLogSession(c)
	if err != nil {
		return err
	}
	if err := h.nightEntries.RemoveNote(c.Request().Context(), sess, c.QueryParam("date"), sightingViewer(c), c.Param("noteId")); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}
