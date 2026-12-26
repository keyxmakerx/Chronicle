package main

import "github.com/keyxmakerx/chronicle/internal/plugins/mysteries"

// mysteries: what the party must work out, the pages that give each answer
// away and the lines shown to players. Its foreign keys point at core campaigns
// and entities only.
func init() {
	addPluginSchema(360, mysteries.PluginSlug, mysteries.MigrationsFS)
}
