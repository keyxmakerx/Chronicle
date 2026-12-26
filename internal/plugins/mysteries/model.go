package mysteries

import (
	"context"
	"time"
)

// SafeWays is how many ways in an answer needs before one missed clue can't
// stall the night.
const SafeWays = 3

// Limits, in characters or rows. The first four match the columns.
const (
	MaxTitle     = 200
	MaxAnswer    = 200
	MaxHint      = 200
	MaxTold      = 280
	MaxMysteries = 60
	MaxAnswers   = 30
	MaxWays      = 20
	// MaxBodyBytes bounds a request body.
	MaxBodyBytes = 64 << 10
)

// Viewer is who is asking. Only a Director (the owner or a co-Director) may
// use anything here but the players' read.
type Viewer struct {
	UserID   string
	Role     int
	Director bool
}

// Mystery is one question the party has to answer.
type Mystery struct {
	ID    int64
	Title string
	// Heading is what players read above its answers; "" shows none.
	Heading string
	Answers []Answer
}

// Answer is one thing to work out.
type Answer struct {
	ID        int64
	MysteryID int64
	Body      string
	// FoundAt is nil until the party has it.
	FoundAt *time.Time
	// FoundPage is where they found it; "" when it came another way.
	FoundPage string
	// Told is the line players read; "" keeps the answer the Director's.
	Told string
	Ways []Way
}

// Way is a page that can give an answer away.
type Way struct {
	ID       int64
	AnswerID int64
	EntityID string
	Hint     string
	// RumourID names a rumour on that page that carries the clue; "" when the
	// page itself does.
	RumourID string
}

// Told is one line players may read, as stored: no title, no answer, no hint.
type Told struct {
	MysteryID int64
	Heading   string
	Body      string
	PageID    string
	At        time.Time
}

// Page is a page the Director may pick.
type Page struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// Rumour is a line the party has already heard about a page.
type Rumour struct {
	ID    string
	Quote string
}

// Pages is implemented in internal/app over the entities service.
type Pages interface {
	// Names gives the live campaign pages among ids; a missing, trashed or
	// foreign page is left out.
	Names(ctx context.Context, campaignID string, ids []string) (map[string]string, error)
	// Openable is Names cut to the pages this viewer may open.
	Openable(ctx context.Context, campaignID string, ids []string, v Viewer) (map[string]string, error)
	// Find lists pages by name.
	Find(ctx context.Context, campaignID, query string, v Viewer) ([]Page, error)
}

// Nights is implemented in internal/app over the game nights.
type Nights interface {
	// Seen gives the pages among ids the nights' records say the party saw.
	Seen(ctx context.Context, campaignID string, ids []string) (map[string]bool, error)
}

// Rumours is implemented in internal/app over the rumours service.
type Rumours interface {
	On(ctx context.Context, campaignID, entityID string, v Viewer) ([]Rumour, error)
}

// Switch says whether the campaign has the add-on on.
type Switch interface {
	On(ctx context.Context, campaignID string) (bool, error)
}

// MysteryInput adds or changes a mystery; nil leaves a part alone.
type MysteryInput struct {
	Title   *string `json:"title"`
	Heading *string `json:"heading"`
	// Up swaps it with the one before it.
	Up bool `json:"up"`
}

// AnswerInput adds or changes an answer; nil leaves a part alone.
type AnswerInput struct {
	Body *string `json:"body"`
	// Told changes the line of an answer players already read.
	Told *string `json:"told"`
	Up   bool    `json:"up"`
}

// WayInput adds or changes a way in; nil leaves a part alone.
type WayInput struct {
	Page   string  `json:"page"`
	Hint   *string `json:"hint"`
	Rumour *string `json:"rumour"`
}

// UndoInput is the Undo of one mark. Heading is what the players' heading was
// before it, or nil when that press showed players nothing.
type UndoInput struct {
	Heading *string `json:"heading"`
}

// FoundInput marks an answer found, or shows a found one to players.
type FoundInput struct {
	// Page is where they found it; "" for another way.
	Page string `json:"page"`
	// Show gives players Line under Heading.
	Show    bool   `json:"show"`
	Line    string `json:"line"`
	Heading string `json:"heading"`
}
