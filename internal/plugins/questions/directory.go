package questions

import (
	"context"

	"github.com/keyxmakerx/chronicle/internal/systems"
)

// PageDirectory is owned by this plugin and implemented in internal/app over
// the entities service, so this plugin never imports another one.
type PageDirectory interface {
	// Access answers what the viewer may do with a page, using the page's
	// own rules. A page that is missing or in another campaign comes back
	// with Exists false.
	Access(ctx context.Context, campaignID, entityID string, v Viewer) (PageAccess, error)
}

// PageAccess is one viewer's standing on one page.
type PageAccess struct {
	Exists  bool
	CanView bool
	CanEdit bool
}

// Calendar is the campaign calendar reduced to the one thing a try needs:
// today's in-world date, as a label.
type Calendar interface {
	// Today returns the primary calendar's current date label; ok is false
	// when the campaign has no calendar or the calendar addon is off.
	Today(ctx context.Context, campaignID string) (label string, ok bool, err error)
}

// Hero is a character a try can be made for.
type Hero struct {
	ID   string
	Name string
}

// Heroes lists the characters the viewer may roll for: a player's own
// claimed heroes, every hero for the Director. It is how "a player rolls
// only for a hero they claimed" is decided, so it must never widen a player.
type Heroes interface {
	Heroes(ctx context.Context, campaignID string, v Viewer) ([]Hero, error)
}

// Sheets reads a hero's sheet: a characteristic (ok is false when the field
// holds no number) and the skills it lists.
type Sheets interface {
	Stat(ctx context.Context, campaignID, characterID, key string) (value int, ok bool, err error)
	Skills(ctx context.Context, campaignID, characterID string) (skills []string, ok bool, err error)
}

// Rules reads the crafting rules of the campaign's game system, which carry
// the dice, the characteristics and the test judge.
type Rules interface {
	CraftingRules(ctx context.Context, campaignID string) (systems.CraftingRules, string)
}
