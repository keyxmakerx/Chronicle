package tablelimits

import "embed"

// PluginSlug names this plugin in the registry and the migration bookkeeping,
// so a failed migration leaves out only the limits page and the pause.
const PluginSlug = "tablelimits"

// MigrationsFS contains the embedded SQL migration files.
//
//go:embed migrations/*.sql
var MigrationsFS embed.FS

// StaticAssetsFS holds the limits page's script, served at
// /static/plugins/tablelimits/.
//
//go:embed static
var StaticAssetsFS embed.FS
