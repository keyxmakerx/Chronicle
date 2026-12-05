package main

import "github.com/keyxmakerx/chronicle/internal/plugins/entities/herolevelupschema"

// hero_levelup_lease: the level-up hold. Its foreign keys point at core
// campaigns and entities.
func init() {
	addPluginSchema(198, herolevelupschema.SchemaSlug, herolevelupschema.MigrationsFS)
}
