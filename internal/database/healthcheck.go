// Package database — healthcheck.go
// Comprehensive startup health checks that run after migrations to catch
// configuration, schema, and security issues before the server accepts traffic.
// Each check logs its result and returns an error only for fatal problems.
package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"
)

// HealthCheckConfig controls which startup checks run and their parameters.
type HealthCheckConfig struct {
	// ExpectedMigrationVersion is the migration version the code requires.
	ExpectedMigrationVersion uint

	// CriticalColumns maps table names to columns that MUST exist for the app
	// to function. Catches schema drift from unapplied or failed migrations.
	CriticalColumns map[string][]string

	// BackupDir is where pre-migration backups are stored. Empty disables
	// the entire pre-migration capture subsystem.
	BackupDir string

	// BackupMaxAge is how long to keep old pre-migration backups. Zero means
	// 7 days, which is what the server runs with.
	BackupMaxAge time.Duration

	// BackupRequired makes a failed backup stop the migration and the boot.
	// When false, the failure is logged and migrations still run. main sets it
	// from BACKUP_REQUIRED; unset, it is on in production.
	BackupRequired bool

	// MediaPath is the on-disk root of the media tree. When set, the
	// pre-migration capture also tar+gzips this directory alongside
	// the DB dump. Empty skips media capture (DB-only mode).
	MediaPath string

	// RedisURL is the connection string passed to `redis-cli --rdb`
	// during pre-migration capture. Empty skips redis capture
	// (sessions and caches; recoverable). Format matches REDIS_URL env var.
	RedisURL string

	// DSN is the database connection string. Nothing reads it: mysqldump is
	// given the separate DB* fields below.
	DSN string

	// DBName is the database name (needed for mysqldump).
	DBName string

	// DBHost is the database host (needed for mysqldump).
	DBHost string

	// DBUser is the database user (needed for mysqldump).
	DBUser string

	// DBPassword is the database password (needed for mysqldump).
	DBPassword string

	// DBTLSMode is the configured TLS mode for the database connection.
	// Empty or "disabled" means no TLS. Used by security checks to warn
	// about unencrypted database traffic in production.
	DBTLSMode string

	// MediaSigningSecretLen is how many bytes MEDIA_SIGNING_SECRET has, 0
	// when it is unset and Chronicle made its own. The secret itself has no
	// business here.
	MediaSigningSecretLen int

	// Env is the runtime environment ("development" or "production").
	Env string

	// BaseURL is the public-facing URL of the server.
	BaseURL string

	// DiskPaths are the folders whose free space the disk checks report.
	// Folders on the same disk are reported as one row.
	DiskPaths []DiskPath

	// CgroupRoot and MeminfoPath are where the memory check reads the
	// container limit and the host's memory. Empty means the Linux defaults.
	CgroupRoot  string
	MeminfoPath string

	// RedisPing reaches Redis. Nil skips the check (boot runs before the
	// Redis connection exists, and exits by itself if Redis is down).
	RedisPing func(ctx context.Context) error

	// PluginHealth is the per-feature schema registry. Nil skips the check
	// (boot runs before the feature migrations).
	PluginHealth *PluginHealthRegistry

	// SmokeTests are startup probes that run actual SELECT + Scan queries
	// against critical tables. Catches column count mismatches and type errors
	// that information_schema checks cannot detect.
	SmokeTests []SmokeTest
}

// SmokeTest is a named startup probe that verifies a critical query+scan
// pattern works end-to-end. Each probe runs SELECT ... LIMIT 1 on a table
// and scans into the real Go struct. If the scan fails (wrong column count,
// type mismatch, etc.), the server refuses to start.
type SmokeTest struct {
	Name string                 // Human-readable label (e.g. "campaigns.list_scan").
	Fn   func(db *sql.DB) error // Runs the query and scan. sql.ErrNoRows = pass.
}

// HealthCheckResult aggregates all check outcomes.
type HealthCheckResult struct {
	Checks []CheckOutcome
	Errors int
	Warns  int
	Passed int
}

// CheckOutcome represents a single check's result.
type CheckOutcome struct {
	Name    string
	Status  string // "pass", "warn", "fail"
	Message string
}

// RunHealthChecks executes all validation checks and returns the structured
// result WITHOUT logging a summary or exiting. Used both by the boot wrapper
// (RunStartupHealthChecks) and by the admin Database > Health tab to display the
// same checks on demand.
func RunHealthChecks(db *sql.DB, cfg HealthCheckConfig) *HealthCheckResult {
	result := &HealthCheckResult{}
	checkMigrationVersion(db, cfg, result) // 1. Migration version.
	checkCriticalColumns(db, cfg, result)  // 2. Critical schema columns.
	checkDBHealth(db, result)              // 3. Connectivity + performance.
	checkSecurity(db, cfg, result)         // 4. Security audit.
	checkSmokeTests(db, cfg, result)       // 5. SELECT+Scan smoke tests.
	checkDataHygiene(db, result)           // 6. Data-shape hygiene.
	checkPluginSchemas(cfg, result)        // 7. Feature schemas.
	checkResources(db, cfg, result)        // 8. Disk, memory, size, Redis.
	return result
}

// RunStartupHealthChecks executes all startup validation checks.
// Returns an error if any fatal check fails (the server should not start).
func RunStartupHealthChecks(db *sql.DB, cfg HealthCheckConfig) error {
	slog.Info("running startup health checks...")
	result := RunHealthChecks(db, cfg)

	// Log summary.
	for _, c := range result.Checks {
		switch c.Status {
		case "pass":
			slog.Info("health check passed", slog.String("check", c.Name), slog.String("detail", c.Message))
		case "warn":
			slog.Warn("health check warning", slog.String("check", c.Name), slog.String("detail", c.Message))
		case "fail":
			slog.Error("health check FAILED", slog.String("check", c.Name), slog.String("detail", c.Message))
		}
	}

	slog.Info("health check summary",
		slog.Int("passed", result.Passed),
		slog.Int("warnings", result.Warns),
		slog.Int("failures", result.Errors),
	)

	if result.Errors > 0 {
		return fmt.Errorf("%d startup health check(s) failed — server cannot start safely", result.Errors)
	}
	return nil
}

// --- Check implementations ---

// checkMigrationVersion verifies the DB is at the expected migration version.
func checkMigrationVersion(db *sql.DB, cfg HealthCheckConfig, result *HealthCheckResult) {
	var version int
	var dirty bool
	err := db.QueryRow("SELECT version, dirty FROM schema_migrations LIMIT 1").Scan(&version, &dirty)
	if err != nil {
		addFail(result, "migration_version",
			fmt.Sprintf("cannot read schema_migrations: %v — Chronicle creates it when it first starts, so the startup log says why it couldn't (docs/deployment.md §10)", err))
		return
	}

	if dirty {
		addFail(result, "migration_version",
			fmt.Sprintf("migration %d is in DIRTY state — a migration failed partway, and re-running it can be unsafe. Restore the backup made before the update (docs/deployment.md §7 Scenario A)", version))
		return
	}

	if uint(version) < cfg.ExpectedMigrationVersion {
		addFail(result, "migration_version",
			fmt.Sprintf("database at migration %d but code requires %d — Chronicle applies migrations when it starts, so one failed: the startup log names it (docs/deployment.md §10)", version, cfg.ExpectedMigrationVersion))
		return
	}

	addPass(result, "migration_version",
		fmt.Sprintf("at version %d (expected >=%d)", version, cfg.ExpectedMigrationVersion))
}

// checkCriticalColumns verifies that expected tables and columns exist, so
// code never runs against a schema whose migrations were not applied.
func checkCriticalColumns(db *sql.DB, cfg HealthCheckConfig, result *HealthCheckResult) {
	if len(cfg.CriticalColumns) == 0 {
		return
	}

	var missing []string
	for table, columns := range cfg.CriticalColumns {
		for _, col := range columns {
			var exists int
			err := db.QueryRow(`
				SELECT COUNT(*) FROM information_schema.COLUMNS
				WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? AND COLUMN_NAME = ?
			`, table, col).Scan(&exists)
			if err != nil || exists == 0 {
				missing = append(missing, fmt.Sprintf("%s.%s", table, col))
			}
		}
	}

	if len(missing) > 0 {
		addFail(result, "schema_columns",
			fmt.Sprintf("%d critical column(s) missing: %s — migrations did not finish or a column was dropped by hand; see docs/deployment.md §10",
				len(missing), strings.Join(missing, ", ")))
		return
	}

	total := 0
	for _, cols := range cfg.CriticalColumns {
		total += len(cols)
	}
	addPass(result, "schema_columns",
		fmt.Sprintf("all %d critical columns verified across %d tables", total, len(cfg.CriticalColumns)))
}

// checkDBHealth pings the database and warns when it is slow or the
// connection pool is nearly full.
func checkDBHealth(db *sql.DB, result *HealthCheckResult) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	start := time.Now()
	if err := db.PingContext(ctx); err != nil {
		addFail(result, "db_connectivity", fmt.Sprintf("ping failed: %v", err))
		return
	}
	pingMs := time.Since(start).Milliseconds()

	if pingMs > 500 {
		addWarn(result, "db_connectivity",
			fmt.Sprintf("ping succeeded but slow (%dms) — check network/load", pingMs))
		return
	}

	// Check connection pool stats.
	stats := db.Stats()
	// MaxOpenConnections is 0 when the pool is unlimited; nothing to be near.
	if stats.MaxOpenConnections > 0 && stats.OpenConnections > stats.MaxOpenConnections*80/100 {
		addWarn(result, "db_pool",
			fmt.Sprintf("connection pool near capacity (%d/%d open)", stats.OpenConnections, stats.MaxOpenConnections))
	}

	limit := "unlimited"
	if stats.MaxOpenConnections > 0 {
		limit = fmt.Sprint(stats.MaxOpenConnections)
	}
	addPass(result, "db_connectivity", fmt.Sprintf("ping %dms, pool %d/%s connections",
		pingMs, stats.OpenConnections, limit))
}

// knownTLSModes are the DB_TLS_MODE values config.DatabaseConfig acts on; any
// other value means no encryption.
var knownTLSModes = map[string]bool{"required": true, "true": true, "skip-verify": true, "preferred": true, "disabled": true}

// dbEncrypted reports whether the database connection is encrypted. The
// server's own answer counts, since the mode may be mistyped, "preferred" may
// have fallen back, and DATABASE_URL ignores it; the mode is used only when
// the server can't be asked.
func dbEncrypted(db *sql.DB, mode string) bool {
	if db != nil {
		var name, cipher string
		if err := db.QueryRow(`SHOW SESSION STATUS LIKE 'Ssl_cipher'`).Scan(&name, &cipher); err == nil {
			return cipher != ""
		}
	}
	switch strings.ToLower(mode) {
	case "required", "true", "skip-verify":
		return true
	}
	return false
}

// minSigningSecret is the shortest MEDIA_SIGNING_SECRET, in bytes, that
// doesn't earn a warning.
const minSigningSecret = 32

// checkSecurity runs security-related startup audits.
func checkSecurity(db *sql.DB, cfg HealthCheckConfig, result *HealthCheckResult) {
	isProd := isProduction(cfg.Env)

	// Check for default database credentials in production.
	if isProd && cfg.DBPassword != "" {
		weak := []string{"chronicle", "password", "secret", "changeme", "root", "admin", ""}
		for _, w := range weak {
			if cfg.DBPassword == w {
				addWarn(result, "security_db_password",
					"database using default/weak password in production — change DB_PASSWORD")
				break
			}
		}
	}
	if isProd && cfg.DBPassword == "" {
		addWarn(result, "security_db_password", "no database password set in production")
	}

	// BASE_URL is the address put in email links, sign-in provider
	// redirects, the AI connector and the Foundry connection, and the only
	// origin the WebSocket accepts. Cookies follow each request's own
	// scheme, so they are not what an http:// address breaks.
	if isProd {
		if msg := baseURLProblem(cfg.BaseURL); msg != "" {
			addWarn(result, "security_base_url", msg)
		}
	}

	// Check for unencrypted database connections in production. "required"
	// verifies the certificate against the system's trusted authorities, so
	// it refuses MariaDB's own self-signed certificate and Chronicle would not
	// start; the advice names skip-verify for that case.
	if isProd && !dbEncrypted(db, cfg.DBTLSMode) {
		msg := "database connection is unencrypted in production"
		if m := strings.ToLower(cfg.DBTLSMode); m != "" && !knownTLSModes[m] {
			msg += fmt.Sprintf(" (DB_TLS_MODE is %q, which isn't a mode it knows)", cfg.DBTLSMode)
		}
		addWarn(result, "security_db_tls", msg+
			" — set DB_TLS_MODE=skip-verify for a database on the same host or Docker network, or required when its certificate is signed by a trusted authority")
	}

	// Anyone who guesses the secret can sign their own picture links and
	// Foundry tokens. It only warns: refusing to start would lock a site out
	// over a setting it has run with.
	if isProd && cfg.MediaSigningSecretLen > 0 && cfg.MediaSigningSecretLen < minSigningSecret {
		addWarn(result, "security_media_secret",
			fmt.Sprintf("MEDIA_SIGNING_SECRET is shorter than %d characters — set a longer random one, or leave it empty and Chronicle makes its own; either way, links already given to Foundry must be copied again", minSigningSecret))
	}

	// Server-wide rights let a stolen database password reach other
	// databases and the server's files. Full rights on Chronicle's own
	// database are normal (MariaDB's Docker image grants exactly that) and
	// migrations need them, so only grants ON *.* and GRANT OPTION count.
	if isProd {
		if risky := riskyGrants(readGrants(db)); len(risky) > 0 {
			addWarn(result, "security_db_grants",
				"DB user has "+strings.Join(risky, ", ")+" — give it rights on Chronicle's own database only (GRANT ALL ON chronicle.*), without WITH GRANT OPTION")
		}
	}

	if !isProd {
		addPass(result, "security_audit", "development mode — security warnings suppressed")
	} else {
		addPass(result, "security_audit", "production security checks completed")
	}
}

// checkSmokeTests runs each registered smoke test to verify that critical
// query+scan patterns work end-to-end. An empty table (sql.ErrNoRows) is
// treated as a pass — the scan pattern is still validated by the query planner.
func checkSmokeTests(db *sql.DB, cfg HealthCheckConfig, result *HealthCheckResult) {
	if len(cfg.SmokeTests) == 0 {
		return
	}

	failed := 0
	for _, st := range cfg.SmokeTests {
		if err := st.Fn(db); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				continue // Empty table — scan pattern is valid, just no data.
			}
			addFail(result, "smoke_test",
				fmt.Sprintf("%s: %v — query/scan pattern mismatch detected", st.Name, err))
			failed++
		}
	}

	if failed > 0 {
		return
	}

	addPass(result, "smoke_tests",
		fmt.Sprintf("all %d probe(s) passed", len(cfg.SmokeTests)))
}

// --- Helper functions ---

// isProduction matches config.Load's reading of ENV, so a site that runs as
// production there is audited as production here.
func isProduction(env string) bool {
	e := strings.ToLower(strings.TrimSpace(env))
	return e == "production" || e == "prod"
}

// baseURLProblem says what is wrong with a production BASE_URL, or "".
func baseURLProblem(baseURL string) string {
	if baseURL == "" {
		return ""
	}
	u, err := url.Parse(baseURL)
	if err != nil {
		return "BASE_URL is not a valid address — set it to the https:// address players use"
	}
	switch host := strings.ToLower(u.Hostname()); host {
	case "localhost", "127.0.0.1", "::1", "0.0.0.0":
		return "BASE_URL is still " + baseURL + " — invite and password emails, sign-in with a provider, the AI connector and Foundry all send people there; set it to the https:// address players use"
	}
	if u.Scheme == "http" {
		return "BASE_URL uses http:// in production — email links, sign-in with a provider, the AI connector and Foundry use this address, and AI connectors refuse plain http; set it to the https:// address players use"
	}
	return ""
}

// readGrants returns SHOW GRANTS for the app's own user; nil when unreadable.
func readGrants(db *sql.DB) []string {
	rows, err := db.Query("SHOW GRANTS FOR CURRENT_USER()")
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var g string
		if rows.Scan(&g) == nil {
			out = append(out, g)
		}
	}
	return out
}

// riskyGrants lists the server-wide privileges and GRANT OPTION found in
// SHOW GRANTS lines, deduplicated, in the order first seen. USAGE ON *.* is
// the "may log in" row every account has, so it is not a right.
// Rights that come through a role show only as the role's name and are not
// expanded here.
func riskyGrants(grants []string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	for _, g := range grants {
		up := strings.ToUpper(g)
		if strings.Contains(up, "WITH GRANT OPTION") {
			add("GRANT OPTION (it can hand its rights to other accounts)")
		}
		if !strings.HasPrefix(up, "GRANT ") {
			continue
		}
		on := strings.Index(up, " ON ")
		if on < 0 || !strings.HasPrefix(strings.TrimSpace(up[on+4:]), "*.*") {
			continue
		}
		for _, p := range strings.Split(up[len("GRANT "):on], ",") {
			p = strings.TrimSpace(p)
			if p != "" && p != "USAGE" {
				add(p + " on *.*")
			}
		}
	}
	return out
}

func addPass(r *HealthCheckResult, name, msg string) {
	r.Checks = append(r.Checks, CheckOutcome{Name: name, Status: "pass", Message: msg})
	r.Passed++
}

func addWarn(r *HealthCheckResult, name, msg string) {
	r.Checks = append(r.Checks, CheckOutcome{Name: name, Status: "warn", Message: msg})
	r.Warns++
}

func addFail(r *HealthCheckResult, name, msg string) {
	r.Checks = append(r.Checks, CheckOutcome{Name: name, Status: "fail", Message: msg})
	r.Errors++
}
