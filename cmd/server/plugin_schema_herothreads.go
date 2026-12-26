package main

import "github.com/keyxmakerx/chronicle/internal/plugins/herothreads"

// herothreads: what each hero still wants, owes or fears. Its foreign keys
// point at core campaigns and entities only.
func init() {
	addPluginSchema(370, herothreads.PluginSlug, herothreads.MigrationsFS)
}
