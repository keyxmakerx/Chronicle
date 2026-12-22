package auth

import (
	"context"
	"testing"
	"time"
)

// A new password stops every link sent before it, and a confirmed email
// change stops the reset links sent to the old address. Skipped under -short.
func TestPasswordAndEmailChangeVoidOldLinks_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}
	db := openAuthTestDB(t)
	defer db.Close()
	ctx := context.Background()
	repo := NewUserRepository(db)
	id := authTestUUID(t)
	mustAuthExec(t, db, `INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, ?, ?)`,
		id, "links-"+id+"@example.test", "Links", "x")
	defer mustAuthExec(t, db, `DELETE FROM users WHERE id = ?`, id)

	later := time.Now().UTC().Add(time.Hour)
	verify, reset := hashToken("v"+id), hashToken("r"+id)
	if err := repo.SetPendingEmail(ctx, id, "other-"+id+"@example.test", verify, later); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateResetToken(ctx, id, "links-"+id+"@example.test", reset, later); err != nil {
		t.Fatal(err)
	}
	if err := repo.UpdatePassword(ctx, id, "y"); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := repo.FindByEmailVerifyToken(ctx, verify); err == nil {
		t.Error("the email change link still works after a new password")
	}
	if _, _, _, _, err := repo.FindResetToken(ctx, reset); err == nil {
		t.Error("the old reset link still works after a new password")
	}

	if err := repo.CreateResetToken(ctx, id, "links-"+id+"@example.test", reset, later); err != nil {
		t.Fatal(err)
	}
	if err := repo.ConfirmEmailChange(ctx, id, "new-"+id+"@example.test"); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := repo.FindResetToken(ctx, reset); err == nil {
		t.Error("a reset link sent to the old address still works")
	}
}
