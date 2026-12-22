package main

import (
	"log/slog"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/config"
)

func TestBackupRequired(t *testing.T) {
	tests := []struct {
		name, raw, env string
		want           bool
	}{
		{"unset in development", "", "development", false},
		{"unset in production", "", "production", true},
		{"unset in prod", "", "Prod", true},
		{"explicit on in development", "1", "development", true},
		{"explicit true", "TRUE", "development", true},
		{"explicit off in production", "0", "production", false},
		{"explicit false in production", "false", "production", false},
		{"unknown value falls back to env", "maybe", "production", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := backupRequired(tt.raw, tt.env); got != tt.want {
				t.Fatalf("backupRequired(%q, %q) = %v, want %v", tt.raw, tt.env, got, tt.want)
			}
		})
	}
}

// The backup before an update must dump the database Chronicle is connected
// to, which DATABASE_URL names when it is set.
func TestBootBackupConfig_FollowsDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "keeper:s3cret@tcp(db.lan:3307)/realms?parseTime=true")
	t.Setenv("DB_HOST", "localhost:3306")
	t.Setenv("DB_NAME", "chronicle")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	got, _ := bootBackupConfig(cfg)
	if got.DBHost != "db.lan:3307" || got.DBUser != "keeper" || got.DBPassword != "s3cret" || got.DBName != "realms" {
		t.Errorf("backs up %s@%s/%s, want keeper@db.lan:3307/realms", got.DBUser, got.DBHost, got.DBName)
	}
}

func TestLogLevel(t *testing.T) {
	for _, tt := range []struct {
		env, raw string
		want     slog.Level
		wantErr  bool
	}{
		{"development", "", slog.LevelDebug, false},
		{"production", "", slog.LevelInfo, false},
		{"production", "warn", slog.LevelWarn, false},
		{"production", " DEBUG ", slog.LevelDebug, false},
		{"development", "error", slog.LevelError, false},
		{"production", "loud", slog.LevelInfo, true},
	} {
		got, err := logLevel(&config.Config{Env: tt.env, LogLevel: tt.raw})
		if got != tt.want || (err != nil) != tt.wantErr {
			t.Errorf("logLevel(%s, %q) = %v, %v; want %v, error %v", tt.env, tt.raw, got, err, tt.want, tt.wantErr)
		}
	}
}
