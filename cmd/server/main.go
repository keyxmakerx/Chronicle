// Package main is the entry point for the Chronicle server. It loads
// configuration, establishes database connections, wires together all
// plugins/systems/widgets, and starts the HTTP server.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/keyxmakerx/chronicle/internal/app"
	"github.com/keyxmakerx/chronicle/internal/config"
	"github.com/keyxmakerx/chronicle/internal/database"
	"github.com/keyxmakerx/chronicle/internal/maintenance"
	"github.com/keyxmakerx/chronicle/internal/plugins/foundry_vtt"
	"github.com/keyxmakerx/chronicle/internal/systems"
)

func main() {
	// --- Load Configuration ---
	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load config", slog.Any("error", err))
		os.Exit(1)
	}

	// Configure structured logging based on environment.
	setupLogging(cfg)

	slog.Info("starting Chronicle",
		slog.String("env", cfg.Env),
		slog.Int("port", cfg.Port),
	)

	// --- Connect to MariaDB ---
	db, err := database.NewMariaDB(cfg.Database)
	if err != nil {
		slog.Error("failed to connect to MariaDB", slog.Any("error", err))
		os.Exit(1)
	}
	defer db.Close()
	slog.Info("connected to MariaDB")

	// --- Run Database Migrations ---
	// Auto-apply pending migrations on startup so no manual migrate step is
	// needed after deployment. MigrateWithBackup backs up only when a
	// migration is actually pending, and tolerates a database AHEAD of this
	// build (rollback, or an applied-but-missing migration) by logging and
	// starting anyway instead of crash-looping. BACKUP_REQUIRED=1 makes a
	// backup failure on the pending path abort the boot. See ADR-037 and ADR-045.
	backupCfg, backupRequired := bootBackupConfig(cfg)

	// A restore marker means the last run stopped in the middle of replacing
	// the database. Chronicle then starts closed (the app reads the same
	// marker), and a schema that cannot migrate or pass its checks must not
	// crash-loop the process: the admin needs the page that explains it.
	restoreMarker := maintenance.MarkerExists(filepath.Join(cfg.BackupDir, maintenance.MarkerName))
	if restoreMarker {
		slog.Warn("a restore was in progress when Chronicle last stopped; starting in maintenance")
	}
	coreBackedUp, err := database.MigrateWithBackup(db, cfg.Database.DSN(), "db/migrations", backupCfg)
	if err != nil {
		if !restoreMarker {
			fatalBoot("failed to run migrations", err)
		}
		slog.Error("migrations failed while a restore marker is present; continuing in maintenance", slog.Any("error", err))
	}

	// --- Startup Health Checks ---
	// Validates migration version, schema columns, DB health, and security;
	// refuses to start if any fatal check fails. Config is shared with the
	// admin Database > Health tab via app.StartupHealthCheckConfig so the two
	// surfaces never disagree.
	if err := database.RunStartupHealthChecks(db, app.StartupHealthCheckConfig(cfg)); err != nil {
		if !restoreMarker {
			fatalBoot("startup health checks failed", err)
		}
		slog.Error("startup health checks failed while a restore marker is present; continuing in maintenance", slog.Any("error", err))
	}

	// --- Run Plugin Migrations ---
	// Each plugin runs its own schema migrations independently; failures
	// disable the plugin instead of crashing the app. Migrations are embedded
	// via embed.FS so they work in any environment.
	//
	// Run foundry_vtt's pre-migration check before the migration loop: it
	// refuses to start the server if the (deprecated) foundry_module_versions
	// table has rows, since a manual upload could otherwise be silently
	// dropped by the migration. Idempotent; a no-op once the migration applied.
	if err := foundry_vtt.PreMigrationCheck(context.Background(), db); err != nil {
		slog.Error("foundry_vtt pre-migration check failed", slog.Any("error", err))
		os.Exit(1)
	}
	// The check above only guards the UPGRADE path. On a fresh database,
	// migration 001's RENAME of foundry_module_campaign_tokens has no source
	// table (its plugin was deleted), so it fails on its first statement. The
	// reconciler records 001 as applied wherever it can never succeed, so the
	// runner reaches migration 002's idempotent DDL. A failure here is fatal:
	// it means the schema state cannot even be read, so the migration
	// decision would be a guess.
	if err := foundry_vtt.ReconcileConsolidationState(context.Background(), db); err != nil {
		slog.Error("foundry_vtt consolidation reconcile failed", slog.Any("error", err))
		os.Exit(1)
	}
	pluginHealth := database.NewPluginHealthRegistry()
	pluginSchemas := registeredPlugins()

	// Pre-PLUGIN-migration backup. MigrateWithBackup above guards only CORE
	// migrations, so a release with destructive plugin migrations and no core
	// ones would otherwise ship with no automatic backup. Detect pending
	// plugin migrations the same way the runner will, and back up under the
	// same BACKUP_REQUIRED semantics as the core gate. Skipped when the core
	// path already captured a snapshot this boot.
	pendingPlugins, pendErr := database.PendingPluginMigrations(db, pluginSchemas)
	if pendErr != nil {
		// If the tracking state cannot be read, the safe assumption is that
		// something is pending: fail toward taking a backup, never away.
		slog.Warn("could not determine pending plugin migrations; assuming some are pending",
			slog.Any("error", pendErr))
		pendingPlugins = []string{"(undetermined)"}
	}
	if len(pendingPlugins) > 0 && !coreBackedUp {
		slog.Info("pending plugin migration(s) detected — backing up before applying",
			slog.String("plugins", strings.Join(pendingPlugins, ", ")))
		if backupErr := database.PreMigrationBackup(db, backupCfg); backupErr != nil {
			if backupRequired {
				fatalBoot("pre-plugin-migration backup failed and BACKUP_REQUIRED=1; refusing to apply plugin migrations", backupErr)
			}
			slog.Warn("pre-plugin-migration backup failed (non-fatal in default mode); plugin migrations will still apply",
				slog.Any("error", backupErr))
		}
	}

	pluginResults := database.RunPluginMigrations(db, pluginSchemas)
	for _, r := range pluginResults {
		pluginHealth.Register(r.Slug, r.Healthy, r.Error, r.Version, r.LatestVersion)
	}
	if degraded := pluginHealth.DegradedPlugins(); len(degraded) > 0 {
		slog.Warn("some plugins are degraded — features disabled",
			slog.Any("plugins", degraded),
		)
	}

	// Repair any stored icon name that fails the shared icon check. Runs after
	// every migration so all icon tables exist, and before serving so no page
	// is built from an old bad value. Idempotent; a failure is logged and
	// boot continues, since every page also escapes icons.
	if n, err := database.ReconcileIconColumns(context.Background(), db, app.IconColumns()); err != nil {
		slog.Error("icon reconcile failed", slog.Any("error", err), slog.Int("rows_fixed", n))
	} else if n > 0 {
		slog.Info("icon reconcile: repaired stored icons", slog.Int("rows", n))
	}

	// Remove GM-only parts from text every reader is served as stored (event
	// and timeline descriptions, recaps) that was saved before those writes
	// stripped them. Same placement and failure rule as the icon reconcile.
	if n, err := database.ReconcilePublicTextColumns(context.Background(), db, app.PublicTextColumns()); err != nil {
		slog.Error("public text reconcile failed", slog.Any("error", err), slog.Int("rows_fixed", n))
	} else if n > 0 {
		slog.Info("public text reconcile: removed GM-only parts", slog.Int("rows", n))
	}
	// Apply the write path's HTML policy to campaign entry item texts saved
	// before it covered them. Same placement and failure rule.
	if n, err := systems.ReconcileEntryItemTexts(context.Background(), db); err != nil {
		slog.Error("entry item text reconcile failed", slog.Any("error", err), slog.Int("rows_fixed", n))
	} else if n > 0 {
		slog.Info("entry item text reconcile: cleaned stored item texts", slog.Int("rows", n))
	}

	// --- Connect to Redis ---
	rdb, err := database.NewRedis(cfg.Redis)
	if err != nil {
		slog.Error("failed to connect to Redis", slog.Any("error", err))
		os.Exit(1)
	}
	defer func() { _ = rdb.Close() }()
	slog.Info("connected to Redis")

	// --- Initialize Game Systems ---
	// Discover and load system manifests + data from internal/systems/.
	if err := systems.Init("internal/systems"); err != nil {
		slog.Warn("system initialization failed", slog.Any("error", err))
	}
	// Package-installed systems load in RegisterRoutes, from the package
	// catalog: only what it records as installed is served.

	// --- Create Application ---
	application, err := app.New(cfg, db, rdb, pluginHealth, pluginSchemas)
	if err != nil {
		slog.Error("failed to create application", slog.Any("error", err))
		os.Exit(1)
	}

	// The admin restore page migrates the restored database with the same
	// steps as this boot.
	application.PostRestoreSchema = postRestoreSchema(cfg, db, pluginHealth, pluginSchemas)

	// Register all routes (public, plugin, system, widget, API).
	application.RegisterRoutes()

	// --- Graceful Shutdown ---
	// Listen for interrupt/term signals to drain connections cleanly.
	// This is required for Docker/Cosmos restarts to be seamless.
	go func() {
		quit := make(chan os.Signal, 1)
		signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
		<-quit

		slog.Info("shutting down server...")

		// Signal long-running background jobs (e.g. the media content-hash
		// backfill, #711) to stop instead of continuing to work against a
		// closing DB connection.
		application.ShutdownCancel()

		// Give in-flight requests 10 seconds to complete.
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		// Unload all WASM plugins before stopping the server.
		if application.WASMPluginManager != nil {
			application.WASMPluginManager.UnloadAll(ctx)
		}

		if err := application.Shutdown(ctx); err != nil {
			slog.Error("server forced shutdown", slog.Any("error", err))
		}
	}()

	// --- Start Server ---
	if err := application.Start(); err != nil {
		// The server returns http.ErrServerClosed on graceful shutdown, which is expected.
		slog.Info("server stopped", slog.Any("reason", err))
	}
}

// backupRequired decides whether a failed pre-migration backup stops the boot.
// An explicit BACKUP_REQUIRED wins; unset, production fails closed so a bare
// binary without mysqldump cannot migrate a live database unprotected, while
// development keeps the warn-and-proceed default.
func backupRequired(raw, env string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true":
		return true
	case "0", "false":
		return false
	}
	return config.IsProductionEnv(env)
}

// bootBackupConfig builds the pre-migration backup settings and reports
// whether a failed backup must stop the boot (BACKUP_REQUIRED).
func bootBackupConfig(cfg *config.Config) (database.HealthCheckConfig, bool) {
	required := backupRequired(os.Getenv("BACKUP_REQUIRED"), cfg.Env)
	return database.HealthCheckConfig{
		BackupDir:      cfg.BackupDir,
		BackupRequired: required,
		MediaPath:      cfg.Upload.MediaPath,
		RedisURL:       cfg.Redis.URL,
		DBName:         cfg.Database.Name,
		DBHost:         cfg.Database.Host,
		DBUser:         cfg.Database.User,
		DBPassword:     cfg.Database.Password,
	}, required
}

// setupLogging configures the global slog logger based on the environment.
// Development uses text format for readability. Production uses JSON for
// structured log aggregation.
func setupLogging(cfg *config.Config) {
	var handler slog.Handler

	level, err := logLevel(cfg)
	opts := &slog.HandlerOptions{Level: level}
	if cfg.IsDevelopment() {
		handler = slog.NewTextHandler(os.Stdout, opts)
	} else {
		handler = slog.NewJSONHandler(os.Stdout, opts)
	}

	slog.SetDefault(slog.New(handler))
	if err != nil {
		slog.Warn("LOG_LEVEL ignored; use debug, info, warn or error", slog.String("value", cfg.LogLevel))
	}
}

// logLevel is LOG_LEVEL when it names a level, else debug in development and
// info otherwise. The error reports a value it could not read.
func logLevel(cfg *config.Config) (slog.Level, error) {
	fallback := slog.LevelInfo
	if cfg.IsDevelopment() {
		fallback = slog.LevelDebug
	}
	raw := strings.TrimSpace(cfg.LogLevel)
	if raw == "" {
		return fallback, nil
	}
	var level slog.Level
	if err := level.UnmarshalText([]byte(raw)); err != nil {
		return fallback, err
	}
	return level, nil
}

// getEnvDefault reads an environment variable or returns the fallback.
func getEnvDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// fatalBoot logs an unrecoverable boot error and exits — but first sleeps a
// backoff (BOOT_FAIL_BACKOFF, default 45s) so a `restart: unless-stopped`
// container retries at ~1/min instead of hot-looping, which floods logs and
// disk. Use ONLY for errors that won't fix themselves on a fast retry (bad
// migration/schema state, failed health checks, misconfiguration). Transient
// dependency waits (e.g. DB not ready yet) keep exiting fast so the
// orchestrator can retry quickly.
func fatalBoot(msg string, err error) {
	slog.Error(msg, slog.Any("error", err))
	backoff := 45 * time.Second
	if raw := getEnvDefault("BOOT_FAIL_BACKOFF", ""); raw != "" {
		if d, perr := time.ParseDuration(raw); perr == nil {
			backoff = d
		} else {
			slog.Warn("invalid BOOT_FAIL_BACKOFF; using default",
				slog.String("value", raw), slog.Duration("default", backoff))
		}
	}
	if backoff > 0 {
		slog.Error("unrecoverable boot error — sleeping before exit to avoid a restart hot-loop",
			slog.Duration("backoff", backoff),
			slog.String("hint", "fix the underlying issue or roll back the image; see docs/deployment.md"),
		)
		time.Sleep(backoff)
	}
	os.Exit(1)
}
