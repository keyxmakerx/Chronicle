// Runs the write rules and the repair against a real MariaDB when one is up:
//
//	tools/start-test-db.sh
//	CHRONICLE_TEST_DB_DSN='root@tcp(127.0.0.1:13306)/' go test ./internal/widgets/relations/ -run TextMetadata
package relations

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"testing"

	"github.com/go-sql-driver/mysql"
)

// A client that encodes metadata twice must not get a string stored, by any
// of the three writes.
func TestTextMetadataWrites(t *testing.T) {
	const twice = `"{\"quantity\":4}"`
	var created, updated, merged json.RawMessage
	repo := &mockRelationRepo{
		createFn: func(_ context.Context, rel *Relation) error {
			if created == nil {
				created = rel.Metadata
			}
			return nil
		},
		findByIDFn: func(context.Context, int) (*Relation, error) {
			return &Relation{ID: 7, Metadata: json.RawMessage(twice)}, nil
		},
		updateIfFn: func() (bool, error) { return true, nil },
	}
	svc := NewRelationService(textRepo{captureRepo{repo, &merged}, &updated})
	ctx := context.Background()

	if _, err := svc.Create(ctx, "c", "a", "b", "Has Item", "In Inventory Of", "u", json.RawMessage(twice)); err != nil {
		t.Fatal(err)
	}
	if err := svc.UpdateMetadata(ctx, 7, json.RawMessage(twice)); err != nil {
		t.Fatal(err)
	}
	// The row already holds a string: a one-key change keeps the rest.
	if err := svc.MergeMetadata(ctx, 7, map[string]json.RawMessage{"equipped": json.RawMessage(`true`)}); err != nil {
		t.Fatal(err)
	}
	for name, got := range map[string]string{"create": string(created), "update": string(updated)} {
		if got != `{"quantity":4}` {
			t.Errorf("%s stored %s", name, got)
		}
	}
	if string(merged) != `{"equipped":true,"quantity":4}` {
		t.Errorf("merge stored %s", merged)
	}

	for _, bad := range []string{`"hello"`, `"[1]"`, `"null"`} {
		if err := svc.UpdateMetadata(ctx, 7, json.RawMessage(bad)); err == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
}

type textRepo struct {
	captureRepo
	updated *json.RawMessage
}

func (r textRepo) UpdateMetadata(_ context.Context, _ int, m json.RawMessage) error {
	*r.updated = m
	return nil
}

func TestTextMetadataReconcile(t *testing.T) {
	raw := os.Getenv("CHRONICLE_TEST_DB_DSN")
	if raw == "" {
		t.Skip("set CHRONICLE_TEST_DB_DSN (make test-db-up)")
	}
	cfg, err := mysql.ParseDSN(raw)
	if err != nil {
		t.Fatal(err)
	}
	cfg.DBName = ""
	admin, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })
	name := fmt.Sprintf("chronicle_textmeta_%06d", rand.Intn(1000000)) //nolint:gosec // test schema name
	if _, err := admin.Exec("CREATE DATABASE `" + name + "`"); err != nil {
		t.Skipf("no test DB: %v", err)
	}
	t.Cleanup(func() { _, _ = admin.Exec("DROP DATABASE IF EXISTS `" + name + "`") })
	cfg.DBName = name
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	for _, q := range []string{
		`CREATE TABLE entity_relations (id INT PRIMARY KEY, metadata JSON)`,
		`INSERT INTO entity_relations VALUES
		   (1, '"{\\"quantity\\":4,\\"notes\\":\\"a \\\\\\"b\\\\\\"\\"}"'),
		   (2, '{"quantity":2}'), (3, '"just words"'), (4, NULL)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	store := NewRelationRepository(db).(TextMetadataStore)
	for run, want := range []int{1, 0} {
		n, err := ReconcileTextMetadata(context.Background(), store)
		if err != nil || n != want {
			t.Fatalf("run %d: repaired %d (%v), want %d", run, n, err, want)
		}
	}
	for id, want := range map[int]string{1: `{"quantity":4,"notes":"a \"b\""}`, 2: `{"quantity":2}`, 3: `"just words"`} {
		var got string
		if err := db.QueryRow(`SELECT metadata FROM entity_relations WHERE id = ?`, id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("row %d = %s, want %s", id, got, want)
		}
	}
}
