// Package herothreads keeps what each hero still wants, owes or fears, in the
// player's own words, and tells the Director which of them the story has left
// alone for too long. The player reads and writes their own hero's threads and
// is never told that one went quiet, what is planned or which other pages the
// Director follows for it.
package herothreads

import "embed"

// PluginSlug names this plugin in the registry and the health/migration
// bookkeeping.
const PluginSlug = "herothreads"

// AddonSlug is the campaign switch. It is off until the owner turns it on.
const AddonSlug = "hero-threads"

// PageBlockType is the block on a hero's page.
const PageBlockType = "story_threads"

// MigrationsFS contains the embedded SQL migration files.
//
//go:embed migrations/*.sql
var MigrationsFS embed.FS

// StaticAssetsFS holds the script and styles, served at
// /static/plugins/herothreads/.
//
//go:embed static
var StaticAssetsFS embed.FS
