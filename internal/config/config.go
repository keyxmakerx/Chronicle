// Package config loads application configuration from environment variables,
// with defaults for development. A few settings are read where they are used
// instead: BACKUP_REQUIRED and BOOT_FAIL_BACKOFF in cmd/server,
// CHRONICLE_VERSION in hostinfo, and GITHUB_TOKEN by the code that calls
// GitHub.
package config

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/keyxmakerx/chronicle/internal/middleware"
)

// Config holds all application configuration. Populated from environment
// variables at startup. Passed to other packages via dependency injection.
type Config struct {
	// Env is the runtime environment: "development" or "production".
	Env string

	// Port is the HTTP listen port (default: 8080).
	Port int

	// BaseURL is the public-facing URL used for links and redirects.
	BaseURL string

	// LogLevel controls log verbosity: "debug", "info", "warn", "error". Empty
	// means debug in development and info otherwise.
	LogLevel string

	// Database holds MariaDB connection settings.
	Database DatabaseConfig

	// Redis holds Redis connection settings.
	Redis RedisConfig

	// Auth holds authentication-related settings.
	Auth AuthConfig

	// Upload holds file upload settings.
	Upload UploadConfig

	// TrustedProxies lists the reverse proxies whose X-Real-IP and
	// X-Forwarded-For headers are believed, as CIDR blocks or bare addresses.
	// Set TRUSTED_PROXY_CIDRS to REPLACE the default list (it does not append),
	// which a deployment must do when its proxy reaches Chronicle from outside
	// the private ranges -- a mesh VPN peer, for instance. Name the proxy's own
	// address rather than its whole range. See middleware.DefaultTrustedProxies.
	TrustedProxies []string

	// ExtensionsPath is the root directory for user-installed content extensions.
	ExtensionsPath string

	// BackupDir is the directory where the operator backup script writes
	// artifacts and where the admin backup UI lists them. Same value
	// passed to the backup.sh / restore.sh scripts via BACKUP_DIR env.
	// Defaults to "/app/data/backups" — the persistent volume created
	// by the Dockerfile — so a fresh deploy has a working backup dir
	// without operator intervention. Override via BACKUP_DIR for hosts
	// that mount backups on a different path.
	BackupDir string

	// BackupScriptPath is the absolute path to scripts/backup.sh. The
	// admin "Run backup" button shells out to this. Default
	// "/app/scripts/backup.sh" matches the Docker image layout.
	BackupScriptPath string

	// RestoreScriptPath is the absolute path to scripts/restore.sh. The
	// admin restore UI shells out to this. Default
	// "/app/scripts/restore.sh" matches the Docker image layout.
	RestoreScriptPath string
}

// DatabaseConfig holds MariaDB connection parameters. Individual fields
// (Host, User, Password, Name) are read from separate env vars so
// container orchestrators like Cosmos Cloud can manage each independently.
// If DATABASE_URL is set, it takes precedence over the individual fields.
type DatabaseConfig struct {
	// Host is the MariaDB address in host:port format (default: "localhost:3306").
	// If no port is specified, 3306 is appended automatically.
	Host string

	// User is the MariaDB username (default: "chronicle").
	User string

	// Password is the MariaDB password (default: "chronicle").
	Password string

	// Name is the database name (default: "chronicle").
	Name string

	// dsnOverride is set when DATABASE_URL is provided, bypassing individual fields.
	dsnOverride string

	// TLSMode controls database connection encryption.
	// Values: "" or "disabled" (no TLS), "required" (verify server cert),
	// "skip-verify" (encrypt but don't verify cert), "preferred" (TLS if available).
	TLSMode string

	// MaxOpenConns is the maximum number of open connections in the pool.
	MaxOpenConns int

	// MaxIdleConns is the maximum number of idle connections in the pool.
	MaxIdleConns int

	// ConnMaxLifetime is how long a connection can be reused.
	ConnMaxLifetime time.Duration
}

// DSN returns the go-sql-driver/mysql connection string. If DATABASE_URL was
// set, it is returned as-is. Otherwise the DSN is built from the individual
// Host/User/Password/Name fields using the driver's Config.FormatDSN()
// to safely handle special characters in passwords.
func (d DatabaseConfig) DSN() string {
	if d.dsnOverride != "" {
		return d.dsnOverride
	}
	cfg := mysql.NewConfig()
	cfg.User = d.User
	cfg.Passwd = d.Password
	cfg.Net = "tcp"
	cfg.Addr = ensurePort(d.Host, "3306")
	cfg.DBName = d.Name
	cfg.ParseTime = true

	// TLS: map DB_TLS_MODE to go-sql-driver/mysql tls parameter.
	// "required" verifies the server certificate against system CA pool.
	// "skip-verify" encrypts traffic but doesn't verify the certificate.
	// "preferred" uses TLS if available, falls back to plaintext.
	switch strings.ToLower(d.TLSMode) {
	case "required", "true":
		cfg.TLSConfig = "true"
	case "skip-verify":
		cfg.TLSConfig = "skip-verify"
	case "preferred":
		cfg.TLSConfig = "preferred"
	}

	return cfg.FormatDSN()
}

// ScriptEnv is these settings as the DB_* variables scripts/backup.sh and
// scripts/restore.sh read.
func (d DatabaseConfig) ScriptEnv() []string {
	return []string{"DB_HOST=" + d.Host, "DB_USER=" + d.User, "DB_PASSWORD=" + d.Password, "DB_NAME=" + d.Name}
}

// readDatabaseURL copies DATABASE_URL's parts into the individual fields, so
// what reads them (backups, the security checks) sees the database Chronicle
// is really connected to.
func (d *DatabaseConfig) readDatabaseURL() error {
	if d.dsnOverride == "" {
		return nil
	}
	parsed, err := mysql.ParseDSN(d.dsnOverride)
	if err != nil {
		// The driver's message can quote the value, which holds a password.
		return fmt.Errorf("DATABASE_URL is not a valid address; expected user:password@tcp(host:3306)/name")
	}
	d.Host, d.User, d.Password, d.Name = parsed.Addr, parsed.User, parsed.Passwd, parsed.DBName
	d.TLSMode = parsed.TLSConfig
	return nil
}

// ensurePort appends the default port if the host string doesn't include one.
// Allows users to set DB_HOST=mydb (gets :3306) or DB_HOST=mydb:3307 (as-is).
func ensurePort(host, defaultPort string) string {
	_, _, err := net.SplitHostPort(host)
	if err != nil {
		return net.JoinHostPort(host, defaultPort)
	}
	return host
}

// RedisConfig holds Redis connection parameters.
type RedisConfig struct {
	// URL is the Redis connection URL (e.g., "redis://localhost:6379").
	URL string
}

// AuthConfig holds authentication settings.
type AuthConfig struct {
	// SecretKey is the site secret (32+ characters) that encryption keys for
	// stored secrets are derived from. It does not sign sessions.
	SecretKey string

	// SessionTTL is how long sessions last before expiring.
	SessionTTL time.Duration
}

// UploadConfig holds file upload settings.
type UploadConfig struct {
	// MaxSize is the maximum upload file size in bytes.
	MaxSize int64

	// MediaPath is the root directory for media file storage.
	MediaPath string

	// SigningSecret is the HMAC-SHA256 key for signing media URLs.
	// Auto-generated on first boot if not set. Fewer than 32 bytes earns a
	// startup warning.
	SigningSecret string

	// SigningSecretFile is where an auto-generated signing secret is
	// persisted so it survives restarts (used only when SigningSecret is
	// empty). Without persistence, every restart invalidates outstanding
	// Foundry manifest tokens, since foundry_vtt's TokenSigner shares this
	// key. Leave empty only in test environments; production should keep
	// the default or set MEDIA_SIGNING_SECRET directly.
	SigningSecretFile string

	// ServeRateLimit is the max requests per minute per IP for media serve
	// routes (GET /media/:id). 0 means use default (300/min).
	ServeRateLimit int
}

// Load reads configuration from environment variables with sensible defaults.
// Returns an error if required variables are missing.
func Load() (*Config, error) {
	cfg := &Config{
		Env:      getEnv("ENV", "development"),
		Port:     getEnvInt("PORT", 8080),
		BaseURL:  strings.TrimRight(getEnv("BASE_URL", "http://localhost:8080"), "/"),
		LogLevel: getEnv("LOG_LEVEL", ""),

		Database: DatabaseConfig{
			Host:            getEnv("DB_HOST", "localhost:3306"),
			User:            getEnv("DB_USER", "chronicle"),
			Password:        getEnv("DB_PASSWORD", "chronicle"),
			Name:            getEnv("DB_NAME", "chronicle"),
			dsnOverride:     getEnv("DATABASE_URL", ""),
			TLSMode:         getEnv("DB_TLS_MODE", ""),
			MaxOpenConns:    getEnvInt("DB_MAX_OPEN_CONNS", 25),
			MaxIdleConns:    getEnvInt("DB_MAX_IDLE_CONNS", 5),
			ConnMaxLifetime: getEnvDuration("DB_CONN_MAX_LIFETIME", 5*time.Minute),
		},

		Redis: RedisConfig{
			URL: getEnv("REDIS_URL", "redis://localhost:6379"),
		},

		Auth: AuthConfig{
			SecretKey:  getEnv("SECRET_KEY", ""),
			SessionTTL: getEnvDuration("SESSION_TTL", 720*time.Hour),
		},

		ExtensionsPath: getEnv("EXTENSIONS_PATH", "./extensions"),
		TrustedProxies: getEnvList("TRUSTED_PROXY_CIDRS", middleware.DefaultTrustedProxies),

		BackupDir:         getEnv("BACKUP_DIR", "/app/data/backups"),
		BackupScriptPath:  getEnvNonEmpty("BACKUP_SCRIPT_PATH", "/app/scripts/backup.sh"),
		RestoreScriptPath: getEnvNonEmpty("RESTORE_SCRIPT_PATH", "/app/scripts/restore.sh"),

		Upload: UploadConfig{
			MaxSize:           getEnvInt64("MAX_UPLOAD_SIZE", 10*1024*1024), // 10MB
			MediaPath:         getEnv("MEDIA_PATH", "./data/media"),
			SigningSecret:     getEnv("MEDIA_SIGNING_SECRET", ""),
			SigningSecretFile: getEnvNonEmpty("MEDIA_SIGNING_SECRET_FILE", "./data/.signing-secret"),
			ServeRateLimit:    getEnvInt("MEDIA_SERVE_RATE_LIMIT", 300),
		},
	}

	if err := cfg.Database.readDatabaseURL(); err != nil {
		return nil, err
	}

	if cfg.IsProduction() {
		if cfg.Auth.SecretKey == "" {
			return nil, fmt.Errorf("SECRET_KEY is required in production")
		}
		if len(cfg.Auth.SecretKey) < 32 {
			return nil, fmt.Errorf("SECRET_KEY must be at least 32 characters in production")
		}
		// The published placeholders are long enough to pass the length check,
		// and anyone can read them.
		if isPublishedSecret(cfg.Auth.SecretKey) {
			return nil, fmt.Errorf("SECRET_KEY is still the example value; generate one with: openssl rand -base64 32")
		}
		// Refuse to start with default database credentials in production.
		if cfg.Database.Password == "chronicle" {
			return nil, fmt.Errorf("DB_PASSWORD must be changed from the default value in production")
		}
	}

	// Provide a dev-only default secret so local dev works without .env.
	if cfg.Auth.SecretKey == "" {
		cfg.Auth.SecretKey = devSecretKey
	}

	return cfg, nil
}

// devSecretKey is the secret development falls back to when none is set.
const devSecretKey = "dev-secret-key-do-not-use-in-production!!"

// publishedSecrets are secret values that appear in this repository, so they
// protect nothing. Production refuses them.
var publishedSecrets = []string{
	devSecretKey,
	"change-me-generate-a-real-secret-key", // .env.example
}

// isPublishedSecret reports whether key is one of publishedSecrets.
func isPublishedSecret(key string) bool {
	key = strings.TrimSpace(key)
	for _, p := range publishedSecrets {
		if key == p {
			return true
		}
	}
	return false
}

// IsDevelopment returns true if running in development mode.
func (c *Config) IsDevelopment() bool {
	env := strings.ToLower(c.Env)
	return env == "development" || env == "dev"
}

// IsProduction returns true if running in production mode ("prod" counts).
func (c *Config) IsProduction() bool {
	return IsProductionEnv(c.Env)
}

// IsProductionEnv reports whether an ENV value names production.
func IsProductionEnv(env string) bool {
	env = strings.ToLower(strings.TrimSpace(env))
	return env == "production" || env == "prod"
}

// --- Helper functions for reading environment variables ---

// getEnv reads a string env var or returns the default.
func getEnv(key, defaultVal string) string {
	if val, ok := os.LookupEnv(key); ok {
		return val
	}
	return defaultVal
}

// getEnvNonEmpty is getEnv for file paths, where an empty line in .env means
// "not set" and an empty path would break the feature that needs it.
func getEnvNonEmpty(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}

// getEnvList reads a comma-separated env var into a slice, trimming blanks. An
// unset var returns the default; an empty var returns an empty list, which for
// the trusted-proxy list means "trust nothing", a deliberate and reachable
// choice rather than a fall back to the default.
func getEnvList(key string, defaultVal []string) []string {
	val, ok := os.LookupEnv(key)
	if !ok {
		return defaultVal
	}
	var out []string
	for _, part := range strings.Split(val, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// getEnvInt reads an integer env var or returns the default.
func getEnvInt(key string, defaultVal int) int {
	if val, ok := os.LookupEnv(key); ok {
		if i, err := strconv.Atoi(val); err == nil {
			return i
		}
	}
	return defaultVal
}

// getEnvInt64 reads an int64 env var or returns the default.
func getEnvInt64(key string, defaultVal int64) int64 {
	if val, ok := os.LookupEnv(key); ok {
		if i, err := strconv.ParseInt(val, 10, 64); err == nil {
			return i
		}
	}
	return defaultVal
}

// getEnvDuration reads a duration env var (e.g., "720h") or returns the default.
func getEnvDuration(key string, defaultVal time.Duration) time.Duration {
	if val, ok := os.LookupEnv(key); ok {
		if d, err := time.ParseDuration(val); err == nil {
			return d
		}
	}
	return defaultVal
}
