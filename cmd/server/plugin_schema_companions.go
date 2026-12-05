package main

import "github.com/keyxmakerx/chronicle/internal/plugins/entities/companionschema"

// entity_companions: companion pages tied to a hero. Its foreign keys point at
// core campaigns and entities.
func init() {
	addPluginSchema(199, companionschema.SchemaSlug, companionschema.MigrationsFS)
}
