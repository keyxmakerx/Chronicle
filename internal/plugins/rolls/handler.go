package rolls

import (
	"net/http"
	"strconv"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// Handler serves the Table tab's rolls as JSON. It binds and calls the
// service; who may see and do what is the service's.
type Handler struct {
	svc   Service
	power PowerRollSource
}

// SetPowerRolls gives the handler the game system's power roll; without it
// the Table never shows a power roll line.
func (h *Handler) SetPowerRolls(src PowerRollSource) { h.power = src }

// NewHandler creates the rolls handler.
func NewHandler(svc Service) *Handler {
	return &Handler{svc: svc}
}

// maxBodyBytes bounds a request body: a roll is a formula and a label.
const maxBodyBytes = 4 << 10

// RegisterRoutes mounts the Table tab's routes. Every member may read the log
// and roll; the service narrows what each one sees.
func RegisterRoutes(e *echo.Echo, h *Handler, campaignSvc campaigns.CampaignService, authSvc auth.AuthService) {
	cg := e.Group("/campaigns/:id",
		auth.RequireAuth(authSvc),
		campaigns.RequireCampaignAccess(campaignSvc),
	)
	rollRoutes(cg, h, campaigns.RequireRole(campaigns.RolePlayer))
}

// RegisterAppRoutes mounts the same routes on an outside app's grant group
// (the Foundry frame's screens: the Table's Rolls and Dice cards and the Dice
// tray), at the site's gate. A grant's session carries only the user id, so
// the roller's name is looked up for the log.
func RegisterAppRoutes(g *echo.Group, h *Handler, authSvc auth.AuthService) {
	named := func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if s := auth.GetSession(c); s != nil && s.Name == "" {
				if u, err := authSvc.GetUser(c.Request().Context(), s.UserID); err == nil && u != nil {
					s.Name = u.DisplayName
				}
			}
			return next(c)
		}
	}
	player := campaigns.RequireRole(campaigns.RolePlayer)
	rollRoutes(g, h, func(next echo.HandlerFunc) echo.HandlerFunc { return player(named(next)) })
}

// rollRoutes is the one list both doors share, so they can't drift apart.
func rollRoutes(cg *echo.Group, h *Handler, player echo.MiddlewareFunc) {
	cg.GET("/rolls", h.List, player)
	cg.POST("/rolls", h.Roll, player)
	cg.GET("/rolls/settings", h.Settings, player)
	cg.PUT("/rolls/settings", h.SetSettings, player)
	cg.GET("/rolls/power", h.Power, player)
	cg.GET("/rolls/my-dice", h.MyDice, player)
	cg.PUT("/rolls/my-dice", h.SetMyDice, player)
}

// ViewerOf is who is asking, from the campaign context. A member with DM
// access counts as a Director, as on every page.
func ViewerOf(cc *campaigns.CampaignContext, c *echo.Context) Viewer {
	v := Viewer{UserID: auth.GetUserID(c), Director: cc.VisibilityRole() >= int(campaigns.RoleOwner)}
	if s := auth.GetSession(c); s != nil {
		v.Name = s.Name
	}
	return v
}

func (h *Handler) viewer(c *echo.Context) (string, Viewer, error) {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return "", Viewer{}, apperror.NewMissingContext()
	}
	return cc.Campaign.ID, ViewerOf(cc, c), nil
}

func bind(c *echo.Context, into any) error {
	c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, maxBodyBytes)
	if err := c.Bind(into); err != nil {
		return apperror.NewBadRequest("invalid request body")
	}
	return nil
}

// List returns a page of the log, oldest first: ?before=<roll id>&limit=N.
func (h *Handler) List(c *echo.Context) error {
	campaignID, v, err := h.viewer(c)
	if err != nil {
		return err
	}
	limit, _ := strconv.Atoi(c.QueryParam("limit"))
	page, err := h.svc.List(c.Request().Context(), campaignID, v, c.QueryParam("before"), limit)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, page)
}

// Roll makes a roll at the table and returns it as the roller sees it.
func (h *Handler) Roll(c *echo.Context) error {
	campaignID, v, err := h.viewer(c)
	if err != nil {
		return err
	}
	var in TableInput
	if err := bind(c, &in); err != nil {
		return err
	}
	out, err := h.svc.Table(c.Request().Context(), campaignID, v, in)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, out)
}

// Settings returns the campaign's dice: the table's look and the 3D picks.
func (h *Handler) Settings(c *echo.Context) error {
	campaignID, _, err := h.viewer(c)
	if err != nil {
		return err
	}
	out, err := h.svc.Settings(c.Request().Context(), campaignID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, settingsView{out, Themes()})
}

// settingsView is the settings answer the pickers read: the campaign's dice
// and the themed sets, so a picker can say what each theme brings.
type settingsView struct {
	*Settings
	Themes []ThemeView `json:"themes"`
}

// SetSettings changes the campaign's dice. The body is partial: only the keys
// it carries change. The service refuses anyone but a Director.
func (h *Handler) SetSettings(c *echo.Context) error {
	campaignID, v, err := h.viewer(c)
	if err != nil {
		return err
	}
	var in UpdateSettingsInput
	if err := bind(c, &in); err != nil {
		return err
	}
	out, err := h.svc.SetSettings(c.Request().Context(), campaignID, v, in)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, settingsView{out, Themes()})
}

// MyDice returns the caller's own dice pick and the dice their rolls are
// thrown in.
func (h *Handler) MyDice(c *echo.Context) error {
	campaignID, v, err := h.viewer(c)
	if err != nil {
		return err
	}
	out, err := h.svc.MyDice(c.Request().Context(), campaignID, v)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// SetMyDice replaces the caller's own dice pick; the service checks it
// against what the campaign offers.
func (h *Handler) SetMyDice(c *echo.Context) error {
	campaignID, v, err := h.viewer(c)
	if err != nil {
		return err
	}
	var in DicePick
	if err := bind(c, &in); err != nil {
		return err
	}
	out, err := h.svc.SetMyDice(c.Request().Context(), campaignID, v, in)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// Power returns the campaign's power roll and the viewer's own hero's
// characteristics: only the caller's claimed character, never anyone else's.
func (h *Handler) Power(c *echo.Context) error {
	campaignID, v, err := h.viewer(c)
	if err != nil {
		return err
	}
	if h.power == nil {
		return c.JSON(http.StatusOK, PowerRollLine{})
	}
	out, err := h.power.PowerRoll(c.Request().Context(), campaignID, v.UserID, v.Director)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}
