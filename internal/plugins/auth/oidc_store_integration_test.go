package auth

import (
	"context"
	"testing"
)

// TestOIDCStore_Hold_Integration runs the hold, keep and remove SQL against a
// real schema: a mock store can't show that the column exists, that FindIdentity
// reports it, or that one person can't touch another's link.
func TestOIDCStore_Hold_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}
	db := openAuthTestDB(t)
	defer db.Close()
	ctx := context.Background()
	store := NewOIDCStore(db)

	owner, other := authTestUUID(t), authTestUUID(t)
	for _, id := range []string{owner, other} {
		mustAuthExec(t, db, `INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, ?, ?)`,
			id, "hold-int-"+id+"@example.test", "Hold Int", "x")
		defer mustAuthExec(t, db, `DELETE FROM users WHERE id = ?`, id)
	}
	const iss = "https://idp.example.test"
	if err := store.LinkIdentity(ctx, owner, iss, "sub-a", "a@example.test"); err != nil {
		t.Fatal(err)
	}
	if err := store.LinkIdentity(ctx, owner, iss, "sub-b", "b@example.test"); err != nil {
		t.Fatal(err)
	}

	if _, held, err := store.FindIdentity(ctx, iss, "sub-a"); err != nil || held {
		t.Fatalf("fresh link: held=%v err=%v", held, err)
	}
	n, err := store.HoldIdentities(ctx, owner)
	if err != nil || n != 2 {
		t.Fatalf("hold: n=%d err=%v", n, err)
	}
	if n, _ := store.HoldIdentities(ctx, owner); n != 0 {
		t.Fatalf("holding again held %d more", n)
	}
	if _, held, _ := store.FindIdentity(ctx, iss, "sub-a"); !held {
		t.Fatal("FindIdentity did not report the hold")
	}
	list, err := store.ListIdentities(ctx, owner)
	if err != nil || len(list) != 2 || list[0].HeldAt == nil || list[0].ID == 0 {
		t.Fatalf("list = %+v, %v", list, err)
	}

	// Another account cannot keep or remove it.
	_ = store.KeepIdentity(ctx, other, list[0].ID)
	_ = store.RemoveIdentity(ctx, other, list[1].ID)
	if l, _ := store.ListIdentities(ctx, owner); len(l) != 2 || l[0].HeldAt == nil {
		t.Fatalf("another account changed the links: %+v", l)
	}

	if err := store.KeepIdentity(ctx, owner, list[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := store.RemoveIdentity(ctx, owner, list[1].ID); err != nil {
		t.Fatal(err)
	}
	l, _ := store.ListIdentities(ctx, owner)
	if len(l) != 1 || l[0].HeldAt != nil || l[0].Subject != "sub-a" {
		t.Fatalf("after keep and remove: %+v", l)
	}
}
