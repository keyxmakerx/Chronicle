package auth

import (
	"context"
	"crypto/rand"
	"database/sql"
	"fmt"
	mrand "math/rand"
	"os"
	"path/filepath"
	"testing"

	"github.com/go-sql-driver/mysql"

	"github.com/keyxmakerx/chronicle/internal/database"
)

// TestUserRepository_UpdateAvatarPath_Integration exercises the idempotent
// clear against a real MariaDB, where the fix matters: MariaDB reports zero
// rows affected when an UPDATE's new value equals the one already stored,
// which a mock repository can't reproduce. Clearing an avatar that is
// already NULL must stay a success (not apperror.NotFound), so double-
// clicking "Remove" on the account page doesn't surface a 404.
//
// Skipped under `-short`. The server comes from CHRONICLE_TEST_DB_DSN, else
// the DB_* env vars; each run gets its own scratch schema. If no server
// answers, the test SKIPS rather than fails. Run with `make test-int-local`.
func TestUserRepository_UpdateAvatarPath_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}

	db := openAuthTestDB(t)
	defer db.Close()

	ctx := context.Background()
	repo := NewUserRepository(db)

	userID := authTestUUID(t)
	mustAuthExec(t, db, `INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, ?, ?)`,
		userID, "avatar-int-"+userID+"@example.test", "Avatar Int Test", "x")
	defer mustAuthExec(t, db, `DELETE FROM users WHERE id = ?`, userID)

	// A fresh user's avatar_path starts NULL. Clearing it (no-op at the DB
	// level -- NULL to NULL) must succeed, not report "user not found".
	if err := repo.UpdateAvatarPath(ctx, userID, nil); err != nil {
		t.Fatalf("clearing an already-NULL avatar_path: %v", err)
	}

	// Set a real value, then clear it twice. The second clear is the case
	// that used to surface as a 404: RowsAffected is 0 both times a value
	// doesn't change, whether that's "user not found" or "already this value".
	mediaID := "media-" + userID
	if err := repo.UpdateAvatarPath(ctx, userID, &mediaID); err != nil {
		t.Fatalf("setting avatar_path: %v", err)
	}
	if err := repo.UpdateAvatarPath(ctx, userID, nil); err != nil {
		t.Fatalf("first clear: %v", err)
	}
	if err := repo.UpdateAvatarPath(ctx, userID, nil); err != nil {
		t.Fatalf("second clear of an already-cleared avatar_path must succeed (idempotent), got: %v", err)
	}

	// Clearing a genuinely nonexistent user must still report NotFound.
	if err := repo.UpdateAvatarPath(ctx, authTestUUID(t), nil); err == nil {
		t.Error("clearing avatar_path for a nonexistent user must return an error")
	}
}

// TestUserRepository_ClearAvatarPathIfMatches_Integration exercises the
// reconciler's conditional clear against a real MariaDB: it must clear only
// when the stored value still equals the expected one, and must never
// clobber a row a concurrent write already changed.
func TestUserRepository_ClearAvatarPathIfMatches_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}

	db := openAuthTestDB(t)
	defer db.Close()

	ctx := context.Background()
	repo := NewUserRepository(db)

	userID := authTestUUID(t)
	legacyPath := "/uploads/avatars/legacy.jpg"
	mustAuthExec(t, db, `INSERT INTO users (id, email, display_name, password_hash, avatar_path) VALUES (?, ?, ?, ?, ?)`,
		userID, "clearifmatch-int-"+userID+"@example.test", "Clear If Match Int Test", "x", legacyPath)
	defer mustAuthExec(t, db, `DELETE FROM users WHERE id = ?`, userID)

	// A stale expected value (as if a concurrent real upload had already
	// overwritten the row) must not clear it.
	if didClear, err := repo.ClearAvatarPathIfMatches(ctx, userID, "not-the-current-value"); err != nil || didClear {
		t.Fatalf("stale expected value must not clear the row: didClear=%v err=%v", didClear, err)
	}

	// The real current value clears it.
	if didClear, err := repo.ClearAvatarPathIfMatches(ctx, userID, legacyPath); err != nil || !didClear {
		t.Fatalf("matching expected value should clear the row: didClear=%v err=%v", didClear, err)
	}

	// A second attempt with the same (now-stale) expected value is a no-op,
	// not an error.
	if didClear, err := repo.ClearAvatarPathIfMatches(ctx, userID, legacyPath); err != nil || didClear {
		t.Fatalf("clearing an already-cleared row with a stale expected value must be a no-op: didClear=%v err=%v", didClear, err)
	}
}

// --- helpers (mirrors the entities package's own integration-test helpers) ---

func openAuthTestDB(t *testing.T) *sql.DB {
	t.Helper()
	raw := os.Getenv("CHRONICLE_TEST_DB_DSN")
	if raw == "" {
		cfg := mysql.NewConfig()
		cfg.User = authGetenvDefault("DB_USER", "chronicle")
		cfg.Passwd = authGetenvDefault("DB_PASSWORD", "chronicle")
		cfg.Net = "tcp"
		cfg.Addr = authGetenvDefault("DB_HOST", "127.0.0.1:3306")
		raw = cfg.FormatDSN()
	}
	cfg, err := mysql.ParseDSN(raw)
	if err != nil {
		t.Skipf("CHRONICLE_TEST_DB_DSN is not a valid DSN: %v", err)
	}
	cfg.ParseTime = true

	// Always a fresh scratch schema with the core migrations applied, so the
	// test runs the same whether the DSN names a database or only a server
	// (as `make test-int-local` and CI's database step pass it).
	serverCfg := *cfg
	serverCfg.DBName = ""
	admin, err := sql.Open("mysql", serverCfg.FormatDSN())
	if err != nil {
		t.Skipf("no test DB (sql.Open: %v)", err)
	}
	t.Cleanup(func() { admin.Close() })
	if err := admin.Ping(); err != nil {
		t.Skipf("no test DB server reachable at %s: %v — run `make test-db-up`", cfg.Addr, err)
	}
	name := fmt.Sprintf("chronicle_auth_%06d", mrand.Intn(1000000)) //nolint:gosec // test schema name
	if _, err := admin.Exec("CREATE DATABASE `" + name + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci"); err != nil {
		t.Skipf("cannot create scratch schema: %v", err)
	}
	t.Cleanup(func() { _, _ = admin.Exec("DROP DATABASE IF EXISTS `" + name + "`") })

	scratchCfg := *cfg
	scratchCfg.DBName = name
	db, err := sql.Open("mysql", scratchCfg.FormatDSN())
	if err != nil {
		t.Fatalf("opening scratch schema: %v", err)
	}
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatalf("repo root: %v", err)
	}
	if err := database.RunMigrations(db, scratchCfg.FormatDSN(), filepath.Join(root, "db", "migrations")); err != nil {
		db.Close()
		t.Fatalf("core migrations did not apply: %v", err)
	}
	return db
}

func authGetenvDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func mustAuthExec(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}

func authTestUUID(t *testing.T) string {
	t.Helper()
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		t.Fatalf("rand: %v", err)
	}
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// TestUserRepository_GetTimezonesByIDs_Integration runs the batch zone read
// against a real MariaDB: set zones come back, NULL/empty and unknown ids are
// absent, and an empty id list makes no query.
func TestUserRepository_GetTimezonesByIDs_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}

	db := openAuthTestDB(t)
	defer db.Close()

	ctx := context.Background()
	repo := NewUserRepository(db)

	withTZ, withEmpty, withNull := authTestUUID(t), authTestUUID(t), authTestUUID(t)
	for _, id := range []string{withTZ, withEmpty, withNull} {
		mustAuthExec(t, db, `INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, ?, ?)`,
			id, "tz-int-"+id+"@example.test", "TZ Int Test", "x")
		defer mustAuthExec(t, db, `DELETE FROM users WHERE id = ?`, id)
	}
	mustAuthExec(t, db, `UPDATE users SET timezone = ? WHERE id = ?`, "Europe/Paris", withTZ)
	mustAuthExec(t, db, `UPDATE users SET timezone = '' WHERE id = ?`, withEmpty)

	got, err := repo.GetTimezonesByIDs(ctx, []string{withTZ, withEmpty, withNull, authTestUUID(t)})
	if err != nil {
		t.Fatalf("GetTimezonesByIDs: %v", err)
	}
	if len(got) != 1 || got[withTZ] != "Europe/Paris" {
		t.Errorf("got %v, want only %s -> Europe/Paris", got, withTZ)
	}

	empty, err := repo.GetTimezonesByIDs(ctx, nil)
	if err != nil || len(empty) != 0 {
		t.Errorf("empty id list = %v, %v; want empty map, nil", empty, err)
	}
}

// TestUserRepository_UpdateIsAdmin_LastAdmin_Integration checks the last-admin
// guard against a real MariaDB, where the row locks are what make it hold: two
// admins removing each other at the same moment must leave one admin, never
// none. Each run has its own scratch schema, so these are the only admins.
func TestUserRepository_UpdateIsAdmin_LastAdmin_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}

	db := openAuthTestDB(t)
	defer db.Close()

	ctx := context.Background()
	repo := NewUserRepository(db)

	a, b := authTestUUID(t), authTestUUID(t)
	for _, id := range []string{a, b} {
		mustAuthExec(t, db, `INSERT INTO users (id, email, display_name, password_hash, is_admin) VALUES (?, ?, ?, ?, true)`,
			id, "admin-int-"+id+"@example.test", "Admin Int Test", "x")
		defer mustAuthExec(t, db, `DELETE FROM users WHERE id = ?`, id)
	}

	errs := make(chan error, 2)
	for _, id := range []string{a, b} {
		go func(id string) { errs <- repo.UpdateIsAdmin(ctx, id, false) }(id)
	}
	var ok, refused int
	for range 2 {
		switch err := <-errs; err {
		case nil:
			ok++
		case ErrLastAdmin:
			refused++
		default:
			t.Fatalf("revoking admin: %v", err)
		}
	}
	if ok != 1 || refused != 1 {
		t.Fatalf("two simultaneous revokes: %d succeeded, %d refused; want 1 and 1", ok, refused)
	}

	n, err := repo.CountAdmins(ctx)
	if err != nil {
		t.Fatalf("counting admins: %v", err)
	}
	if n != 1 {
		t.Fatalf("admins left = %d, want 1", n)
	}

	// Granting is never refused, and a disabled admin can't stand in for one.
	if err := repo.UpdateIsAdmin(ctx, a, true); err != nil {
		t.Fatalf("granting admin: %v", err)
	}
	mustAuthExec(t, db, `UPDATE users SET is_admin = true, is_disabled = true WHERE id = ?`, b)
	mustAuthExec(t, db, `UPDATE users SET is_admin = true, is_disabled = false WHERE id = ?`, a)
	if err := repo.UpdateIsAdmin(ctx, a, false); err != ErrLastAdmin {
		t.Fatalf("revoking the only admin who can sign in: got %v, want ErrLastAdmin", err)
	}
}

// TestUserRepository_EmailProven_Integration checks the proof provider
// sign-in relies on: a new account starts unproven, a proof for its current
// email sticks, a proof for another address does nothing, and keeping a guest
// or deleting the account clears it.
func TestUserRepository_EmailProven_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}
	db := openAuthTestDB(t)
	defer db.Close()
	ctx := context.Background()
	repo := NewUserRepository(db)

	userID := authTestUUID(t)
	email := "proven-int-" + userID + "@example.test"
	mustAuthExec(t, db, `INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, ?, ?)`,
		userID, email, "Proven Int Test", "x")
	defer mustAuthExec(t, db, `DELETE FROM users WHERE id = ?`, userID)

	proven := func() bool {
		t.Helper()
		u, err := repo.FindByEmail(ctx, email)
		if err != nil {
			t.Fatalf("FindByEmail: %v", err)
		}
		byID, err := repo.FindByID(ctx, userID)
		if err != nil || byID.EmailProven != u.EmailProven {
			t.Fatalf("FindByID disagrees: %+v, %v", byID, err)
		}
		return u.EmailProven
	}
	if proven() {
		t.Fatal("a new account starts proven")
	}
	if err := repo.MarkEmailProven(ctx, userID, "someone-else@example.test"); err != nil || proven() {
		t.Fatalf("a proof for another address counted: %v", err)
	}
	if err := repo.MarkEmailProven(ctx, userID, email); err != nil || !proven() {
		t.Fatalf("a proof for the account's email didn't stick: %v", err)
	}

	// A guest who keeps their account types an address nobody checked.
	campaignID := authTestUUID(t)
	mustAuthExec(t, db, `UPDATE users SET guest_campaign_id = ? WHERE id = ?`, campaignID, userID)
	email = "kept-int-" + userID + "@example.test"
	if err := repo.KeepGuestAccount(ctx, userID, email, "y"); err != nil {
		t.Fatalf("KeepGuestAccount: %v", err)
	}
	if proven() {
		t.Fatal("keeping a guest account left a proof standing")
	}
	if err := repo.ConfirmEmailChange(ctx, userID, email); err != nil || !proven() {
		t.Fatalf("a confirmed email change isn't a proof: %v", err)
	}
}
