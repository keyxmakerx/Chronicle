package sessions

import (
	"encoding/json"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// maxEveningBytes bounds a change to an evening.
const maxEveningBytes = 32 << 10

// SetEveningService wires ending a night; without it the routes answer 404.
func (h *Handler) SetEveningService(s *EveningService) { h.evenings = s }

// EveningRequest names the night and what to do to it.
type EveningRequest struct {
	Date   string `json:"date"`
	Key    string `json:"key"`
	Answer string `json:"answer"`
	EveningInput
}

// eveningNight reads the request's body and its night, checked to be this
// campaign's.
func (h *Handler) eveningNight(c *echo.Context) (*Session, EveningRequest, error) {
	var req EveningRequest
	if h.evenings == nil {
		return nil, req, apperror.NewNotFound("ending a game night is not available")
	}
	sess, err := h.requireSessionInCampaign(c, c.Param("sid"), campaigns.GetCampaignContext(c).Campaign.ID)
	if err != nil {
		return nil, req, err
	}
	if c.Request().Method == http.MethodGet {
		req.Date = c.QueryParam("date")
	} else {
		c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, maxEveningBytes)
		if err := json.NewDecoder(c.Request().Body).Decode(&req); err != nil {
			return nil, req, apperror.NewBadRequest("invalid request")
		}
	}
	if req.Date == "" {
		req.Date = strPtrVal(sess.ScheduledDate)
	}
	return sess, req, nil
}

// TonightEveningAPI is the night under way, for the Director.
// GET /campaigns/:id/sessions/evening; {"evening": null} when there is none.
func (h *Handler) TonightEveningAPI(c *echo.Context) error {
	if h.evenings == nil {
		return apperror.NewNotFound("ending a game night is not available")
	}
	ev, err := h.evenings.Tonight(c.Request().Context(), campaigns.GetCampaignContext(c).Campaign.ID, sightingViewer(c))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"evening": ev})
}

// EveningAPI is one night: GET /campaigns/:id/sessions/:sid/evening?date=.
func (h *Handler) EveningAPI(c *echo.Context) error {
	sess, req, err := h.eveningNight(c)
	if err != nil {
		return err
	}
	return answerEvening(c)(h.evenings.Read(c.Request().Context(), sess, req.Date, sightingViewer(c)))
}

// SaveEveningAPI keeps what is left out and the line for next time.
// PUT /campaigns/:id/sessions/:sid/evening  {"date","leftOut","forNextTime"}
func (h *Handler) SaveEveningAPI(c *echo.Context) error {
	sess, req, err := h.eveningNight(c)
	if err != nil {
		return err
	}
	return answerEvening(c)(h.evenings.Save(c.Request().Context(), sess, req.Date, sightingViewer(c), req.EveningInput))
}

// AnswerEveningAPI keeps how one moment ended.
// POST /campaigns/:id/sessions/:sid/evening/answer  {"date","key","answer"}
func (h *Handler) AnswerEveningAPI(c *echo.Context) error {
	sess, req, err := h.eveningNight(c)
	if err != nil {
		return err
	}
	return answerEvening(c)(h.evenings.Answer(c.Request().Context(), sess, req.Date, sightingViewer(c), req.Key, req.Answer))
}

// EndEveningAPI ends the night.
// POST /campaigns/:id/sessions/:sid/evening/end  {"date"}
func (h *Handler) EndEveningAPI(c *echo.Context) error {
	sess, req, err := h.eveningNight(c)
	if err != nil {
		return err
	}
	out, err := h.evenings.End(c.Request().Context(), sess, req.Date, sightingViewer(c))
	if err != nil {
		return err
	}
	if out.Next != nil {
		h.AnnounceNextNight(c.Request().Context(), campaigns.GetCampaignContext(c).Campaign, out.Next)
	}
	return c.JSON(http.StatusOK, out)
}

// KeepPlayingAPI opens an ended evening again.
// POST /campaigns/:id/sessions/:sid/evening/keep-playing  {"date"}
func (h *Handler) KeepPlayingAPI(c *echo.Context) error {
	sess, req, err := h.eveningNight(c)
	if err != nil {
		return err
	}
	return answerEvening(c)(h.evenings.KeepPlaying(c.Request().Context(), sess, req.Date, sightingViewer(c)))
}

func answerEvening(c *echo.Context) func(*Evening, error) error {
	return func(ev *Evening, err error) error {
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{"evening": ev})
	}
}
