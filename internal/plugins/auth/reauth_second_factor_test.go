package auth

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// An account with two-factor on must give a code to change its password or
// its email, and to start linking a provider, as it does to delete itself.
func TestSensitiveAccountChangesAskForCodeWhenTwoFactorIsOn(t *testing.T) {
	type call func(r *oidcRig, code string) error
	changePassword := func(r *oidcRig, code string) error {
		_, err := r.svc.ChangePassword(context.Background(), "mara", "correct horse", "another horse", code, "", "")
		return err
	}
	changeEmail := func(r *oidcRig, code string) error {
		return r.svc.RequestEmailChange(context.Background(), "mara", "new@else.org", "correct horse", code)
	}
	linkProvider := func(r *oidcRig, code string) error {
		_, _, err := r.svc.BeginOIDCLink(context.Background(), "mara", "correct horse", code)
		return err
	}
	tests := []struct {
		name string
		do   call
	}{
		{"change password", changePassword},
		{"change email", changeEmail},
		{"link provider", linkProvider},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newOIDCRig(t)
			secret, _ := r.turnOn(t, "mara")
			assertAppError(t, tt.do(r, ""), http.StatusBadRequest)
			assertAppError(t, tt.do(r, "000000"), http.StatusUnauthorized)
			if err := tt.do(r, unusedCode(secret)); err != nil {
				t.Fatalf("with a right code: %v", err)
			}
		})
	}
}

// Without two-factor the code is not asked for, but the password still is.
func TestSensitiveAccountChangesStillAskForPassword(t *testing.T) {
	r := newOIDCRig(t)
	ctx := context.Background()
	if _, err := r.svc.ChangePassword(ctx, "mara", "wrong", "another horse", "", "", ""); err == nil {
		t.Fatal("changed password with a wrong current one")
	}
	if err := r.svc.RequestEmailChange(ctx, "mara", "new@else.org", "wrong", ""); err == nil {
		t.Fatal("changed email with a wrong password")
	}
	_, _, err := r.svc.BeginOIDCLink(ctx, "mara", "wrong", "")
	assertAppError(t, err, http.StatusBadRequest)
	if _, _, err := r.svc.BeginOIDCLink(ctx, "mara", "correct horse", ""); err != nil {
		t.Fatalf("link with the password alone: %v", err)
	}
}

// The old address hears about an email change, so a change the owner didn't
// ask for doesn't go unnoticed.
func TestEmailChangeNoticeGoesToOldAddress(t *testing.T) {
	r := newTwoFactorRig(t)
	var sent []string
	var bodies []string
	r.mail.sendMailFn = func(_ context.Context, to []string, _, body string) error {
		sent = append(sent, strings.Join(to, ","))
		bodies = append(bodies, body)
		return nil
	}
	if err := r.svc.RequestEmailChange(context.Background(), "mara", "new@else.org", "correct horse", ""); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 2 || sent[0] != "new@else.org" || sent[1] != "mara@example.com" {
		t.Fatalf("mail went to %v", sent)
	}
	if strings.Contains(bodies[1], "token=") {
		t.Fatal("the notice to the old address carries the verification link")
	}
}

// A provider email that only matches under the database's accent-blind
// comparison must neither link to nor collide with the existing account.
func TestOIDCLoginNeedsExactEmailMatch(t *testing.T) {
	tests := []struct {
		name    string
		email   string
		signup  bool
		regMode string
		wantErr bool
	}{
		{"exact match links", "mara@example.com", false, "invite", false},
		{"accent near-match does not link", "mará@example.com", false, "invite", true},
		{"accent near-match does not create a colliding account", "mará@example.com", true, "", true},
		{"accent near-match refused with sign-up on and invite mode", "mará@example.com", true, "invite", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newOIDCRig(t)
			// The database treats an accented address as the stored one.
			exact := r.repo.findByEmailFn
			r.repo.findByEmailFn = func(ctx context.Context, email string) (*User, error) {
				if email == "mará@example.com" {
					email = "mara@example.com"
				}
				return exact(ctx, email)
			}
			r.store.row.AllowSignup = tt.signup
			if tt.regMode != "" {
				r.svc.regPolicy = fakeRegPolicy{mode: tt.regMode}
			}
			r.op.claims = map[string]any{"sub": "sx", "email": tt.email, "email_verified": true}
			res, err := r.roundTrip(t, OIDCModeLogin, "", "", "good-code")
			if tt.wantErr {
				assertAppError(t, err, http.StatusForbidden)
				if err != nil && !strings.Contains(err.(*apperror.AppError).Message, "already uses this email") {
					t.Fatalf("message = %q", err.(*apperror.AppError).Message)
				}
				if len(r.store.links) != 0 || len(r.users) != 0 {
					t.Fatalf("linked or created anyway: links=%v users=%v", r.store.links, r.users)
				}
				return
			}
			if err != nil || res.User.ID != "mara" {
				t.Fatalf("sign-in: %+v, %v", res, err)
			}
		})
	}
}
