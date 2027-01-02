package worldturn

import "context"

// How a faction acts when time passes.
const (
	PaceAlways = "always" // makes its next move every turn
	PaceRoll   = "roll"   // rolls a d6 and moves on RollNeed or more
	PaceWait   = "wait"   // is left out of the turn
)

// RollNeed is the lowest d6 result on which a rolling faction moves.
const RollNeed = 4

// What brought a turn.
const (
	CauseDay   = "day"
	CauseNight = "night"
)

// A turn's standing.
const (
	statusOpen    = "open"
	statusKept    = "kept"
	statusDropped = "dropped"
)

// Limits, in characters or rows. They match the columns.
const (
	MaxWants    = 200
	MaxMove     = 200
	MaxNews     = 280
	MaxFactions = 40
	MaxMoves    = 30
	// newsShown bounds one read of the news.
	newsShown = 50
	// MaxBodyBytes bounds a request body.
	MaxBodyBytes = 64 << 10
)

// Viewer is who is asking. Only a Director (the owner or a co-Director) may
// use anything here but the news.
type Viewer struct {
	UserID   string
	Role     int
	Director bool
}

// Faction is a page that takes part in the world turn.
type Faction struct {
	EntityID string
	Wants    string
	// TrackerRef names the clock that ticks when they move ("" for none), as
	// Clock.Ref gives it.
	TrackerRef string
	Pace       string
}

// Move is one planned move. News is what players will read once it is kept;
// empty tells them nothing.
type Move struct {
	ID       int64
	EntityID string
	Body     string
	News     string
}

// Turn is one passing of time offered to the Director.
type Turn struct {
	ID     int64
	Cause  string
	Status string
	// GameLabel is the Director's date. NewsLabel is the date its news
	// carries, "" when players had none to read.
	GameLabel string
	NewsLabel string
	Steps     []Step
}

// Step is one faction's part of a turn.
type Step struct {
	ID       int64
	EntityID string
	MoveID   int64 // 0 when no move was planned
	Moves    bool  // false when the roll said no
	Rolled   int   // 0 when nothing was rolled
	Keep     bool
	Body     string
	News     string
	EntryID  int64 // the clock's log line, 0 when none was written
}

// News is one line players may read.
type News struct {
	ID        int64
	Body      string
	GameLabel string
}

// Clock is a tracker on a faction's page.
type Clock struct {
	// Ref is how a faction names it: a tracker's id, or "kind:<id>" for one a
	// kind puts on every page and nobody has changed yet.
	Ref string
	// Was is the ref it had before its first line gave it an id, so a faction
	// that picked it then still finds it. "" when it never had one.
	Was     string
	Name    string
	Value   int
	Min     int
	Max     int
	Bounded bool
	// Shown is true when anyone but a Director sees it, so ticking it tells
	// them something.
	Shown bool
	// NextAt and NextText are the next level that means something.
	NextAt   int
	NextText string
}

// Full reports a clock with no room to tick.
func (c Clock) Full() bool { return c.Bounded && c.Value >= c.Max }

// Page is a page the Director may add as a faction.
type Page struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// Pages is implemented in internal/app over the entities service.
type Pages interface {
	// Names gives the live campaign pages among ids; a missing, trashed or
	// foreign page is left out.
	Names(ctx context.Context, campaignID string, ids []string) (map[string]string, error)
	// Find lists pages the viewer may open: the Factions or Organizations
	// categories with no query, any page by name with one.
	Find(ctx context.Context, campaignID, query string, v Viewer) ([]Page, error)
}

// Clocks is implemented in internal/app over the trackers service.
type Clocks interface {
	On(ctx context.Context, campaignID, entityID string, v Viewer) ([]Clock, error)
	// Tick adds one and returns the log line it wrote.
	Tick(ctx context.Context, campaignID, entityID, ref, note string, v Viewer) (entryID int64, err error)
	// Untick strikes that line.
	Untick(ctx context.Context, campaignID string, entryID int64, v Viewer) error
}

// GameDay names today in the campaign's calendar as v reads it; "" when v has
// none.
type GameDay interface {
	Today(ctx context.Context, campaignID string, v Viewer) (string, error)
}

// Switch says whether the campaign has the add-on on.
type Switch interface {
	On(ctx context.Context, campaignID string) (bool, error)
}

// StepInput is what the Director set on a step; nil leaves a part alone.
type StepInput struct {
	ID   int64   `json:"id"`
	Keep *bool   `json:"keep"`
	Body *string `json:"body"`
	News *string `json:"news"`
	// Move turns a step whose roll said no into a move.
	Move bool `json:"move"`
	// Was is the step as the card sending this last knew it. Keep refuses when
	// another card has changed it since, so nobody is told words this Director
	// never saw.
	Was *StepWas `json:"was"`
}

// StepWas is what a card last knew to be saved for a step.
type StepWas struct {
	Keep bool   `json:"keep"`
	Body string `json:"body"`
	News string `json:"news"`
}

// FactionInput changes a faction; nil leaves a part alone.
type FactionInput struct {
	Wants *string `json:"wants"`
	Clock *string `json:"clock"`
	Pace  *string `json:"pace"`
}

// MoveInput changes a planned move; nil leaves a part alone.
type MoveInput struct {
	Body *string `json:"body"`
	News *string `json:"news"`
	// Up swaps the move with the one before it.
	Up bool `json:"up"`
}
