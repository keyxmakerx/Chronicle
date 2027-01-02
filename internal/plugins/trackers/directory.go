package trackers

import (
	"context"
	"time"
)

// EntityDirectory is owned by this plugin and implemented in internal/app
// over the entities service, so trackers never imports another plugin.
type EntityDirectory interface {
	// Access answers what the viewer may do with a page, using the page's own
	// rules. A page that is missing or in another campaign has Exists false.
	Access(ctx context.Context, campaignID, entityID string, v Viewer) (PageAccess, error)
	// Types lists the campaign's page categories, for "on every page of".
	Types(ctx context.Context, campaignID string) ([]TypeRef, error)
	// Names gives the names of the campaign's pages among ids; a page that
	// is missing or trashed is left out.
	Names(ctx context.Context, campaignID string, ids []string) (map[string]string, error)
	// LayoutKeeps says whether a page's layout places the block that shows
	// trackers only where the Directors see it. kindOwner is the kind's
	// owner: a recipe's trackers follow the recipe's own block where the
	// layout has one.
	LayoutKeeps(ctx context.Context, campaignID, entityID, kindOwner string) (bool, error)
}

// PageAccess is one viewer's standing on one page.
type PageAccess struct {
	Exists  bool
	CanView bool
	// TypeID is the page's category, which decides the kinds a page gets
	// without anyone placing them.
	TypeID int
}

// GameClock reads today's in-game date, implemented in internal/app over
// the calendar service. It returns nil, nil when the campaign has no default
// calendar the viewer may see: a log line is still written, just undated.
type GameClock interface {
	Today(ctx context.Context, campaignID string, v Viewer) (*GameDate, error)
}

// MemberDirectory lists the campaign's members, implemented in internal/app
// over the campaigns service. It names the players a Director can choose and
// the people who wrote log lines.
type MemberDirectory interface {
	Members(ctx context.Context, campaignID string) ([]Member, error)
}

// Member is one person in the campaign.
type Member struct {
	UserID string
	Name   string
	// Character is the name of the member's own character page, or "".
	Character string
	// Director is the owner or a co-Director: someone who already sees every
	// tracker and so cannot be chosen as a player.
	Director bool
	// JoinedAt is when the member joined; a player grant made before it is
	// from an earlier stay and no longer counts.
	JoinedAt time.Time
}
