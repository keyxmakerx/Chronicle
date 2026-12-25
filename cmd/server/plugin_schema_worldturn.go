package main

import "github.com/keyxmakerx/chronicle/internal/plugins/worldturn"

// worldturn: factions, their planned moves, the turns and the news players
// read. Its foreign keys point at core campaigns and entities only.
func init() {
	addPluginSchema(340, worldturn.PluginSlug, worldturn.MigrationsFS)
}
