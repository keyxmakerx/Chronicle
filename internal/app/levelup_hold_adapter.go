package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/armory"
	"github.com/keyxmakerx/chronicle/internal/plugins/dmscreen"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/syncapi"
)

// levelUpHoldAdapter serves the level-up hold to the sync API. It resolves who
// the call acts as (the same acting-as rule as the stash calls), loads the hero
// and refuses one from another campaign, and turns the rule's verdict into
// the wire shape. A Director is a campaign owner or a co-DM.
type levelUpHoldAdapter struct {
	actors *armory.StashAPI
	hero   interface {
		GetByID(ctx context.Context, id string) (*entities.Entity, error)
		CheckEntityAccess(ctx context.Context, entityID string, role int, userID string) (*entities.EffectivePermission, error)
	}
	holds *entities.LevelUpHoldService
	// offers says whether a player may start levelling this hero. Nil allows
	// everyone the rule already allows.
	offers levelUpOffers
}

// levelUpOffers answers whether a player, not a Director, may level a hero up.
type levelUpOffers interface {
	MayStart(ctx context.Context, campaignID, entityID string) (bool, error)
}

// levelUpOfferGate allows a player's level-up when the campaign lets players
// level up on their own or the Director has a level-up open for that hero.
type levelUpOfferGate struct {
	settings interface {
		SelfServe(ctx context.Context, campaignID string) (bool, error)
	}
	ups interface {
		LiveForHero(ctx context.Context, campaignID, entityID string) (*dmscreen.LevelUpRecord, error)
	}
}

func (g levelUpOfferGate) MayStart(ctx context.Context, campaignID, entityID string) (bool, error) {
	on, err := g.settings.SelfServe(ctx, campaignID)
	if err != nil {
		return false, err
	}
	if on {
		return true, nil
	}
	rec, err := g.ups.LiveForHero(ctx, campaignID, entityID)
	return rec != nil, err
}

var _ syncapi.LevelUpHoldAPIService = (*levelUpHoldAdapter)(nil)

func (a *levelUpHoldAdapter) load(ctx context.Context, campaignID, keyUserID, actingUserID, entityID string) (*entities.Entity, armory.Actor, error) {
	actor, err := a.actors.ActorFor(ctx, campaignID, keyUserID, actingUserID)
	if err != nil {
		return nil, armory.Actor{}, err
	}
	e, err := a.hero.GetByID(ctx, entityID)
	if err != nil {
		return nil, armory.Actor{}, err
	}
	if e == nil || e.CampaignID != campaignID {
		return nil, armory.Actor{}, apperror.NewNotFound("page")
	}
	// A page this person can't open answers as a missing one.
	if access, err := a.hero.CheckEntityAccess(ctx, entityID, actor.Role, actor.UserID); err != nil {
		return nil, armory.Actor{}, err
	} else if !access.CanView {
		return nil, armory.Actor{}, apperror.NewNotFound("page")
	}
	return e, actor, nil
}

func holdState(l *entities.LevelUpLease, userID string) syncapi.LevelUpHoldState {
	st := syncapi.LevelUpHoldState{TTLSeconds: int(entities.LevelUpLeaseTTL / time.Second)}
	if l == nil {
		return st
	}
	st.Held, st.Side, st.UserID, st.Mine = true, l.Side, l.UserID, l.UserID == userID
	st.ExpiresAt = l.ExpiresAt.UTC().Format(time.RFC3339)
	return st
}

func (a *levelUpHoldAdapter) Status(ctx context.Context, campaignID, keyUserID, actingUserID, entityID string) (syncapi.LevelUpHoldState, error) {
	e, actor, err := a.load(ctx, campaignID, keyUserID, actingUserID, entityID)
	if err != nil {
		return syncapi.LevelUpHoldState{}, err
	}
	cur, err := a.holds.Status(ctx, e)
	if err != nil {
		return syncapi.LevelUpHoldState{}, err
	}
	return holdState(cur, actor.UserID), nil
}

func (a *levelUpHoldAdapter) Hold(ctx context.Context, campaignID, keyUserID, actingUserID, entityID, side string, takeover bool) (syncapi.LevelUpHoldState, error) {
	e, actor, err := a.load(ctx, campaignID, keyUserID, actingUserID, entityID)
	if err != nil {
		return syncapi.LevelUpHoldState{}, err
	}
	if a.offers != nil && !actor.IsOwner() {
		// A player who already holds the hero keeps renewing it even if the
		// switch flips mid-level-up; only a new start needs the Director's say.
		cur, err := a.holds.Status(ctx, e)
		if err != nil {
			return syncapi.LevelUpHoldState{}, err
		}
		if cur == nil || cur.UserID != actor.UserID {
			ok, err := a.offers.MayStart(ctx, campaignID, entityID)
			if err != nil {
				// A blip must not stop a player's level-up; the next call re-checks.
				slog.Warn("level-up permission not read", "campaign", campaignID, "hero", entityID, "error", err)
			} else if !ok {
				return syncapi.LevelUpHoldState{}, apperror.NewForbidden("your Director has not turned on levelling up on your own, and has not opened a level-up for this hero")
			}
		}
	}
	d, err := a.holds.Hold(ctx, e, side, actor.UserID, actor.IsOwner(), takeover)
	if err != nil {
		return syncapi.LevelUpHoldState{}, err
	}
	switch d.Verdict {
	case entities.LeaseRefused:
		if side != entities.LeaseChronicle && side != entities.LeaseFoundry {
			return syncapi.LevelUpHoldState{}, apperror.NewBadRequest("side must be chronicle or foundry")
		}
	case entities.LeaseGranted, entities.LeaseRenewed:
		return holdState(&d.Lease, actor.UserID), nil
	case entities.LeaseHeld:
		return syncapi.LevelUpHoldState{}, apperror.NewConflict("someone else is levelling this hero up")
	}
	return syncapi.LevelUpHoldState{}, apperror.NewForbidden("you cannot level this hero up")
}

func (a *levelUpHoldAdapter) Release(ctx context.Context, campaignID, keyUserID, actingUserID, entityID string) error {
	e, actor, err := a.load(ctx, campaignID, keyUserID, actingUserID, entityID)
	if err != nil {
		return err
	}
	if ok, err := a.holds.Release(ctx, e, actor.UserID, actor.IsOwner()); err != nil {
		return err
	} else if !ok {
		return apperror.NewForbidden("only the one levelling this hero up, or a Director, can end it")
	}
	return nil
}
