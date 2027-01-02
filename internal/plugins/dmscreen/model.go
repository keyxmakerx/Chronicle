// Package dmscreen serves the DM Screen, the control panel for the owner and
// co-DMs, and the players' screen built from the same dock. It owns only the
// Adventures board, each person's screen layouts and the level-up records.
// Every other section is read from another plugin through the source
// interfaces in sources.go, and a section whose source is missing or fails is
// left out rather than failing the whole screen.
package dmscreen

import (
	"fmt"
	"strings"
	"time"

	"github.com/a-h/templ"
)

// Viewer is the person opening the screen.
type Viewer struct {
	UserID string
	// Role is the campaign visibility role (3 owner or co-DM, 2 scribe, 1
	// player).
	Role int
	// Layouts is true for the campaign's owner, who alone may change a
	// category's page layout; a co-DM sees the owner's view but not that.
	Layouts bool
}

// IsOwner reports whether the viewer is the owner or a Co-DM, who alone may
// open the screen and change game state such as the downtime switch.
func (v Viewer) IsOwner() bool { return v.Role >= 3 }

// View is everything the panel template draws. The Foundry module gets the
// same data as JSON from the sync API, so the field tags are a wire contract.
type View struct {
	CampaignID string `json:"campaign_id"`

	// Downtime is nil when the campaign has no armory (no downtime switch).
	Downtime *DowntimeView `json:"downtime,omitempty"`

	// World is nil when the campaign has no calendar the viewer can see.
	World *WorldView `json:"world,omitempty"`

	// Night is nil when no game night is coming up.
	Night *NightView `json:"night,omitempty"`

	Foundry FoundryView `json:"foundry"`

	// Notes is nil when notes are unavailable; the Notes tab is then hidden.
	Notes *NotesView `json:"notes,omitempty"`

	// Requests is nil when the campaign has no armory or nothing waits.
	Requests *RequestsView `json:"requests,omitempty"`

	// Presence is nil when the campaign has no players or the source is not
	// wired; the strip then says nothing about who is here.
	Presence *PresenceView `json:"presence,omitempty"`

	// SystemName is the enabled game system, empty when none.
	SystemName string `json:"system_name"`

	// PartyFilled is true when the game system declares party meters; when
	// false the party panel lists names only and says why.
	PartyFilled bool       `json:"party_filled"`
	Party       []HeroView `json:"party,omitempty"`

	// Hidden lists characters players can't see yet, newest first.
	Hidden []HiddenView `json:"hidden,omitempty"`

	// HiddenMore is true when more are hidden than Hidden lists.
	HiddenMore bool `json:"hidden_more,omitempty"`
	// CanTell offers "Tell the players now" on Reveal, and TellHere is how
	// many it would reach.
	CanTell  bool `json:"-"`
	TellHere int  `json:"-"`

	// Conditions is empty when the system declares none; the tab is hidden.
	Conditions []ConditionView `json:"conditions,omitempty"`

	// LevelUp is the party card's level-up control and fold; nil leaves
	// them out. Not on the wire, for the same reason as Adventures.
	LevelUp *LevelUpView `json:"-"`

	// Respite is the party card's "Take a respite" and its preview; nil
	// leaves them out. Not on the wire, for the same reason as Adventures.
	Respite *RespiteView `json:"-"`

	// LevelUpPicks are the checked level-ups waiting on the Director, drawn
	// in the "Waiting for you" block beside the armory's requests. Not on the
	// wire: the Foundry module reads Requests as it always did.
	LevelUpPicks []LevelUpWaitingView `json:"-"`

	// Adventures is the Adventures tab, nil when the board is unavailable. It
	// is not on the wire: the Foundry module has no use for it and the sync
	// contract stays as it was.
	Adventures *AdventuresView `json:"-"`

	// Homebrew fills the Homebrew drawer; nil leaves the drawer and its
	// button out. Only the owner and co-DMs get it, since a recipe's rules
	// are theirs to run. Not on the wire, for the same reason as Adventures.
	Homebrew templ.Component `json:"-"`

	// Fight fills the Fight tab; nil leaves the tab out. Only the owner and
	// co-DMs get it, since the encounters behind it are theirs. Not on the
	// wire, for the same reason as Adventures.
	Fight templ.Component `json:"-"`

	// Decks fills the Card decks section; nil leaves it out. Only the owner and
	// co-DMs get it, and only with the Card decks add-on on. DecksSummary is its
	// one line on the rail. Neither is on the wire.
	Decks        templ.Component `json:"-"`
	DecksSummary string          `json:"-"`

	// WorldTurn fills the World turn section; nil leaves it out. It holds the
	// Director's plans, so only the owner and co-DMs get it.
	WorldTurn        templ.Component `json:"-"`
	WorldTurnSummary string          `json:"-"`
	WorldTurnWaiting int             `json:"-"`

	// Mysteries fills the Mysteries section; nil leaves it out. It holds the
	// answers, so only the owner and co-DMs get it.
	Mysteries        templ.Component `json:"-"`
	MysteriesSummary string          `json:"-"`

	// Benches fills the At the benches section; nil leaves it out. Only the
	// owner and co-DMs get it, since it can name a secret recipe.
	Benches        templ.Component `json:"-"`
	BenchesSummary string          `json:"-"`

	// Framed is set for the screen shown in an outside app's frame (the Foundry
	// window), which has no page beside it for a card's own leaf. Not on the
	// wire.
	Framed bool `json:"-"`

	// FightReady is how many fights are marked Ready; FightCounted is false
	// when that could not be read, so the summary stays a plain line rather
	// than a made-up count. Neither is on the wire.
	FightReady   int  `json:"-"`
	FightCounted bool `json:"-"`
}

// DowntimeView is the downtime switch's state plus requests waiting on the GM.
type DowntimeView struct {
	Open      bool `json:"open"`
	CanToggle bool `json:"can_toggle"`
	Pending   int  `json:"pending"`
}

// Confirm is the question the switch asks before changing anything, and
// its yes button. Starting downtime puts every waiting request through at
// once, so a stray click must not do it.
func (d DowntimeView) Confirm() (text, yes string) {
	if d.Open {
		return "End downtime? Moves will need your OK again and shops close.", "End downtime"
	}
	switch d.Pending {
	case 0:
		return "Start downtime? Moves will happen at once and shops open.", "Start downtime"
	case 1:
		return "Start downtime? 1 waiting request goes through now and shops open.", "Start downtime"
	}
	return fmt.Sprintf("Start downtime? %d waiting requests go through now and shops open.", d.Pending), "Start downtime"
}

// WorldView is the in-world date and today's weather.
type WorldView struct {
	CalendarID string `json:"calendar_id"`
	DateLabel  string `json:"date_label"`
	TimeLabel  string `json:"time_label"`
	// Weather is a one-line description, empty when none is set for today.
	Weather string `json:"weather"`
	// CanStep is true when the viewer may move the date forward by hand and
	// the calendar lets them: not a real-time calendar, and not a scribe.
	CanStep bool `json:"can_step"`
}

// TimeStep is one of the three chips under the date: how far to move it.
type TimeStep struct {
	// Key is the wire value the chip posts.
	Key   string
	Label string
	// Hours and Days are in the calendar's own units; a day is the calendar's
	// hours per day, not 24.
	Hours, Days int
}

// TimeSteps are the chips, in the order they are drawn.
var TimeSteps = []TimeStep{
	{Key: "1h", Label: "+1 hour", Hours: 1},
	{Key: "8h", Label: "+8 hours", Hours: 8},
	{Key: "1d", Label: "Next day", Days: 1},
}

// stepByKey finds a chip by its wire value.
func stepByKey(key string) (TimeStep, bool) {
	for _, s := range TimeSteps {
		if s.Key == key {
			return s, true
		}
	}
	return TimeStep{}, false
}

// NightView is the next game night and its answers so far.
type NightView struct {
	// Key identifies this night for keeping things with it: the session id,
	// plus the date when the session repeats so each occurrence is its own.
	// Not on the wire.
	Key      string `json:"-"`
	Name     string `json:"name"`
	When     string `json:"when"`
	Going    int    `json:"going"`
	Maybe    int    `json:"maybe"`
	Cant     int    `json:"cant"`
	NoAnswer int    `json:"no_answer"`
}

// FoundryView says whether the campaign's Foundry world is connected.
type FoundryView struct {
	Connected bool       `json:"connected"`
	NeverSeen bool       `json:"never_seen"`
	LastSeen  *time.Time `json:"last_seen,omitempty"`
}

// HeroView is one player character with the meters the system declares.
type HeroView struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	PlayerName string `json:"player_name"`
	// PlayerUserID and PlayerHere are additive: the dot after "Played by"
	// needs to know whether that player is here right now.
	PlayerUserID string `json:"player_user_id,omitempty"`
	PlayerHere   bool   `json:"player_here,omitempty"`
	// Subtitle and Conditions come from the sheet fields the system's
	// manifest names; either may be empty.
	Subtitle string `json:"subtitle"`
	// Level is the sheet's `level` value when the hero has one, so a reader
	// that is not the screen (the AI's players lookup) can say it. It is read
	// from the same narrowed values as the meters.
	Level string `json:"level,omitempty"`
	// ReadyFor is the level this hero is below and so ready for, 0 when the
	// hero is not below the level-up target. It draws the row's pill and is
	// not on the wire.
	ReadyFor int `json:"-"`
	// OfferedTo and OfferID say this hero has a live level-up, to that level
	// and with that row id. They draw the "Level N offered" pill and the
	// hero's "Take it back"; neither is on the wire.
	OfferedTo int    `json:"-"`
	OfferID   string `json:"-"`
	// Took names the extras this hero took at the latest night's level-up,
	// kept for the Director since the sheet has no field for them. Not on
	// the wire.
	Took []string `json:"-"`
	// Story is the hero's story threads, for the owner and co-DMs only. Not on
	// the wire.
	Story      HeroStory   `json:"-"`
	Conditions []string    `json:"conditions,omitempty"`
	Meters     []MeterView `json:"meters,omitempty"`
	// Portrait is the hero's small picture for this site's own pages. Not on
	// the wire: Foundry shows its own token art.
	Portrait string `json:"-"`
}

// Folded splits a hero's meters for the one-line folded row: the first
// meter with a max becomes the bar, and every meter without a max (a class
// resource, an armour class) becomes a chip. Rest is what folds open.
func (h HeroView) Folded() (bar *MeterView, chips, rest []MeterView) {
	for i := range h.Meters {
		m := h.Meters[i]
		switch {
		case !m.HasMax:
			chips = append(chips, m)
		case bar == nil:
			bar = &h.Meters[i]
		default:
			rest = append(rest, m)
		}
	}
	return bar, chips, rest
}

// MeterView is one number on a hero. HasMax draws it as a bar.
type MeterView struct {
	Label   string `json:"label"`
	Current string `json:"current"`
	Max     string `json:"max"`
	HasMax  bool   `json:"has_max"`
	// Percent is 0-100 for the bar width.
	Percent int  `json:"percent"`
	Low     bool `json:"low"`
}

// HiddenView is a character the GM can reveal from the screen.
type HiddenView struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	TypeName string `json:"type_name"`
	Revealed bool   `json:"revealed"`
	// CanUndo offers the revealed row's Undo, which is for the DM team only.
	CanUndo bool `json:"-"`
	// Told says what became of telling the players, when that was asked for.
	Told string `json:"-"`
}

// ConditionView is one condition and its rule text, markup flattened.
type ConditionView struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

// PresenceView counts the campaign's players who are here right now. Every
// member but the owner and co-DMs is a player here, scribes included.
type PresenceView struct {
	Here  int `json:"here"`
	Total int `json:"total"`
	// HereNames and AwayNames are display names, sorted, for the strip's tooltip.
	HereNames []string `json:"here_names,omitempty"`
	AwayNames []string `json:"away_names,omitempty"`
}

// Label is the strip text: "3 of 4 players here".
func (p PresenceView) Label() string {
	noun := "players"
	if p.Total == 1 {
		noun = "player"
	}
	return fmt.Sprintf("%d of %d %s here", p.Here, p.Total, noun)
}

// Title is the strip's tooltip: "Here: a, b. Not here: c."
func (p PresenceView) Title() string {
	list := func(names []string) string {
		if len(names) == 0 {
			return "nobody"
		}
		return strings.Join(names, ", ")
	}
	return "Here: " + list(p.HereNames) + ". Not here: " + list(p.AwayNames) + "."
}

// Request kinds, which pick the armory route a button posts to.
const (
	RequestMove     = "move"
	RequestPurchase = "purchase"
)

// RequestView is one stash move or ask-to-buy request waiting on the owner.
type RequestView struct {
	Kind string `json:"kind"`
	ID   int64  `json:"id"`
	// Text is one plain line: "Bren: move 2 × Healing potion from A to B".
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"created_at"`
}

// ApprovePath and DeclinePath are the armory routes the buttons post to.
func (r RequestView) ApprovePath(campaignID string) string { return r.path(campaignID, "approve") }
func (r RequestView) DeclinePath(campaignID string) string { return r.path(campaignID, "decline") }

func (r RequestView) path(campaignID, verb string) string {
	dir := "moves"
	if r.Kind == RequestPurchase {
		dir = "purchase-requests"
	}
	return fmt.Sprintf("/campaigns/%s/armory/%s/%d/%s", campaignID, dir, r.ID, verb)
}

// LevelUpWaitingView is one hero's checked level-up waiting on the Director:
// what the player chose, in plain words, and the extras taken.
type LevelUpWaitingView struct {
	ID       string
	HeroID   string
	HeroName string
	To       int
	Chose    []string
	Extras   []string
}

// Summary is the row's one plain line. The picks are the table's own words
// and the extras are named as extras, so the Director can tell a choice of
// the class from something they handed out themselves.
func (w LevelUpWaitingView) Summary() string {
	var b strings.Builder
	b.WriteString(w.HeroName)
	if len(w.Chose) > 0 {
		b.WriteString(" chose " + joinWords(w.Chose))
	} else {
		b.WriteString(" is ready")
	}
	fmt.Fprintf(&b, " for level %d", w.To)
	switch len(w.Extras) {
	case 0:
	case 1:
		b.WriteString(", and took the extra " + w.Extras[0])
	default:
		b.WriteString(", and took the extras " + joinWords(w.Extras))
	}
	return b.String()
}

// joinWords reads a list as "A", "A and B" or "A, B and C".
func joinWords(ws []string) string {
	if len(ws) <= 1 {
		return strings.Join(ws, "")
	}
	return strings.Join(ws[:len(ws)-1], ", ") + " and " + ws[len(ws)-1]
}

// AllowPath and ChangePath are the DM Screen routes the row's controls use.
func (w LevelUpWaitingView) AllowPath(campaignID string) string {
	return fmt.Sprintf("/campaigns/%s/dm-screen/level-ups/%s/allow", campaignID, w.ID)
}
func (w LevelUpWaitingView) ChangePath(campaignID string) string {
	return fmt.Sprintf("/campaigns/%s/dm-screen/level-ups/%s/change", campaignID, w.ID)
}

// RequestsView is the "Waiting for you" block: the oldest few requests, and
// how many more sit on the Stashes page.
type RequestsView struct {
	Items []RequestView `json:"items"`
	More  int           `json:"more,omitempty"`
}

// NotesView is a screen's note: on the DM Screen one per game night, shared
// with the GM side; on the players' screen the viewer's own private note.
type NotesView struct {
	// Label reads "Kept with <game night>" or "Not tied to a game night", or
	// on the players' screen who can see the note.
	Label string `json:"label"`
	// Text is the note as plain lines; empty before anything is saved.
	Text string `json:"text"`
	// NoteID is empty until the first save creates the note.
	NoteID string `json:"note_id,omitempty"`
	// Link opens the note in the Journal; empty until it exists.
	Link string `json:"link,omitempty"`
	// ReadOnly is true when the note holds more than plain paragraphs
	// (headings, lists, marks, images, mentions); the tab shows its text and
	// never saves, so formatting made in the full editor cannot be flattened.
	ReadOnly bool `json:"read_only,omitempty"`
	// Version names the stored body. A save sends it back and is refused (409)
	// if the note changed since, so a stale tab cannot overwrite newer text.
	Version string `json:"version"`
}
