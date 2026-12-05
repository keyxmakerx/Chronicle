package auth

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/notifyprefs"
	"github.com/redis/go-redis/v9"
)

// --- Mock Repository ---

// mockUserRepo implements UserRepository for testing.
type mockUserRepo struct {
	viewPrefs            []byte
	notifyPrefs          map[string][]byte
	anonymized           []string
	totpSecret           map[string]*string
	totpEnabled          map[string]bool
	recoveryCodes        map[string]map[string]bool // user -> hash -> used
	createFn             func(ctx context.Context, user *User) error
	findByIDFn           func(ctx context.Context, id string) (*User, error)
	findByEmailFn        func(ctx context.Context, email string) (*User, error)
	emailExistsFn        func(ctx context.Context, email string) (bool, error)
	updateLastLoginFn    func(ctx context.Context, id string) error
	updatePasswordFn     func(ctx context.Context, userID, passwordHash string) error
	createResetTokenFn   func(ctx context.Context, userID, email, tokenHash string, expiresAt time.Time) error
	findResetTokenFn     func(ctx context.Context, tokenHash string) (string, string, time.Time, *time.Time, error)
	markResetTokenUsedFn func(ctx context.Context, tokenHash string) (bool, error)
	keepGuestFn          func(ctx context.Context, userID, email, passwordHash string) error
	campaignGuests       map[string][]string
	seen                 []string
	proven               []string        // "user|email" per MarkEmailProven call
	unproven             map[string]bool // ids the two-factor rig reads as never proven
	listUsersFn          func(ctx context.Context, offset, limit int) ([]User, int, error)
	updateIsAdminFn      func(ctx context.Context, id string, isAdmin bool) error
	countUsersFn         func(ctx context.Context) (int, error)
	countAdminsFn        func(ctx context.Context) (int, error)
	updateIsDisabledFn   func(ctx context.Context, id string, isDisabled bool) error
	updateAvatarPathFn   func(ctx context.Context, userID string, avatarPath *string) error
}

func (m *mockUserRepo) Create(ctx context.Context, user *User) error {
	if m.createFn != nil {
		return m.createFn(ctx, user)
	}
	return nil
}

func (m *mockUserRepo) FindByID(ctx context.Context, id string) (*User, error) {
	if m.findByIDFn != nil {
		return m.findByIDFn(ctx, id)
	}
	return nil, apperror.NewNotFound("user not found")
}

func (m *mockUserRepo) FindByEmail(ctx context.Context, email string) (*User, error) {
	if m.findByEmailFn != nil {
		return m.findByEmailFn(ctx, email)
	}
	return nil, apperror.NewNotFound("user not found")
}

func (m *mockUserRepo) EmailExists(ctx context.Context, email string) (bool, error) {
	if m.emailExistsFn != nil {
		return m.emailExistsFn(ctx, email)
	}
	return false, nil
}

func (m *mockUserRepo) UpdateLastLogin(ctx context.Context, id string) error {
	if m.updateLastLoginFn != nil {
		return m.updateLastLoginFn(ctx, id)
	}
	return nil
}

func (m *mockUserRepo) UpdatePassword(ctx context.Context, userID, passwordHash string) error {
	if m.updatePasswordFn != nil {
		return m.updatePasswordFn(ctx, userID, passwordHash)
	}
	return nil
}

func (m *mockUserRepo) CreateResetToken(ctx context.Context, userID, email, tokenHash string, expiresAt time.Time) error {
	if m.createResetTokenFn != nil {
		return m.createResetTokenFn(ctx, userID, email, tokenHash, expiresAt)
	}
	return nil
}

func (m *mockUserRepo) FindResetToken(ctx context.Context, tokenHash string) (string, string, time.Time, *time.Time, error) {
	if m.findResetTokenFn != nil {
		return m.findResetTokenFn(ctx, tokenHash)
	}
	return "", "", time.Time{}, nil, apperror.NewNotFound("token not found")
}

func (m *mockUserRepo) MarkResetTokenUsed(ctx context.Context, tokenHash string) (bool, error) {
	if m.markResetTokenUsedFn != nil {
		return m.markResetTokenUsedFn(ctx, tokenHash)
	}
	return true, nil
}

func (m *mockUserRepo) ListUsers(ctx context.Context, offset, limit int) ([]User, int, error) {
	if m.listUsersFn != nil {
		return m.listUsersFn(ctx, offset, limit)
	}
	return nil, 0, nil
}

func (m *mockUserRepo) SearchUsers(ctx context.Context, opts UserSearchOptions) ([]User, error) {
	return nil, nil
}

func (m *mockUserRepo) CountUserFilters(ctx context.Context, query string) (UserFilterCounts, error) {
	return UserFilterCounts{}, nil
}

func (m *mockUserRepo) UpdateIsAdmin(ctx context.Context, id string, isAdmin bool) error {
	if m.updateIsAdminFn != nil {
		return m.updateIsAdminFn(ctx, id, isAdmin)
	}
	return nil
}

func (m *mockUserRepo) CountUsers(ctx context.Context) (int, error) {
	if m.countUsersFn != nil {
		return m.countUsersFn(ctx)
	}
	return 0, nil
}

func (m *mockUserRepo) CountAdmins(ctx context.Context) (int, error) {
	if m.countAdminsFn != nil {
		return m.countAdminsFn(ctx)
	}
	return 0, nil
}

func (m *mockUserRepo) UpdateIsDisabled(ctx context.Context, id string, isDisabled bool) error {
	if m.updateIsDisabledFn != nil {
		return m.updateIsDisabledFn(ctx, id, isDisabled)
	}
	return nil
}

func (m *mockUserRepo) UpdateTimezone(ctx context.Context, userID, timezone string) error {
	return nil
}

func (m *mockUserRepo) GetTimezonesByIDs(ctx context.Context, userIDs []string) (map[string]string, error) {
	return map[string]string{}, nil
}

func (m *mockUserRepo) GetViewPrefs(ctx context.Context, userID string) ([]byte, error) {
	return m.viewPrefs, nil
}

func (m *mockUserRepo) SetViewPrefs(ctx context.Context, userID string, prefs []byte) error {
	m.viewPrefs = prefs
	return nil
}

func (m *mockUserRepo) GetNotifyPrefs(ctx context.Context, userID string) ([]byte, error) {
	return m.notifyPrefs[userID], nil
}

func (m *mockUserRepo) SetNotifyPrefs(ctx context.Context, userID string, prefs []byte) error {
	if m.notifyPrefs == nil {
		m.notifyPrefs = map[string][]byte{}
	}
	m.notifyPrefs[userID] = prefs
	return nil
}

func (m *mockUserRepo) ListNotifyPrefs(ctx context.Context, userIDs []string) (map[string][]byte, error) {
	out := map[string][]byte{}
	for _, id := range userIDs {
		if raw, ok := m.notifyPrefs[id]; ok {
			out[id] = raw
		}
	}
	return out, nil
}

func (m *mockUserRepo) AnonymizeUser(ctx context.Context, userID, email, displayName, passwordHash string) error {
	m.anonymized = append(m.anonymized, userID+"|"+email+"|"+displayName)
	return nil
}

func (m *mockUserRepo) SetTOTP(ctx context.Context, userID string, encryptedSecret *string, enabled bool) error {
	if m.totpSecret == nil {
		m.totpSecret, m.totpEnabled = map[string]*string{}, map[string]bool{}
	}
	m.totpSecret[userID], m.totpEnabled[userID] = encryptedSecret, enabled
	return nil
}

func (m *mockUserRepo) ReplaceRecoveryCodes(ctx context.Context, userID string, hashes []string) error {
	if m.recoveryCodes == nil {
		m.recoveryCodes = map[string]map[string]bool{}
	}
	set := map[string]bool{}
	for _, h := range hashes {
		set[h] = false
	}
	m.recoveryCodes[userID] = set
	return nil
}

func (m *mockUserRepo) UseRecoveryCode(ctx context.Context, userID, hash string) (bool, error) {
	used, ok := m.recoveryCodes[userID][hash]
	if !ok || used {
		return false, nil
	}
	m.recoveryCodes[userID][hash] = true
	return true, nil
}

func (m *mockUserRepo) CountRecoveryCodes(ctx context.Context, userID string) (int, error) {
	n := 0
	for _, used := range m.recoveryCodes[userID] {
		if !used {
			n++
		}
	}
	return n, nil
}

func (m *mockUserRepo) KeepGuestAccount(ctx context.Context, userID, email, passwordHash string) error {
	if m.keepGuestFn != nil {
		return m.keepGuestFn(ctx, userID, email, passwordHash)
	}
	return nil
}

func (m *mockUserRepo) ListCampaignGuests(ctx context.Context, campaignID string) ([]string, error) {
	return m.campaignGuests[campaignID], nil
}

func (m *mockUserRepo) TouchLastSeen(ctx context.Context, userID string) error {
	m.seen = append(m.seen, userID)
	return nil
}

func (m *mockUserRepo) UpdateDisplayName(ctx context.Context, userID, displayName string) error {
	return nil
}

func (m *mockUserRepo) UpdateAvatarPath(ctx context.Context, userID string, avatarPath *string) error {
	if m.updateAvatarPathFn != nil {
		return m.updateAvatarPathFn(ctx, userID, avatarPath)
	}
	return nil
}

func (m *mockUserRepo) ListLegacyAvatarPaths(ctx context.Context, prefix string) (map[string]string, error) {
	return nil, nil
}

func (m *mockUserRepo) ClearAvatarPathIfMatches(ctx context.Context, userID, expectedPath string) (bool, error) {
	return false, nil
}

func (m *mockUserRepo) SetPendingEmail(ctx context.Context, userID, pendingEmail, tokenHash string, expiresAt time.Time) error {
	return nil
}

func (m *mockUserRepo) FindByEmailVerifyToken(ctx context.Context, tokenHash string) (string, string, time.Time, error) {
	return "", "", time.Time{}, nil
}

func (m *mockUserRepo) ConfirmEmailChange(ctx context.Context, userID, newEmail string) error {
	return nil
}

func (m *mockUserRepo) MarkEmailProven(_ context.Context, userID, email string) error {
	m.proven = append(m.proven, userID+"|"+email)
	return nil
}

// --- Mock Mail Sender ---

// mockMailSender implements MailSender for testing.
type mockMailSender struct {
	sendMailFn     func(ctx context.Context, to []string, subject, body string) error
	isConfiguredFn func(ctx context.Context) bool
	// Capture fields for assertions.
	lastTo      []string
	lastSubject string
	lastBody    string
	sendCount   int
}

func (m *mockMailSender) SendMail(ctx context.Context, to []string, subject, body string) error {
	m.lastTo = to
	m.lastSubject = subject
	m.lastBody = body
	m.sendCount++
	if m.sendMailFn != nil {
		return m.sendMailFn(ctx, to, subject, body)
	}
	return nil
}

func (m *mockMailSender) IsConfigured(ctx context.Context) bool {
	if m.isConfiguredFn != nil {
		return m.isConfiguredFn(ctx)
	}
	return true
}

// --- Test Helpers ---

// newTestAuthService creates an authService with a mock repo and no Redis
// (password reset tests don't need Redis; register/login Redis paths are
// tested separately in integration tests).
func newTestAuthService(repo *mockUserRepo) *authService {
	return &authService{
		repo:       repo,
		sessionTTL: 24 * time.Hour,
	}
}

// assertAppError checks that err is an *apperror.AppError with the expected code.
func assertAppError(t *testing.T, err error, expectedCode int) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error with code %d, got nil", expectedCode)
	}
	var appErr *apperror.AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("expected *apperror.AppError, got %T: %v", err, err)
	}
	if appErr.Code != expectedCode {
		t.Errorf("expected status %d, got %d (message: %s)", expectedCode, appErr.Code, appErr.Message)
	}
}

// --- Register Tests ---

func TestRegister_Success(t *testing.T) {
	repo := &mockUserRepo{
		emailExistsFn: func(ctx context.Context, email string) (bool, error) {
			return false, nil
		},
		countUsersFn: func(ctx context.Context) (int, error) {
			return 1, nil // Not the first user.
		},
		createFn: func(ctx context.Context, user *User) error {
			if user.Email != "alice@example.com" {
				t.Errorf("expected email alice@example.com, got %s", user.Email)
			}
			if user.DisplayName != "Alice" {
				t.Errorf("expected display name Alice, got %s", user.DisplayName)
			}
			if user.IsAdmin {
				t.Error("expected non-admin user")
			}
			if user.PasswordHash == "" {
				t.Error("expected password hash to be set")
			}
			return nil
		},
	}

	svc := newTestAuthService(repo)
	user, err := svc.Register(context.Background(), RegisterInput{
		Email:       "Alice@Example.com",
		DisplayName: "Alice",
		Password:    "secure-password-123",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if user == nil {
		t.Fatal("expected user, got nil")
	}
	if user.ID == "" {
		t.Error("expected user ID to be generated")
	}
}

func TestRegister_FirstUserBecomesAdmin(t *testing.T) {
	repo := &mockUserRepo{
		emailExistsFn: func(ctx context.Context, email string) (bool, error) {
			return false, nil
		},
		countUsersFn: func(ctx context.Context) (int, error) {
			return 0, nil // First user.
		},
	}

	svc := newTestAuthService(repo)
	user, err := svc.Register(context.Background(), RegisterInput{
		Email:       "admin@example.com",
		DisplayName: "Admin",
		Password:    "secure-password-123",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !user.IsAdmin {
		t.Error("expected first user to be admin")
	}
}

func TestRegister_DuplicateEmail(t *testing.T) {
	repo := &mockUserRepo{
		emailExistsFn: func(ctx context.Context, email string) (bool, error) {
			return true, nil
		},
	}

	svc := newTestAuthService(repo)
	_, err := svc.Register(context.Background(), RegisterInput{
		Email:       "taken@example.com",
		DisplayName: "Test",
		Password:    "secure-password-123",
	})
	assertAppError(t, err, 409)
}

func TestRegister_EmailCheckError(t *testing.T) {
	repo := &mockUserRepo{
		emailExistsFn: func(ctx context.Context, email string) (bool, error) {
			return false, errors.New("db connection lost")
		},
	}

	svc := newTestAuthService(repo)
	_, err := svc.Register(context.Background(), RegisterInput{
		Email:       "test@example.com",
		DisplayName: "Test",
		Password:    "secure-password-123",
	})
	assertAppError(t, err, 500)
}

func TestRegister_CreateError(t *testing.T) {
	repo := &mockUserRepo{
		emailExistsFn: func(ctx context.Context, email string) (bool, error) {
			return false, nil
		},
		countUsersFn: func(ctx context.Context) (int, error) {
			return 1, nil
		},
		createFn: func(ctx context.Context, user *User) error {
			return errors.New("db write error")
		},
	}

	svc := newTestAuthService(repo)
	_, err := svc.Register(context.Background(), RegisterInput{
		Email:       "test@example.com",
		DisplayName: "Test",
		Password:    "secure-password-123",
	})
	assertAppError(t, err, 500)
}

func TestRegister_EmailNormalization(t *testing.T) {
	var capturedEmail string
	repo := &mockUserRepo{
		emailExistsFn: func(ctx context.Context, email string) (bool, error) {
			return false, nil
		},
		countUsersFn: func(ctx context.Context) (int, error) {
			return 1, nil
		},
		createFn: func(ctx context.Context, user *User) error {
			capturedEmail = user.Email
			return nil
		},
	}

	svc := newTestAuthService(repo)
	_, err := svc.Register(context.Background(), RegisterInput{
		Email:       "  Alice@EXAMPLE.com  ",
		DisplayName: "Alice",
		Password:    "secure-password-123",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if capturedEmail != "alice@example.com" {
		t.Errorf("expected normalized email alice@example.com, got %s", capturedEmail)
	}
}

// --- Password Hashing Tests ---

func TestHashAndVerifyPassword(t *testing.T) {
	password := "my-secret-password-123"

	hash, err := hashPassword(password)
	if err != nil {
		t.Fatalf("hashPassword failed: %v", err)
	}
	if hash == "" {
		t.Fatal("expected non-empty hash")
	}

	// Correct password should verify.
	if !verifyPassword(password, hash) {
		t.Error("expected correct password to verify")
	}

	// Wrong password should not verify.
	if verifyPassword("wrong-password", hash) {
		t.Error("expected wrong password to fail verification")
	}
}

func TestVerifyPassword_InvalidHash(t *testing.T) {
	tests := []struct {
		name string
		hash string
	}{
		{"empty string", ""},
		{"random text", "not-a-hash"},
		{"too few parts", "$argon2id$v=19$m=65536"},
		{"corrupted salt", "$argon2id$v=19$m=65536,t=3,p=4$!!!invalid$aGFzaA"},
		{"corrupted hash", "$argon2id$v=19$m=65536,t=3,p=4$c2FsdA$!!!invalid"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if verifyPassword("password", tt.hash) {
				t.Error("expected invalid hash to fail verification")
			}
		})
	}
}

func TestHashPassword_UniqueSalts(t *testing.T) {
	hash1, err := hashPassword("same-password")
	if err != nil {
		t.Fatalf("hashPassword failed: %v", err)
	}
	hash2, err := hashPassword("same-password")
	if err != nil {
		t.Fatalf("hashPassword failed: %v", err)
	}
	if hash1 == hash2 {
		t.Error("expected different salts to produce different hashes")
	}
}

// --- Password Reset Tests ---

func TestInitiatePasswordReset_Success(t *testing.T) {
	var capturedTokenHash string
	mail := &mockMailSender{}
	repo := &mockUserRepo{
		findByEmailFn: func(ctx context.Context, email string) (*User, error) {
			return &User{ID: "user-123", Email: "alice@example.com"}, nil
		},
		createResetTokenFn: func(ctx context.Context, userID, email, tokenHash string, expiresAt time.Time) error {
			if userID != "user-123" {
				t.Errorf("expected user-123, got %s", userID)
			}
			if email != "alice@example.com" {
				t.Errorf("expected alice@example.com, got %s", email)
			}
			if tokenHash == "" {
				t.Error("expected non-empty token hash")
			}
			capturedTokenHash = tokenHash
			// Verify expiry is roughly 1 hour from now.
			untilExpiry := time.Until(expiresAt)
			if untilExpiry < 55*time.Minute || untilExpiry > 65*time.Minute {
				t.Errorf("expected expiry ~1 hour, got %v", untilExpiry)
			}
			return nil
		},
	}

	svc := newTestAuthService(repo)
	svc.mail = mail
	svc.baseURL = "https://chronicle.example.com"

	err := svc.InitiatePasswordReset(context.Background(), "alice@example.com")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify email was sent.
	if mail.sendCount != 1 {
		t.Errorf("expected 1 email sent, got %d", mail.sendCount)
	}
	if len(mail.lastTo) != 1 || mail.lastTo[0] != "alice@example.com" {
		t.Errorf("expected email to alice@example.com, got %v", mail.lastTo)
	}
	if mail.lastSubject == "" {
		t.Error("expected non-empty subject")
	}

	// Token hash in DB should not be empty.
	if capturedTokenHash == "" {
		t.Error("expected token hash to be stored")
	}
}

func TestInitiatePasswordReset_UnknownEmail(t *testing.T) {
	repo := &mockUserRepo{
		findByEmailFn: func(ctx context.Context, email string) (*User, error) {
			return nil, apperror.NewNotFound("user not found")
		},
	}
	mail := &mockMailSender{}

	svc := newTestAuthService(repo)
	svc.mail = mail

	// Should return nil (no error) to prevent email enumeration.
	err := svc.InitiatePasswordReset(context.Background(), "unknown@example.com")
	if err != nil {
		t.Fatalf("expected nil error for unknown email, got: %v", err)
	}

	// No email should have been sent.
	if mail.sendCount != 0 {
		t.Errorf("expected no emails sent for unknown user, got %d", mail.sendCount)
	}
}

func TestInitiatePasswordReset_TokenStorageError(t *testing.T) {
	repo := &mockUserRepo{
		findByEmailFn: func(ctx context.Context, email string) (*User, error) {
			return &User{ID: "user-123", Email: "alice@example.com"}, nil
		},
		createResetTokenFn: func(ctx context.Context, userID, email, tokenHash string, expiresAt time.Time) error {
			return errors.New("db error")
		},
	}

	svc := newTestAuthService(repo)
	err := svc.InitiatePasswordReset(context.Background(), "alice@example.com")
	assertAppError(t, err, 500)
}

func TestInitiatePasswordReset_NoMailSender(t *testing.T) {
	var tokenStored bool
	repo := &mockUserRepo{
		findByEmailFn: func(ctx context.Context, email string) (*User, error) {
			return &User{ID: "user-123", Email: "alice@example.com"}, nil
		},
		createResetTokenFn: func(ctx context.Context, userID, email, tokenHash string, expiresAt time.Time) error {
			tokenStored = true
			return nil
		},
	}

	// No mail sender configured -- should still succeed (token stored, no email).
	svc := newTestAuthService(repo)
	err := svc.InitiatePasswordReset(context.Background(), "alice@example.com")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !tokenStored {
		t.Error("expected token to be stored even without mail sender")
	}
}

func TestInitiatePasswordReset_EmailNormalization(t *testing.T) {
	var capturedEmail string
	repo := &mockUserRepo{
		findByEmailFn: func(ctx context.Context, email string) (*User, error) {
			capturedEmail = email
			return &User{ID: "user-123", Email: email}, nil
		},
		createResetTokenFn: func(ctx context.Context, userID, email, tokenHash string, expiresAt time.Time) error {
			return nil
		},
	}

	svc := newTestAuthService(repo)
	_ = svc.InitiatePasswordReset(context.Background(), "  ALICE@Example.COM  ")
	if capturedEmail != "alice@example.com" {
		t.Errorf("expected normalized email, got %s", capturedEmail)
	}
}

func TestValidateResetToken_Valid(t *testing.T) {
	plainToken := "abcdef1234567890abcdef1234567890abcdef1234567890abcdef1234567890"
	expectedHash := hashToken(plainToken)

	repo := &mockUserRepo{
		findResetTokenFn: func(ctx context.Context, tokenHash string) (string, string, time.Time, *time.Time, error) {
			if tokenHash != expectedHash {
				t.Errorf("expected hash %s, got %s", expectedHash, tokenHash)
			}
			return "user-123", "alice@example.com", time.Now().Add(30 * time.Minute), nil, nil
		},
	}

	svc := newTestAuthService(repo)
	email, err := svc.ValidateResetToken(context.Background(), plainToken)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if email != "alice@example.com" {
		t.Errorf("expected alice@example.com, got %s", email)
	}
}

func TestValidateResetToken_NotFound(t *testing.T) {
	repo := &mockUserRepo{
		findResetTokenFn: func(ctx context.Context, tokenHash string) (string, string, time.Time, *time.Time, error) {
			return "", "", time.Time{}, nil, apperror.NewNotFound("not found")
		},
	}

	svc := newTestAuthService(repo)
	_, err := svc.ValidateResetToken(context.Background(), "invalid-token")
	assertAppError(t, err, 400)
}

func TestValidateResetToken_AlreadyUsed(t *testing.T) {
	usedAt := time.Now().Add(-10 * time.Minute)
	repo := &mockUserRepo{
		findResetTokenFn: func(ctx context.Context, tokenHash string) (string, string, time.Time, *time.Time, error) {
			return "user-123", "alice@example.com", time.Now().Add(30 * time.Minute), &usedAt, nil
		},
	}

	svc := newTestAuthService(repo)
	_, err := svc.ValidateResetToken(context.Background(), "some-token")
	assertAppError(t, err, 400)
}

func TestValidateResetToken_Expired(t *testing.T) {
	repo := &mockUserRepo{
		findResetTokenFn: func(ctx context.Context, tokenHash string) (string, string, time.Time, *time.Time, error) {
			return "user-123", "alice@example.com", time.Now().Add(-10 * time.Minute), nil, nil
		},
	}

	svc := newTestAuthService(repo)
	_, err := svc.ValidateResetToken(context.Background(), "expired-token")
	assertAppError(t, err, 400)
}

func TestResetPassword_Success(t *testing.T) {
	var updatedHash string
	var tokenMarkedUsed bool

	repo := &mockUserRepo{
		findResetTokenFn: func(ctx context.Context, tokenHash string) (string, string, time.Time, *time.Time, error) {
			return "user-123", "alice@example.com", time.Now().Add(30 * time.Minute), nil, nil
		},
		updatePasswordFn: func(ctx context.Context, userID, passwordHash string) error {
			if userID != "user-123" {
				t.Errorf("expected user-123, got %s", userID)
			}
			updatedHash = passwordHash
			return nil
		},
		markResetTokenUsedFn: func(ctx context.Context, tokenHash string) (bool, error) {
			tokenMarkedUsed = true
			return true, nil
		},
	}

	svc := newTestAuthService(repo)
	err := svc.ResetPassword(context.Background(), "valid-token", "new-secure-password")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Password hash should have been updated.
	if updatedHash == "" {
		t.Error("expected password hash to be updated")
	}
	// Verify the new hash works with the new password.
	if !verifyPassword("new-secure-password", updatedHash) {
		t.Error("expected new password to verify against updated hash")
	}
	// Token should have been marked as used.
	if !tokenMarkedUsed {
		t.Error("expected token to be marked as used")
	}
}

// Using an emailed reset link proves the inbox it was sent to.
func TestResetPassword_ProvesTheEmailItWasSentTo(t *testing.T) {
	repo := &mockUserRepo{
		findResetTokenFn: func(context.Context, string) (string, string, time.Time, *time.Time, error) {
			return "user-123", "alice@example.com", time.Now().Add(30 * time.Minute), nil, nil
		},
		markResetTokenUsedFn: func(context.Context, string) (bool, error) { return true, nil },
	}
	svc := newTestAuthService(repo)
	if err := svc.ResetPassword(context.Background(), "valid-token", "new-secure-password"); err != nil {
		t.Fatal(err)
	}
	if len(repo.proven) != 1 || repo.proven[0] != "user-123|alice@example.com" {
		t.Fatalf("proven = %v", repo.proven)
	}
}

func TestResetPassword_InvalidToken(t *testing.T) {
	repo := &mockUserRepo{
		findResetTokenFn: func(ctx context.Context, tokenHash string) (string, string, time.Time, *time.Time, error) {
			return "", "", time.Time{}, nil, apperror.NewNotFound("not found")
		},
	}

	svc := newTestAuthService(repo)
	err := svc.ResetPassword(context.Background(), "bad-token", "new-password")
	assertAppError(t, err, 400)
}

func TestResetPassword_UsedToken(t *testing.T) {
	usedAt := time.Now().Add(-5 * time.Minute)
	repo := &mockUserRepo{
		findResetTokenFn: func(ctx context.Context, tokenHash string) (string, string, time.Time, *time.Time, error) {
			return "user-123", "alice@example.com", time.Now().Add(30 * time.Minute), &usedAt, nil
		},
	}

	svc := newTestAuthService(repo)
	err := svc.ResetPassword(context.Background(), "used-token", "new-password")
	assertAppError(t, err, 400)
}

func TestResetPassword_ExpiredToken(t *testing.T) {
	repo := &mockUserRepo{
		findResetTokenFn: func(ctx context.Context, tokenHash string) (string, string, time.Time, *time.Time, error) {
			return "user-123", "alice@example.com", time.Now().Add(-10 * time.Minute), nil, nil
		},
	}

	svc := newTestAuthService(repo)
	err := svc.ResetPassword(context.Background(), "expired-token", "new-password")
	assertAppError(t, err, 400)
}

func TestResetPassword_UpdatePasswordError(t *testing.T) {
	repo := &mockUserRepo{
		findResetTokenFn: func(ctx context.Context, tokenHash string) (string, string, time.Time, *time.Time, error) {
			return "user-123", "alice@example.com", time.Now().Add(30 * time.Minute), nil, nil
		},
		updatePasswordFn: func(ctx context.Context, userID, passwordHash string) error {
			return errors.New("db write error")
		},
	}

	svc := newTestAuthService(repo)
	err := svc.ResetPassword(context.Background(), "valid-token", "new-password")
	assertAppError(t, err, 500)
}

// --- Hash Token Tests ---

func TestHashToken_Deterministic(t *testing.T) {
	token := "test-token-12345"
	hash1 := hashToken(token)
	hash2 := hashToken(token)
	if hash1 != hash2 {
		t.Error("expected hashToken to be deterministic")
	}
}

func TestHashToken_DifferentInputs(t *testing.T) {
	hash1 := hashToken("token-a")
	hash2 := hashToken("token-b")
	if hash1 == hash2 {
		t.Error("expected different tokens to produce different hashes")
	}
}

func TestHashToken_Length(t *testing.T) {
	hash := hashToken("any-token")
	// SHA-256 = 32 bytes = 64 hex characters.
	if len(hash) != 64 {
		t.Errorf("expected 64-char hex hash, got %d chars", len(hash))
	}
}

// --- UUID Generation Tests ---

func TestGenerateUUID_Format(t *testing.T) {
	uuid := generateUUID()
	// UUID v4 format: xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx (36 chars).
	if len(uuid) != 36 {
		t.Errorf("expected 36-char UUID, got %d chars: %s", len(uuid), uuid)
	}
	if uuid[8] != '-' || uuid[13] != '-' || uuid[18] != '-' || uuid[23] != '-' {
		t.Errorf("expected UUID format with dashes, got %s", uuid)
	}
	// Version nibble should be '4'.
	if uuid[14] != '4' {
		t.Errorf("expected version 4 UUID, got version %c", uuid[14])
	}
}

func TestGenerateUUID_Unique(t *testing.T) {
	seen := make(map[string]bool)
	for i := 0; i < 100; i++ {
		uuid := generateUUID()
		if seen[uuid] {
			t.Fatalf("UUID collision after %d iterations", i)
		}
		seen[uuid] = true
	}
}

// --- ConfigureMailSender Tests ---

func TestConfigureMailSender(t *testing.T) {
	repo := &mockUserRepo{}
	svc := newTestAuthService(repo)

	mail := &mockMailSender{}
	ConfigureMailSender(svc, mail, "https://example.com")

	if svc.mail != mail {
		t.Error("expected mail sender to be set")
	}
	if svc.baseURL != "https://example.com" {
		t.Errorf("expected baseURL https://example.com, got %s", svc.baseURL)
	}
}

// --- Session Revalidation Tests ---

// newTestAuthServiceWithRedis creates an authService backed by miniredis for
// testing session revalidation logic.
func newTestAuthServiceWithRedis(t *testing.T, repo *mockUserRepo) (*authService, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	return &authService{
		repo:       repo,
		redis:      rdb,
		sessionTTL: 24 * time.Hour,
	}, mr
}

// seedSession stores a session directly in miniredis and returns the token.
func seedSession(t *testing.T, svc *authService, mr *miniredis.Miniredis, session Session) string {
	t.Helper()
	token, err := generateSessionToken()
	if err != nil {
		t.Fatalf("generating token: %v", err)
	}
	data, err := json.Marshal(session)
	if err != nil {
		t.Fatalf("marshaling session: %v", err)
	}
	key := sessionKeyPrefix + token
	_ = mr.Set(key, string(data))
	mr.SetTTL(key, svc.sessionTTL)
	return token
}

func TestValidateSession_WithinRevalidationWindow(t *testing.T) {
	findByIDCalled := false
	repo := &mockUserRepo{
		findByIDFn: func(ctx context.Context, id string) (*User, error) {
			findByIDCalled = true
			return &User{ID: id}, nil
		},
	}
	svc, mr := newTestAuthServiceWithRedis(t, repo)

	token := seedSession(t, svc, mr, Session{
		UserID:        "user-1",
		Email:         "alice@example.com",
		Name:          "Alice",
		IsAdmin:       true,
		LastValidated: time.Now().UTC(), // Just validated.
	})

	session, err := svc.ValidateSession(context.Background(), token)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if session.UserID != "user-1" {
		t.Errorf("expected user-1, got %s", session.UserID)
	}
	if findByIDCalled {
		t.Error("expected no DB lookup within revalidation window")
	}
}

func TestValidateSession_StaleSession_UserValid(t *testing.T) {
	repo := &mockUserRepo{
		findByIDFn: func(ctx context.Context, id string) (*User, error) {
			return &User{
				ID:          id,
				Email:       "alice-new@example.com",
				DisplayName: "Alice Updated",
				IsAdmin:     false,
			}, nil
		},
	}
	svc, mr := newTestAuthServiceWithRedis(t, repo)

	token := seedSession(t, svc, mr, Session{
		UserID:        "user-1",
		Email:         "alice@example.com",
		Name:          "Alice",
		IsAdmin:       true,
		LastValidated: time.Now().Add(-10 * time.Minute), // Stale.
	})

	session, err := svc.ValidateSession(context.Background(), token)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Session fields should be updated from DB.
	if session.IsAdmin {
		t.Error("expected IsAdmin to be updated to false")
	}
	if session.Email != "alice-new@example.com" {
		t.Errorf("expected updated email, got %s", session.Email)
	}
	if session.Name != "Alice Updated" {
		t.Errorf("expected updated name, got %s", session.Name)
	}

	// Verify the session was written back to Redis.
	key := sessionKeyPrefix + token
	data, getErr := mr.Get(key)
	if getErr != nil {
		t.Fatal("expected session to still exist in Redis")
	}
	var stored Session
	if jsonErr := json.Unmarshal([]byte(data), &stored); jsonErr != nil {
		t.Fatalf("unmarshaling stored session: %v", jsonErr)
	}
	if stored.IsAdmin {
		t.Error("expected stored session IsAdmin to be false")
	}
	if stored.LastValidated.IsZero() {
		t.Error("expected LastValidated to be set after revalidation")
	}
}

func TestValidateSession_StaleSession_UserDeleted(t *testing.T) {
	repo := &mockUserRepo{
		findByIDFn: func(ctx context.Context, id string) (*User, error) {
			return nil, apperror.NewNotFound("user not found")
		},
	}
	svc, mr := newTestAuthServiceWithRedis(t, repo)

	token := seedSession(t, svc, mr, Session{
		UserID:        "deleted-user",
		Email:         "gone@example.com",
		Name:          "Gone",
		IsAdmin:       true,
		LastValidated: time.Now().Add(-10 * time.Minute),
	})

	_, err := svc.ValidateSession(context.Background(), token)
	assertAppError(t, err, 401)

	// Session should be destroyed in Redis.
	key := sessionKeyPrefix + token
	if mr.Exists(key) {
		t.Error("expected session to be destroyed after user deletion")
	}
}

func TestValidateSession_StaleSession_UserDisabled(t *testing.T) {
	repo := &mockUserRepo{
		findByIDFn: func(ctx context.Context, id string) (*User, error) {
			return &User{
				ID:         id,
				Email:      "disabled@example.com",
				IsDisabled: true,
			}, nil
		},
	}
	svc, mr := newTestAuthServiceWithRedis(t, repo)

	token := seedSession(t, svc, mr, Session{
		UserID:        "disabled-user",
		Email:         "disabled@example.com",
		Name:          "Disabled",
		LastValidated: time.Now().Add(-10 * time.Minute),
	})

	_, err := svc.ValidateSession(context.Background(), token)
	assertAppError(t, err, 401)

	// Session should be destroyed.
	key := sessionKeyPrefix + token
	if mr.Exists(key) {
		t.Error("expected session to be destroyed after user disabled")
	}
}

func TestValidateSession_ZeroLastValidated_TriggersRevalidation(t *testing.T) {
	findByIDCalled := false
	repo := &mockUserRepo{
		findByIDFn: func(ctx context.Context, id string) (*User, error) {
			findByIDCalled = true
			return &User{
				ID:          id,
				Email:       "alice@example.com",
				DisplayName: "Alice",
				IsAdmin:     true,
			}, nil
		},
	}
	svc, mr := newTestAuthServiceWithRedis(t, repo)

	// Zero-value LastValidated (simulates a pre-existing session).
	token := seedSession(t, svc, mr, Session{
		UserID:  "user-1",
		Email:   "alice@example.com",
		Name:    "Alice",
		IsAdmin: true,
		// LastValidated intentionally zero.
	})

	_, err := svc.ValidateSession(context.Background(), token)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !findByIDCalled {
		t.Error("expected DB lookup for zero-value LastValidated")
	}
}

func TestValidateSession_DBError_AllowsStaleSesssion(t *testing.T) {
	repo := &mockUserRepo{
		findByIDFn: func(ctx context.Context, id string) (*User, error) {
			return nil, apperror.NewInternal(errors.New("db connection lost"))
		},
	}
	svc, mr := newTestAuthServiceWithRedis(t, repo)

	token := seedSession(t, svc, mr, Session{
		UserID:        "user-1",
		Email:         "alice@example.com",
		Name:          "Alice",
		IsAdmin:       true,
		LastValidated: time.Now().Add(-10 * time.Minute),
	})

	// Should succeed despite DB error (fail-open for transient errors).
	session, err := svc.ValidateSession(context.Background(), token)
	if err != nil {
		t.Fatalf("expected nil error on transient DB failure, got: %v", err)
	}
	if session.UserID != "user-1" {
		t.Errorf("expected user-1, got %s", session.UserID)
	}
}

func TestValidateSession_TTLPreserved(t *testing.T) {
	repo := &mockUserRepo{
		findByIDFn: func(ctx context.Context, id string) (*User, error) {
			return &User{
				ID:          id,
				Email:       "alice@example.com",
				DisplayName: "Alice",
				IsAdmin:     true,
			}, nil
		},
	}
	svc, mr := newTestAuthServiceWithRedis(t, repo)

	token := seedSession(t, svc, mr, Session{
		UserID:        "user-1",
		Email:         "alice@example.com",
		Name:          "Alice",
		IsAdmin:       true,
		LastValidated: time.Now().Add(-10 * time.Minute),
	})

	// Set a specific TTL shorter than the session TTL.
	key := sessionKeyPrefix + token
	mr.SetTTL(key, 2*time.Hour)

	_, err := svc.ValidateSession(context.Background(), token)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// TTL should not have been extended to the full session TTL.
	ttl := mr.TTL(key)
	if ttl > 3*time.Hour {
		t.Errorf("expected TTL to be preserved (~2h), got %v", ttl)
	}
}

// TestRevalidateSession_KeyDeletedBeforeWrite_StaysGone pins the fix for a
// TTL-read-then-unconditional-SET race: if the session key is deleted
// between the caller's read and revalidateSession's write -- e.g. a
// concurrent logout -- the write must not recreate it. SetXX only succeeds
// when the key still exists, so a vanished key must stay gone.
func TestRevalidateSession_KeyDeletedBeforeWrite_StaysGone(t *testing.T) {
	repo := &mockUserRepo{
		findByIDFn: func(ctx context.Context, id string) (*User, error) {
			return &User{
				ID:          id,
				Email:       "alice@example.com",
				DisplayName: "Alice",
				IsAdmin:     true,
			}, nil
		},
	}
	svc, mr := newTestAuthServiceWithRedis(t, repo)

	session := Session{UserID: "user-1", Email: "alice@example.com"}
	token := seedSession(t, svc, mr, session)
	key := sessionKeyPrefix + token

	// Simulate the key disappearing between the caller's read and this
	// write (e.g. a concurrent DestroySession racing this revalidation).
	mr.Del(key)

	if err := svc.revalidateSession(context.Background(), key, token, &session); err != nil {
		t.Fatalf("revalidateSession: %v", err)
	}

	if mr.Exists(key) {
		t.Error("revalidateSession must not recreate a session key that was deleted concurrently")
	}
}

func TestAllowedRecipients(t *testing.T) {
	repo := &mockUserRepo{notifyPrefs: map[string][]byte{
		"off":    []byte(`{"choices":{"gameNightInvites":{"email":false}}}`),
		"paused": []byte(`{"pauseEmail":true}`),
	}}
	svc := newTestAuthService(repo)
	tests := []struct {
		name string
		ch   notifyprefs.Channel
		want []string
	}{
		{"email honours switches and pause", notifyprefs.Email, []string{"fresh"}},
		{"bell untouched by email choices", notifyprefs.Bell, []string{"off", "fresh", "paused"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := svc.AllowedRecipients(context.Background(), []string{"off", "fresh", "paused"}, notifyprefs.GameNightInvites, tt.ch)
			if strings.Join(got, ",") != strings.Join(tt.want, ",") {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestUpdateNotifyPrefsKeepsOtherSwitches(t *testing.T) {
	repo := &mockUserRepo{}
	svc := newTestAuthService(repo)
	ctx := context.Background()
	f := false
	if _, err := svc.UpdateNotifyPrefs(ctx, "u1", notifyprefs.Update{Choices: map[string]map[notifyprefs.Channel]bool{notifyprefs.ItemsGiven: {notifyprefs.Bell: f}}}); err != nil {
		t.Fatal(err)
	}
	p, err := svc.UpdateNotifyPrefs(ctx, "u1", notifyprefs.Update{Choices: map[string]map[notifyprefs.Channel]bool{notifyprefs.GameNightInvites: {notifyprefs.Email: f}}})
	if err != nil {
		t.Fatal(err)
	}
	if p.Allows(notifyprefs.ItemsGiven, notifyprefs.Bell) || p.Allows(notifyprefs.GameNightInvites, notifyprefs.Email) {
		t.Fatalf("expected both switches off, got %+v", p)
	}
}
