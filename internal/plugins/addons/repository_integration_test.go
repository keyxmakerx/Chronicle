package addons

import (
	"context"
	"database/sql"
	"fmt"
	"math/rand"
	"os"
	"testing"

	"github.com/go-sql-driver/mysql"
)

// TestDB_UpsertKeepsDeprecated runs the boot-time upsert against MariaDB:
// a status changed in code propagates, an admin's "deprecated" stays. Skips
// when CHRONICLE_TEST_DB_DSN is unset (make test-db-up).
func TestDB_UpsertKeepsDeprecated(t *testing.T) {
	cfg, err := mysql.ParseDSN(os.Getenv("CHRONICLE_TEST_DB_DSN"))
	if os.Getenv("CHRONICLE_TEST_DB_DSN") == "" || err != nil {
		t.Skip("set CHRONICLE_TEST_DB_DSN to run the addon upsert test")
	}
	cfg.DBName = ""
	admin, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil || admin.Ping() != nil {
		t.Skip("no test DB server reachable")
	}
	t.Cleanup(func() { _ = admin.Close() })
	name := fmt.Sprintf("chronicle_addons_%06d", rand.Intn(1000000)) //nolint:gosec // test schema name
	if _, err := admin.Exec("CREATE DATABASE `" + name + "`"); err != nil {
		t.Skipf("cannot create scratch schema: %v", err)
	}
	t.Cleanup(func() { _, _ = admin.Exec("DROP DATABASE IF EXISTS `" + name + "`") })
	cfg.DBName = name
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(`CREATE TABLE addons (
		id INT AUTO_INCREMENT PRIMARY KEY, slug VARCHAR(100) NOT NULL UNIQUE, name VARCHAR(200) NOT NULL,
		description TEXT, version VARCHAR(50) NOT NULL, category ENUM('system','widget','integration','plugin') NOT NULL,
		status ENUM('active','planned','deprecated') NOT NULL, icon VARCHAR(100), author VARCHAR(200))`); err != nil {
		t.Fatal(err)
	}

	repo := NewAddonRepository(db)
	ctx := context.Background()
	upsert := func(slug string, status AddonStatus) string {
		t.Helper()
		if err := repo.Upsert(ctx, &Addon{Slug: slug, Name: slug, Version: "1", Category: CategoryPlugin, Status: status}); err != nil {
			t.Fatal(err)
		}
		var got string
		if err := db.QueryRow("SELECT status FROM addons WHERE slug = ?", slug).Scan(&got); err != nil {
			t.Fatal(err)
		}
		return got
	}

	upsert("new-feature", StatusPlanned)
	if got := upsert("new-feature", StatusActive); got != "active" {
		t.Errorf("planned in the table, active in code: got %s", got)
	}
	if _, err := db.Exec("UPDATE addons SET status = 'deprecated' WHERE slug = 'new-feature'"); err != nil {
		t.Fatal(err)
	}
	if got := upsert("new-feature", StatusActive); got != "deprecated" {
		t.Errorf("an admin's deprecated was overwritten with %s", got)
	}
}
