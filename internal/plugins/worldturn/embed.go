// Package worldturn lets the world act when time passes. The Director lists
// factions, each with a goal, a clock on its page and its next moves. Pressing
// Next day, or marking a game night played, offers one turn: a step for each
// faction to keep or skip. Players read only the news lines the Director wrote
// for them; everything else here is the Director's.
package worldturn

import "embed"

// PluginSlug names this plugin in the registry and the health/migration
// bookkeeping.
const PluginSlug = "worldturn"

// AddonSlug is the campaign switch. It is off until the owner turns it on.
const AddonSlug = "world-turn"

// MigrationsFS contains the embedded SQL migration files.
//
//go:embed migrations/*.sql
var MigrationsFS embed.FS

// StaticAssetsFS holds the card's script and styles, served at
// /static/plugins/worldturn/.
//
//go:embed static
var StaticAssetsFS embed.FS
