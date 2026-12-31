package app

// transformations_adapters.go bridges hero layers to the entities service.
// The plugin owns the narrow interface; the adapter lives here so neither
// imports the other.

import (
	"context"

	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/encounters"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/transformations"
	ws "github.com/keyxmakerx/chronicle/internal/websocket"
)

// transformationsPageAdapter implements transformations.PageDirectory with
// the same page rules the encounters and Tests blocks use.
type transformationsPageAdapter struct{ pages *encountersPageAdapter }

func (a *transformationsPageAdapter) Access(ctx context.Context, campaignID, entityID string, v transformations.Viewer) (transformations.PageAccess, error) {
	got, err := a.pages.Access(ctx, campaignID, entityID, encounters.Viewer{UserID: v.UserID, VisibilityRole: v.VisibilityRole})
	return transformations.PageAccess{Exists: got.Exists, CanView: got.CanView, CanEdit: got.CanEdit}, err
}

// transformationsTokenStates implements entities.TokenStates: the layers a
// look may follow are the ones the page's owner is shown when read as a plain
// player, whatever their role, so a layer only the Director sees (or any
// later hidden one) never changes a token. With the add-on off the sheet
// shows no layers, so none counts.
type transformationsTokenStates struct {
	svc    transformations.Service
	addons interface {
		IsEnabledForCampaign(ctx context.Context, campaignID, addonSlug string) (bool, error)
	}
}

func (a *transformationsTokenStates) VisibleTokenStates(ctx context.Context, campaignID, entityID, ownerUserID string) ([]string, error) {
	if a.addons != nil {
		on, err := a.addons.IsEnabledForCampaign(ctx, campaignID, transformations.AddonSlug)
		if err != nil || !on {
			return nil, err
		}
	}
	got, err := a.svc.ListForPage(ctx, campaignID, entityID, transformations.Viewer{UserID: ownerUserID, VisibilityRole: permissions.RolePlayer})
	if err != nil || got == nil {
		// The owner cannot see the page (or it is gone): no state is theirs to see.
		return nil, nil
	}
	out := make([]string, 0, len(got.Layers))
	for i := len(got.Layers) - 1; i >= 0; i-- {
		out = append(out, entities.TokenStateKey(got.Layers[i].Source, got.Layers[i].Name))
	}
	return out, nil
}

// transformationsLayersSyncAdapter serves a page's layers on the Sync API
// through the same service, so the page rules hold there too. Beside them it
// names the look the hero's token follows now, so the module can switch the
// map token; it is worked out on the server, from the states the owner can
// see, and only from token keys the caller may read.
type transformationsLayersSyncAdapter struct {
	svc   transformations.Service
	pages entities.EntityService
}

// syncTokenLook is the look the token shows now, as the module reads it.
type syncTokenLook struct {
	State      string `json:"state"`
	Name       string `json:"name"`
	TokenImage string `json:"tokenImage"`
}

func (a *transformationsLayersSyncAdapter) PageLayers(ctx context.Context, campaignID, entityID, userID string, role int) (any, error) {
	got, err := a.svc.ListForPage(ctx, campaignID, entityID, transformations.Viewer{UserID: userID, VisibilityRole: role})
	if err != nil {
		return nil, err
	}
	out := struct {
		*transformations.PageLayers
		TokenLook *syncTokenLook `json:"tokenLook"`
	}{PageLayers: got}
	if look, ok := a.tokenLook(ctx, entityID, userID, role); ok {
		out.TokenLook = &syncTokenLook{State: look.State, Name: look.Name, TokenImage: look.TokenImage}
	}
	return out, nil
}

func (a *transformationsLayersSyncAdapter) tokenLook(ctx context.Context, entityID, userID string, role int) (entities.TokenLook, bool) {
	r, ok := a.pages.(interface {
		ActiveTokenLookFor(context.Context, *entities.Entity, map[string]any) (entities.TokenLook, bool)
	})
	if !ok {
		return entities.TokenLook{}, false
	}
	e, err := a.pages.GetByID(ctx, entityID)
	if err != nil || e == nil {
		return entities.TokenLook{}, false
	}
	fields := e.FieldsData
	if role < int(permissions.RoleOwner) {
		et, err := a.pages.GetEntityTypeByID(ctx, e.EntityTypeID)
		if err != nil || et == nil {
			return entities.TokenLook{}, false
		}
		fields = entities.FilterRestrictedFields(fields, entities.KeptPartsOf(ctx, a.pages, e).FieldRules(e, et.Fields, userID), false, e.IsOwnedBy(userID))
	}
	return r.ActiveTokenLookFor(ctx, e, fields)
}

// transformationsLayersPublisher tells the GM side over the WebSocket that a
// page's layers changed. RequiresDM keeps it to the owner-keyed Foundry
// module and DM-team browsers; the message names the page only.
type transformationsLayersPublisher struct{ bus ws.EventBus }

func (p *transformationsLayersPublisher) LayersChanged(campaignID, entityID string) {
	msg := ws.NewMessage(ws.MsgHeroLayersChanged, campaignID, entityID, nil)
	msg.RequiresDM = true
	p.bus.Publish(msg)
}
