package decks

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"unicode"
	"unicode/utf8"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/middleware"
)

// The deck workshop: the Director's pages for making and running decks. They
// are server rendered; every write goes through the JSON routes in
// handler.go, so a page can never do what a route would refuse. A player or
// scribe is told the page is not there (404), never that it is not theirs.

// Tabs of a deck's page, in the order they are shown.
var workshopTabs = []struct{ Key, Name string }{
	{"cards", "Cards"}, {"look", "Look"}, {"rules", "Rules"}, {"players", "Players"},
}

// tabOf reads a tab key; an unknown one is the first tab.
func tabOf(s string) string {
	for _, t := range workshopTabs {
		if t.Key == s {
			return s
		}
	}
	return workshopTabs[0].Key
}

// director returns the campaign and the viewer, or the 404 a non-Director gets.
func (h *Handler) director(c *echo.Context) (string, Viewer, error) {
	cid, v, err := viewerFrom(c)
	if err != nil {
		return "", Viewer{}, err
	}
	if !v.Director {
		return "", Viewer{}, apperror.NewNotFound("page not found")
	}
	return cid, v, nil
}

// pictureURL is where a card's picture is loaded from: the media route, with
// the 300px thumbnail at row and hand size.
func pictureURL(id string, size CardSize) string {
	if id == "" {
		return ""
	}
	if size == SizeOpen {
		return "/media/" + id
	}
	return "/media/" + id + "/thumb/300"
}

// dirFace is a card's face as a Director's page draws it.
func dirFace(c DirectorCard) Face {
	return Face{CardID: c.ID, Name: c.Name, KindKey: c.KindKey, Words: c.Words, Picture: c.Picture, Corner: c.Corner, Sign: c.Sign, Rare: c.Rare,
		When: printedFrom(c.When), Effects: c.Effects}
}

// upState is the card face up at a size, picture and all.
func upState(c DirectorCard, size CardSize) CardState {
	return FaceUp(dirFace(c), pictureURL(c.Picture, size))
}

// sampleCard is the card the Look tab and the style pickers draw: the deck's
// first card, or a plain sample when it has none.
func sampleCard(d DirectorDeck, kindKey string) DirectorCard {
	var c DirectorCard
	if len(d.Cards) > 0 {
		c = d.Cards[0]
	} else {
		c = DirectorCard{ID: "sample", Name: "A sample card", Corner: "7", Words: "The words of a card sit here, a few short lines."}
	}
	if kindKey != "" {
		c.KindKey = kindKey
	} else if c.KindKey == "" && len(d.Look.Kinds) > 0 {
		c.KindKey = d.Look.Kinds[0].Key
	}
	return c
}

// sampleCardFor is the card a style fan or a choice swatch draws for a look.
func sampleCardFor(l Look, c DirectorCard) DirectorCard {
	if c.KindKey == "" && len(l.Kinds) > 0 {
		c.KindKey = l.Kinds[0].Key
	}
	return c
}

// swatchSample is the look and card a choice's picture draws. A deck with no
// kinds still shows a kind marker and a corner value on its swatches, or the
// rows for those choices would show five identical cards.
func swatchSample(l Look, c DirectorCard) (Look, DirectorCard) {
	if len(l.Kinds) == 0 {
		l.Kinds = []KindDef{{Key: "sample", Name: "Boon", Colour: "indigo", Sign: "round"}}
		c.KindKey = "sample"
	} else if _, ok := kindOf(l, c.KindKey); !ok {
		c.KindKey = l.Kinds[0].Key
	}
	if c.Corner == "" {
		c.Corner = "7"
	}
	return l, c
}

// A page's deck as Directors see it, with the rest of the workshop's reads.
type deckPage struct {
	CampaignID string
	Deck       DirectorDeck
	Roster     Roster
	// Others are the campaign's other decks, for "put it in a deck for keeps".
	Others []DirectorDeck
	Tab    string
	// Card is the card open in the editor, "" for none; Kind is the kind the
	// Look tab's big card wears.
	Card, Kind string
	// Error is a plain sentence a fragment shows when it could not be read.
	Error string
}

func (p deckPage) base() string { return "/campaigns/" + p.CampaignID + "/decks" }

func (p deckPage) pageURL(tab string) string {
	return p.base() + "/workshop/" + p.Deck.ID + "?tab=" + tab
}

func (p deckPage) frag(name string) string {
	return p.base() + "/workshop/" + p.Deck.ID + "/" + name
}

func (p deckPage) cardByID(id string) (DirectorCard, bool) {
	for _, c := range p.Deck.Cards {
		if c.ID == id {
			return c, true
		}
	}
	return DirectorCard{}, false
}

func (p deckPage) heroName(id string) string {
	for _, h := range p.Roster.Heroes {
		if h.ID == id {
			return h.Name
		}
	}
	return ""
}

// totalCards is every copy of the deck, wherever it is.
func (p deckPage) totalCards() int {
	n := p.Deck.Counts
	return n.Pile + n.Shown + n.Hand + n.Play + n.Used + n.Gone
}

// forWhom says who the deck is for, in words.
func (p deckPage) forWhom() string {
	switch p.Deck.Kind {
	case KindHero:
		if n := p.heroName(p.Deck.HolderEntityID); n != "" {
			return "A hero's deck, for " + n
		}
		if p.Deck.HolderEntityID != "" {
			return "A hero's deck"
		}
		return "A hero's deck, for no one yet"
	case KindParty:
		return "The party's deck"
	}
	return "An event deck"
}

// load reads a deck for a Director with everything a page needs.
func (h *Handler) load(c *echo.Context, withOthers bool) (deckPage, error) {
	cid, v, err := h.director(c)
	if err != nil {
		return deckPage{}, err
	}
	ctx := c.Request().Context()
	view, err := h.svc.Get(ctx, cid, c.Param("did"), v)
	if err != nil {
		return deckPage{}, err
	}
	d, ok := view.(DirectorDeck)
	if !ok {
		return deckPage{}, apperror.NewNotFound("page not found")
	}
	roster, err := h.svc.Roster(ctx, cid, v)
	if err != nil {
		return deckPage{}, err
	}
	p := deckPage{CampaignID: cid, Deck: d, Roster: roster, Tab: tabOf(c.QueryParam("tab")), Card: c.QueryParam("card"), Kind: c.QueryParam("kind")}
	if withOthers {
		list, err := h.svc.List(ctx, cid, v)
		if err != nil {
			return deckPage{}, err
		}
		if dl, ok := list.(DirectorList); ok {
			for _, o := range dl.Decks {
				if o.ID != d.ID {
					p.Others = append(p.Others, o)
				}
			}
		}
	}
	return p, nil
}

// WorkshopList handles GET /campaigns/:id/decks/workshop: the Decks app page.
func (h *Handler) WorkshopList(c *echo.Context) error {
	cid, v, err := h.director(c)
	if err != nil {
		return err
	}
	list, err := h.svc.List(c.Request().Context(), cid, v)
	if err != nil {
		return err
	}
	dl, _ := list.(DirectorList)
	// The roster only names heroes and players in the boxes and hover cards;
	// without it the page still lists every deck, unnamed.
	roster, err := h.svc.Roster(c.Request().Context(), cid, v)
	if err != nil {
		slog.Warn("decks: the roster could not be read for the Decks page", slog.String("campaign_id", cid), slog.Any("error", err))
		roster = Roster{}
	}
	return middleware.Render(c, http.StatusOK, WorkshopListPage(cid, deckRows(cid, dl.Decks, roster)))
}

// newPage is what the "making a deck" page draws.
type newPage struct {
	CampaignID string
	Styles     []DeckStyle
	Heroes     []Hero
	// Decks are the campaign's decks, for "Copy a deck".
	Decks []DirectorDeck
	// Tables are the rolling tables, for "From a rolling table".
	Tables TableChoices
	// Ready are the ready-made decks, for "A ready-made deck".
	Ready []ReadyDeck
}

// newStarts are the four ways to start a deck, in the order the tabs show.
var newStarts = []struct{ Key, Name string }{
	{"style", "A style"}, {"ready", "A ready-made deck"}, {"copy", "Copy a deck"}, {"table", "From a rolling table"},
}

// newHint is the one line under a start's body, beside the button.
func newHint(key string) string {
	switch key {
	case "copy":
		return "The copy has the same look, rules and cards, all in the pile. Who may draw, what is in hands or in front of everyone, and what has been used are not copied."
	case "table":
		return "Each line becomes a card in the Plain style: its name, its words, and its weight as copies."
	case "ready":
		return "The deck comes with its look, kinds and cards written. Change any of it later, or add your own pictures to the cards."
	}
	return "A style sets the border, shape, back, finish and turn-over at once. Everything can be changed later on the Look tab."
}

func linesWords(n int) string {
	if n == 1 {
		return "1 line"
	}
	return strconv.Itoa(n) + " lines"
}

// WorkshopNew handles GET /campaigns/:id/decks/workshop/new.
func (h *Handler) WorkshopNew(c *echo.Context) error {
	cid, v, err := h.director(c)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	roster, err := h.svc.Roster(ctx, cid, v)
	if err != nil {
		return err
	}
	list, err := h.svc.List(ctx, cid, v)
	if err != nil {
		return err
	}
	dl, _ := list.(DirectorList)
	tables, err := h.svc.RollingTables(ctx, cid, v)
	if err != nil {
		return err
	}
	return middleware.Render(c, http.StatusOK, WorkshopNewPage(newPage{CampaignID: cid, Styles: DeckStyles(), Heroes: roster.Heroes, Decks: dl.Decks, Tables: tables, Ready: ReadyDecks()}))
}

// CreateFrom handles POST /campaigns/:id/decks/from: a deck started from
// another deck or a rolling table. The Director check comes first, so anyone
// else is told 404 before the body is read or the service is asked.
func (h *Handler) CreateFrom(c *echo.Context) error {
	cid, v, err := h.director(c)
	if err != nil {
		return err
	}
	var in CreateFromInput
	if err := bind(c, &in, false); err != nil {
		return err
	}
	deck, report, err := h.svc.CreateFrom(c.Request().Context(), cid, v, in)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, struct {
		Deck   DeckView   `json:"deck"`
		Report FromReport `json:"report"`
	}{deck, report})
}

// WorkshopDeck handles GET /campaigns/:id/decks/workshop/:did.
func (h *Handler) WorkshopDeck(c *echo.Context) error {
	p, err := h.load(c, true)
	if err != nil {
		return err
	}
	return middleware.Render(c, http.StatusOK, WorkshopDeckPage(p))
}

// WorkshopTable handles the table row's fragment.
func (h *Handler) WorkshopTable(c *echo.Context) error {
	p, err := h.load(c, true)
	if err != nil {
		return err
	}
	return middleware.Render(c, http.StatusOK, DeckTable(p))
}

// WorkshopTab handles one tab's fragment.
func (h *Handler) WorkshopTab(tab string) echo.HandlerFunc {
	return func(c *echo.Context) error {
		p, err := h.load(c, false)
		if err != nil {
			return err
		}
		p.Tab = tab
		return middleware.Render(c, http.StatusOK, deckTabPanel(p))
	}
}

// ---- table row -----------------------------------------------------------

// shownCard is one card in the shown spot.
type shownCard struct {
	CopyID string
	Card   DirectorCard
}

// playCard is one card in play, with where it lies.
type playCard struct {
	CopyID string
	Card   DirectorCard
	Where  string
}

// tableView is the table row: the pile, the shown spot, the used pile and
// what is in play, read from the deck a Director holds.
type tableView struct {
	Pile, Used, InHands int
	// MaxDraw is how many a draw may take now: five less what is shown.
	MaxDraw  int
	Shown    []shownCard
	UsedTop  *DirectorCard
	Play     []playCard
	Held     []heldCard
	HasHeros bool
}

// heldCard is a copy in a hand, with what a Director may know of how its
// holder has treated it: turned over or not, shown or not, asking to play it.
type heldCard struct {
	CopyID string
	Card   DirectorCard
	Where  string
	Turned bool
	Shown  bool
	// Everyone is a card a Director turned over for the whole campaign.
	Everyone bool
	Asked    bool
}

func (p deckPage) table() tableView {
	d := p.Deck
	byID := map[string]DirectorCard{}
	for _, c := range d.Cards {
		byID[c.ID] = c
	}
	cps := append([]DirectorCopy(nil), d.Copies...)
	sort.SliceStable(cps, func(i, j int) bool { return cps[i].MovedAt.Before(cps[j].MovedAt) })
	t := tableView{Pile: d.Counts.Pile, Used: d.Counts.Used, InHands: d.Counts.Hand, HasHeros: len(p.Roster.Heroes) > 0}
	for _, cp := range cps {
		card, ok := byID[cp.CardID]
		if !ok {
			continue
		}
		switch cp.Zone {
		case ZoneShown:
			t.Shown = append(t.Shown, shownCard{cp.ID, card})
		case ZoneUsed:
			cc := card
			t.UsedTop = &cc
		case ZoneHand:
			where := "the party's hand"
			if cp.HolderEntityID != "" {
				where = p.heroName(cp.HolderEntityID)
				if where == "" {
					where = "a hero"
				}
			}
			t.Held = append(t.Held, heldCard{CopyID: cp.ID, Card: card, Where: where, Turned: cp.FaceUp, Shown: cp.Open, Everyone: cp.Open && cp.Everyone, Asked: cp.AskedAt != nil})
		case ZonePlay:
			where := "everyone"
			if cp.HolderEntityID != "" {
				where = p.heroName(cp.HolderEntityID)
				if where == "" {
					where = "a hero"
				}
			}
			t.Play = append(t.Play, playCard{cp.ID, card, where})
		}
	}
	t.MaxDraw = MaxShown - len(t.Shown)
	if t.MaxDraw > MaxDrawCount {
		t.MaxDraw = MaxDrawCount
	}
	if t.MaxDraw < 0 {
		t.MaxDraw = 0
	}
	return t
}

// heldGroup is the cards one holder keeps in hand, in the order they were
// last moved, so a long hand is one line and one row instead of a column.
type heldGroup struct {
	Where string
	Cards []heldCard
}

// playGroup is the cards in play in one place, grouped the same way.
type playGroup struct {
	Where string
	Cards []playCard
}

// heldGroups groups the held cards by holder, holders in the order they first appear.
func (t tableView) heldGroups() []heldGroup {
	var out []heldGroup
	at := map[string]int{}
	for _, h := range t.Held {
		i, ok := at[h.Where]
		if !ok {
			i = len(out)
			at[h.Where] = i
			out = append(out, heldGroup{Where: h.Where})
		}
		out[i].Cards = append(out[i].Cards, h)
	}
	return out
}

// playGroups groups the cards in play by where they lie.
func (t tableView) playGroups() []playGroup {
	var out []playGroup
	at := map[string]int{}
	for _, c := range t.Play {
		i, ok := at[c.Where]
		if !ok {
			i = len(out)
			at[c.Where] = i
			out = append(out, playGroup{Where: c.Where})
		}
		out[i].Cards = append(out[i].Cards, c)
	}
	return out
}

// holdsWords is the line under a holder's name: how many cards they hold.
func holdsWords(n int) string {
	if n == 1 {
		return "holds 1 card"
	}
	return "holds " + strconv.Itoa(n) + " cards"
}

// upperFirst starts a place's name with a capital where it opens a line
// ("the party's hand" is named at the head of its group).
func upperFirst(s string) string {
	if s == "" {
		return s
	}
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}

// left says how many are in the pile, in words.
func (t tableView) left() string { return strconv.Itoa(t.Pile) + " left" }

func boolWord(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// fanLook is a style's look with one kind, so its sample face wears a marker.
func fanLook(s DeckStyle) Look {
	l := s.Look()
	col := s.Colour
	if col == "" {
		col = "violet"
	}
	l.Kinds = []KindDef{{Key: "sample", Name: "Boon", Colour: col, Sign: "round"}}
	return l
}

func fanFace() Face {
	return Face{CardID: "sample", Name: "A sample card", KindKey: "sample", Corner: "7", Words: "Words go here."}
}

// playerRow is one member on the Players tab.
type playerRow struct {
	UserID, Name, Left string
	Chosen             bool
}

// playerRows lists the campaign's players and scribes (Directors always draw)
// with whether the deck has chosen them and how many draws they have left.
func (p deckPage) playerRows() []playerRow {
	chosen := map[string]DirectorPlayer{}
	for _, pl := range p.Deck.Players {
		chosen[pl.UserID] = pl
	}
	var out []playerRow
	for _, m := range p.Roster.Members {
		if m.Director {
			continue
		}
		r := playerRow{UserID: m.UserID, Name: m.Name}
		if r.Name == "" {
			r.Name = "A player"
		}
		if c, ok := chosen[m.UserID]; ok {
			r.Chosen = true
			if c.DrawsLeft != nil {
				r.Left = strconv.Itoa(*c.DrawsLeft)
			}
		}
		out = append(out, r)
	}
	return out
}

// styleJSON is a style as the look body the deck routes take, so the page
// sends exactly what the style says and the service checks it as any look.
func styleJSON(s DeckStyle) string {
	b, err := json.Marshal(s.LookInput())
	if err != nil {
		return "{}"
	}
	return string(b)
}

// askChoice is a hero whose player the Director can ask to draw: Who is the
// player's name, Hero the hero's. UserID is the player's, so a caller can
// match an open ask by person rather than by a name two players may share.
type askChoice struct {
	HeroID, UserID, Who, Hero string
}

// askSent is an open ask on the deck, worded by the asked player's name.
type askSent struct {
	UserID, Who string
	// Offer is how many cards they pick from; 0 is a blind draw.
	Offer int
	// CardID is the card chosen for them, "" when chance decides.
	CardID string
}

// Words says what the asked player was asked to do.
func (a askSent) Words() string {
	if a.Offer > 0 {
		return a.Who + " is asked to pick one of " + countWord(a.Offer) + "."
	}
	return a.Who + " is asked to draw one card."
}

// countWord says an offer's size, which is two when a deck had no third card.
func countWord(n int) string {
	if n == 2 {
		return "two"
	}
	return "three"
}

// askChoices lists the heroes played by a current player, in the roster's
// order. A hero deck offers only its own hero.
func (p deckPage) askChoices() []askChoice {
	return askOptions(p.Deck.Kind, p.Deck.HolderEntityID, p.Roster.Heroes, p.Roster.Members)
}

// asksSent words the deck's open asks for the table row.
func (p deckPage) asksSent() []askSent {
	return asksWorded(p.Deck.Asks, p.Roster.Members)
}

func askOptions(kind, holder string, heroes []Hero, members []Member) []askChoice {
	names := map[string]string{}
	for _, m := range members {
		if !m.Director {
			names[m.UserID] = memberName(m)
		}
	}
	out := []askChoice{}
	for _, h := range heroes {
		who, ok := names[h.OwnerUserID]
		if h.OwnerUserID == "" || !ok {
			continue
		}
		if kind == KindHero && h.ID != holder {
			continue
		}
		out = append(out, askChoice{HeroID: h.ID, UserID: h.OwnerUserID, Who: who, Hero: h.Name})
	}
	return out
}

func asksWorded(asks []DirectorAsk, members []Member) []askSent {
	out := []askSent{}
	for _, a := range asks {
		who := "A player"
		for _, m := range members {
			if m.UserID == a.UserID {
				who = memberName(m)
			}
		}
		out = append(out, askSent{UserID: a.UserID, Who: who, Offer: a.Offer, CardID: a.CardID})
	}
	return out
}

// memberName is how a member is named on the table row.
func memberName(m Member) string {
	if m.Name != "" {
		return m.Name
	}
	return "A player"
}

// inPileCards are the deck's cards with a copy in the pile, in card order:
// the only ones a draw could take, so the only ones "Their card" offers.
func (p deckPage) inPileCards() []DirectorCard {
	in := map[string]bool{}
	for _, c := range p.Deck.Copies {
		if c.Zone == ZonePile {
			in[c.CardID] = true
		}
	}
	out := []DirectorCard{}
	for _, c := range p.Deck.Cards {
		if in[c.ID] {
			out = append(out, c)
		}
	}
	return out
}

// runePalette is the colour class the rune picker draws in: the card's kind's
// colour, so each rune shows as it will on the card. A card with no kind
// draws in the campaign's colour.
func runePalette(l Look, kindKey string) string {
	if k, ok := kindOf(l, kindKey); ok {
		return paletteOf(k.Colour)
	}
	return ""
}
