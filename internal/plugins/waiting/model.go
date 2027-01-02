package waiting

import (
	"context"
	"time"
)

// Viewer is who is asking, taken from the campaign context. Director is the
// owner or a co-Director; Owner is the owner alone. Both are false while the
// owner views the campaign as a player.
type Viewer struct {
	UserID   string
	Director bool
	Owner    bool
}

// Need is one thing a hero or a creature lacks: the sheet field and the word
// a person knows it by.
type Need struct {
	Key   string
	Label string
}

// Hero is a claimed hero that lacks something it needs to play.
type Hero struct {
	ID         string
	Name       string
	PlayerID   string
	PlayerName string
	Missing    []Need
}

// Creature is a creature in a fight marked Ready that lacks a number.
type Creature struct {
	ID        string
	Name      string
	Encounter string
	Missing   []Need
}

// Emptied is a sheet a sync left blank where it held something before.
type Emptied struct {
	EntityID string
	Name     string
	RowID    int64
	// Lost are the fields that went blank and still are, the ones the hero
	// can't play without first.
	Lost []Need
	At   time.Time
}

// Request is one queue waiting for the owner's answer.
type Request struct {
	Key   string
	Title string
	Why   string
	URL   string
	Count int
}

// Night is the next game night: Date is its day as written on it.
type Night struct {
	Key  string
	Date string
}

// Person is a member as the ring needs them.
type Person struct {
	UserID   string
	Name     string
	Director bool
	Owner    bool
	Zone     *time.Location
}

// Kinds of button a line can carry.
const (
	ActLink    = "link"
	ActRemind  = "remind"
	ActPutBack = "putback"
	ActHide    = "hide"
)

// Action is one button of a line. The first is the fix.
type Action struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
	URL   string `json:"url,omitempty"`
}

// Line is one thing waiting on a Director. It is never sent to a player; see
// HeroLine.
type Line struct {
	Key     string   `json:"key"`
	Title   string   `json:"title"`
	Why     string   `json:"why"`
	Actions []Action `json:"actions"`
	// Count is how many things the line stands for, at least 1.
	Count int `json:"count"`

	// mark changes when what the line says changes.
	mark string
	// lost is set for a line that rings at once, and when it happened.
	lost   bool
	at     time.Time
	player string // who can fix it, for Remind
	name   string // the hero's name
	url    string
}

// HeroLine is what a player reads about their own hero. It holds nothing but
// that hero: no other name, count or plan.
type HeroLine struct {
	HeroID string   `json:"heroId"`
	Title  string   `json:"title"`
	Why    string   `json:"why"`
	Label  string   `json:"label"`
	URL    string   `json:"url"`
	Lacks  []string `json:"lacks"`

	name string
	mark string
}

// State is what one person was told or put off about one line.
type State struct {
	FirstSeen  *time.Time
	WasThere   bool
	ToldAt     *time.Time
	HiddenMark string
	HiddenAt   *time.Time
}

// Sources reads what the lines are worked out from. Any may be nil, which
// leaves its lines out; one that fails is logged and left out.
type Sources struct {
	Heroes    HeroSource
	Creatures CreatureSource
	Emptied   EmptiedSource
	Requests  RequestSource
	// More are lines other features add for everyone running the campaign.
	// Viewer is a Director; the source leaves out what only the owner may see.
	More   []LineSource
	Nights NightSource
	People PeopleSource
	// Ringer sends the bell and the email; nil keeps the list quiet.
	Ringer Ringer
}

// HeroSource reads heroes that lack something.
type HeroSource interface {
	// Unready lists every claimed hero that lacks something, for Directors.
	Unready(ctx context.Context, campaignID string, v Viewer) ([]Hero, error)
	// Needs names what a hero needs in this campaign, as one text that changes
	// when the list does. Empty while that isn't known, such as when the game
	// package isn't loaded.
	Needs(ctx context.Context, campaignID string) string
	// Mine lists the heroes userID plays that lack something, leaving out any
	// field that player may not see.
	Mine(ctx context.Context, campaignID, userID string) ([]Hero, error)
}

// CreatureSource reads the creatures of the fights marked Ready.
type CreatureSource interface {
	Unready(ctx context.Context, campaignID string, v Viewer) ([]Creature, error)
}

// EmptiedSource reads sheets a sync emptied since a time.
type EmptiedSource interface {
	Emptied(ctx context.Context, campaignID string, since time.Time) ([]Emptied, error)
}

// RequestSource reads the queues only the owner can answer.
type RequestSource interface {
	Requests(ctx context.Context, campaignID, ownerID string) ([]Request, error)
}

// LineSource lets another feature put its own waiting jobs on the list.
type LineSource interface {
	Waiting(ctx context.Context, campaignID string, v Viewer) ([]Request, error)
}

// NightSource reads the next game night, nil when none is planned.
type NightSource interface {
	Next(ctx context.Context, campaignID string, now time.Time) (*Night, error)
}

// PeopleSource reads the campaigns and who is in them now.
type PeopleSource interface {
	Campaigns(ctx context.Context) ([]string, error)
	// SyncedSince lists the campaigns a sync wrote a sheet in since a time.
	SyncedSince(ctx context.Context, since time.Time) ([]string, error)
	People(ctx context.Context, campaignID string) ([]Person, error)
}

// Ring is one message to one person.
type Ring struct {
	CampaignID string
	UserID     string
	Type       string
	Title      string
	Detail     string
	// Mail is the email's one line when Title says too much for an inbox. The
	// email carries a name and a link, never Detail.
	Mail string
	// Action labels URL, the page the message leads to.
	Action string
	URL    string
}

// Bell types, also the keys notifyprefs files them under.
const (
	RingGameTomorrow = "waiting_game_tomorrow"
	RingSheetEmptied = "waiting_sheet_emptied"
	RingHeroUnready  = "waiting_hero_unready"
	RingAsked        = "waiting_asked"
)

// Ringer sends a Ring as each person chose: bell, email, both or neither.
type Ringer interface {
	Ring(ctx context.Context, r Ring) error
}
