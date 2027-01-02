package decks

import (
	"time"

	"github.com/keyxmakerx/chronicle/internal/patch"
)

// Deck kinds. A kind only sets defaults; every deck is the same thing with
// settings.
const (
	KindHero  = "hero"
	KindParty = "party"
	KindEvent = "event"
)

// Zones a copy can be in.
const (
	ZonePile  = "pile"
	ZoneShown = "shown"
	ZoneHand  = "hand"
	ZonePlay  = "play"
	ZoneUsed  = "used"
	ZoneGone  = "gone"
)

// Fates: where a copy goes after it is played, taken off or discarded.
const (
	FateBack = "back"
	FateUsed = "used"
	FateGone = "gone"
	FatePlay = "play"
)

// Log actions, as stored in deck_log. Keep the names: lines already written
// use them.
const (
	ActDraw     = "drawn"
	ActDeal     = "dealt"
	ActTurn     = "turned"
	ActShow     = "shown"
	ActPlay     = "played"
	ActAsk      = "asked"
	ActApprove  = "approved"
	ActTurnDown = "turned-down"
	ActTakeOff  = "taken-off"
	ActDiscard  = "discarded"
	ActTakeBack = "taken-back"
	ActPutBack  = "put-back"
	ActSlip     = "slipped"
	ActKeep     = "kept"
	ActShuffle  = "shuffled"
	ActGather   = "gathered"
)

// Limits. They bound what a Director can store; the service enforces them.
const (
	MaxDecksPerCampaign = 60
	MaxCardsPerDeck     = 200
	MaxCopiesPerDeck    = 600
	MaxCopiesPerCard    = 20
	MaxNameChars        = 120
	// MaxDescriptionChars is a deck's one-line description.
	MaxDescriptionChars = 200
	MaxWordsChars       = 2000
	MaxNoteChars        = 2000
	MaxKindKeyChars     = 32
	MaxCornerChars      = 12
	MaxPictureChars     = 255
	MaxBackWordsChars   = 24
	MaxKinds            = 12
	// MaxShown is how many copies of one deck the shown spot holds at once.
	MaxShown = 5
	// MaxDrawCount is how many cards a Director takes in one draw.
	MaxDrawCount     = 5
	MaxKindNameChars = 24
	MaxPlayersChosen = 200
	MaxDraws         = 1000
	LogKept          = 1000
	LogShown         = 200
	MaxBodyBytes     = 256 << 10
	maxIDChars       = 64
)

// Viewer is who is asking, taken from the campaign context in the handler.
type Viewer struct {
	UserID string
	// MemberRole is the real membership role (0 none/guest .. 3 owner). A
	// player rule needs at least RolePlayer, so a former member or a visitor
	// to a public campaign never matches.
	MemberRole int
	// VisibilityRole decides what the viewer may see on a hero page.
	VisibilityRole int
	// Director is the owner or a co-Director.
	Director bool
}

// Deck is a stored deck.
type Deck struct {
	ID             string
	CampaignID     string
	Name           string
	Kind           string
	HolderEntityID string
	// Description is the Director's one line on what the deck is for. It is
	// never sent to a player.
	Description string
	// NextCardID and LastCardID are the Director's two nudges to the draw: the
	// card the next draw takes, and the card left out while anything else is in
	// the pile. "" is unset. Players never receive either.
	NextCardID string
	LastCardID string
	Settings   Settings
	Look       Look
	Version    int
	SortOrder  int
	CreatedAt  time.Time
	UpdatedAt  time.Time
	// Players is who a Director chose for the deck. The repository fills it
	// on every deck read, so no caller can decide who sees a deck without it.
	Players []Player
}

// DrawAsk is a Director asking one player to draw one card from a deck into
// one of their heroes' hands. A deck holds at most one per player; the draw
// that answers it removes it in the same transaction.
type DrawAsk struct {
	ID         string
	CampaignID string
	DeckID     string
	UserID     string
	HeroID     string
	AskedBy    string
	// Offer is the cards a "pick one of these" ask lays out, in order; empty
	// for an ask to draw blind. The cards stay in the pile until one is picked.
	Offer []string
	// CardID is the card the Director chose for this draw, "" when chance
	// decides. The player is never told there was a choice.
	CardID    string
	CreatedAt time.Time
}

// Player is one player a Director chose for a deck.
type Player struct {
	UserID string
	// DrawsLeft is how many draws the player has left; nil is no limit.
	DrawsLeft *int
	// GrantedAt is when the Director chose the player; a grant older than the
	// member's joined_at belongs to an earlier stay and counts for nothing.
	GrantedAt time.Time
	// KeepDraws, on a save, leaves a stored player's DrawsLeft as it is.
	KeepDraws bool
}

// Card is a card definition.
type Card struct {
	ID           string
	DeckID       string
	CampaignID   string
	Name         string
	KindKey      string
	Words        string
	DirectorNote string
	Picture      string
	Corner       string
	// Sign is the rune the card wears in its window, one of runeValues, or ""
	// for its kind's sign. It is part of the face.
	Sign string
	// Rare is part of the card's face: it is sent only with a face.
	Rare   bool
	Copies int
	// Fate is "" for the deck's default.
	Fate string
	// When is the card's list of tests, at most MaxTests, all of which must hold
	// for the card to come up. WhenOpen is derived from it: true when at least one
	// test is printed on the card.
	When     []WhenTest
	WhenOpen bool
	// SaidAt is when a Director said so, for the "the Director says so" test.
	SaidAt *time.Time
	// Effects is what playing the card does to the hero it is played for: at
	// most MaxEffects, stored as the Director saved them (see effects.go).
	Effects []Effect
	// FitsSince is when the card's tests last started to hold, kept so a moment
	// is raised on the rising edge only. Nil while they do not hold.
	FitsSince *time.Time
	// Printed is the card's printed line as the reader may see it. It is never
	// stored; the service fills it where a face is built.
	Printed   string
	AskFirst  bool
	SortOrder int
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Copy is one physical card.
type Copy struct {
	ID             string
	DeckID         string
	CampaignID     string
	CardID         string
	Zone           string
	HolderEntityID string
	FaceUp         bool
	// Open is a face-up card in a hand that its holder has shown to the table.
	// It implies FaceUp and is cleared whenever the copy leaves the hand.
	Open bool
	// Everyone is an open card turned over for the whole campaign, so
	// every member reads it whatever the deck lets others see.
	Everyone bool
	AskedAt  *time.Time
	DealtBy  string
	DealtAt  *time.Time
	TurnedAt *time.Time
	// PeekedAt is when the holder looked at the copy while it lay face down in
	// their hero's hand; nil once it goes anywhere else.
	PeekedAt *time.Time
	MovedAt  time.Time
}

// LogLine is one move, for Directors.
type LogLine struct {
	ID             int64     `json:"id"`
	DeckID         string    `json:"deckId"`
	CardID         string    `json:"cardId,omitempty"`
	CardName       string    `json:"cardName"`
	CopyID         string    `json:"copyId,omitempty"`
	Action         string    `json:"action"`
	ActorUserID    string    `json:"actorUserId"`
	HolderEntityID string    `json:"holderEntityId,omitempty"`
	Seen           bool      `json:"seen"`
	CreatedAt      time.Time `json:"createdAt"`
}

// Hero is a page a hero deck can belong to and a player can own.
type Hero struct {
	ID   string
	Name string
	// OwnerUserID is the claimed owner, "" when unclaimed.
	OwnerUserID string
	// Picture is the page's picture, a stored media value, "" for none.
	Picture string
}

// ---- Inputs -------------------------------------------------------------

// CreateDeckInput makes a deck. Settings and Look are optional; whatever is
// left out takes the kind's default.
type CreateDeckInput struct {
	Name           string         `json:"name"`
	Kind           string         `json:"kind"`
	HolderEntityID string         `json:"holderEntityId"`
	Description    string         `json:"description"`
	Settings       *SettingsInput `json:"settings"`
	Look           *LookInput     `json:"look"`
}

// UpdateDeckInput is a partial update: an absent key keeps the stored value,
// an explicit null clears the hero page, a value replaces. Version is
// required and is the version the editor loaded.
type UpdateDeckInput struct {
	Version        patch.Field[int]           `json:"version"`
	Name           patch.Field[string]        `json:"name"`
	Description    patch.Field[string]        `json:"description"`
	Kind           patch.Field[string]        `json:"kind"`
	HolderEntityID patch.Field[string]        `json:"holderEntityId"`
	Settings       patch.Field[SettingsInput] `json:"settings"`
	Look           patch.Field[LookInput]     `json:"look"`
	// NextCardID and LastCardID are Director-only: absent keeps, null or ""
	// clears, a card id of this deck sets.
	NextCardID patch.Field[string] `json:"nextCardId"`
	LastCardID patch.Field[string] `json:"lastCardId"`
}

// PlayerInput chooses one player and how many draws they have.
type PlayerInput struct {
	UserID string `json:"userId"`
	// DrawsLeft nil is no limit.
	DrawsLeft *int `json:"drawsLeft"`
	// KeepDraws says the Director did not touch this number: the stored
	// count stands, with any draws spent since the page was opened.
	KeepDraws bool `json:"keepDraws"`
}

// SetPlayersInput replaces a deck's chosen players.
type SetPlayersInput struct {
	Version int           `json:"version"`
	Players []PlayerInput `json:"players"`
}

// CreateCardInput makes a card; Copies defaults to 1.
type CreateCardInput struct {
	Name         string `json:"name"`
	KindKey      string `json:"kindKey"`
	Words        string `json:"words"`
	DirectorNote string `json:"directorNote"`
	Picture      string `json:"picture"`
	Corner       string `json:"corner"`
	Sign         string `json:"sign"`
	Rare         bool   `json:"rare"`
	Copies       *int   `json:"copies"`
	Fate         string `json:"fate"`
	// When is the card's tests; "", null and [] mean none.
	When     WhenList `json:"when"`
	AskFirst bool     `json:"askFirst"`
	// Effects is what the card does when played from a hero's hand; "", null
	// and [] mean none.
	Effects EffectList `json:"effects"`
}

// UpdateCardInput is a partial update of a card.
type UpdateCardInput struct {
	Name         patch.Field[string] `json:"name"`
	KindKey      patch.Field[string] `json:"kindKey"`
	Words        patch.Field[string] `json:"words"`
	DirectorNote patch.Field[string] `json:"directorNote"`
	Picture      patch.Field[string] `json:"picture"`
	Corner       patch.Field[string] `json:"corner"`
	Sign         patch.Field[string] `json:"sign"`
	Rare         patch.Field[bool]   `json:"rare"`
	Copies       patch.Field[int]    `json:"copies"`
	Fate         patch.Field[string] `json:"fate"`
	// When replaces the whole list of tests; null or [] clears it.
	When     patch.Field[WhenList] `json:"when"`
	AskFirst patch.Field[bool]     `json:"askFirst"`
	// Effects replaces the whole list; null or [] clears it.
	Effects patch.Field[EffectList] `json:"effects"`
}

// DrawInput names the hero a player draws into; a Director's draw goes to the
// shown spot and names none. Count is how many cards a Director takes, 1 to 5,
// and 0 means one; a player's draw is always one card.
type DrawInput struct {
	HeroID string `json:"heroId"`
	Count  int    `json:"count"`
	// Pick answers a "pick one of these" ask: the place of the chosen card in
	// the offer, from 1. 0 leaves the choice to chance.
	Pick int `json:"pick"`
	// AskKey is the ask the pick answers, so a pick from an offer the Director
	// has since replaced is refused instead of taking another card.
	AskKey string `json:"askKey"`
}

// ActInput carries what a verb needs: where a deal goes, or the deck a card is
// kept in.
type ActInput struct {
	// To is "hand" or "table" for deal. A hand deal on a party deck with no
	// HeroID lands in the party's own hand.
	To     string `json:"to"`
	HeroID string `json:"heroId"`
	// TargetDeckID is the deck `keep` copies the card into.
	TargetDeckID string `json:"targetDeckId"`
}

// DealCardInput deals a named card's pile copy. To "me" brings it to the
// Director's own shown spot, as a draw would.
type DealCardInput struct {
	CardID string `json:"cardId"`
	To     string `json:"to"`
	HeroID string `json:"heroId"`
}

// ---- Director responses ------------------------------------------------

// DeckView is what Get and every move return. Only DirectorDeck and
// PlayerDeck implement it, so a handler cannot send anything else.
type DeckView interface{ deckView() }

// DeckListView is what List returns: DirectorList or PlayerList.
type DeckListView interface{ deckListView() }

// ZoneCounts is how many copies a deck has in each zone.
type ZoneCounts struct {
	Pile  int `json:"pile"`
	Shown int `json:"shown"`
	Hand  int `json:"hand"`
	Play  int `json:"play"`
	Used  int `json:"used"`
	Gone  int `json:"gone"`
}

// DirectorAsk is an open ask to draw as a Director sees it.
type DirectorAsk struct {
	UserID string `json:"userId"`
	HeroID string `json:"heroId"`
	// Offer is how many cards the player picks from; 0 is a blind draw.
	Offer int `json:"offer,omitempty"`
	// CardID is the card chosen for them, "" when chance decides.
	CardID string    `json:"cardId,omitempty"`
	At     time.Time `json:"at"`
}

// DirectorPlayer is a chosen player as a Director sees them.
type DirectorPlayer struct {
	UserID    string `json:"userId"`
	DrawsLeft *int   `json:"drawsLeft"`
}

// DirectorCard is a card with everything a Director wrote.
type DirectorCard struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	KindKey      string `json:"kindKey"`
	Words        string `json:"words"`
	DirectorNote string `json:"directorNote"`
	Picture      string `json:"picture"`
	Corner       string `json:"corner"`
	Sign         string `json:"sign"`
	Rare         bool   `json:"rare"`
	Copies       int    `json:"copies"`
	Fate         string `json:"fate"`
	// When is the card's tests, each with its sentence and whether it still
	// resolves. WhenOpen is true when at least one is printed. FitsNow and WhyNot
	// are filled for a deck read whole, only for a card that has tests.
	When     []WhenView `json:"when"`
	WhenOpen bool       `json:"whenOpen"`
	FitsNow  bool       `json:"fitsNow"`
	WhyNot   string     `json:"whyNot,omitempty"`
	SaidAt   *time.Time `json:"saidAt,omitempty"`
	AskFirst bool       `json:"askFirst"`
	// Effects is what playing the card does to a hero's sheet, a list even
	// when empty.
	Effects   []Effect `json:"effects"`
	SortOrder int      `json:"sortOrder"`
}

// DirectorCopy is one copy wherever it is.
type DirectorCopy struct {
	ID             string     `json:"id"`
	CardID         string     `json:"cardId"`
	Zone           string     `json:"zone"`
	HolderEntityID string     `json:"holderEntityId,omitempty"`
	FaceUp         bool       `json:"faceUp"`
	Open           bool       `json:"open"`
	Everyone       bool       `json:"everyone,omitempty"`
	AskedAt        *time.Time `json:"askedAt,omitempty"`
	DealtBy        string     `json:"dealtBy,omitempty"`
	DealtAt        *time.Time `json:"dealtAt,omitempty"`
	TurnedAt       *time.Time `json:"turnedAt,omitempty"`
	MovedAt        time.Time  `json:"movedAt"`
}

// DirectorDeck is a whole deck for a Director. Cards, Copies and Log are
// filled for one deck (Get and moves) and left out of the list.
type DirectorDeck struct {
	ID             string           `json:"id"`
	Name           string           `json:"name"`
	Kind           string           `json:"kind"`
	HolderEntityID string           `json:"holderEntityId,omitempty"`
	Description    string           `json:"description"`
	NextCardID     string           `json:"nextCardId"`
	LastCardID     string           `json:"lastCardId"`
	Settings       Settings         `json:"settings"`
	Look           Look             `json:"look"`
	Version        int              `json:"version"`
	Players        []DirectorPlayer `json:"players"`
	Counts         ZoneCounts       `json:"counts"`
	// Asks are the players asked to draw and not drawn yet.
	Asks   []DirectorAsk  `json:"asks,omitempty"`
	Cards  []DirectorCard `json:"cards,omitempty"`
	Copies []DirectorCopy `json:"copies,omitempty"`
	Log    []LogLine      `json:"log,omitempty"`
}

func (DirectorDeck) deckView() {}

// DirectorList is the Director's list of decks.
type DirectorList struct {
	Decks []DirectorDeck `json:"decks"`
}

func (DirectorList) deckListView() {}

// ---- Player responses ---------------------------------------------------
//
// These are separate types, never a Director type with fields blanked: a
// field a player must not see is not on them at all.

// Face is what a player reads on a card that is face up: never the Director's
// note or a condition. Picture is the card's media file id; the media server
// decides who may fetch it (ADR-078), and a face-down copy carries none.
type Face struct {
	CardID  string `json:"cardId"`
	Name    string `json:"name"`
	KindKey string `json:"kindKey"`
	Words   string `json:"words"`
	Picture string `json:"picture"`
	Corner  string `json:"corner"`
	Sign    string `json:"sign,omitempty"`
	Rare    bool   `json:"rare"`
	// When is the card's printed line ("When ... and ..."), empty when no test is
	// printed. Only tests the Director chose to print are in it.
	When string `json:"when,omitempty"`
	// Effects is what playing the card does to a hero's sheet. It is part of
	// the face, so it is on every face that is sent and on no face-down copy.
	Effects []Effect `json:"effects,omitempty"`
}

// PlayerCopy is a copy a player may know about. Face is present only for a
// copy that is face up; a face-down copy is its id, its deck and that it is
// face down.
type PlayerCopy struct {
	ID     string `json:"id"`
	DeckID string `json:"deckId"`
	FaceUp bool   `json:"faceUp"`
	// Waiting is true while a play of this card waits for a Director.
	Waiting bool `json:"waiting"`
	// Open is true on a face-up card its holder has shown to the table. It is
	// never set on a face-down copy, so a face-down entry is always the same
	// four keys.
	Open bool `json:"open,omitempty"`
	// AskFirst is true on a face-up card whose play waits for a Director's
	// answer, so the holder's button reads "Ask to play". It is never set on a
	// face-down copy.
	AskFirst bool  `json:"askFirst,omitempty"`
	Face     *Face `json:"face,omitempty"`
}

// PlayerHand is one of the viewer's own heroes and what they hold of a deck.
type PlayerHand struct {
	HeroID string       `json:"heroId"`
	Hand   []PlayerCopy `json:"hand"`
	Play   []PlayerCopy `json:"play"`
}

// KindCount is how many cards of a kind are in the pile.
type KindCount struct {
	KindKey string `json:"kindKey"`
	Count   int    `json:"count"`
}

// OtherHolds is what another hero holds, by what the deck lets others see.
type OtherHolds struct {
	HeroID string `json:"heroId"`
	Count  int    `json:"count"`
	// Faces are the face-up cards, sent only when others may see faces.
	Faces []Face `json:"faces,omitempty"`
}

// PlayerDeck is a deck as a listed player sees it.
type PlayerDeck struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Look      Look   `json:"look"`
	CanDraw   bool   `json:"canDraw"`
	DrawsLeft *int   `json:"drawsLeft"`
	// DrawsOpen is true for a player the deck lets draw for themselves, even
	// with no draws left, so the screen can say so.
	DrawsOpen bool `json:"drawsOpen"`
	// Discard is whether the deck lets a player discard from their own hand,
	// so a screen offers the control only where Chronicle will take it.
	Discard bool `json:"discard"`
	// CanPeek is whether the viewer may look at their own face-down cards, and
	// ShowAll whether showing a card reaches every player in the campaign.
	CanPeek bool         `json:"canPeek,omitempty"`
	ShowAll bool         `json:"showAll,omitempty"`
	Hands   []PlayerHand `json:"hands"`
	// PartyHand is the party deck's own hand, held by no hero and seen by every
	// member of the campaign. Face-down copies are face-down entries.
	PartyHand []PlayerCopy `json:"partyHand,omitempty"`
	// Pile is the pile's count, present when the deck lets players know it.
	Pile *int `json:"pile,omitempty"`
	// Kinds is the pile's count per kind, present for "kinds" and "faces".
	Kinds []KindCount `json:"kinds,omitempty"`
	// Cards is every card's face, present only for "faces".
	Cards []Face `json:"cards,omitempty"`
	// Others is what other heroes hold, by the deck's othersSee.
	Others []OtherHolds `json:"others,omitempty"`
	// Used is the used pile of a party deck, visible to every member.
	Used []PlayerCopy `json:"used,omitempty"`
	// InvitedHeroID is set only for the player a Director invited to draw, and
	// names the hero the card will go to. Everyone else's deck omits it.
	InvitedHeroID string `json:"invitedHeroId,omitempty"`
	// Asked says the invitation is a Director's ask to draw rather than a
	// card's moment; it is set only alongside InvitedHeroID.
	Asked bool `json:"asked,omitempty"`
}

func (PlayerDeck) deckView() {}

// PlayerList is a player's list of decks.
type PlayerList struct {
	Decks []PlayerDeck `json:"decks"`
}

func (PlayerList) deckListView() {}

// ActionResult is what a move returns: the copy it touched and the deck as
// the same viewer now sees it.
type ActionResult struct {
	CopyID string `json:"copyId,omitempty"`
	// CopyIDs lists the copies a draw took, a list even when it holds one. A
	// player's draw has the same shape.
	CopyIDs []string `json:"copyIds,omitempty"`
	Deck    DeckView `json:"deck"`
	// Bend is present only on the reply to a fate card played on a roll: what
	// the roll was and now is.
	Bend *BentRoll `json:"bend,omitempty"`
}

// TableCard is a card lying on the table, for every member.
type TableCard struct {
	CopyID string `json:"copyId"`
	Face   Face   `json:"face"`
	// HeroID is the hero whose hand a shown card is still in, never sent; the
	// name is sent to those who may open the hero's page.
	HeroID   string `json:"-"`
	HeroName string `json:"heroName,omitempty"`
}

// TableDeck is one deck's cards on the table.
type TableDeck struct {
	DeckID string      `json:"deckId"`
	Name   string      `json:"name"`
	Kind   string      `json:"kind"`
	Look   Look        `json:"look"`
	Cards  []TableCard `json:"cards"`
}

// TableView is every card everyone sees: one put in front of all, or one shown
// to everyone from a hero's hand.
type TableView struct {
	Decks []TableDeck `json:"decks"`
}
