// Package mysteries keeps track of what the party must work out. The Director
// writes a mystery, its answers and the pages that can give each answer away,
// and is warned while preparing when one missed clue could stall the night.
// Players read only the lines the Director shows them for answers they found.
package mysteries

import "embed"

// PluginSlug names this plugin in the registry and the health/migration
// bookkeeping.
const PluginSlug = "mysteries"

// AddonSlug is the campaign switch. It is off until the owner turns it on.
const AddonSlug = "mysteries"

// PageBlockType is the Director-only page block that lists what a page gives
// away.
const PageBlockType = "gives_away"

// MigrationsFS contains the embedded SQL migration files.
//
//go:embed migrations/*.sql
var MigrationsFS embed.FS

// StaticAssetsFS holds the script and styles, served at
// /static/plugins/mysteries/.
//
//go:embed static
var StaticAssetsFS embed.FS
