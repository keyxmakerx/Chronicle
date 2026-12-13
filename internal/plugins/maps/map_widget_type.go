// map_widget_type.go registers "map" with the widget-binding framework: a
// widget_bindings row (widget_type="map") takes precedence over the legacy
// entity.map_id column, while an unbound entity still resolves via
// entity.map_id (the block closure's fallback).
package maps

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/a-h/templ"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/widgetbindings"
)

// WidgetTypeMap is the persisted widget_type discriminator for maps — an
// append-only namespace value; never rename.
const WidgetTypeMap = "map"

// isNotFound reports whether err is (or wraps) a 404 AppError. apperror.SafeCode
// misses wrapped errors (GetMap wraps not-found via %w), so we use errors.As: a
// genuine not-found is sweepable, anything else is transient and must NOT
// trigger a sweep (mirror calendar/timeline).
func isNotFound(err error) bool {
	var ae *apperror.AppError
	return errors.As(err, &ae) && ae.Code == http.StatusNotFound
}

type mapWidgetType struct {
	svc MapService
}

// NewMapWidgetType builds the map WidgetType for registration into the
// widget-binding registry at app startup.
func NewMapWidgetType(svc MapService) widgetbindings.WidgetType {
	return &mapWidgetType{svc: svc}
}

func (w *mapWidgetType) Slug() string { return WidgetTypeMap }

// InstanceExists is the orphan guard + campaign-scope security check: a map
// validates only if it exists AND belongs to the campaign. Genuine not-found →
// (false, nil) so the dead binding is sweepable; any other error → (false, err)
// so a transient DB blip does NOT sweep. A map in this campaign's Trash is an
// error too: its bindings must still be there if it is restored.
func (w *mapWidgetType) InstanceExists(ctx context.Context, campaignID, instanceID string) (bool, error) {
	m, err := w.svc.GetMap(ctx, instanceID)
	if err != nil && !isNotFound(err) {
		return false, err
	}
	if m == nil {
		return false, w.trashedHere(ctx, campaignID, instanceID)
	}
	// SECURITY: cross-campaign maps must not validate.
	return m.CampaignID == campaignID, nil
}

// errMapInTrash keeps the orphan guard from sweeping a trashed map's bindings.
var errMapInTrash = errors.New("map is in the Trash")

// trashedHere reports errMapInTrash when instanceID is in the campaign's
// Trash, and nil when it is truly gone.
func (w *mapWidgetType) trashedHere(ctx context.Context, campaignID, instanceID string) error {
	list, err := w.svc.ListTrashedMaps(ctx, campaignID)
	if err != nil {
		return err
	}
	for _, t := range list {
		if t.ID == instanceID {
			return errMapInTrash
		}
	}
	return nil
}

// DefaultInstance: maps has NO campaign-level default. The per-entity legacy
// fallback (entity.map_id) is handled in the map_editor block closure (which
// has the entities-plugin context), keeping this WidgetType free of any
// entities dependency. Mirrors P2 timeline's "no single default".
func (w *mapWidgetType) DefaultInstance(ctx context.Context, host widgetbindings.HostRef) (string, bool, error) {
	return "", false, nil
}

// ListInstances returns the campaign's maps for the create-or-pick UI.
func (w *mapWidgetType) ListInstances(ctx context.Context, campaignID string, role int) ([]widgetbindings.InstanceRef, error) {
	ms, err := w.svc.ListMaps(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	out := make([]widgetbindings.InstanceRef, 0, len(ms))
	for _, m := range ms {
		out = append(out, widgetbindings.InstanceRef{ID: m.ID, Name: m.Name, Icon: "fa-map-location-dot"})
	}
	return out, nil
}

// CreateInstance makes a barebones (named) map and returns its id — the "create
// new" half of the picker; the user adds the image + markers later in the editor.
func (w *mapWidgetType) CreateInstance(ctx context.Context, campaignID string, input any) (string, error) {
	name := ""
	if ci, ok := input.(widgetbindings.CreateInput); ok {
		name = strings.TrimSpace(ci.Name)
	}
	m, err := w.svc.CreateMap(ctx, CreateMapInput{CampaignID: campaignID, Name: name})
	if err != nil {
		return "", err
	}
	return m.ID, nil
}

// RenderBlock re-renders the map_editor block for an in-place HTMX swap: the
// three render branches (embed / choose / empty) live here so the binding
// handler can re-render after a bind/unbind. The resolved instance is
// rc.Resolution.InstanceID (the binding, or the legacy entity.map_id
// fallback folded in on first render). Wrapped in BlockHost for the stable
// swap target.
//
// The embed is a framed preview, so a bind that swaps INTO the block shows the
// finished picture immediately: it needs no script to run after the swap (the
// click handler is inline, and the live viewer is fetched on click).
func (w *mapWidgetType) RenderBlock(ctx context.Context, rc widgetbindings.BlockRenderContext) templ.Component {
	return widgetbindings.BlockHost(WidgetTypeMap, rc.HostID, w.renderInner(ctx, rc))
}

func (w *mapWidgetType) renderInner(ctx context.Context, rc widgetbindings.BlockRenderContext) templ.Component {
	if rc.CC == nil || rc.CC.Campaign == nil || rc.HostID == "" {
		return templ.NopComponent
	}
	isScribe := rc.Role >= int(campaigns.RoleScribe)
	mapID := rc.Resolution.InstanceID
	if mapID != "" {
		m, err := w.svc.GetMap(ctx, mapID)
		// SECURITY: only render an in-campaign map (cross-campaign / dangling →
		// fall through to the choose/empty branch rather than leak or 500).
		if err == nil && m != nil && m.CampaignID == rc.CC.Campaign.ID {
			// A map not given to this Player reads as no map at all.
			ok, gerr := w.svc.CanSeeMap(ctx, m.CampaignID, m.ID, rc.Role, rc.UserID)
			if gerr != nil {
				slog.Error("map widget RenderBlock: cannot check who may see the map",
					slog.String("map_id", mapID), slog.Any("error", gerr))
				return templ.NopComponent
			}
			if !ok {
				return BlockEntityMapEmpty()
			}
			// No markers: the preview is a picture. The live viewer fetches its own,
			// role-filtered, when it is opened.
			display, _ := w.svc.ResolveDisplay(ctx, m)
			// The preview is a picture, so it gets the viewer's version of it.
			vm, verr := w.svc.ForViewer(ctx, m, rc.Role)
			if verr != nil {
				slog.Error("map widget RenderBlock: cannot prepare the map picture",
					slog.String("map_id", mapID), slog.Any("error", verr))
				return templ.NopComponent
			}
			m = vm
			viewData := MapViewData{
				CampaignID: rc.CC.Campaign.ID, Map: m, IsScribe: isScribe,
				IsOwner: rc.Role >= int(campaigns.RoleOwner), UserID: rc.UserID, Display: display,
				OpenOnArrival: rc.OpenOnArrival,
			}
			return BlockEntityMapEmbed(rc.CC, rc.HostID, viewData, isScribe, rc.Resolution.Source)
		}
		if err != nil {
			slog.Warn("map widget RenderBlock: assigned map not found, falling back",
				slog.String("entity_id", rc.HostID), slog.String("map_id", mapID), slog.Any("error", err))
		}
	}
	// No (valid) map: players get the friendly empty state; Scribe+ get the
	// map picker over the campaign's maps.
	if !isScribe {
		return BlockEntityMapEmpty()
	}
	ms, err := w.svc.ListMaps(ctx, rc.CC.Campaign.ID)
	if err != nil {
		slog.Error("map widget RenderBlock: cannot list maps for the picker",
			slog.String("entity_id", rc.HostID), slog.Any("error", err))
		return templ.NopComponent
	}
	// The thumbnails are the pictures this viewer may see, as on the map list.
	ms, err = w.svc.ForViewerList(ctx, ms, rc.Role)
	if err != nil {
		slog.Error("map widget RenderBlock: cannot prepare the map pictures",
			slog.String("entity_id", rc.HostID), slog.Any("error", err))
		return templ.NopComponent
	}
	return BlockEntityMapChoose(rc.CC, rc.HostID, ms)
}
