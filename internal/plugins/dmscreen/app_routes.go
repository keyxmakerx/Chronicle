package dmscreen

import (
	"fmt"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// App routes: the dock for an outside app's frame (the Foundry window) over a
// member's notes grant. The group g already authenticates the grant and checks
// live campaign membership (notes.RegisterAppGrantRoutes); every route here
// repeats the gate the same route has on the site, and the service checks the
// role again, so a grant is never worth more than its holder's own session.
//
// The cards' own plugins mount their routes on the same group (the armory's
// downtime and requests, the Fight, Homebrew, Card decks, Trackers, the Table's
// rolls, the screen prefs), each at its site gate; see internal/app/routes.go.

const dmOnlyMsg = "the DM Screen is for the people running this campaign"

// RegisterAppRoutes mounts the framed dock's routes on g.
func RegisterAppRoutes(g *echo.Group, h *Handler) {
	dm := campaigns.RequireCapability(CanOpen, dmOnlyMsg)

	// Which screen the frame shows is decided here, from the holder's live role.
	g.GET("/screen/embed", h.EmbedFragment)

	g.GET("/dm-screen", h.ShowApp, dm)
	g.POST("/dm-screen/time", h.StepTime, dm)
	g.POST("/dm-screen/respite", h.TakeRespite, dm)
	g.POST("/dm-screen/respite/undo", h.UndoRespite, dm)
	g.POST("/dm-screen/award", h.AwardVictory, dm)
	g.POST("/dm-screen/award/undo", h.UndoAward, dm)
	g.GET("/dm-screen/notes", h.ShowNote, dm)
	g.PUT("/dm-screen/notes", h.SaveNote, dm)
	g.POST("/dm-screen/reveal/:eid", h.Reveal, dm)
	g.POST("/dm-screen/hide/:eid", h.UndoReveal, campaigns.RequireCapability(func(cc *campaigns.CampaignContext) bool {
		return cc.CanAuthorDmOnly()
	}, "only the campaign owner or a member with DM access may do this"))
	g.GET("/dm-screen/adventures/pages", h.PickPages, dm)
	g.POST("/dm-screen/adventures/pins", h.PinPage, dm)
	g.POST("/dm-screen/adventures/notes", h.AddBoardNote, dm)
	g.DELETE("/dm-screen/adventures/items/:itemID", h.RemoveBoardItem, dm)
	g.POST("/dm-screen/level-ups", h.StartLevelUp, dm)
	g.POST("/dm-screen/level-ups/:lid/withdraw", h.WithdrawLevelUp, dm)
	g.POST("/dm-screen/level-ups/:lid/allow", h.AllowLevelUp, dm)
	g.POST("/dm-screen/level-ups/:lid/change", h.ChangeLevelUp, dm)

	// The player's level-up story and its card: the service answers 404 to
	// everyone but the hero's own player, as on the site.
	g.GET("/level-ups/card", h.LevelUpCard)
	g.GET("/level-ups/mine", h.MyLevelUps)
	g.GET("/level-ups/:lid", h.ShowLevelUp)
	g.POST("/level-ups/:lid/open", h.OpenLevelUp)
	g.POST("/level-ups/:lid/picks", h.PickLevelUp)
	g.POST("/level-ups/:lid/later", h.LaterLevelUp)

	g.GET("/player-screen", h.ShowPlayerApp, requirePlayers)
	g.GET("/player-screen/card/:card", h.ShowPlayerCard, requirePlayers)
	g.GET("/player-screen/notes", h.ShowPlayerNote, requirePlayers)
	g.PUT("/player-screen/notes", h.SavePlayerNote, requirePlayers)
}

// ForFrame marks the view as shown in an outside app's frame, which has no page
// beside it for a leaf. Every card the site's screen has is drawn there too.
func (v *View) ForFrame() {
	v.Framed = true
}

// ForFrame marks the players' view the same way.
func (v *PlayerView) ForFrame() {
	v.Framed = true
}

// ShowApp handles GET /api/notes-app/campaigns/:id/dm-screen: the DM Screen
// panel, trimmed for a frame.
func (h *Handler) ShowApp(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	view, err := h.svc.Build(c.Request().Context(), cc.Campaign.ID, viewerOf(c, cc))
	if err != nil {
		return err
	}
	view.ForFrame()
	return middleware.Render(c, http.StatusOK, Panel(view, middleware.GetCSRFToken(c)))
}

// ShowPlayerApp handles GET /api/notes-app/campaigns/:id/player-screen.
func (h *Handler) ShowPlayerApp(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	view, err := h.svc.BuildPlayer(c.Request().Context(), cc.Campaign.ID, playerViewerOf(c, cc))
	if err != nil {
		return err
	}
	view.ForFrame()
	return middleware.Render(c, http.StatusOK, PlayerPanel(view))
}

// EmbedFragment handles GET /api/notes-app/campaigns/:id/screen/embed: the
// element that mounts the dock for whichever screen the grant holder's live
// role opens. The DM Screen is for CanOpen, the players' screen for
// CanOpenPlayers, and anyone else gets a refusal, so a player's frame can
// never be handed the DM Screen's address.
func (h *Handler) EmbedFragment(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	switch {
	case CanOpen(cc):
		return middleware.Render(c, http.StatusOK, ScreenEmbedHost(cc.Campaign.ID, "dm", fmt.Sprintf("/campaigns/%s/dm-screen", cc.Campaign.ID)))
	case CanOpenPlayers(c, cc):
		return middleware.Render(c, http.StatusOK, ScreenEmbedHost(cc.Campaign.ID, "player", fmt.Sprintf("/campaigns/%s/player-screen", cc.Campaign.ID)))
	}
	return apperror.NewForbidden("there is no screen for your role in this campaign")
}

// railTitle is a rail icon's tooltip. Dragging a section onto its own leaf is
// off in a frame, so the frame's tooltip doesn't offer it.
func railTitle(sec SectionView, framed bool) string {
	t := sec.Title + ": " + sec.Summary + "."
	if framed {
		return t
	}
	return t + " Drag toward the page to open it on its own leaf."
}
