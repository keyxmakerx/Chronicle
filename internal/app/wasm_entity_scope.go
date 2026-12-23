package app

import (
	"context"
	"encoding/json"
	"fmt"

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

// wasmPages is what the calls below read pages and their categories through.
type wasmPages interface {
	entities.MentionHider
	GetEntityTypes(ctx context.Context, campaignID string) ([]entities.EntityType, error)
	GetEntityTypeByID(ctx context.Context, id int) (*entities.EntityType, error)
}

// servePagesToCaller turns stored pages into the copies the caller may read,
// in place: the owner and Co-DMs get them whole, anyone else without GM-only
// text, the names of pages they can't open and the fields hidden from them.
func servePagesToCaller(ctx context.Context, svc wasmPages, campaignID string, pages ...*entities.Entity) error {
	role, userID := wasmViewer(ctx)
	if role >= int(campaigns.RoleOwner) || len(pages) == 0 {
		return nil
	}
	types, err := svc.GetEntityTypes(ctx, campaignID)
	if err != nil {
		return err
	}
	entities.ServePages(ctx, svc, campaignID, role, userID, types, pages...)
	return nil
}

// keepFieldsHiddenFromCaller is a whole-map field save as the caller may make
// it: a field they aren't served keeps its stored value.
func keepFieldsHiddenFromCaller(ctx context.Context, svc wasmPages, ent *entities.Entity, incoming map[string]any) (map[string]any, error) {
	role, userID := wasmViewer(ctx)
	if role >= int(campaigns.RoleOwner) {
		return incoming, nil
	}
	et, err := svc.GetEntityTypeByID(ctx, ent.EntityTypeID)
	if err != nil {
		return nil, err
	}
	return entities.KeepRestrictedFields(ent.FieldsData, incoming, entities.RestrictedFieldKeys(ent, et, false, ent.IsOwnedBy(userID))), nil
}

// wasmRelation is what an extension sends to link two pages.
type wasmRelation struct {
	SourceEntityID      string          `json:"source_entity_id"`
	TargetEntityID      string          `json:"target_entity_id"`
	RelationType        string          `json:"relation_type"`
	ReverseRelationType string          `json:"reverse_relation_type"`
	CreatedBy           string          `json:"created_by"`
	Metadata            json.RawMessage `json:"metadata"`
	DmOnly              bool            `json:"dm_only"`
}

// relationForCaller reads a link an extension wants to make and holds it to
// the rules the page itself has: the caller may edit the page it is made from
// and see the other, only the owner or a Co-DM hides one, and it is recorded
// as made by the caller whoever the extension names.
func relationForCaller(ctx context.Context, svc entityAccessByID, campaignID string, input json.RawMessage) (*wasmRelation, error) {
	var req wasmRelation
	if err := json.Unmarshal(input, &req); err != nil {
		return nil, fmt.Errorf("invalid relation input: %w", err)
	}
	if _, err := entityForCaller(ctx, svc, campaignID, req.SourceEntityID, true); err != nil {
		return nil, err
	}
	if _, err := entityForCaller(ctx, svc, campaignID, req.TargetEntityID, false); err != nil {
		return nil, err
	}
	if c, ok := extensions.CallerFrom(ctx); ok {
		if req.DmOnly && !wasmSeesDirectorContent(ctx) {
			return nil, apperror.NewForbidden("only the owner or a co-DM can hide a link from players")
		}
		req.CreatedBy = c.UserID
	}
	return &req, nil
}
