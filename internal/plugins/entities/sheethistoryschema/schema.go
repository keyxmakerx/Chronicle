// Package sheethistoryschema holds the migrations for a sheet's history:
// every change to a page's field values, so a change nobody wanted can be
// undone. It is its own package so the tables run under their own slug: a
// failed migration leaves only the history out and the rest of the entities
// plugin keeps working.
package sheethistoryschema

import "embed"

// SchemaSlug names the sheet history tables in the plugin migration
// bookkeeping and the health registry.
const SchemaSlug = "sheet_history"

// MigrationsFS contains the embedded SQL migration files.
//
//go:embed migrations/*.sql
var MigrationsFS embed.FS
