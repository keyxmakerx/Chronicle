// Package companionschema holds the migration for the ties between a
// companion page and its hero. It is its own package so the table runs under
// its own slug: a failed migration leaves only companions out (every page
// stays an ordinary page) and the rest of the entities plugin keeps working.
package companionschema

import "embed"

// SchemaSlug names the companion table in the plugin migration bookkeeping and
// the health registry.
const SchemaSlug = "entity_companions"

// MigrationsFS contains the embedded SQL migration files.
//
//go:embed migrations/*.sql
var MigrationsFS embed.FS
