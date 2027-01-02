package trackers

import "time"

// Shapes a kind can take.
const (
	// ShapeCount is a number, optionally bounded, with bands that say what
	// each level means.
	ShapeCount = "count"
	// ShapeSteps is a list of named steps; the value is the index of the
	// current one.
	ShapeSteps = "steps"
	// ShapeClock is a countdown drawn as a circle of segments.
	ShapeClock = "clock"
	// ShapePull is a tug of war between two sides: its two Steps name them,
	// left then right, and say what each gets by winning. The value runs from
	// -Max, where the left side wins, to Max, where the right one does.
	ShapePull = "pull"
)

// Who sees a tracker. A kind's default and a newly placed tracker use only
// the first two; "players" is chosen per placed tracker, with its list.
const (
	SeeDirectors = "directors"
	SeeEveryone  = "everyone"
	// SeePlayers shows the tracker to the Directors and to the players named
	// in Tracker.Players, and to nobody else.
	SeePlayers = "players"
)

// Log operations. A step forward or back is an add of +1 or -1.
const (
	OpAdd = "add"
	OpSet = "set"
)

// Where a log line came from: a person, or a Homebrew rule.
const (
	SourceHand = "hand"
	SourceRule = "rule"
)

// Viewer is who is asking, taken from the campaign context in the handler.
type Viewer struct {
	UserID string
	// MemberRole is the real membership role (0 guest .. 3 owner).
	MemberRole int
	// VisibilityRole decides what the viewer may see; a member the owner
	// gave DM access counts as an owner there.
	VisibilityRole int
	// Director is the owner or a co-Director: the only people who define
	// kinds, see hidden trackers and change any tracker.
	Director bool
}

// Step is one named step of a steps kind. Text says what it means.
type Step struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

// Band says what a count or clock means from At upward, until the next band.
type Band struct {
	At   int    `json:"at"`
	Text string `json:"text"`
}

// Kind is a campaign's own tracker definition.
type Kind struct {
	ID         string `json:"id"`
	CampaignID string `json:"-"`
	Name       string `json:"name"`
	Shape      string `json:"shape"`
	// Min and Max bound a count (nil is unbounded on that side). A clock's
	// Max is its number of segments. Steps ignores both.
	Min   *int   `json:"min"`
	Max   *int   `json:"max"`
	Steps []Step `json:"steps"`
	Bands []Band `json:"bands"`
	// Visibility is the default for trackers placed from this kind.
	Visibility string `json:"visibility"`
	// EveryTypeID puts this kind on every page of one category, so a
	// per-hero tracker needs no setting up per page. 0 is none.
	EveryTypeID int `json:"everyTypeId"`
	Version     int `json:"version"`
	// Owner names the record another plugin keeps this kind in step with
	// (a Homebrew Workshop recipe's part); "" for a kind made by hand. Such
	// a kind is changed only through its owner.
	Owner string `json:"-"`
	// Managed tells the Director the kind is kept by its owner.
	Managed bool `json:"managed"`
	// InUse counts the trackers placed from this kind; filled for the
	// kinds list only.
	InUse int `json:"inUse"`
}

// Tracker is a kind placed on a page.
type Tracker struct {
	ID         string
	CampaignID string
	EntityID   string
	KindID     string
	Name       string
	Visibility string
	SortOrder  int
	// Players is who a SeePlayers tracker is shown to. The repository fills
	// it on every read, so shownTo cannot be asked without it.
	Players []Player
}

// Player is one player chosen to see a tracker.
type Player struct {
	UserID string
	// CanChange lets the player log add and set lines. It never lets them
	// strike a line, rename, hide, remove or reshape the tracker.
	CanChange bool
	// GrantedAt is when the Director chose the player. A grant older than the
	// member's joined_at belongs to an earlier stay and counts for nothing.
	GrantedAt time.Time
}

// Entry is one log line.
type Entry struct {
	ID        int64
	TrackerID string
	Op        string
	Amount    int
	Note      string
	Source    string
	Game      *GameDate
	CreatedBy string
	CreatedAt time.Time
	StruckAt  *time.Time
}

// GameDate is an in-game date from the campaign's default calendar.
type GameDate struct {
	Year  int    `json:"year"`
	Month int    `json:"month"`
	Day   int    `json:"day"`
	Label string `json:"label"`
}

// EntryView is a log line as the widget shows it.
type EntryView struct {
	ID     int64  `json:"id"`
	Op     string `json:"op"`
	Amount int    `json:"amount"`
	Note   string `json:"note"`
	Source string `json:"source"`
	// When is the in-game date's label, or "" when there was no calendar.
	When string `json:"when"`
	// At is the real time, for ordering and a tooltip.
	At     time.Time `json:"at"`
	Struck bool      `json:"struck"`
	// By names who wrote a player's line: the player's name to a Director,
	// "You" to the player. Empty for a Director's own lines and rule lines.
	By string `json:"by,omitempty"`
	// After is the value right after this line, so the log reads as a
	// running balance.
	After int `json:"after"`
}

// TrackerView is one tracker as the viewer may see it, with its value worked
// out from the log.
type TrackerView struct {
	// ID is "" for a tracker that a kind puts on every page of a category
	// and that nobody has changed yet; the first change creates it.
	ID         string `json:"id"`
	KindID     string `json:"kindId"`
	Name       string `json:"name"`
	Shape      string `json:"shape"`
	Visibility string `json:"visibility"`
	Value      int    `json:"value"`
	Min        *int   `json:"min"`
	Max        *int   `json:"max"`
	Steps      []Step `json:"steps"`
	Bands      []Band `json:"bands"`
	// Now is what the current value means: the step's or band's text.
	Now      string      `json:"now"`
	Log      []EntryView `json:"log"`
	LogCount int         `json:"logCount"`
	// CanChange is true for a Director and for a chosen player who may
	// change this tracker; the widget draws its change controls from it.
	CanChange bool `json:"canChange"`
	// Players is who a "players" tracker is shown to; Directors only.
	Players []PlayerView `json:"players,omitempty"`
	// AlsoSeenBy names the other chosen players, for a chosen player's own
	// copy, so it can say who else sees it.
	AlsoSeenBy []string `json:"alsoSeenBy,omitempty"`
	// LayoutKeeps tells a Director that players don't see this tracker,
	// whatever Visibility says, because the page's layout keeps it.
	LayoutKeeps bool `json:"layoutKeeps,omitempty"`
}

// PlayerView is a chosen player as a Director sees them.
type PlayerView struct {
	UserID    string `json:"userId"`
	Name      string `json:"name"`
	CanChange bool   `json:"canChange"`
}

// MemberChoice is a campaign player a Director can choose for a tracker.
type MemberChoice struct {
	UserID    string `json:"userId"`
	Name      string `json:"name"`
	Character string `json:"character,omitempty"`
}

// KindChoice is a kind a Director can place on a page.
type KindChoice struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Shape      string `json:"shape"`
	Visibility string `json:"visibility"`
}

// PageView is everything the Trackers block needs for one page.
type PageView struct {
	Trackers []TrackerView `json:"trackers"`
	CanEdit  bool          `json:"canEdit"`
	// Kinds is filled for Directors only, for "Add a tracker".
	Kinds []KindChoice `json:"kinds,omitempty"`
	// Members is the players a Director can choose for a tracker.
	Members []MemberChoice `json:"members,omitempty"`
}

// BoardPage is one page's trackers on the campaign-wide board.
type BoardPage struct {
	Page     PageRef       `json:"page"`
	Trackers []TrackerView `json:"trackers"`
}

// KindInput is a create or update body for a kind. Version is required on
// update and a mismatch is a conflict.
type KindInput struct {
	Name        string `json:"name"`
	Shape       string `json:"shape"`
	Min         *int   `json:"min"`
	Max         *int   `json:"max"`
	Steps       []Step `json:"steps"`
	Bands       []Band `json:"bands"`
	Visibility  string `json:"visibility"`
	EveryTypeID int    `json:"everyTypeId"`
	Version     int    `json:"version"`
}

// PlaceInput puts a kind on a page.
type PlaceInput struct {
	KindID     string `json:"kindId"`
	Name       string `json:"name"`
	Visibility string `json:"visibility"`
}

// PlayerPick is one chosen player in a patch.
type PlayerPick struct {
	UserID    string `json:"userId"`
	CanChange bool   `json:"canChange"`
}

// TrackerPatch renames a tracker or changes who sees it; nil leaves a field.
// Players is a pointer to a slice so an absent key keeps the chosen players,
// while an empty list chooses nobody; it is read only when the visibility is
// (or becomes) "players".
type TrackerPatch struct {
	Name       *string       `json:"name"`
	Visibility *string       `json:"visibility"`
	Players    *[]PlayerPick `json:"players"`
}

// LogInput is one change. TrackerID names a placed tracker; a tracker a kind
// puts on every page and that has no row yet is named by KindID instead.
type LogInput struct {
	TrackerID string `json:"trackerId"`
	KindID    string `json:"kindId"`
	// Owner is the prefix of the owned view the change came from, which
	// lets a first change create the row of a kind owned under it.
	Owner  string `json:"owner"`
	Op     string `json:"op"`
	Amount int    `json:"amount"`
	Note   string `json:"note"`
}

// TypeRef is a page category, for the "on every page of" picker.
type TypeRef struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}
