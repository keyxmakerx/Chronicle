package tablelimits

import "time"

// Level is what a member asked for on one topic.
type Level int

// Fine is stored as no row at all.
const (
	Fine Level = iota
	Fade
	No
)

const (
	// MaxOwn is how many topics of their own one member can keep.
	MaxOwn = 30
	// MaxTopic is the longest topic, in characters.
	MaxTopic = 80
	// PauseWindow is how long an unanswered pause keeps showing. A Director
	// who opens Chronicle late still hears of it, and next week's game does not.
	PauseWindow = time.Hour
	// askBurst pauses a minute is all one person can send.
	askBurst  = 4
	askWindow = time.Minute
)

// levelNames are the levels as the page sends them.
var levelNames = map[string]Level{"fine": Fine, "fade": Fade, "no": No}

// Name is the level as the page sends it.
func (l Level) Name() string {
	switch l {
	case Fade:
		return "fade"
	case No:
		return "no"
	}
	return "fine"
}

// Topic is one of the topics every member is offered.
type Topic struct{ Key, Name string }

// Topics are offered in this order, by name. A key is stored with a member's
// limits, so it is never reused or renamed.
var Topics = []Topic{
	{"body-horror", "Body horror"},
	{"cruelty-to-animals", "Cruelty to animals"},
	{"drowning", "Drowning and suffocation"},
	{"drugs", "Drugs and addiction"},
	{"gore", "Graphic gore"},
	{"harm-to-children", "Harm to children"},
	{"mind-control", "Mind control and possession"},
	{"pregnancy", "Pregnancy and birth going wrong"},
	{"bigotry", "Racism and bigotry"},
	{"romance", "Romance between heroes"},
	{"self-harm", "Self-harm and suicide"},
	{"sexual-content", "Sexual content"},
	{"sexual-violence", "Sexual violence"},
	{"slavery", "Slavery"},
	{"spiders", "Spiders and insects"},
	{"torture", "Torture"},
}

// Viewer is who is asking, from their real membership. A preview never
// changes it.
type Viewer struct {
	UserID string
	Member bool
	Owner  bool
	// Director is the owner or a member with DM access.
	Director bool
	// CoDMs are the user ids with DM access.
	CoDMs []string
}

// Row is one stored limit, without whose it is.
type Row struct {
	Own   bool
	Topic string
	Level Level
}

// Line is one topic and its level, for the page of the member who set it.
type Line struct {
	Key   string `json:"key,omitempty"`
	Name  string `json:"name"`
	Level Level  `json:"-"`
}

// Mine is a member's own limits.
type Mine struct {
	Topics []Line
	Own    []Line
}

// Listing is topics by level, in alphabetical order: the Director's list for
// the table, or what one member adds to it.
type Listing struct {
	No   []string `json:"no"`
	Fade []string `json:"fade"`
}

// Empty reports whether nothing is limited.
func (l Listing) Empty() bool { return len(l.No) == 0 && len(l.Fade) == 0 }

// SetInput is one change. Exactly one of Topic (a key) and Own (the member's
// words) is given.
type SetInput struct {
	Topic string `json:"topic"`
	Own   string `json:"own"`
	Level string `json:"level"`
}

// SetResult is what the change left: the topic's name as kept and what the
// Director now sees from this member.
type SetResult struct {
	Name string  `json:"name"`
	Key  string  `json:"key,omitempty"`
	Sees Listing `json:"sees"`
}
