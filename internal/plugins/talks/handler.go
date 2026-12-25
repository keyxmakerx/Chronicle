package talks

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// PictureServer sends a stored picture's bytes. It is asked only for the
// picture of the NPC whose talk is on, or by a Director.
type PictureServer interface {
	ServePicture(c *echo.Context, campaignID, mediaID string) error
}

// Handler serves the talk routes: bind, call the service, answer in JSON.
type Handler struct {
	svc      *Service
	pictures PictureServer
}

// NewHandler builds the handler. pictures may be nil: a talk then has none.
func NewHandler(svc *Service, pictures PictureServer) *Handler {
	return &Handler{svc: svc, pictures: pictures}
}

// maxBody bounds a request body; every one is a few short words.
const maxBody = 4096

func viewer(c *echo.Context) (string, Viewer, error) {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return "", Viewer{}, apperror.NewMissingContext()
	}
	v := Viewer{UserID: auth.GetUserID(c), Director: cc.CanAuthorDmOnly()}
	if s := auth.GetSession(c); s != nil {
		v.Name = s.Name
	}
	return cc.Campaign.ID, v, nil
}

func bind(c *echo.Context, to any) error {
	r := c.Request()
	r.Body = http.MaxBytesReader(c.Response(), r.Body, maxBody)
	if err := c.Bind(to); err != nil {
		return apperror.NewBadRequest("the request could not be read")
	}
	return nil
}

func answer(c *echo.Context, v any, err error) error {
	if err != nil {
		return err
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.JSON(http.StatusOK, v)
}

// mine is what every open page asks for: the player's view, or for a Director
// which NPC to open the Director's side for.
type mine struct {
	*PlayerView
	Director bool   `json:"director,omitempty"`
	EntityID string `json:"entityId,omitempty"`
}

// Mine handles GET /campaigns/:id/talk.
func (h *Handler) Mine(c *echo.Context) error {
	cid, v, err := viewer(c)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	p, err := h.svc.Player(ctx, cid, v)
	if err != nil {
		return err
	}
	out := mine{PlayerView: p}
	if v.Director {
		out.Director = true
		if out.EntityID, err = h.svc.LiveEntity(ctx, cid, v); err != nil {
			return err
		}
	}
	return answer(c, out, nil)
}

// Roll handles POST /campaigns/:id/talk/roll.
func (h *Handler) Roll(c *echo.Context) error {
	cid, v, err := viewer(c)
	if err != nil {
		return err
	}
	var in RollInput
	if err := bind(c, &in); err != nil {
		return err
	}
	out, err := h.svc.Roll(c.Request().Context(), cid, v, in)
	return answer(c, out, err)
}

// Hand handles POST /campaigns/:id/talk/hand.
func (h *Handler) Hand(c *echo.Context) error {
	cid, v, err := viewer(c)
	if err != nil {
		return err
	}
	var in struct {
		Hero string `json:"hero"`
		Up   bool   `json:"up"`
	}
	if err := bind(c, &in); err != nil {
		return err
	}
	out, err := h.svc.Hand(c.Request().Context(), cid, v, in.Hero, in.Up)
	return answer(c, out, err)
}

// Picture handles GET /campaigns/:id/talk/picture.
func (h *Handler) Picture(c *echo.Context) error {
	cid, _, err := viewer(c)
	if err != nil {
		return err
	}
	id, err := h.svc.Picture(c.Request().Context(), cid)
	return h.send(c, cid, id, err)
}

// DirectorPicture handles GET /campaigns/:id/talk/npc/:eid/picture.
func (h *Handler) DirectorPicture(c *echo.Context) error {
	cid, v, err := viewer(c)
	if err != nil {
		return err
	}
	id, err := h.svc.DirectorPicture(c.Request().Context(), cid, c.Param("eid"), v)
	return h.send(c, cid, id, err)
}

func (h *Handler) send(c *echo.Context, cid, id string, err error) error {
	if err != nil {
		return err
	}
	if h.pictures == nil {
		return errNotFound()
	}
	return h.pictures.ServePicture(c, cid, id)
}

// Director handles GET /campaigns/:id/talk/npc/:eid.
func (h *Handler) Director(c *echo.Context) error {
	cid, v, err := viewer(c)
	if err != nil {
		return err
	}
	out, err := h.svc.Director(c.Request().Context(), cid, c.Param("eid"), v)
	return answer(c, out, err)
}

// Do handles POST /campaigns/:id/talk/npc/:eid.
func (h *Handler) Do(c *echo.Context) error {
	cid, v, err := viewer(c)
	if err != nil {
		return err
	}
	var in Act
	if err := bind(c, &in); err != nil {
		return err
	}
	out, err := h.svc.Do(c.Request().Context(), cid, c.Param("eid"), v, in)
	return answer(c, out, err)
}

// Start handles POST /campaigns/:id/talk/npc/:eid/start.
func (h *Handler) Start(c *echo.Context) error {
	cid, v, err := viewer(c)
	if err != nil {
		return err
	}
	var in struct {
		ShowHidden bool `json:"showHidden"`
	}
	if err := bind(c, &in); err != nil {
		return err
	}
	out, err := h.svc.Start(c.Request().Context(), cid, c.Param("eid"), v, in.ShowHidden)
	return answer(c, out, err)
}

// End handles POST /campaigns/:id/talk/end.
func (h *Handler) End(c *echo.Context) error {
	cid, v, err := viewer(c)
	if err != nil {
		return err
	}
	if err := h.svc.End(c.Request().Context(), cid, v); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}
