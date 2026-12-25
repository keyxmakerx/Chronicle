package main

import "github.com/keyxmakerx/chronicle/internal/plugins/tablelimits"

// tablelimits: what members asked to keep out of the game, and the pause.
func init() {
	addPluginSchema(340, tablelimits.PluginSlug, tablelimits.MigrationsFS)
}
