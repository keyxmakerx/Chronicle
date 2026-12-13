package questions

import "embed"

// PluginSlug names this plugin in the registry and the health/migration
// bookkeeping, so a failed migration leaves only the Open question block out.
const PluginSlug = "questions"

// MigrationsFS contains the embedded SQL migration files so the table is
// created from the compiled binary regardless of the working directory.
//
//go:embed migrations/*.sql
var MigrationsFS embed.FS

// StaticAssetsFS holds the block's widget script, served at
// /static/plugins/questions/ and loaded only on pages that show the block.
//
//go:embed static
var StaticAssetsFS embed.FS
