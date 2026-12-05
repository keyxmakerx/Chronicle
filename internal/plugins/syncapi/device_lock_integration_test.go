package syncapi

// BindDevice's conditional UPDATE is what tells the first world to lock a key
// from one that lost the race, so it runs against a migrated scratch schema.
// Skips (never fails) when no server is reachable.
//
//	tools/start-test-db.sh
//	CHRONICLE_TEST_DB_DSN='root@tcp(127.0.0.1:13306)/' go test ./internal/plugins/syncapi/ -run TestBindDeviceIntegration

import (
	"context"
	"testing"
	"time"
)

func TestBindDeviceIntegration_OnlyTheFirstWorldLocks(t *testing.T) {
	db := newSyncStatsScratchDB(t)
	ctx := context.Background()
	uid, cid := "u-lock-00000000000000000000000000001", "c-lock-00000000000000000000000000001"
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO users (id, email, display_name, password_hash) VALUES (?,?,?,?)`, []any{uid, "lock@example.test", "Ana", "x"}},
		{`INSERT INTO campaigns (id, name, slug, created_by) VALUES (?,?,?,?)`, []any{cid, "Locked", "locked", uid}},
		{`INSERT INTO api_keys (key_hash, key_prefix, user_id, campaign_id, name, permissions) VALUES (?,?,?,?,?,?)`,
			[]any{"h1", "chr_lock", uid, cid, "Foundry", `["read","write","sync"]`}},
	} {
		if _, err := db.Exec(q.sql, q.args...); err != nil {
			t.Fatalf("%s: %v", q.sql, err)
		}
	}
	var keyID int
	if err := db.QueryRow(`SELECT id FROM api_keys WHERE key_prefix = 'chr_lock'`).Scan(&keyID); err != nil {
		t.Fatal(err)
	}
	repo := NewSyncAPIRepository(db)
	now := time.Now().UTC()

	if locked, err := repo.BindDevice(ctx, keyID, "world-aaaa", now); err != nil || !locked {
		t.Fatalf("first world: locked=%v err=%v, want it to lock the key", locked, err)
	}
	if locked, err := repo.BindDevice(ctx, keyID, "world-bbbb", now); err != nil || locked {
		t.Fatalf("second world: locked=%v err=%v, want the key left as it was", locked, err)
	}
	key, err := repo.FindKeyByID(ctx, keyID)
	if err != nil || key.DeviceFingerprint == nil || *key.DeviceFingerprint != "world-aaaa" {
		t.Fatalf("key after both: %+v err=%v, want locked to world-aaaa", key, err)
	}
}
