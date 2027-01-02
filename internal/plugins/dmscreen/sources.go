package dmscreen

import (
	"context"
	"time"

	"github.com/a-h/templ"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/systems"
)

// DowntimeSource reads the armory's downtime switch and how many stash moves
// wait for approval. ok is false when the campaign has no armory.
type DowntimeSource interface {
	Downtime(ctx context.Context, campaignID string, v Viewer) (open bool, pending int, ok bool, err error)

	// SetDowntime opens or closes downtime; opening applies the requests
	// waiting on it. The armory enforces that only the owner may switch.
	SetDowntime(ctx context.Context, campaignID string, v Viewer, open bool) (applied, failed int, err error)
}

// Request is one request waiting on the owner, in the armory's wording.
type Request struct {
	Kind      string
	ID        int64
	Text      string
	CreatedAt time.Time
}

// RequestSource lists every request waiting on the viewer, in any order; the
// service sorts oldest first and trims. ok is false when the campaign has no
// armory.
type RequestSource interface {
	WaitingRequests(ctx context.Context, campaignID string, v Viewer) (reqs []Request, ok bool, err error)
}

// ScreenNote is the stored note behind the Notes tab.
type ScreenNote struct {
	ID    string
	Title string
	// Entry is the note's ProseMirror JSON as stored.
	Entry string
	// Legacy is the text of an old block-style note with no Entry; such a note
	// is shown read-only.
	Legacy string
	// Shared is true when the note is shared with anyone besides its owner;
	// the players' screen says so rather than "only you".
	Shared bool
}

// ErrNoteChanged is returned by NotesSource.Save when the note's body no longer
// matches the version the caller loaded.
var ErrNoteChanged = apperror.NewConflict("changed elsewhere")

// NotesSource keeps the screen's note in the notes widget. nightKey names the
// game night the note is kept with (NightView.Key); empty means the campaign's
// standing note. The note's id is derived from the campaign and key, so
// nothing here owns a table. Find returns nil, nil before the first save.
// Save creates the note (shared with the GM side, titled title) or, when it
// exists, replaces only its body; it never retitles. version is the body
// version the caller loaded ("" for no note yet) and a mismatch returns
// ErrNoteChanged.
type NotesSource interface {
	Find(ctx context.Context, campaignID, nightKey string, v Viewer) (*ScreenNote, error)
	Save(ctx context.Context, campaignID, nightKey string, v Viewer, title, entry, entryHTML, version string) (*ScreenNote, error)
}

// PlayerNotesSource keeps each player's own note for the players' screen: one
// note per member per campaign, private to them, in the notes widget so it
// also shows in their Journal. Its id is derived from the campaign and the
// viewer, so nothing here owns a table, and only a note the viewer owns is
// ever read or written. FindMine returns nil, nil before the first save;
// SaveMine creates it (titled title) or replaces only its body, refusing
// with ErrNoteChanged when version no longer matches.
type PlayerNotesSource interface {
	FindMine(ctx context.Context, campaignID string, v Viewer) (*ScreenNote, error)
	SaveMine(ctx context.Context, campaignID string, v Viewer, title, entry, entryHTML, version string) (*ScreenNote, error)
}

// WorldSource reads the default calendar's current date and today's weather.
// It returns nil, nil when there is no calendar the viewer can see. It sets
// WorldView.CanStep only for what the calendar allows (not a real-time
// calendar); the service adds the role check.
type WorldSource interface {
	World(ctx context.Context, campaignID string, v Viewer) (*WorldView, error)

	// Advance moves the default calendar forward by hours and whole days of
	// its own length. The calendar refuses a real-time calendar.
	Advance(ctx context.Context, campaignID string, v Viewer, hours, days int) error
}

// NightSource returns the next game night that hasn't happened, or nil.
type NightSource interface {
	NextNight(ctx context.Context, campaignID string, v Viewer) (*NightView, error)
}

// FoundrySource reports whether the campaign's Foundry world is connected.
type FoundrySource interface {
	FoundryPresence(campaignID string) (lastSeen *time.Time, connected bool)
}

// PlayerPresence is one player of the campaign and whether they are here now.
type PlayerPresence struct {
	UserID string
	Name   string
	Here   bool
}

// PresenceSource lists the campaign's players (every member but the owner and
// co-DMs) with whether each is here. A campaign with no players returns an
// empty list.
type PresenceSource interface {
	Players(ctx context.Context, campaignID string) ([]PlayerPresence, error)
}

// Hero is a claimed player character with its raw sheet fields.
type Hero struct {
	ID           string
	TypeID       int // the hero's category, which says which sheet values are restricted
	Name         string
	PlayerName   string
	PlayerUserID string
	// Portrait is the address of the page's picture, small; empty without one.
	Portrait string
	Fields   map[string]any
	// PageRestricted names the fields added to just this hero's page that
	// are GM-only or owner-only; a narrower withholds them along with the
	// category's restricted fields.
	PageRestricted []string

	// The rest is filled only by PlayerPartySource, for the players' screen.
	// GMOnly names the values no player may see and OwnerOnly those only the
	// hero's own player may see, from the category's fields and the page's
	// own. RestrictionsKnown is false when they could not be read; a player
	// then gets none of the hero's values, since unknown is treated as hidden.
	GMOnly            []string
	OwnerOnly         []string
	RestrictionsKnown bool
	// UpdatedAt picks the viewer's own hero when they have several: the one
	// played most recently, as the Table's power roll line does.
	UpdatedAt time.Time
}

// PartySource lists the campaign's player characters.
type PartySource interface {
	Heroes(ctx context.Context, campaignID string, v Viewer) ([]Hero, error)
}

// PlayerPartySource lists the claimed heroes a player may open (pages hidden
// from them are left out), each with its restriction keys filled, for the
// players' screen.
type PlayerPartySource interface {
	PlayerHeroes(ctx context.Context, campaignID string, v Viewer) ([]Hero, error)
}

// Hidden is a character entity players can't see.
type Hidden struct {
	ID       string
	Name     string
	TypeName string
}

// HiddenSource lists hidden characters and reveals one, returning its name.
// HiddenCharacters returns at most limit of the newest and reports whether
// more exist beyond them, so the panel can point at the full list.
// Reveal must only ever make an entity visible, never hide it, and must refuse
// an entity outside campaignID. Hide is Reveal's undo: it only ever hides, and
// only the entities Reveal could show.
type HiddenSource interface {
	HiddenCharacters(ctx context.Context, campaignID string, v Viewer, limit int) (hidden []Hidden, more bool, err error)
	Reveal(ctx context.Context, entityID, campaignID string) (name string, err error)
	Hide(ctx context.Context, entityID, campaignID string) (name string, err error)
}

// SystemSource returns the game system enabled for the campaign, or nil.
type SystemSource interface {
	EnabledSystem(ctx context.Context, campaignID string) systems.System
}

// HomebrewSource draws what fills the Homebrew drawer: its stylesheets and
// the widget that reads the campaign's homebrew itself, so the screen holds
// no homebrew data of its own. canPlace offers placing a Trackers block,
// which only the campaign's owner may do.
type HomebrewSource interface {
	DrawerMount(campaignID string, canPlace bool) templ.Component
}

// FightSource draws the Fight tab: the encounter tracker's own widget, which
// reads and saves the fight itself, so the screen holds no fight data.
// conditions are the game system's condition names, offered when the DM
// marks a creature.
type FightSource interface {
	FightMount(campaignID string, conditions []string) templ.Component
	// ReadyCount is how many fights the viewer could start now.
	ReadyCount(ctx context.Context, campaignID string, v Viewer) (int, error)
}

// DecksSource draws the Card decks section: the decks plugin's own fragment
// and its one-line summary, so the screen holds no deck data. ok is false when
// the campaign has the add-on off, so the section is left out.
type DecksSource interface {
	DecksSection(ctx context.Context, campaignID string, v Viewer) (body templ.Component, summary string, ok bool, err error)
}

// WorldTurnSource draws the World turn section: what the campaign's factions
// do between sessions, from its own plugin. waiting is 1 while a turn waits on
// the Director. ok is false when the campaign has the add-on off.
type WorldTurnSource interface {
	WorldTurnSection(ctx context.Context, campaignID string, v Viewer) (body templ.Component, summary string, waiting int, ok bool, err error)
	// DayPassed offers a turn after the date moved on by a day or more.
	DayPassed(ctx context.Context, campaignID string) error
}

// HeroStory is what a feature adds to one hero's row in the party card: Folded
// under the closed row, Open inside the open one. Either may be nil.
type HeroStory struct {
	Folded templ.Component
	Open   templ.Component
}

// HeroStorySource gives the party card each hero's story threads by page id,
// from their own plugin; empty when the campaign has the add-on off.
type HeroStorySource interface {
	HeroStories(ctx context.Context, campaignID string, v Viewer) (map[string]HeroStory, error)
}

// MysteriesSource draws the Mysteries section: what the party must work out and
// the ways in to each answer, from its own plugin. ok is false when the
// campaign has the add-on off.
type MysteriesSource interface {
	MysteriesSection(ctx context.Context, campaignID string, v Viewer) (body templ.Component, summary string, ok bool, err error)
}

// BenchesSource draws the At the benches section: whose crafting turn is open
// since the latest respite, from the crafting plugin. ok is false when there
// is no turn to follow or the add-on is off.
type BenchesSource interface {
	BenchesSection(ctx context.Context, campaignID string, v Viewer) (body templ.Component, summary string, ok bool, err error)
}

// Sources groups the screen's inputs. Any of them may be nil, which leaves
// that section out.
type Sources struct {
	Downtime DowntimeSource
	Requests RequestSource
	Notes    NotesSource
	World    WorldSource
	Nights   NightSource
	Foundry  FoundrySource
	Presence PresenceSource
	Party    PartySource
	Hidden   HiddenSource
	System   SystemSource
	Homebrew HomebrewSource
	Fight    FightSource
	Decks    DecksSource
	// WorldTurn also hears each day that passes; nil leaves the card out.
	WorldTurn WorldTurnSource
	Mysteries MysteriesSource
	Benches   BenchesSource
	// HeroStories feeds the party card; nil leaves the threads out.
	HeroStories HeroStorySource
	// Respite carries out the party card's respite; nil leaves it out.
	Respite RespiteSource

	// PlayerParty and PlayerNotes feed the players' screen only.
	PlayerParty PlayerPartySource
	PlayerNotes PlayerNotesSource
	// PlayerFight and PlayerTrackers feed its Turn order and Trackers cards;
	// nil leaves the card out.
	PlayerFight    PlayerFightSource
	PlayerTrackers PlayerTrackersSource

	// Board and Adventures together feed the Adventures tab; with either
	// missing (the table failed to migrate) the tab is left out.
	Board      BoardRepository
	Adventures AdventureSource

	// LevelUps and LevelUpSettings together feed the party card's level-up
	// control; with either missing (the table failed to migrate) the control
	// is left out.
	LevelUps        LevelUpRepository
	LevelUpSettings LevelUpSettings
	// PlayerGroups are the campaign's named groups an extra can be offered
	// to. Without them the fold offers only everyone and named players, and a
	// group extra is shown to nobody.
	PlayerGroups LevelUpGroups

	// LevelUpSheet, LevelTable, LevelUpHold and SkillCatalog feed the player's
	// level-up story. Without a sheet there is no story; without a table the
	// story tells the level and the extras alone; without a hold nothing
	// stops two windows editing one level-up; without a catalog a skill or
	// perk word is saved as typed.
	LevelUpSheet LevelUpSheet
	LevelTable   LevelTable
	LevelUpHold  LevelUpHold
	SkillCatalog SkillCatalog
	PerkCatalog  PerkCatalog

	// LevelUpDirectorHold is the same hold taken as a Director, for Allow.
	// It never takes the hold over from another window. Nil: no-op.
	LevelUpDirectorHold LevelUpHold

	// LevelUpPublisher puts a ready level-up on its player's screen. Nil: the
	// level-up is stored and the player finds it on the hero's page.
	LevelUpPublisher LevelUpPublisher
}

// PlayerFightSource reads the running fight as a player may see it; nil when
// no fight is on. It filters: nothing here is narrowed again.
type PlayerFightSource interface {
	PlayerFight(ctx context.Context, campaignID string, v Viewer) (*FightView, error)
}

// PlayerTrackersSource lists the trackers this player may see, already
// filtered.
type PlayerTrackersSource interface {
	PlayerTrackers(ctx context.Context, campaignID string, v Viewer) ([]TrackerLine, error)
}
