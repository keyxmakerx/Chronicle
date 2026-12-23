package main

import "github.com/keyxmakerx/chronicle/internal/plugins/history/historyschema"

// campaign_history: whole-campaign save points and the record of going back.
// Its foreign keys point at core campaigns and at its own tables only.
func init() {
	addPluginSchema(330, historyschema.SchemaSlug, historyschema.MigrationsFS)
}
