// Package calendar - calendar.go holds the plugin's identity: its embedded
// migrations, its addon slug and its widget type names. Applied migrations and
// saved widget bindings point at these, so they never change.
package calendar

import "embed"

// MigrationsFS contains the embedded SQL migration files for the calendar
// plugin, registered by cmd/server/plugin_schemas.go with the startup
// migration runner.
//
//go:embed migrations/*.sql
var MigrationsFS embed.FS

// PluginSlug is the addon slug the calendar plugin gates on.
//
// calendar/routes.go's own RegisterRoutes gates directly on it via
// addons.RequireAddon. The entity_calendar/entity_worldstate/skybox/
// upcoming_events dashboard blocks (internal/app/routes.go) do not call
// RequireAddon themselves — they register with entities.BlockRegistry,
// passing this slug as their BlockMeta.Addon, and BlockRegistry.Render is
// what checks it before rendering each block.
const PluginSlug = "calendar"

// WidgetTypeCalendar and WidgetTypeWorldstate are the widgetbindings widget
// types a GM's saved entity bindings point at. calendarWidgetType and
// worldstateWidgetType (calendar_widget_type.go) implement
// widgetbindings.WidgetType for them; internal/app/routes.go registers both.
const (
	WidgetTypeCalendar   = "calendar"
	WidgetTypeWorldstate = "worldstate"
)
