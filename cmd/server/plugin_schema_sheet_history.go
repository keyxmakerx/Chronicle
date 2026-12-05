package main

import "github.com/keyxmakerx/chronicle/internal/plugins/entities/sheethistoryschema"

// sheet_history: every change to a page's field values, so one can be undone.
// Its foreign keys point at core campaigns and entities only.
func init() {
	addPluginSchema(199, sheethistoryschema.SchemaSlug, sheethistoryschema.MigrationsFS)
}
