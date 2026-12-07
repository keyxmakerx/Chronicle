package entities

import "context"

// CompanionLookup names the hero a page is a companion of.
type CompanionLookup interface {
	CompanionHero(ctx context.Context, entityID string) (heroID string, ok bool, err error)
}

// PlayerHolds reports whether userID holds e as its player. A companion
// hidden from players after its tie keeps its hero's owner on the row, but
// that owner gets nothing from it until the page is shown again, since the
// tie itself needs a page players can see. A failed lookup counts as a
// companion. src is checked for CompanionLookup so a reader without
// companions behaves as before; Directors are the caller's own check.
func PlayerHolds(ctx context.Context, src any, e *Entity, userID string) bool {
	if e == nil || userID == "" || !e.IsOwnedBy(userID) {
		return false
	}
	if !e.IsPrivate && e.Visibility != VisibilityCustom {
		return true
	}
	c, ok := src.(CompanionLookup)
	if !ok || c == nil {
		return true
	}
	_, tied, err := c.CompanionHero(ctx, e.ID)
	return err == nil && !tied
}

var _ CompanionLookup = (EntityService)(nil)
