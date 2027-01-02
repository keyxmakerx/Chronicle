package decks

import (
	"bytes"
	"context"
	"net/http"

	"github.com/a-h/templ"
	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/templates/layouts"
)

// The routes behind the Card decks section and the draw overlay. Each reads
// through one service call; the player ones only reach the player types.

// ScreenComponent is the section body, for a caller (the DM Screen) that draws
// it inside its own card.
func ScreenComponent(v *ScreenView) templ.Component { return ScreenBody(v) }

// markup renders a component to a string for a JSON field.
func markup(ctx context.Context, c templ.Component) (string, error) {
	var buf bytes.Buffer
	if err := c.Render(ctx, &buf); err != nil {
		return "", apperror.NewInternal(err)
	}
	return buf.String(), nil
}

// ScreenFragment handles GET /campaigns/:id/decks/screen: the section body.
func (h *Handler) ScreenFragment(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	view, err := h.svc.Screen(c.Request().Context(), cid, v)
	if err != nil {
		return err
	}
	return middleware.Render(c, http.StatusOK, ScreenBody(view))
}

// ChooserFragment handles GET /campaigns/:id/decks/:did/chooser: the deck face
// up, for a Director to choose a card from.
func (h *Handler) ChooserFragment(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	view, err := h.svc.Chooser(c.Request().Context(), cid, c.Param("did"), v)
	if err != nil {
		return err
	}
	return middleware.Render(c, http.StatusOK, DeckChooser(view))
}

// setPicksInput is the body of PUT /decks/screen/picks.
type setPicksInput struct {
	DeckIDs []string `json:"deckIds"`
}

// SetScreenPicks handles PUT /campaigns/:id/decks/screen/picks.
func (h *Handler) SetScreenPicks(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	var in setPicksInput
	if err := bind(c, &in, false); err != nil {
		return err
	}
	if err := h.svc.SetScreenPicks(c.Request().Context(), cid, v, in.DeckIDs); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// SetSameRoom handles PUT /campaigns/:id/decks/screen/room.
func (h *Handler) SetSameRoom(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	var in struct {
		SameRoom bool `json:"sameRoom"`
	}
	if err := bind(c, &in, false); err != nil {
		return err
	}
	if err := h.svc.SetSameRoom(c.Request().Context(), cid, v, in.SameRoom); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

type shownJSON struct {
	CopyID string `json:"copyId"`
	HTML   string `json:"html"`
}

// offerJSON is one card of an offer: its place, which is what a pick names,
// and the card as drawn. It carries no card id.
type offerJSON struct {
	Place int    `json:"place"`
	Gone  bool   `json:"gone,omitempty"`
	HTML  string `json:"html"`
}

type drawViewJSON struct {
	DeckID    string `json:"deckId"`
	Name      string `json:"name"`
	Sub       string `json:"sub"`
	Shape     string `json:"shape"`
	Turn      string `json:"turn"`
	Pile      *int   `json:"pile"`
	Fan       int    `json:"fan"`
	BackHTML  string `json:"backHtml"`
	CanDraw   bool   `json:"canDraw"`
	CanShow   bool   `json:"canShow"`
	Refusal   string `json:"refusal"`
	DrawsLeft *int   `json:"drawsLeft"`
	HeroID    string `json:"heroId"`
	// Asked, on a player's draw that answers an ask, is the overlay's
	// heading for it.
	Asked *askedJSON `json:"asked,omitempty"`
	// Offer is the cards an asked player picks one of, and AskKey the ask a
	// pick answers.
	Offer  []offerJSON `json:"offer,omitempty"`
	AskKey string      `json:"askKey,omitempty"`
	Shown  []shownJSON `json:"shown"`
}

// DrawView handles GET /campaigns/:id/decks/:did/draw-view.
func (h *Handler) DrawView(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	preview := c.QueryParam("preview") == "1"
	var dv *DrawView
	if preview {
		dv, err = h.svc.PreviewDrawView(ctx, cid, c.Param("did"), v)
	} else {
		dv, err = h.svc.DrawView(ctx, cid, c.Param("did"), v)
	}
	if err != nil {
		return err
	}
	back, err := markup(ctx, CardBack(dv.Look, SizeHand))
	if err != nil {
		return err
	}
	out := drawViewJSON{DeckID: dv.DeckID, Name: dv.Name, Sub: dv.Sub, Shape: dv.Shape, Turn: dv.Turn, Pile: dv.Pile, Fan: dv.Fan,
		BackHTML: back, CanDraw: dv.CanDraw, CanShow: dv.CanShow, Refusal: dv.Refusal, DrawsLeft: dv.DrawsLeft, HeroID: dv.HeroID, Shown: []shownJSON{}}
	if dv.Asked {
		out.Asked = &askedJSON{Title: askedTitle(layouts.GMTerm(ctx)), Sub: askedSub(dv.Name, dv.AskedFor)}
		if len(dv.Offer) > 0 {
			out.Asked = &askedJSON{Title: pickTitle(layouts.GMTerm(ctx)), Sub: pickSub(dv.Name, dv.AskedFor)}
		}
	}
	if preview {
		out.Asked = &askedJSON{Title: askedTitle(layouts.GMTerm(ctx)), Sub: dv.Name + " · a preview: nothing is drawn"}
	}
	out.AskKey = dv.AskKey
	for _, o := range dv.Offer {
		html, err := markup(ctx, drawnCard(dv.Look, o.Face))
		if err != nil {
			return err
		}
		out.Offer = append(out.Offer, offerJSON{Place: o.Place, Gone: o.Gone, HTML: html})
	}
	for _, s := range dv.Shown {
		html, err := markup(ctx, drawnCard(dv.Look, s.Face))
		if err != nil {
			return err
		}
		out.Shown = append(out.Shown, shownJSON{CopyID: s.CopyID, HTML: html})
	}
	return c.JSON(http.StatusOK, out)
}

// PreviewFaceFragment handles GET /campaigns/:id/decks/:did/preview-face: the
// card a player's draw would take now, or ?card= the one about to be chosen,
// for a Director's preview. Nothing moves.
func (h *Handler) PreviewFaceFragment(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	card, err := h.svc.PreviewCard(c.Request().Context(), cid, c.Param("did"), v, c.QueryParam("card"))
	if err != nil {
		return err
	}
	return middleware.Render(c, http.StatusOK, ShownFace(card))
}

// ShownFaceFragment handles GET /campaigns/:id/decks/:did/copies/:copy/face.
func (h *Handler) ShownFaceFragment(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	card, err := h.svc.ShownFace(c.Request().Context(), cid, c.Param("did"), c.Param("copy"), v)
	if err != nil {
		return err
	}
	return middleware.Render(c, http.StatusOK, ShownFace(card))
}

type freshJSON struct {
	DeckID   string `json:"deckId"`
	CopyID   string `json:"copyId"`
	DeckName string `json:"deckName"`
	Sub      string `json:"sub"`
	BackHTML string `json:"backHtml"`
	Turn     string `json:"turn"`
	Shape    string `json:"shape"`
}

// FreshCards handles GET /campaigns/:id/decks/hand/fresh.
func (h *Handler) FreshCards(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	cards, err := h.svc.FreshCards(ctx, cid, v)
	if err != nil {
		return err
	}
	asks, err := h.svc.AskedDraws(ctx, cid, v)
	if err != nil {
		return err
	}
	out := struct {
		Cards []freshJSON `json:"cards"`
		// Asks are the Director's asks to draw waiting for this player, so the
		// screen can pop up the draw.
		Asks []askJSON `json:"asks"`
	}{Cards: []freshJSON{}, Asks: []askJSON{}}
	for _, a := range asks {
		out.Asks = append(out.Asks, askJSON(a))
	}
	for _, f := range cards {
		back, err := markup(ctx, CardBack(f.Look, SizeHand))
		if err != nil {
			return err
		}
		out.Cards = append(out.Cards, freshJSON{DeckID: f.DeckID, CopyID: f.CopyID, DeckName: f.DeckName, Sub: f.Sub,
			BackHTML: back, Turn: f.Look.Turn, Shape: f.Look.Shape})
	}
	return c.JSON(http.StatusOK, out)
}

// FreshSeen handles POST /campaigns/:id/decks/hand/fresh/:copy/seen.
func (h *Handler) FreshSeen(c *echo.Context) error {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return err
	}
	if err := h.svc.MarkFreshSeen(c.Request().Context(), cid, c.Param("copy"), v); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// askedJSON heads the draw overlay for an ask: "Your Director asks you to
// draw", then "Tyne Says · one card, for Tyne".
type askedJSON struct {
	Title string `json:"title"`
	Sub   string `json:"sub"`
}

// askJSON is one waiting ask to draw on the fresh list.
type askJSON struct {
	DeckID   string `json:"deckId"`
	DeckName string `json:"deckName"`
	HeroID   string `json:"heroId"`
	// Offer is how many cards they pick from; 0 is a blind draw.
	Offer int    `json:"offer"`
	Key   string `json:"key"`
}
