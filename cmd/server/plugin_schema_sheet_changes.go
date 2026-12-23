package main

import "github.com/keyxmakerx/chronicle/internal/plugins/entities/sheetchangeschema"

// sheet_changes: numbers a player changed in Foundry that wait for a
// Director. Its foreign keys point at core campaigns and entities only.
func init() {
	addPluginSchema(197, sheetchangeschema.SchemaSlug, sheetchangeschema.MigrationsFS)
}
