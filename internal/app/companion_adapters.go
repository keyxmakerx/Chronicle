package app

import (
	"context"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// companion_adapters.go keeps companions with their hero on the paths that
// release a hero without going through the entity service: a player leaving
// the campaign and a practice hero's promotion. Both write owner_user_id with
// SQL of their own, so each calls the one idempotent reconcile afterwards.

// companionReconciler is the part of the entity service these paths need.
type companionReconciler interface {
	ReconcileCompanions(ctx context.Context, campaignID string) error
}

// companionLeaveAdapter reconciles after a leaver's characters are released.
// Without a reconciler (companions not wired) it is the plain adapter.
type companionLeaveAdapter struct {
	inner      campaigns.CharacterReleaser
	reconciler companionReconciler
}

var _ campaigns.CharacterReleaser = (*companionLeaveAdapter)(nil)

func (a *companionLeaveAdapter) ReleaseCharacters(ctx context.Context, campaignID, userID string) ([]string, error) {
	names, err := a.inner.ReleaseCharacters(ctx, campaignID, userID)
	if err != nil {
		return names, err
	}
	// The release marks every page the leaver held playable, companions
	// included; the reconcile hands each companion to its hero's (now
	// absent) owner and takes it off the roster again.
	if a.reconciler != nil {
		_ = a.reconciler.ReconcileCompanions(ctx, campaignID)
	}
	return names, nil
}

func (a *companionLeaveAdapter) ClaimedCharacters(ctx context.Context, userID string, campaignIDs []string) (map[string][]string, error) {
	return a.inner.ClaimedCharacters(ctx, userID, campaignIDs)
}

// companionReleaser reconciles after a practice promotion frees the old hero.
type companionReleaser struct {
	inner      entities.HeroReleaser
	reconciler companionReconciler
}

var _ entities.HeroReleaser = (*companionReleaser)(nil)

func (r *companionReleaser) ReleaseOne(ctx context.Context, campaignID, entityID, userID string) (bool, error) {
	released, err := r.inner.ReleaseOne(ctx, campaignID, entityID, userID)
	if err == nil && released && r.reconciler != nil {
		_ = r.reconciler.ReconcileCompanions(ctx, campaignID)
	}
	return released, err
}

// companionLookup names the hero a page is a companion of.
type companionLookup interface {
	CompanionHero(ctx context.Context, entityID string) (heroID string, ok bool, err error)
}

// playerHolds reports whether userID holds e as its player. A companion
// hidden from players after its tie keeps its hero's owner on the row, but
// that owner gets nothing from it until the page is shown again, since the
// tie itself needs a page players can see. A failed lookup counts as a
// companion. src is checked for companionLookup so a reader without
// companions behaves as before.
func playerHolds(ctx context.Context, src any, e *entities.Entity, userID string) bool {
	if e == nil || userID == "" || !e.IsOwnedBy(userID) {
		return false
	}
	if !e.IsPrivate && e.Visibility != entities.VisibilityCustom {
		return true
	}
	c, ok := src.(companionLookup)
	if !ok {
		return true
	}
	_, tied, err := c.CompanionHero(ctx, e.ID)
	return err == nil && !tied
}
