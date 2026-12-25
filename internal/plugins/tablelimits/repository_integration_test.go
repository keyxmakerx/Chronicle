package tablelimits

// Runs the hand-written SQL and the foreign keys on a migrated scratch schema.
// Skips when CHRONICLE_TEST_DB_DSN is unset or no server answers.
//
//	CHRONICLE_TEST_DB_DSN='root@tcp(127.0.0.1:13306)/' go test ./internal/plugins/tablelimits/ -run Integration

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/keyxmakerx/chronicle/internal/database"
)

func scratchDB(t *testing.T) *sql.DB {
	t.Helper()
	raw := os.Getenv("CHRONICLE_TEST_DB_DSN")
	if raw == "" {
		t.Skip("set CHRONICLE_TEST_DB_DSN to run the table limits repository tests")
	}
	cfg, err := mysql.ParseDSN(raw)
	if err != nil {
		t.Skipf("invalid CHRONICLE_TEST_DB_DSN: %v", err)
	}
	cfg.ParseTime, cfg.DBName = true, ""
	admin, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Skipf("no test DB: %v", err)
	}
	t.Cleanup(func() { admin.Close() })
	if err := admin.Ping(); err != nil {
		t.Skipf("no test DB reachable: %v", err)
	}
	name := fmt.Sprintf("chronicle_tablelimits_%06d", rand.Intn(1000000)) //nolint:gosec // scratch schema name
	if _, err := admin.Exec("CREATE DATABASE `" + name + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci"); err != nil {
		t.Skipf("cannot create scratch schema: %v", err)
	}
	t.Cleanup(func() { _, _ = admin.Exec("DROP DATABASE IF EXISTS `" + name + "`") })
	cfg.DBName = name
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatalf("open scratch: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	root, _ := filepath.Abs(filepath.Join("..", "..", ".."))
	if err := database.RunMigrations(db, cfg.FormatDSN(), filepath.Join(root, "db", "migrations")); err != nil {
		t.Fatalf("core migrations did not apply: %v", err)
	}
	sub, err := fs.Sub(MigrationsFS, database.PluginMigrationsSubdir)
	if err != nil {
		t.Fatal(err)
	}
	for _, res := range database.RunPluginMigrations(db, []database.PluginSchema{{Slug: PluginSlug, MigrationsFS: sub}}) {
		if !res.Healthy {
			t.Fatalf("migrations did not apply: %v", res.Error)
		}
	}
	return db
}

func TestLimitsIntegration(t *testing.T) {
	db, ctx := scratchDB(t), context.Background()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	id := func(n int) string { return fmt.Sprintf("00000000-0000-0000-0000-%012d", n) }
	own, pat, quinn, account, camp, other := id(1), id(2), id(3), id(4), id(5), id(6)
	for _, u := range []string{own, pat, quinn, account} {
		exec(`INSERT INTO users (id, email, display_name, password_hash) VALUES (?,?,?,'x')`, u, u+"@example.test", "N")
	}
	for i, c := range []string{camp, other} {
		exec(`INSERT INTO campaigns (id, name, slug, created_by) VALUES (?,'C',?,?)`, c, fmt.Sprint("c", i), own)
		exec(`INSERT INTO campaign_members (campaign_id, user_id, role) VALUES (?,?,'owner')`, c, own)
		exec(`INSERT INTO campaign_members (campaign_id, user_id, role) VALUES (?,?,'player')`, c, pat)
		exec(`INSERT INTO campaign_members (campaign_id, user_id, role) VALUES (?,?,'player')`, c, quinn)
	}
	repo := NewRepository(db)
	set := func(c, u string, r Row) {
		t.Helper()
		if err := repo.Set(ctx, c, u, r); err != nil {
			t.Fatal(err)
		}
	}
	combined := func(c string) Listing {
		t.Helper()
		rows, err := repo.Combined(ctx, c)
		if err != nil {
			t.Fatal(err)
		}
		return listing(rows)
	}

	set(camp, pat, Row{Topic: "torture", Level: Fade})
	set(camp, quinn, Row{Topic: "torture", Level: No})
	set(camp, pat, Row{Own: true, Topic: "Clowns", Level: Fade})
	set(camp, quinn, Row{Own: true, Topic: "clowns", Level: Fade})
	set(other, pat, Row{Own: true, Topic: "Elsewhere", Level: No})
	// An owner's leftovers from before they ran the game don't count.
	set(camp, own, Row{Own: true, Topic: "Leftover", Level: No})

	got := combined(camp)
	if !reflect.DeepEqual(got.No, []string{"Torture"}) || len(got.Fade) != 1 || !strings.EqualFold(got.Fade[0], "clowns") {
		t.Fatalf("combined = %+v", got)
	}
	mine, err := repo.ListOwn(ctx, camp, pat)
	if err != nil || len(mine) != 2 || mine[0] != (Row{Topic: "torture", Level: Fade}) {
		t.Fatalf("Pat's own = %+v, %v", mine, err)
	}
	set(camp, pat, Row{Topic: "torture", Level: Fine})
	if mine, _ = repo.ListOwn(ctx, camp, pat); len(mine) != 1 {
		t.Fatalf("after Fine = %+v", mine)
	}

	// A database error says nothing of whose or what.
	err = repo.Set(ctx, camp, id(99), Row{Own: true, Topic: "SECRETWORDS", Level: No})
	if err == nil || strings.Contains(err.Error(), "SECRETWORDS") || strings.Contains(err.Error(), id(99)) {
		t.Fatalf("a non-member's limit = %v", err)
	}

	// Two emoji are two topics.
	set(other, quinn, Row{Own: true, Topic: "🕷", Level: No})
	set(other, quinn, Row{Own: true, Topic: "🐍", Level: No})
	if l := combined(other); len(l.No) != 3 {
		t.Fatalf("emoji = %+v", l)
	}
	// A guest who is a member already keeps the stricter of the two answers,
	// and one who isn't is left to the membership's move.
	set(other, pat, Row{Topic: "torture", Level: No})
	set(other, quinn, Row{Topic: "torture", Level: Fade})
	for _, to := range []string{quinn, account} {
		if err := repo.CopyToMember(ctx, other, pat, to); err != nil {
			t.Fatal(err)
		}
	}
	if mine, _ = repo.ListOwn(ctx, other, quinn); len(mine) != 4 || mine[0] != (Row{Topic: "torture", Level: No}) {
		t.Fatalf("after the merge = %+v", mine)
	}
	// A guest's place becoming an account's carries the limits with it.
	exec(`UPDATE campaign_members SET user_id = ? WHERE campaign_id = ? AND user_id = ?`, account, camp, pat)
	if mine, _ = repo.ListOwn(ctx, camp, account); len(mine) != 1 {
		t.Fatalf("after the move = %+v", mine)
	}
	// Leaving takes them.
	exec(`DELETE FROM campaign_members WHERE campaign_id = ? AND user_id = ?`, camp, account)
	if mine, _ = repo.ListOwn(ctx, camp, account); len(mine) != 0 {
		t.Fatalf("after leaving = %+v", mine)
	}
	// So does deleting the account, everywhere.
	exec(`DELETE FROM users WHERE id = ?`, quinn)
	if l := combined(camp); !l.Empty() {
		t.Fatalf("after the account went = %+v", l)
	}

	now := time.Now()
	waiting := func(since time.Time) bool {
		t.Helper()
		yes, err := repo.PauseWaiting(ctx, camp, since)
		if err != nil {
			t.Fatal(err)
		}
		return yes
	}
	for range 2 {
		if err := repo.AskPause(ctx, camp, now); err != nil {
			t.Fatal(err)
		}
	}
	if !waiting(now.Add(-time.Minute)) || waiting(now.Add(time.Minute)) {
		t.Error("a pause waits from when it was asked, for as long as the caller allows")
	}
	if err := repo.SettlePause(ctx, camp); err != nil || waiting(now.Add(-time.Minute)) {
		t.Errorf("settled, still waiting (%v)", err)
	}
	// No column says who, or when a limit was set.
	for table, want := range map[string]string{"table_limits": "campaign_id,level,own,topic,user_id", "table_pauses": "asked_at,campaign_id"} {
		var cols string
		if err := db.QueryRow(`SELECT GROUP_CONCAT(column_name ORDER BY column_name) FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = ?`, table).Scan(&cols); err != nil || cols != want {
			t.Errorf("%s columns = %s (%v), want %s", table, cols, err, want)
		}
	}
}
