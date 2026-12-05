package app

import (
	"context"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/extensions"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// entityByID is the one entity-service method entityInCampaign needs.
type entityByID interface {
	GetByID(ctx context.Context, id string) (*entities.Entity, error)
}

// entityInCampaign loads an entity and answers not-found unless it belongs to
// campaignID. Extension host functions take entity ids from the extension, so
// each one is bound to the campaign the extension was called for.
func entityInCampaign(ctx context.Context, svc entityByID, campaignID, entityID string) (*entities.Entity, error) {
	ent, err := svc.GetByID(ctx, entityID)
	if err != nil {
		return nil, err
	}
	if campaignID == "" || ent.CampaignID != campaignID {
		return nil, apperror.NewNotFound("entity not found")
	}
	return ent, nil
}

// entityAccessByID adds the per-viewer visibility check to entityByID.
type entityAccessByID interface {
	entityByID
	CheckEntityAccess(ctx context.Context, entityID string, role int, userID string) (*entities.EffectivePermission, error)
}

// wasmViewer is who an extension host call acts for. A member's call carries
// their promoted visibility role, so a Scribe's call never runs as the owner;
// a call with no caller is the server's own (a hook it fires) and keeps the
// campaign's full authority.
func wasmViewer(ctx context.Context) (role int, userID string) {
	if c, ok := extensions.CallerFrom(ctx); ok {
		return c.VisibilityRole, c.UserID
	}
	return int(campaigns.RoleOwner), ""
}

// wasmSeesDirectorContent reports whether the call may read Director-only
// content (hidden tags, for one).
func wasmSeesDirectorContent(ctx context.Context) bool {
	role, _ := wasmViewer(ctx)
	return role >= int(campaigns.RoleOwner)
}

// entityForCaller is entityInCampaign plus the caller's own right to the page:
// one they cannot see reads as missing, and a write also needs edit rights.
func entityForCaller(ctx context.Context, svc entityAccessByID, campaignID, entityID string, write bool) (*entities.Entity, error) {
	ent, err := entityInCampaign(ctx, svc, campaignID, entityID)
	if err != nil {
		return nil, err
	}
	role, userID := wasmViewer(ctx)
	access, err := svc.CheckEntityAccess(ctx, ent.ID, role, userID)
	if err != nil || !access.CanView {
		return nil, apperror.NewNotFound("entity not found")
	}
	if write && !access.CanEdit {
		return nil, apperror.NewForbidden("you cannot change this page")
	}
	return ent, nil
}
