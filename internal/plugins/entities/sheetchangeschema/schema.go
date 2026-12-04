// Package sheetchangeschema holds the migration for the sheet changes a
// player made in Foundry that wait for a Director's yes. It is its own
// package so the table runs under its own slug: a failed migration leaves
// only that feature out (such a change is then held back without a request
// on file) and the rest of the entities plugin keeps working.
package sheetchangeschema

import "embed"

// SchemaSlug names the sheet change table in the plugin migration bookkeeping
// and the health registry.
const SchemaSlug = "sheet_changes"

// MigrationsFS contains the embedded SQL migration files.
//
//go:embed migrations/*.sql
var MigrationsFS embed.FS
