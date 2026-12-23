package auth

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// Whether an address has an account must not show in the answer to a wrong
// password, nor in how long it takes.
func TestLogin_DoesNotTellWhichAddressesHaveAccounts(t *testing.T) {
	hash, err := hashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	accounts := map[string]*User{
		"known@example.com":    {ID: "u1", Email: "known@example.com", PasswordHash: hash},
		"disabled@example.com": {ID: "u2", Email: "disabled@example.com", PasswordHash: hash, IsDisabled: true},
		"provider@example.com": {ID: "u3", Email: "provider@example.com"},
	}
	svc := newTestAuthService(&mockUserRepo{findByEmailFn: func(_ context.Context, email string) (*User, error) {
		if u := accounts[email]; u != nil {
			return u, nil
		}
		return nil, apperror.NewNotFound("user not found")
	}})
	took := func(email string) time.Duration {
		best := time.Hour
		for range 3 {
			at := time.Now()
			_, _, err := svc.Login(context.Background(), LoginInput{Email: email, Password: "wrong"})
			best = min(best, time.Since(at))
			assertAppError(t, err, 401)
			if err.Error() != apperror.NewUnauthorized("invalid email or password").Error() {
				t.Errorf("%s: answer %q", email, err)
			}
		}
		return best
	}
	known := took("known@example.com")
	for _, email := range []string{"nobody@example.com", "disabled@example.com", "provider@example.com"} {
		if d := took(email); d < known/4 {
			t.Errorf("%s refused in %v, an account in %v", email, d, known)
		}
	}
	// Whoever knows the password is told why it doesn't open.
	_, _, err = svc.Login(context.Background(), LoginInput{Email: "disabled@example.com", Password: "correct horse"})
	assertAppError(t, err, 403)
}

// Mailing a link takes long enough to tell an address with an account from
// one without, so the answer doesn't wait for it.
func TestInitiatePasswordReset_AnswersBeforeTheWork(t *testing.T) {
	looked := false
	svc := NewAuthService(&mockUserRepo{findByEmailFn: func(ctx context.Context, email string) (*User, error) {
		looked = true
		return &User{ID: "u1", Email: email}, ctx.Err()
	}}, nil, time.Hour).(*authService)
	var later func()
	svc.background = func(f func()) { later = f }
	mail := &mockMailSender{}
	svc.mail = mail
	ctx, cancel := context.WithCancel(context.Background())
	if err := svc.InitiatePasswordReset(ctx, "alice@example.com"); err != nil {
		t.Fatal(err)
	}
	if looked || mail.sendCount != 0 {
		t.Fatal("the answer waited for the look-up or the mail")
	}
	cancel() // The request is over by the time the work runs.
	later()
	if mail.sendCount != 1 {
		t.Errorf("sent %d mails, want 1", mail.sendCount)
	}
}

// Logs are read and shipped by more people than the accounts belong to.
func TestAuthLogsHoldNoAddresses(t *testing.T) {
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })
	svc, _ := newTestAuthServiceWithRedis(t, &mockUserRepo{findByEmailFn: func(_ context.Context, email string) (*User, error) {
		hash, err := hashPassword("correct horse")
		return &User{ID: "u1", Email: email, PasswordHash: hash}, err
	}})
	if _, err := svc.Register(context.Background(), RegisterInput{Email: "alice@example.com", DisplayName: "Alice", Password: "correct horse"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.Login(context.Background(), LoginInput{Email: "alice@example.com", Password: "correct horse"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.InitiatePasswordReset(context.Background(), "alice@example.com"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "user logged in") || strings.Contains(buf.String(), "alice@") {
		t.Errorf("log: %s", buf.String())
	}
}
