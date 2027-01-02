package syncapi

import (
	"context"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// DeckMove is a move on one copy, in the decks plugin's own words; internal/app
// converts it so this plugin never imports decks.
type DeckMove struct {
	DeckID string
	CopyID string
	Verb   string
	To     string
	HeroID string
}

// DeckDraw is a draw: a hero's hand for a player, a count for a Director, and
// for a "pick one of these" ask the place picked and the ask it answers.
type DeckDraw struct {
	HeroID string `json:"heroId"`
	Count  int    `json:"count"`
	Pick   int    `json:"pick"`
	AskKey string `json:"askKey"`
}

// DecksSyncService is the card decks as the Foundry module needs them,
// implemented in internal/app over the decks service. Every call runs as the
// viewer it is given, so the decks plugin's own rules decide what each person
// sees and may do. Views are opaque here and serialised as returned.
type DecksSyncService interface {
	// Hand is the player's hand view: their heroes' hands, the party's hand,
	// the table, other hands as the decks allow, and decks open to draw.
	Hand(ctx context.Context, campaignID string, v BoardViewer) (any, error)
	// Screen is the Director's decks: pile counts, drawn cards, heroes.
	Screen(ctx context.Context, campaignID string, v BoardViewer) (any, error)
	Draw(ctx context.Context, campaignID, deckID string, v BoardViewer, in DeckDraw) (any, error)
	Act(ctx context.Context, campaignID string, v BoardViewer, m DeckMove) (any, error)
	// Ask asks the player of a hero to draw one card on their own screen,
	// optionally choosing the card that comes up, or laying offer cards in front
	// of them to pick one of; TakeBackAsk withdraws it. Chooser is a whole deck
	// face up, DealCard takes a card by name to a hero, to everyone or to the
	// Director ("me"), and Gather takes every card back and shuffles. All are the
	// Director's alone.
	Ask(ctx context.Context, campaignID, deckID string, v BoardViewer, heroID, cardID string, offer int) (any, error)
	Chooser(ctx context.Context, campaignID, deckID string, v BoardViewer) (any, error)
	DealCard(ctx context.Context, campaignID, deckID string, v BoardViewer, cardID, to, heroID string) (any, error)
	Gather(ctx context.Context, campaignID, deckID string, v BoardViewer) (any, error)
	TakeBackAsk(ctx context.Context, campaignID, deckID string, v BoardViewer, userID string) (any, error)
	// SetSameRoom says the group plays in one room, so no deck offers a peek.
	SetSameRoom(ctx context.Context, campaignID string, v BoardViewer, same bool) error
}

// playerVerbs are the moves the module may make as a player. The decks
// service checks each one again; this list keeps a relayed request from even
// reaching a Director's move such as deal or take-back.
var playerVerbs = map[string]bool{"turn": true, "show": true, "play": true, "discard": true, "peek": true}

// directorVerbs are the Director's moves the module offers.
var directorVerbs = map[string]bool{
	"deal": true, "put-back": true, "another": true, "take-off": true, "take-back": true,
	"turn": true, "show": true, "play": true, "discard": true, "reveal": true,
}

// DecksAPIHandler serves card decks to the Foundry module, which holds only
// the GM's key. Only the owner or a co-DM may call it, because ?user= reads
// and acts as another member: the module relays a player's request from that
// player's own socket.
type DecksAPIHandler struct {
	svc         DecksSyncService
	campaignSvc campaigns.CampaignService
}

// NewDecksAPIHandler creates the handler.
func NewDecksAPIHandler(svc DecksSyncService, campaignSvc campaigns.CampaignService) *DecksAPIHandler {
	return &DecksAPIHandler{svc: svc, campaignSvc: campaignSvc}
}

// WithDecks mounts the card deck endpoints.
func WithDecks(h *DecksAPIHandler) func(*APIHandler) {
	return func(api *APIHandler) { api.decks = h }
}

// viewer resolves who the call runs as: ?user= when given, else the key's
// own user, who is a Director.
func (h *DecksAPIHandler) viewer(c *echo.Context) (BoardViewer, error) {
	keyUser, err := directorKeyUser(c, h.campaignSvc, "card decks")
	if err != nil {
		return BoardViewer{}, err
	}
	target := keyUser
	if u := c.QueryParam("user"); u != "" {
		target = u
	}
	return memberViewer(c.Request().Context(), h.campaignSvc, c.Param("id"), target)
}

// Hand reads the hand view.
// GET /api/v1/campaigns/:id/decks/hand[?user=<chronicleUserID>]
func (h *DecksAPIHandler) Hand(c *echo.Context) error {
	v, err := h.viewer(c)
	if err != nil {
		return err
	}
	out, err := h.svc.Hand(c.Request().Context(), c.Param("id"), v)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// Screen reads the Director's decks. It never takes ?user=: a player has no
// screen, and the Director's view must never be read on a player's behalf.
// GET /api/v1/campaigns/:id/decks/screen
func (h *DecksAPIHandler) Screen(c *echo.Context) error {
	if c.QueryParam("user") != "" {
		return apperror.NewBadRequest("the decks screen is read as the key's own user")
	}
	v, err := h.viewer(c)
	if err != nil {
		return err
	}
	out, err := h.svc.Screen(c.Request().Context(), c.Param("id"), v)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// Draw draws from a deck: a Director's draw goes to the shown spot, a
// player's into the named hero's hand.
// POST /api/v1/campaigns/:id/decks/:deckID/draw[?user=] {"heroId","count","pick","askKey"}
func (h *DecksAPIHandler) Draw(c *echo.Context) error {
	v, err := h.viewer(c)
	if err != nil {
		return err
	}
	var body DeckDraw
	if err := c.Bind(&body); err != nil {
		return apperror.NewBadRequest("invalid request body")
	}
	if !v.Director {
		body.Count = 0
	}
	out, err := h.svc.Draw(c.Request().Context(), c.Param("id"), c.Param("deckID"), v, body)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

type deckActBody struct {
	To     string `json:"to"`
	HeroID string `json:"heroId"`
}

// Act makes one move on a copy. Unknown verbs and verbs the viewer may not
// use answer 404, like a copy they cannot see.
// POST /api/v1/campaigns/:id/decks/:deckID/copies/:copyID/:verb[?user=] {"to","heroId"}
func (h *DecksAPIHandler) Act(c *echo.Context) error {
	v, err := h.viewer(c)
	if err != nil {
		return err
	}
	verb := c.Param("verb")
	allowed := playerVerbs
	if v.Director {
		allowed = directorVerbs
	}
	if !allowed[verb] {
		return apperror.NewNotFound("page not found")
	}
	var body deckActBody
	if err := c.Bind(&body); err != nil {
		return apperror.NewBadRequest("invalid request body")
	}
	out, err := h.svc.Act(c.Request().Context(), c.Param("id"), v, DeckMove{
		DeckID: c.Param("deckID"), CopyID: c.Param("copyID"), Verb: verb, To: body.To, HeroID: body.HeroID,
	})
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

type deckAskBody struct {
	HeroID string `json:"heroId"`
	CardID string `json:"cardId"`
	Offer  int    `json:"offer"`
}

// directorOnly resolves the key's own user for a Director's move. Like the
// screen, it never takes ?user=: these are never done on a player's behalf.
func (h *DecksAPIHandler) directorOnly(c *echo.Context) (BoardViewer, error) {
	if c.QueryParam("user") != "" {
		return BoardViewer{}, apperror.NewBadRequest("this is the key's own user's to do")
	}
	v, err := h.viewer(c)
	if err != nil {
		return BoardViewer{}, err
	}
	if !v.Director {
		return BoardViewer{}, apperror.NewNotFound("page not found")
	}
	return v, nil
}

// Ask asks a hero's player to draw one card on their own screen; the player
// answers with the usual draw.
// POST /api/v1/campaigns/:id/decks/:deckID/ask {"heroId","cardId","offer"}
func (h *DecksAPIHandler) Ask(c *echo.Context) error {
	v, err := h.directorOnly(c)
	if err != nil {
		return err
	}
	var body deckAskBody
	if err := c.Bind(&body); err != nil {
		return apperror.NewBadRequest("invalid request body")
	}
	out, err := h.svc.Ask(c.Request().Context(), c.Param("id"), c.Param("deckID"), v, body.HeroID, body.CardID, body.Offer)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// TakeBackAsk withdraws the ask to one player.
// DELETE /api/v1/campaigns/:id/decks/:deckID/ask/:userID
func (h *DecksAPIHandler) TakeBackAsk(c *echo.Context) error {
	v, err := h.directorOnly(c)
	if err != nil {
		return err
	}
	out, err := h.svc.TakeBackAsk(c.Request().Context(), c.Param("id"), c.Param("deckID"), v, c.Param("userID"))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// Chooser reads a whole deck face up, for a Director to choose a card from.
// GET /api/v1/campaigns/:id/decks/:deckID/chooser
func (h *DecksAPIHandler) Chooser(c *echo.Context) error {
	v, err := h.directorOnly(c)
	if err != nil {
		return err
	}
	out, err := h.svc.Chooser(c.Request().Context(), c.Param("id"), c.Param("deckID"), v)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

type deckDealBody struct {
	CardID string `json:"cardId"`
	To     string `json:"to"`
	HeroID string `json:"heroId"`
}

// DealCard takes a card by name to a hero's hand, to everyone, or to the
// Director ("me").
// POST /api/v1/campaigns/:id/decks/:deckID/deal-card {"cardId","to","heroId"}
func (h *DecksAPIHandler) DealCard(c *echo.Context) error {
	v, err := h.directorOnly(c)
	if err != nil {
		return err
	}
	var body deckDealBody
	if err := c.Bind(&body); err != nil {
		return apperror.NewBadRequest("invalid request body")
	}
	out, err := h.svc.DealCard(c.Request().Context(), c.Param("id"), c.Param("deckID"), v, body.CardID, body.To, body.HeroID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

// SetSameRoom says whether the group plays in one room.
// PUT /api/v1/campaigns/:id/decks/room {"sameRoom"}
func (h *DecksAPIHandler) SetSameRoom(c *echo.Context) error {
	v, err := h.directorOnly(c)
	if err != nil {
		return err
	}
	var body struct {
		SameRoom bool `json:"sameRoom"`
	}
	if err := c.Bind(&body); err != nil {
		return apperror.NewBadRequest("invalid request body")
	}
	if err := h.svc.SetSameRoom(c.Request().Context(), c.Param("id"), v, body.SameRoom); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// Gather takes every card of a deck back and shuffles.
// POST /api/v1/campaigns/:id/decks/:deckID/gather
func (h *DecksAPIHandler) Gather(c *echo.Context) error {
	v, err := h.directorOnly(c)
	if err != nil {
		return err
	}
	out, err := h.svc.Gather(c.Request().Context(), c.Param("id"), c.Param("deckID"), v)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}
