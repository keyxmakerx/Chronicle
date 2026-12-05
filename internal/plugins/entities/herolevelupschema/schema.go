// Package herolevelupschema holds the migration for the level-up hold: which
// side (Chronicle or Foundry) is levelling a hero up. It is its own package so
// the table runs under its own slug: a failed migration leaves only the hold
// out (no hero is ever held) and the rest of the entities plugin keeps working.
package herolevelupschema

import "embed"

// SchemaSlug names the level-up hold table in the plugin migration bookkeeping
// and the health registry.
const SchemaSlug = "hero_levelup_lease"

// MigrationsFS contains the embedded SQL migration files.
//
//go:embed migrations/*.sql
var MigrationsFS embed.FS
