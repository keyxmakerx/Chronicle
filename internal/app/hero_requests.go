package app

import (
	"context"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/syncapi"
	"github.com/keyxmakerx/chronicle/internal/systems"
)

// syncHeroRequestAdapter implements syncapi.HeroRequestAPIService. The sync
// handler has already checked the caller is the owner or a co-DM, and the
// rules service checks the Director again. The routes are registered before
// that service is built, so it is attached afterwards; until then every call
// reads as not found.
type syncHeroRequestAdapter struct {
	svc systems.ChoiceRuleService
}

var _ syncapi.HeroRequestAPIService = (*syncHeroRequestAdapter)(nil)

func (a *syncHeroRequestAdapter) attach(svc systems.ChoiceRuleService) { a.svc = svc }

func (a *syncHeroRequestAdapter) ready() error {
	if a.svc == nil {
		return apperror.NewNotFound("hero requests are not available")
	}
	return nil
}

func (a *syncHeroRequestAdapter) Waiting(ctx context.Context, campaignID, userID string) (any, int, error) {
	if err := a.ready(); err != nil {
		return nil, 0, err
	}
	list, err := a.svc.WaitingRequests(ctx, campaignID, systems.EntryActor{UserID: userID, IsDirector: true})
	if err != nil {
		return nil, 0, err
	}
	return list, len(list), nil
}

func (a *syncHeroRequestAdapter) Allow(ctx context.Context, campaignID, userID string, requestID int64) (any, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	return a.svc.AllowRequest(ctx, campaignID, systems.EntryActor{UserID: userID, IsDirector: true}, requestID)
}

func (a *syncHeroRequestAdapter) Suggest(ctx context.Context, campaignID, userID string, requestID int64, message string) error {
	if err := a.ready(); err != nil {
		return err
	}
	return a.svc.SuggestAnother(ctx, campaignID, systems.EntryActor{UserID: userID, IsDirector: true}, requestID, message)
}
