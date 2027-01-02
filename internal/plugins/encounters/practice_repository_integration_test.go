package encounters

import (
	"context"
	"testing"
)

// The practice table is keyed by campaign and person; an old practice clears
// on read, and one goes with its person's account.
func TestPracticeRepositoryIntegration(t *testing.T) {
	fx := newEncFixture(t)
	ctx := context.Background()
	repo := NewPracticeRepository(fx.db)
	second := "00000000-0000-0000-0000-000000000009"
	fx.exec(t, `INSERT INTO users (id, email, display_name, password_hash) VALUES (?,?,?,?)`, second, "q@example.test", "Q", "x")

	if ok, err := repo.CreatePractice(ctx, fx.campaign, fx.user, []byte(`{"name":"a"}`)); err != nil || !ok {
		t.Fatalf("create: ok=%v err=%v", ok, err)
	}
	if ok, err := repo.CreatePractice(ctx, fx.campaign, fx.user, []byte(`{"name":"b"}`)); err != nil || ok {
		t.Fatalf("a second practice must not be created: ok=%v err=%v", ok, err)
	}
	if _, found, _ := repo.GetPractice(ctx, fx.campaign, second); found {
		t.Fatal("another person must not read the practice")
	}
	if _, found, _ := repo.GetPractice(ctx, fx.other, fx.user); found {
		t.Fatal("another campaign must not read the practice")
	}
	if ok, err := repo.UpdatePractice(ctx, fx.campaign, second, []byte(`{}`), 1); err != nil || ok {
		t.Fatalf("another person must not update: ok=%v err=%v", ok, err)
	}
	if ok, err := repo.UpdatePractice(ctx, fx.campaign, fx.user, []byte(`{"name":"c"}`), 1); err != nil || !ok {
		t.Fatalf("update: ok=%v err=%v", ok, err)
	}
	if err := repo.ReplacePractice(ctx, fx.campaign, fx.user, []byte(`{"name":"d"}`)); err != nil {
		t.Fatalf("replace: %v", err)
	}
	got, found, err := repo.GetPractice(ctx, fx.campaign, fx.user)
	if err != nil || !found || got.Version != 3 || string(got.Data) != `{"name":"d"}` {
		t.Fatalf("after replace: %+v found=%v err=%v", got, found, err)
	}
	if _, ended, _ := repo.EndPractice(ctx, fx.campaign, second); ended {
		t.Fatal("another person must not end the practice")
	}
	if r, ended, err := repo.EndPractice(ctx, fx.campaign, fx.user); err != nil || !ended || string(r.Data) != `{"name":"d"}` {
		t.Fatalf("end: %+v ended=%v err=%v", r, ended, err)
	}

	// A practice untouched for a day reads as none.
	if ok, _ := repo.CreatePractice(ctx, fx.campaign, fx.user, []byte(`{}`)); !ok {
		t.Fatal("create again")
	}
	fx.exec(t, `UPDATE encounter_practice_runs SET updated_at = NOW() - INTERVAL 2 DAY WHERE user_id = ?`, fx.user)
	if _, found, _ := repo.GetPractice(ctx, fx.campaign, fx.user); found {
		t.Fatal("an old practice must clear on read")
	}

	// It goes with the person's account.
	if ok, _ := repo.CreatePractice(ctx, fx.campaign, second, []byte(`{}`)); !ok {
		t.Fatal("create for the second person")
	}
	fx.exec(t, `DELETE FROM users WHERE id = ?`, second)
	var n int
	if err := fx.db.QueryRow(`SELECT COUNT(*) FROM encounter_practice_runs WHERE user_id = ?`, second).Scan(&n); err != nil || n != 0 {
		t.Fatalf("practice outlived its account: n=%d err=%v", n, err)
	}
}
