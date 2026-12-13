package questions

import (
	"time"

	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// BlockType is the layout block that shows a page's open questions.
const BlockType = "open_question"

// What a learned line is. Only the Director's view carries it.
const (
	KindLayer = "layer"
	KindWrong = "wrong"
)

// Viewer is who is asking, taken from the campaign context in the handler.
type Viewer struct {
	UserID string
	// VisibilityRole is the role used for what a viewer may see; a member the
	// owner gave DM access counts as an owner there.
	VisibilityRole int
}

// IsDM is Owner visibility, which an owner and a member with DM access both
// have.
func (v Viewer) IsDM() bool { return v.VisibilityRole >= permissions.RoleOwner }

// Line is one layer or wrong answer: the Director's own words.
type Line struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// Angle is a way to try. Note is a short aside such as "edge, in town".
type Angle struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	Note string `json:"note,omitempty"`
}

// Learned is one line the party has learned, in the order learned. Kind says
// whether it is a true layer or a handed-out wrong answer; only the Director
// is ever sent it.
type Learned struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Ref       string `json:"ref"`
	Hero      string `json:"hero,omitempty"`
	HeroID    string `json:"heroId,omitempty"`
	DateLabel string `json:"dateLabel,omitempty"`
	Try       string `json:"try,omitempty"`
}

// Try is one try, kept for the Director.
type Try struct {
	ID        string    `json:"id"`
	HeroID    string    `json:"heroId"`
	Hero      string    `json:"hero"`
	Angle     string    `json:"angle"`
	Dice      []int     `json:"dice"`
	Stat      int       `json:"stat"`
	Skill     int       `json:"skill"`
	Total     int       `json:"total"`
	Result    string    `json:"result"`
	Label     string    `json:"label"`
	Reward    bool      `json:"reward,omitempty"`
	Learned   []string  `json:"learned"`
	DateLabel string    `json:"dateLabel,omitempty"`
	At        time.Time `json:"at"`
}

// Test is the roll a try makes.
type Test struct {
	// Characteristic is a key from the system's crafting characteristics;
	// empty means the roll adds none.
	Characteristic string `json:"characteristic"`
	// Difficulty is a key from the system's test difficulties; empty when it
	// has none.
	Difficulty string `json:"difficulty"`
	// Skills are skills that add the system's skill bonus when the hero's
	// sheet lists one.
	Skills []string `json:"skills"`
}

// AngleState is one angle with what happened to it.
type AngleState struct {
	Angle
	// Used is the try that took it; empty while unused.
	Used string `json:"used,omitempty"`
	// Pending marks a player's suggestion the Director has not answered.
	Pending bool   `json:"pending,omitempty"`
	By      string `json:"by,omitempty"`
	Name    string `json:"name,omitempty"`
}

// WrongState is a wrong answer with whether it was handed out.
type WrongState struct {
	Line
	Handed bool   `json:"handed"`
	Hero   string `json:"hero,omitempty"`
}

// LayerState is a layer with whether it is revealed.
type LayerState struct {
	Line
	Revealed bool `json:"revealed"`
}

// doc is the JSON stored in the data column.
type doc struct {
	Test    Test         `json:"test"`
	Layers  []LayerState `json:"layers"`
	Wrong   []WrongState `json:"wrong"`
	Angles  []AngleState `json:"angles"`
	Learned []Learned    `json:"learned"`
	Tries   []Try        `json:"tries"`
}

// Question is a question as the Director sees it: everything.
type Question struct {
	ID      string       `json:"id"`
	Name    string       `json:"name"`
	Shown   bool         `json:"shown"`
	Test    Test         `json:"test"`
	Layers  []LayerState `json:"layers"`
	Wrong   []WrongState `json:"wrong"`
	Angles  []AngleState `json:"angles"`
	Learned []Learned    `json:"learned"`
	Tries   []Try        `json:"tries"`
	Version int          `json:"version"`
}

// LearnedLine is what a player is told of one thing their party learned.
// Layers and wrong answers have exactly this shape, so nothing tells them
// apart. ID is the learned line's own id, never the layer's or the answer's.
type LearnedLine struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	Hero string `json:"hero,omitempty"`
	Date string `json:"date,omitempty"`
}

// PlayerAngle is an unused angle a player may try.
type PlayerAngle struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	Note string `json:"note,omitempty"`
}

// PlayerQuestion is a shown question as a player sees it. It is built by
// copying these fields only, so no layer, wrong answer, count or result can
// leave the server by accident.
type PlayerQuestion struct {
	ID      string        `json:"id"`
	Name    string        `json:"name"`
	Learned []LearnedLine `json:"learned"`
	// More is true while the Director has a layer still unrevealed.
	More   bool          `json:"more"`
	Angles []PlayerAngle `json:"angles"`
	// Mine are this player's own suggestions still waiting for the Director.
	Mine []PlayerAngle `json:"mine"`
	// Roll is how the roll reads, for the line under the angles.
	Roll    RollLine `json:"roll"`
	Version int      `json:"version"`
}

// RollLine is what a player is told about the roll, never the difficulty.
type RollLine struct {
	Dice           string   `json:"dice"`
	Characteristic string   `json:"characteristic,omitempty"`
	Skills         []string `json:"skills"`
	// Skill is what a skill that applies adds; 0 when none is named.
	Skill int `json:"skill,omitempty"`
}

// Stat is a characteristic the system offers for a test.
type Stat struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// Difficulty is a difficulty the system offers.
type Difficulty struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// RuleChoices are the system's choices a Director sets a test from.
type RuleChoices struct {
	Dice            string       `json:"dice"`
	Characteristics []Stat       `json:"characteristics"`
	Difficulties    []Difficulty `json:"difficulties"`
	Skill           int          `json:"skill"`
}

// HeroChoice is a hero the viewer may try for.
type HeroChoice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// PageList is what the page's block receives. A player gets Player and no
// Questions; the Director the reverse, and the rule choices.
type PageList struct {
	Questions []Question       `json:"questions,omitempty"`
	Player    []PlayerQuestion `json:"player,omitempty"`
	CanEdit   bool             `json:"canEdit"`
	Heroes    []HeroChoice     `json:"heroes"`
	Rules     *RuleChoices     `json:"rules,omitempty"`
}

// SaveInput is a create or update body: the question's setup. What has been
// learned, which angles are used and the tries are kept by id, so editing the
// words never loses a count made at the table. Version is a pointer so a
// missing one is refused on update.
type SaveInput struct {
	Name    string  `json:"name"`
	Shown   bool    `json:"shown"`
	Test    Test    `json:"test"`
	Layers  []Line  `json:"layers"`
	Wrong   []Line  `json:"wrong"`
	Angles  []Angle `json:"angles"`
	Version *int    `json:"version"`
}

// TryInput is one try: a hero, an unused angle and the version seen.
type TryInput struct {
	Hero    string `json:"hero"`
	Angle   string `json:"angle"`
	Version *int   `json:"version"`
}

// SuggestInput is a player's own angle.
type SuggestInput struct {
	Text    string `json:"text"`
	Note    string `json:"note"`
	Version *int   `json:"version"`
}

// ResolveInput answers a suggestion.
type ResolveInput struct {
	Angle   string `json:"angle"`
	Accept  bool   `json:"accept"`
	Version *int   `json:"version"`
}

// RevealInput reveals or hides one layer by hand.
type RevealInput struct {
	Layer    string `json:"layer"`
	Revealed bool   `json:"revealed"`
	Version  *int   `json:"version"`
}

// ResetInput puts the question back to nothing learned.
type ResetInput struct {
	Version *int `json:"version"`
}

// Rolled is what a try tells the roller. A Director gets the dice, the
// characteristic, the skill and the sum; a player gets the dice alone, since
// the sum hints at the result. Neither is told the result of a try here.
type Rolled struct {
	Dice  []int `json:"dice"`
	Stat  int   `json:"stat,omitempty"`
	Skill int   `json:"skill,omitempty"`
	Total int   `json:"total,omitempty"`
}

// TryResult is the answer to a try, in the shape for the viewer who made it.
type TryResult struct {
	Rolled   Rolled          `json:"rolled"`
	Question *Question       `json:"question,omitempty"`
	Player   *PlayerQuestion `json:"player,omitempty"`
	// Result and Label are the Director's alone.
	Result string `json:"result,omitempty"`
	Label  string `json:"label,omitempty"`
}

// Row is one stored question.
type Row struct {
	ID         string
	CampaignID string
	EntityID   string
	Name       string
	Shown      bool
	Data       []byte
	Version    int
	UpdatedAt  time.Time
}
