// Package waiting is "Waiting for you": the things in a campaign somebody has
// to fix or answer, each with a button that goes to the fix. A line leaves
// when the thing is done, not when it is read, which is what sets it apart
// from the bell's news. The Directors get one list and each player another,
// built by separate functions from separate types, so nothing of the
// Directors' can reach a player by a missed filter.
package waiting

import "embed"

// PluginSlug names this plugin in the health and migration bookkeeping.
const PluginSlug = "waiting"

// MigrationsFS contains the embedded SQL migration files.
//
//go:embed migrations/*.sql
var MigrationsFS embed.FS
