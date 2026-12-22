package extensions

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/keyxmakerx/chronicle/internal/changesource"
)

// HookDispatcher fires events to WASM plugins that have registered for them.
// Hooks are dispatched asynchronously in a fire-and-forget manner — plugin
// failures do not affect the originating operation.
type HookDispatcher struct {
	manager   *PluginManager
	campaigns CampaignExtensionLister
}

// CampaignExtensionLister says which extensions a campaign has switched on.
// ExtensionService satisfies it.
type CampaignExtensionLister interface {
	ListForCampaign(ctx context.Context, campaignID string) ([]CampaignExtension, error)
}

// NewHookDispatcher creates a hook dispatcher backed by the plugin manager.
// campaigns decides which plugins hear a campaign's events; with none wired
// no event is delivered.
func NewHookDispatcher(manager *PluginManager, campaigns CampaignExtensionLister) *HookDispatcher {
	return &HookDispatcher{manager: manager, campaigns: campaigns}
}

// enabledExtensions is the ids of the extensions switched on for a campaign.
func enabledExtensions(ctx context.Context, lister CampaignExtensionLister, campaignID string) (map[string]bool, error) {
	exts, err := lister.ListForCampaign(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	enabled := make(map[string]bool, len(exts))
	for _, ext := range exts {
		if ext.Enabled {
			enabled[ext.ExtID] = true
		}
	}
	return enabled, nil
}

// targetsFor is the loaded plugins that listen for the event and whose
// extension is switched on for the event's campaign. A plugin enabled in one
// campaign must never be handed another campaign's changes, and a failed
// lookup delivers nothing rather than everything.
func (d *HookDispatcher) targetsFor(ctx context.Context, event HookEvent) []pluginHookTarget {
	if d.campaigns == nil {
		return nil
	}
	enabled, err := enabledExtensions(ctx, d.campaigns, event.CampaignID)
	if err != nil {
		slog.Warn("hook not delivered: could not read the campaign's extensions",
			slog.String("type", event.Type),
			slog.String("campaign_id", event.CampaignID),
			slog.Any("error", err),
		)
		return nil
	}
	return d.manager.PluginsForHook(event.Type, enabled)
}

// Dispatch sends a hook event to all loaded WASM plugins that listen for it.
// The dispatch runs each plugin call in a goroutine so the caller is not blocked.
// Errors are logged but never returned — hooks are best-effort.
//
// A write a plugin made itself is not announced (see announced).
func (d *HookDispatcher) Dispatch(ctx context.Context, event HookEvent) {
	if !announced(ctx) {
		return
	}
	targets := d.targetsFor(ctx, event)
	if len(targets) == 0 {
		return
	}

	// Serialize the event payload.
	eventJSON, err := json.Marshal(event)
	if err != nil {
		slog.Warn("failed to serialize hook event",
			slog.String("type", event.Type),
			slog.Any("error", err),
		)
		return
	}

	slog.Debug("dispatching hook event",
		slog.String("type", event.Type),
		slog.Int("targets", len(targets)),
	)

	for _, target := range targets {
		go func(extID, slug string) {
			// Create a fresh context with timeout for the hook call.
			hookCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()

			// Set campaign context for host functions.
			hookCtx = WithCampaignID(hookCtx, event.CampaignID)
			hookCtx = WithExtensionID(hookCtx, extID)
			d.manager.hostEnv.SetCallContext(extID, slug, event.CampaignID)
			defer d.manager.hostEnv.ClearCallContext(extID, slug)

			// Call the plugin's "on_hook" function with the event data.
			resp, err := d.manager.Call(hookCtx, extID, slug, "on_hook", json.RawMessage(eventJSON))
			if err != nil {
				slog.Warn("hook dispatch failed",
					slog.String("ext_id", extID),
					slog.String("slug", slug),
					slog.String("hook", event.Type),
					slog.Any("error", err),
				)
				return
			}

			if resp != nil && resp.Error != "" {
				slog.Warn("hook handler returned error",
					slog.String("ext_id", extID),
					slog.String("slug", slug),
					slog.String("hook", event.Type),
					slog.String("error", resp.Error),
				)
			}

			// Log any plugin output.
			if resp != nil && len(resp.Logs) > 0 {
				for _, logMsg := range resp.Logs {
					slog.Info("WASM hook log",
						slog.String("ext_id", extID),
						slog.String("slug", slug),
						slog.String("hook", event.Type),
						slog.String("message", logMsg),
					)
				}
			}
		}(target.extID, target.slug)
	}
}

// announced reports whether a write on ctx should reach plugins. A plugin's
// own writes do not: one that updates a page on entity.updated would
// otherwise hear its own write and loop forever.
func announced(ctx context.Context) bool {
	src, ok := changesource.From(ctx)
	return !ok || src.Kind != changesource.KindExtension
}

// DispatchEntityCreated fires the entity.created hook.
func (d *HookDispatcher) DispatchEntityCreated(ctx context.Context, campaignID string, payload json.RawMessage) {
	d.Dispatch(ctx, HookEvent{
		Type:       HookEntityCreated,
		CampaignID: campaignID,
		Payload:    payload,
		Timestamp:  time.Now().UTC(),
	})
}

// DispatchEntityUpdated fires the entity.updated hook.
func (d *HookDispatcher) DispatchEntityUpdated(ctx context.Context, campaignID string, payload json.RawMessage) {
	d.Dispatch(ctx, HookEvent{
		Type:       HookEntityUpdated,
		CampaignID: campaignID,
		Payload:    payload,
		Timestamp:  time.Now().UTC(),
	})
}

// DispatchEntityDeleted fires the entity.deleted hook.
func (d *HookDispatcher) DispatchEntityDeleted(ctx context.Context, campaignID string, payload json.RawMessage) {
	d.Dispatch(ctx, HookEvent{
		Type:       HookEntityDeleted,
		CampaignID: campaignID,
		Payload:    payload,
		Timestamp:  time.Now().UTC(),
	})
}

// DispatchCalendarEventCreated fires the calendar.event_created hook.
func (d *HookDispatcher) DispatchCalendarEventCreated(ctx context.Context, campaignID string, payload json.RawMessage) {
	d.Dispatch(ctx, HookEvent{
		Type:       HookCalendarEventCreated,
		CampaignID: campaignID,
		Payload:    payload,
		Timestamp:  time.Now().UTC(),
	})
}

// DispatchCalendarEventUpdated fires the calendar.event_updated hook.
func (d *HookDispatcher) DispatchCalendarEventUpdated(ctx context.Context, campaignID string, payload json.RawMessage) {
	d.Dispatch(ctx, HookEvent{
		Type:       HookCalendarEventUpdated,
		CampaignID: campaignID,
		Payload:    payload,
		Timestamp:  time.Now().UTC(),
	})
}

// DispatchCalendarEventDeleted fires the calendar.event_deleted hook.
func (d *HookDispatcher) DispatchCalendarEventDeleted(ctx context.Context, campaignID string, payload json.RawMessage) {
	d.Dispatch(ctx, HookEvent{
		Type:       HookCalendarEventDeleted,
		CampaignID: campaignID,
		Payload:    payload,
		Timestamp:  time.Now().UTC(),
	})
}

// DispatchTagAdded fires the tag.added hook.
func (d *HookDispatcher) DispatchTagAdded(ctx context.Context, campaignID string, payload json.RawMessage) {
	d.Dispatch(ctx, HookEvent{
		Type:       HookTagAdded,
		CampaignID: campaignID,
		Payload:    payload,
		Timestamp:  time.Now().UTC(),
	})
}

// DispatchTagRemoved fires the tag.removed hook.
func (d *HookDispatcher) DispatchTagRemoved(ctx context.Context, campaignID string, payload json.RawMessage) {
	d.Dispatch(ctx, HookEvent{
		Type:       HookTagRemoved,
		CampaignID: campaignID,
		Payload:    payload,
		Timestamp:  time.Now().UTC(),
	})
}

// DispatchCampaignDeleted fires the campaign.deleted hook so WASM plugins
// can clean up in-memory caches or other campaign-scoped state.
func (d *HookDispatcher) DispatchCampaignDeleted(ctx context.Context, campaignID string) {
	d.Dispatch(ctx, HookEvent{
		Type:       HookCampaignDeleted,
		CampaignID: campaignID,
		Payload:    json.RawMessage(`{}`),
		Timestamp:  time.Now().UTC(),
	})
}
