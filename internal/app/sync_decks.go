package app

// sync_decks.go gives the Foundry module's GM client the card decks over the
// sync API. The sync handler has already checked the key is the owner's or a
// co-DM's and resolved who the call runs as; this adapter checks the Card
// decks add-on, calls the decks service as that viewer, and turns its views
// into camelCase JSON. Only player-safe types are read for a player: the
// hand view is built from PlayerDeck alone, so a hidden field cannot leak.

import (
	"context"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/decks"
	"github.com/keyxmakerx/chronicle/internal/plugins/syncapi"
)

// syncDecksAdapter implements syncapi.DecksSyncService. svc is attached
// once the decks service is built; until then a call is not found.
type syncDecksAdapter struct {
	svc decks.Service
	on  func(ctx context.Context, campaignID string) bool
}

var _ syncapi.DecksSyncService = (*syncDecksAdapter)(nil)

func (a *syncDecksAdapter) attach(svc decks.Service, on func(ctx context.Context, campaignID string) bool) {
	a.svc, a.on = svc, on
}

// ready answers like a missing route when decks are unavailable or switched
// off for the campaign, so the module shows nothing rather than an error.
func (a *syncDecksAdapter) ready(ctx context.Context, campaignID string) error {
	if a.svc == nil || a.on == nil || !a.on(ctx, campaignID) {
		return apperror.NewNotFound("card decks are not switched on")
	}
	return nil
}

func deckViewer(v syncapi.BoardViewer) decks.Viewer {
	return decks.Viewer{UserID: v.UserID, MemberRole: v.MemberRole, VisibilityRole: v.VisibilityRole, Director: v.Director}
}

type syncDeckKind struct {
	Key    string `json:"key"`
	Name   string `json:"name"`
	Colour string `json:"colour"`
}

type syncDeckCard struct {
	DeckID string           `json:"deckId"`
	Copy   decks.PlayerCopy `json:"copy"`
}

type syncDeckHero struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type syncHandSpot struct {
	HeroID string         `json:"heroId"`
	Name   string         `json:"name"`
	Acts   bool           `json:"acts"`
	Hand   []syncDeckCard `json:"hand"`
	Play   []syncDeckCard `json:"play"`
}

type syncHandParty struct {
	DeckID string         `json:"deckId"`
	Pile   *int           `json:"pile"`
	Hand   []syncDeckCard `json:"hand"`
	Used   []syncDeckCard `json:"used"`
}

type syncHandOther struct {
	HeroID   string       `json:"heroId"`
	HeroName string       `json:"heroName"`
	DeckID   string       `json:"deckId"`
	Count    int          `json:"count"`
	Faces    []decks.Face `json:"faces"`
}

type syncHandDraw struct {
	DeckID    string            `json:"deckId"`
	Pile      *int              `json:"pile"`
	Kinds     []decks.KindCount `json:"kinds"`
	DrawsLeft *int              `json:"drawsLeft"`
	CanDraw   bool              `json:"canDraw"`
	Invited   bool              `json:"invited"`
	Heroes    []syncDeckHero    `json:"heroes"`
}

type syncTableCards struct {
	DeckID string            `json:"deckId"`
	Cards  []decks.TableCard `json:"cards"`
}

// syncDeckInfo names a deck once, so each card carries only its deck id.
type syncDeckInfo struct {
	Name  string         `json:"name"`
	Kind  string         `json:"kind,omitempty"`
	Kinds []syncDeckKind `json:"kinds"`
	// Look is the deck's look, so the module can draw Chronicle's own card.
	Look decks.Look `json:"look"`
	// Discard is whether the deck lets a player discard from their own hand.
	Discard bool `json:"discard"`
	// CanPeek is whether the viewer may look at the deck's face-down cards in
	// their own hands, and ShowAll whether Show reaches every player.
	CanPeek bool `json:"canPeek,omitempty"`
	ShowAll bool `json:"showAll,omitempty"`
}

type syncHandView struct {
	Decks  map[string]syncDeckInfo `json:"decks"`
	Mine   []syncHandSpot          `json:"mine"`
	Party  []syncHandParty         `json:"party"`
	Table  []syncTableCards        `json:"table"`
	Others []syncHandOther         `json:"others"`
	Draws  []syncHandDraw          `json:"draws"`
	// Asks are the Director's asks to draw waiting for this member, so the
	// module can pop up the draw; empty for anyone else.
	Asks []syncHandAsk `json:"asks"`
}

type syncHandAsk struct {
	DeckID   string `json:"deckId"`
	DeckName string `json:"deckName"`
	HeroID   string `json:"heroId"`
	// Offer is how many cards they pick from; 0 is a blind draw.
	Offer int    `json:"offer"`
	Key   string `json:"key"`
	// Cards are the cards to pick one of, face up, each named by its place. A
	// card whose last copy has left the pile since is gone and carries no face.
	Cards []syncOffered `json:"cards"`
}

type syncOffered struct {
	Place int         `json:"place"`
	Gone  bool        `json:"gone"`
	Face  *decks.Face `json:"face"`
}

func deckKinds(l decks.Look) []syncDeckKind {
	out := make([]syncDeckKind, 0, len(l.Kinds))
	for _, k := range l.Kinds {
		out = append(out, syncDeckKind{Key: k.Key, Name: k.Name, Colour: k.Colour})
	}
	return out
}

// deckLook is the look as sent: the same one Chronicle draws every player's
// card backs and faces from, with kinds never null.
func deckLook(l decks.Look) decks.Look {
	if l.Kinds == nil {
		l.Kinds = []decks.KindDef{}
	}
	return l
}

func deckHeroes(list []decks.Hero) []syncDeckHero {
	out := make([]syncDeckHero, 0, len(list))
	for _, h := range list {
		out = append(out, syncDeckHero{ID: h.ID, Name: h.Name})
	}
	return out
}

func (a *syncDecksAdapter) Hand(ctx context.Context, campaignID string, v syncapi.BoardViewer) (any, error) {
	if err := a.ready(ctx, campaignID); err != nil {
		return nil, err
	}
	hv, err := a.svc.Hand(ctx, campaignID, deckViewer(v))
	if err != nil {
		return nil, err
	}
	asks, err := a.svc.AskedDraws(ctx, campaignID, deckViewer(v))
	if err != nil {
		return nil, err
	}
	out := handJSON(hv)
	for _, k := range asks {
		ask := syncHandAsk{DeckID: k.DeckID, DeckName: k.DeckName, HeroID: k.HeroID, Offer: k.Offer, Key: k.Key, Cards: []syncOffered{}}
		if k.Offer > 0 {
			dv, err := a.svc.DrawView(ctx, campaignID, k.DeckID, deckViewer(v))
			if err != nil {
				return nil, err
			}
			for _, o := range dv.Offer {
				c := syncOffered{Place: o.Place, Gone: o.Gone}
				if !o.Gone {
					f := o.Face
					c.Face = &f
				}
				ask.Cards = append(ask.Cards, c)
			}
			if _, ok := out.Decks[k.DeckID]; !ok {
				out.Decks[k.DeckID] = syncDeckInfo{Name: k.DeckName, Kinds: deckKinds(dv.Look), Look: deckLook(dv.Look)}
			}
		}
		out.Asks = append(out.Asks, ask)
	}
	return out, nil
}

// handJSON is the hand view as the module reads it. Every list is non-nil so
// the module never has to tell null from empty.
func handJSON(hv *decks.HandView) syncHandView {
	out := syncHandView{Decks: map[string]syncDeckInfo{}, Mine: []syncHandSpot{}, Party: []syncHandParty{},
		Table: []syncTableCards{}, Others: []syncHandOther{}, Draws: []syncHandDraw{}, Asks: []syncHandAsk{}}
	if hv == nil {
		return out
	}
	name := func(id, n, kind string, l decks.Look) {
		if _, ok := out.Decks[id]; !ok {
			out.Decks[id] = syncDeckInfo{Name: n, Kind: kind, Kinds: deckKinds(l), Look: deckLook(l)}
		}
	}
	// Only a held card says what its deck lets its holder do.
	allows := func(c decks.HandCard) {
		if d, ok := out.Decks[c.DeckID]; ok {
			d.Discard, d.CanPeek, d.ShowAll = d.Discard || c.Discard, d.CanPeek || c.Peek, d.ShowAll || c.ShowAll
			out.Decks[c.DeckID] = d
		}
	}
	cards := func(list []decks.HandCard) []syncDeckCard {
		r := make([]syncDeckCard, 0, len(list))
		for _, c := range list {
			name(c.DeckID, c.DeckName, "", c.Look)
			allows(c)
			r = append(r, syncDeckCard{DeckID: c.DeckID, Copy: c.Copy})
		}
		return r
	}
	for _, s := range hv.Mine {
		out.Mine = append(out.Mine, syncHandSpot{HeroID: s.HeroID, Name: s.Name, Acts: s.Acts, Hand: cards(s.Hand), Play: cards(s.Play)})
	}
	for _, p := range hv.Party {
		name(p.DeckID, p.DeckName, decks.KindParty, p.Look)
		out.Party = append(out.Party, syncHandParty{DeckID: p.DeckID, Pile: p.Pile, Hand: cards(p.Hand), Used: cards(p.Used)})
	}
	for _, t := range hv.Table {
		name(t.DeckID, t.Name, t.Kind, t.Look)
		tc := t.Cards
		if tc == nil {
			tc = []decks.TableCard{}
		}
		out.Table = append(out.Table, syncTableCards{DeckID: t.DeckID, Cards: tc})
	}
	for _, o := range hv.Others {
		name(o.DeckID, o.DeckName, "", o.Look)
		f := o.Faces
		if f == nil {
			f = []decks.Face{}
		}
		out.Others = append(out.Others, syncHandOther{HeroID: o.HeroID, HeroName: o.HeroName, DeckID: o.DeckID, Count: o.Count, Faces: f})
	}
	for _, d := range hv.Draws {
		name(d.DeckID, d.DeckName, "", d.Look)
		k := d.Kinds
		if k == nil {
			k = []decks.KindCount{}
		}
		out.Draws = append(out.Draws, syncHandDraw{DeckID: d.DeckID, Pile: d.Pile, Kinds: k, DrawsLeft: d.DrawsLeft,
			CanDraw: d.CanDraw, Invited: d.Invited, Heroes: deckHeroes(d.Heroes)})
	}
	return out
}

type syncScreenShown struct {
	CopyID string     `json:"copyId"`
	Face   decks.Face `json:"face"`
}

type syncScreenDeck struct {
	ID    string            `json:"id"`
	Name  string            `json:"name"`
	Kind  string            `json:"kind"`
	Kinds []syncDeckKind    `json:"kinds"`
	Look  decks.Look        `json:"look"`
	Pile  int               `json:"pile"`
	Drawn []syncScreenShown `json:"drawn"`
	// Picked is whether the Director chose this deck for the Card decks
	// section; the module lists picked decks first.
	Picked bool `json:"picked"`
	// Askable are the heroes whose player may be asked to draw from this
	// deck; Asked are the open asks.
	Askable []syncAskable `json:"askable"`
	Asked   []syncAsked   `json:"asked"`
}

type syncAskable struct {
	HeroID string `json:"heroId"`
	UserID string `json:"userId"`
	Hero   string `json:"hero"`
	Player string `json:"player"`
}

type syncAsked struct {
	UserID string `json:"userId"`
	Player string `json:"player"`
}

type syncScreenView struct {
	Decks  []syncScreenDeck `json:"decks"`
	Heroes []syncScreenHero `json:"heroes"`
	Total  int              `json:"total"`
	// Asks are the open asks with the cards behind them, and Out every card a
	// hero, the party or everyone has.
	Asks []syncScreenAsk `json:"asks"`
	Out  []syncScreenOut `json:"out"`
	// Peeks says some deck lets players peek; SameRoom that none does now.
	Peeks    bool `json:"peeks"`
	SameRoom bool `json:"sameRoom"`
}

// syncScreenHero is a hero a card can go to; Player says somebody plays them,
// so they can be asked to draw.
type syncScreenHero struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Player bool   `json:"player"`
}

type syncScreenAsk struct {
	DeckID string       `json:"deckId"`
	UserID string       `json:"userId"`
	HeroID string       `json:"heroId"`
	Words  string       `json:"words"`
	Cards  []decks.Face `json:"cards"`
}

// syncScreenOut is what one hero holds; an empty heroId is the party's hand
// and the cards in front of everyone.
type syncScreenOut struct {
	HeroID string              `json:"heroId"`
	Name   string              `json:"name"`
	Cards  []syncScreenOutCard `json:"cards"`
}

type syncScreenOutCard struct {
	DeckID string     `json:"deckId"`
	CopyID string     `json:"copyId"`
	Face   decks.Face `json:"face"`
	// Status says who has seen the card; CanReveal is one not everyone sees.
	Status    string `json:"status"`
	CanReveal bool   `json:"canReveal"`
}

func (a *syncDecksAdapter) Screen(ctx context.Context, campaignID string, v syncapi.BoardViewer) (any, error) {
	if !v.Director {
		return nil, apperror.NewNotFound("page not found")
	}
	if err := a.ready(ctx, campaignID); err != nil {
		return nil, err
	}
	sv, err := a.svc.Screen(ctx, campaignID, deckViewer(v))
	if err != nil {
		return nil, err
	}
	return screenJSON(sv), nil
}

func screenJSON(sv *decks.ScreenView) syncScreenView {
	out := syncScreenView{Decks: []syncScreenDeck{}, Heroes: []syncScreenHero{}, Asks: []syncScreenAsk{}, Out: []syncScreenOut{}}
	if sv == nil {
		return out
	}
	add := func(list []decks.ScreenDeck, picked bool) {
		for _, d := range list {
			drawn := make([]syncScreenShown, 0, len(d.Drawn))
			for _, s := range d.Drawn {
				drawn = append(drawn, syncScreenShown{CopyID: s.CopyID, Face: s.Face})
			}
			askable := make([]syncAskable, 0, len(d.Ask))
			for _, k := range d.AskChoices() {
				askable = append(askable, syncAskable{HeroID: k.HeroID, UserID: k.UserID, Hero: k.Hero, Player: k.Who})
			}
			asked := make([]syncAsked, 0, len(d.Asked))
			for _, k := range d.AskedPlayers() {
				asked = append(asked, syncAsked{UserID: k.UserID, Player: k.Who})
			}
			out.Decks = append(out.Decks, syncScreenDeck{ID: d.ID, Name: d.Name, Kind: d.Kind, Kinds: deckKinds(d.Look),
				Look: deckLook(d.Look), Pile: d.Pile, Drawn: drawn, Picked: picked, Askable: askable, Asked: asked})
		}
	}
	add(sv.Shown, true)
	add(sv.Rest, false)
	for _, h := range sv.Heroes {
		out.Heroes = append(out.Heroes, syncScreenHero{ID: h.ID, Name: h.Name, Player: h.Player})
	}
	for _, k := range sv.Asks {
		sa := syncScreenAsk{DeckID: k.Deck.ID, UserID: k.UserID, HeroID: k.Hero.ID, Words: k.Words, Cards: k.Cards}
		if sa.Cards == nil {
			sa.Cards = []decks.Face{}
		}
		out.Asks = append(out.Asks, sa)
	}
	for _, o := range sv.Out {
		so := syncScreenOut{Cards: make([]syncScreenOutCard, 0, len(o.Cards))}
		if o.Hero != nil {
			so.HeroID, so.Name = o.Hero.ID, o.Hero.Name
		}
		for _, c := range o.Cards {
			so.Cards = append(so.Cards, syncScreenOutCard{DeckID: c.Deck.ID, CopyID: c.CopyID, Face: c.Face, Status: c.Status, CanReveal: c.CanReveal})
		}
		out.Out = append(out.Out, so)
	}
	out.Total, out.Peeks, out.SameRoom = sv.Total, sv.Peeks, sv.SameRoom
	return out
}

// syncDeckMoved is what a draw or move answers: the copies it touched. The
// module reads the hand or screen again for everything else, so a Director
// deck view never travels on a path that also serves players.
type syncDeckMoved struct {
	CopyIDs []string `json:"copyIds"`
}

// syncDeckPeek is a face-down card read by its holder, which nothing else the
// module reads ever carries.
type syncDeckPeek struct {
	CopyIDs []string    `json:"copyIds"`
	Face    *decks.Face `json:"face"`
	Look    decks.Look  `json:"look"`
}

func (a *syncDecksAdapter) SetSameRoom(ctx context.Context, campaignID string, v syncapi.BoardViewer, same bool) error {
	if err := a.ready(ctx, campaignID); err != nil {
		return err
	}
	return a.svc.SetSameRoom(ctx, campaignID, deckViewer(v), same)
}

func (a *syncDecksAdapter) Draw(ctx context.Context, campaignID, deckID string, v syncapi.BoardViewer, in syncapi.DeckDraw) (any, error) {
	if err := a.ready(ctx, campaignID); err != nil {
		return nil, err
	}
	res, err := a.svc.Draw(ctx, campaignID, deckID, deckViewer(v), decks.DrawInput{HeroID: in.HeroID, Count: in.Count, Pick: in.Pick, AskKey: in.AskKey})
	if err != nil {
		return nil, err
	}
	ids := []string{}
	if res != nil && res.CopyIDs != nil {
		ids = res.CopyIDs
	}
	return syncDeckMoved{CopyIDs: ids}, nil
}

func (a *syncDecksAdapter) Act(ctx context.Context, campaignID string, v syncapi.BoardViewer, m syncapi.DeckMove) (any, error) {
	if err := a.ready(ctx, campaignID); err != nil {
		return nil, err
	}
	if m.Verb == "peek" {
		card, err := a.svc.Peek(ctx, campaignID, m.DeckID, m.CopyID, deckViewer(v))
		if err != nil {
			return nil, err
		}
		return syncDeckPeek{CopyIDs: []string{m.CopyID}, Face: card.Copy.Face, Look: deckLook(card.Look)}, nil
	}
	res, err := a.svc.Act(ctx, campaignID, m.DeckID, m.CopyID, m.Verb, deckViewer(v), decks.ActInput{To: m.To, HeroID: m.HeroID})
	if err != nil {
		return nil, err
	}
	ids := []string{}
	if res != nil && res.CopyID != "" {
		ids = []string{res.CopyID}
	}
	return syncDeckMoved{CopyIDs: ids}, nil
}

func (a *syncDecksAdapter) Ask(ctx context.Context, campaignID, deckID string, v syncapi.BoardViewer, heroID, cardID string, offer int) (any, error) {
	if err := a.ready(ctx, campaignID); err != nil {
		return nil, err
	}
	if _, err := a.svc.AskToDraw(ctx, campaignID, deckID, deckViewer(v), decks.AskDrawInput{HeroID: heroID, CardID: cardID, Offer: offer}); err != nil {
		return nil, err
	}
	return syncDeckMoved{CopyIDs: []string{}}, nil
}

func (a *syncDecksAdapter) TakeBackAsk(ctx context.Context, campaignID, deckID string, v syncapi.BoardViewer, userID string) (any, error) {
	if err := a.ready(ctx, campaignID); err != nil {
		return nil, err
	}
	if _, err := a.svc.TakeBackAsk(ctx, campaignID, deckID, deckViewer(v), userID); err != nil {
		return nil, err
	}
	return syncDeckMoved{CopyIDs: []string{}}, nil
}

// syncChooserCard is one card of a deck read face up, for a Director to
// choose from. Where says where its copies are when none is left to draw.
type syncChooserCard struct {
	CardID string     `json:"cardId"`
	Face   decks.Face `json:"face"`
	Left   int        `json:"left"`
	Where  string     `json:"where"`
}

func (a *syncDecksAdapter) Chooser(ctx context.Context, campaignID, deckID string, v syncapi.BoardViewer) (any, error) {
	if err := a.ready(ctx, campaignID); err != nil {
		return nil, err
	}
	cv, err := a.svc.Chooser(ctx, campaignID, deckID, deckViewer(v))
	if err != nil {
		return nil, err
	}
	out := struct {
		Cards []syncChooserCard `json:"cards"`
	}{Cards: make([]syncChooserCard, 0, len(cv.Cards))}
	for _, c := range cv.Cards {
		out.Cards = append(out.Cards, syncChooserCard{CardID: c.ID, Face: c.Face, Left: c.Left, Where: c.Where})
	}
	return out, nil
}

func (a *syncDecksAdapter) DealCard(ctx context.Context, campaignID, deckID string, v syncapi.BoardViewer, cardID, to, heroID string) (any, error) {
	if err := a.ready(ctx, campaignID); err != nil {
		return nil, err
	}
	res, err := a.svc.DealCard(ctx, campaignID, deckID, deckViewer(v), decks.DealCardInput{CardID: cardID, To: to, HeroID: heroID})
	if err != nil {
		return nil, err
	}
	ids := []string{}
	if res != nil && res.CopyID != "" {
		ids = []string{res.CopyID}
	}
	return syncDeckMoved{CopyIDs: ids}, nil
}

func (a *syncDecksAdapter) Gather(ctx context.Context, campaignID, deckID string, v syncapi.BoardViewer) (any, error) {
	if err := a.ready(ctx, campaignID); err != nil {
		return nil, err
	}
	if _, err := a.svc.Gather(ctx, campaignID, deckID, deckViewer(v)); err != nil {
		return nil, err
	}
	return syncDeckMoved{CopyIDs: []string{}}, nil
}
