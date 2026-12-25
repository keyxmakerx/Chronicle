package herothreads

import (
	"context"
	"time"
)

// QuietAfter is how many nights without a thread coming up make it worth a
// nudge.
const QuietAfter = 3

// Limits. MaxBody matches the column.
const (
	MaxBody = 200
	// MaxThreads bounds one hero's threads, settled ones included.
	MaxThreads = 30
	MaxFollows = 10
	// MaxBodyBytes bounds a request body.
	MaxBodyBytes = 16 << 10
)

// Viewer is who is asking. A Director is the owner or a co-Director; anyone
// else may reach only the threads of a hero that is theirs.
type Viewer struct {
	UserID   string
	Role     int
	Director bool
}

// Thread is one thing a hero still wants, owes or fears, as stored. Dates are
// YYYY-MM-DD, "" for none. Everything from WrittenOn down is the Directors'.
type Thread struct {
	ID      int64
	HeroID  string
	Body    string
	AboutID string
	Settled bool

	WrittenOn string
	// CameUpOn is the day a Director last said it came up.
	CameUpOn string
	// PlanSession and PlanDate name the night it is planned for.
	PlanSession string
	PlanDate    string
	// Follows are pages that count as it coming up, besides the one it is about.
	Follows []string
}

// Hero is the page the threads belong to.
type Hero struct {
	ID string
	// PlayerID is who claimed it; "" while nobody has.
	PlayerID   string
	PlayerName string
	// Playable is a hero a player may claim.
	Playable bool
}

// Page is a page the reader may pick.
type Page struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// Pages is implemented in internal/app over the entities service.
type Pages interface {
	// Hero is the live campaign page with that id; ok is false without one.
	Hero(ctx context.Context, campaignID, id string) (h Hero, ok bool, err error)
	// Openable names the live campaign pages among ids this viewer may open.
	Openable(ctx context.Context, campaignID string, ids []string, v Viewer) (map[string]string, error)
	// Find lists pages this viewer may open, by name.
	Find(ctx context.Context, campaignID, query string, v Viewer) ([]Page, error)
}

// PlayedNight is a night marked played. Missed holds the members who had said
// they couldn't come.
type PlayedNight struct {
	Date   string
	Missed map[string]bool
}

// PlannedNight is a night still planned.
type PlannedNight struct {
	SessionID string
	Date      string
	// OneOff nights keep their session when they move to another day.
	OneOff bool
	// Next marks the soonest one that has not started.
	Next bool
}

// Nights is implemented in internal/app over the game nights.
type Nights interface {
	Played(ctx context.Context, campaignID string) ([]PlayedNight, error)
	// Planned lists the nights not yet marked played, earliest first. It
	// reaches back a few weeks, for a night nobody has marked yet.
	Planned(ctx context.Context, campaignID string, now time.Time) ([]PlannedNight, error)
	// LastSeen gives the day the party was last recorded seeing each page.
	LastSeen(ctx context.Context, campaignID string, ids []string) (map[string]string, error)
}

// Switch says whether the campaign has the add-on on.
type Switch interface {
	On(ctx context.Context, campaignID string) (bool, error)
}

// ThreadInput adds or changes a thread; nil leaves a part alone.
type ThreadInput struct {
	Body *string `json:"body"`
	// About is a page id; "" takes it off.
	About *string `json:"about"`
}

// PlanInput names the night on the button, so a night that changed meanwhile
// is noticed. An empty one takes the plan back.
type PlanInput struct {
	Session string `json:"session"`
	Date    string `json:"date"`
}
