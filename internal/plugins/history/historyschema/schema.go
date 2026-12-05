// Package historyschema holds the migrations for campaign save points: whole
// copies of a campaign that the Director team can go back to. It is its own
// package so the tables run under their own slug: a failed migration leaves
// only save points out and the rest of Chronicle keeps working.
package historyschema

import "embed"

// SchemaSlug names the save point tables in the plugin migration bookkeeping
// and the health registry.
const SchemaSlug = "campaign_history"

// MigrationsFS contains the embedded SQL migration files.
//
//go:embed migrations/*.sql
var MigrationsFS embed.FS
