package main

import "github.com/keyxmakerx/chronicle/internal/plugins/waiting"

// waiting: who was told about what waits for them. Its foreign keys point at
// core campaigns and users only.
func init() {
	addPluginSchema(380, waiting.PluginSlug, waiting.MigrationsFS)
}
