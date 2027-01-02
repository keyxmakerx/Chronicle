package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/argon2"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/notifyprefs"
)

// sessionKeyPrefix is the Redis key prefix for session data.
const sessionKeyPrefix = "session:"

// lastSeenKeyPrefix marks a person whose last-seen time was written today.
const lastSeenKeyPrefix = "last_seen:"

// userSessionsKeyPrefix is the Redis key prefix for the set of session tokens
// belonging to a user. Used to invalidate all sessions on password reset.
const userSessionsKeyPrefix = "user_sessions:"

// sessionTokenBytes is the number of random bytes in a session token.
// 32 bytes = 256 bits of entropy, hex-encoded to 64 characters.
const sessionTokenBytes = 32

// resetTokenBytes is the number of random bytes in a password reset token.
const resetTokenBytes = 32

// resetTokenExpiry is how long a password reset link stays valid.
const resetTokenExpiry = 1 * time.Hour

// sessionRevalidateInterval is how often sessions are checked against the
// database to detect user deletions, disablements, or privilege changes
// that occurred outside the normal service layer (e.g., direct DB edits,
// database wipe while Redis persists). 5 minutes balances security
// responsiveness against database load.
const sessionRevalidateInterval = 5 * time.Minute

// argon2id parameters tuned for a self-hosted application running on
// modest hardware (2-4 CPU cores, 2-4 GB RAM). These follow OWASP
// recommendations for argon2id: memory=64MB, iterations=3, parallelism=4.
const (
	argonTime    = 3
	argonMemory  = 64 * 1024 // 64 MB in KiB
	argonThreads = 4
	argonKeyLen  = 32
	argonSaltLen = 16
)

// MailSender sends email for password reset and other auth-related flows.
// Matches smtp.MailService to avoid importing the smtp package directly.
type MailSender interface {
	SendMail(ctx context.Context, to []string, subject, body string) error
	IsConfigured(ctx context.Context) bool
}

// AvatarUploader stores a profile picture through the media pipeline's
// Upload (magic-byte validation, EXIF stripping/re-encode, the per-file
// size limit, a disk-space check, 0640 permissions; NOT the per-campaign
// storage/file-count quota, since an avatar has no campaign). Implemented
// by an adapter over media.MediaService in routes.go, keeping auth
// decoupled from the media plugin the same way MediaCampaignVerifier keeps
// entities decoupled from it. UploadAvatar returns the stored file's media
// id (persisted to users.avatar_path) and a URL ready for immediate
// display (signed if URL signing is configured).
type AvatarUploader interface {
	UploadAvatar(ctx context.Context, userID string, fileBytes []byte, originalName, mimeType string) (mediaID, url string, err error)

	// DeleteAvatarMedia removes a previously-stored avatar's media row and
	// file, but only if mediaID still belongs to userID and is still an
	// avatar (never someone else's file, and never one repurposed for
	// something else since it was last a user's avatar). Called after a
	// replacement avatar or a clear has already been persisted, so this is
	// best-effort cleanup of what the column used to point at -- an error
	// here is logged and swallowed, never surfaced to the caller.
	DeleteAvatarMedia(ctx context.Context, userID, mediaID string) error
}

// AuthService defines the business logic contract for authentication.
// Handlers call these methods -- they never touch the repository directly.
type AuthService interface {
	Register(ctx context.Context, input RegisterInput) (*User, error)

	// RegistrationStatus reports the current registration mode and whether a
	// registration bearing inviteToken would be allowed right now (first-user
	// bootstrap is always allowed). Used by the register page to choose between
	// the form and a friendly gated state.
	RegistrationStatus(ctx context.Context, inviteToken string) (mode string, allowed bool, err error)
	Login(ctx context.Context, input LoginInput) (token string, user *User, err error)
	ValidateSession(ctx context.Context, token string) (*Session, error)
	DestroySession(ctx context.Context, token string) error

	// Password reset flow.
	CanEmailResetLinks(ctx context.Context) bool
	InitiatePasswordReset(ctx context.Context, email string) error
	ValidateResetToken(ctx context.Context, token string) (email string, err error)
	ResetPassword(ctx context.Context, token, newPassword string) error

	// Linked provider sign-ins held for review after a reset or sign-out
	// everywhere (signin_hold.go).
	SignOutEverywhere(ctx context.Context, userID string) (int, error)
	HeldSignIns(ctx context.Context, userID string) ([]HeldSignIn, error)
	HasHeldSignIns(ctx context.Context, userID string) bool
	KeepSignIn(ctx context.Context, userID string, id int64) error
	RemoveSignIn(ctx context.Context, userID string, id int64) error

	// User profile.
	GetUser(ctx context.Context, userID string) (*User, error)
	GetTimezonesByIDs(ctx context.Context, userIDs []string) (map[string]string, error)
	UpdateTimezone(ctx context.Context, userID, timezone string) error
	GetViewPrefs(ctx context.Context, userID string) (ViewPrefs, error)
	UpdateViewPrefs(ctx context.Context, userID string, input UpdateViewPrefsInput) (ViewPrefs, error)
	SetBrushHidden(ctx context.Context, userID, campaignID string, hidden bool) (ViewPrefs, error)
	SetStoreHidden(ctx context.Context, userID, campaignID string, hidden bool) (ViewPrefs, error)
	GetNotifyPrefs(ctx context.Context, userID string) (notifyprefs.Prefs, error)
	UpdateNotifyPrefs(ctx context.Context, userID string, in notifyprefs.Update) (notifyprefs.Prefs, error)
	AllowedRecipients(ctx context.Context, ids []string, category string, ch notifyprefs.Channel) []string
	OwnedCampaigns(ctx context.Context, userID string) ([]OwnedCampaignRef, error)
	DeleteOwnAccount(ctx context.Context, userID string, input DeleteAccountInput) error
	UpdateDisplayName(ctx context.Context, userID, displayName string) error
	UpdateAvatarPath(ctx context.Context, userID string, avatarPath *string) error
	ChangePassword(ctx context.Context, userID, currentPassword, newPassword, code, ip, userAgent string) (string, error)

	// UploadAvatar stores fileBytes as userID's avatar through the wired
	// AvatarUploader (media.MediaService, usage_type "avatar", no campaign)
	// and persists the returned media id to users.avatar_path, deleting
	// whatever avatar it replaces. Returns apperror.NewInternal if no
	// uploader is configured (should never happen outside a test that
	// constructs authService directly without ConfigureAvatarUploader).
	UploadAvatar(ctx context.Context, userID string, fileBytes []byte, originalName, mimeType string) (mediaID, url string, err error)

	// ClearAvatar removes the user's avatar (sets avatar_path to NULL) and
	// deletes its underlying media file. A user may only clear their own
	// avatar -- the handler binds userID from the caller's own session,
	// never from a request parameter.
	ClearAvatar(ctx context.Context, userID string) error

	// Email change with verification.
	RequestEmailChange(ctx context.Context, userID, newEmail, currentPassword, code string) error
	ConfirmEmailChange(ctx context.Context, token string) error

	// Admin session management.
	ListAllSessions(ctx context.Context) ([]SessionInfo, error)
	DestroyAllUserSessions(ctx context.Context, userID string) (int, error)

	// DestroySessionByHash finds a session by the SHA-256 hash of its token
	// and destroys it. Used by the admin dashboard to avoid exposing raw tokens.
	DestroySessionByHash(ctx context.Context, tokenHash string) error

	// ListMySessions and SignOutMySession back the account page's list of
	// where the user is signed in. They only ever touch the user's own set.
	ListMySessions(ctx context.Context, userID, currentToken string) ([]MySession, error)
	SignOutMySession(ctx context.Context, userID, sessionID, currentToken string) error

	// Two-factor sign-in.
	TwoFactorStatus(ctx context.Context, userID string) (TwoFactorStatus, error)
	BeginTwoFactor(ctx context.Context, userID, password string) (*TwoFactorSetup, error)
	EnableTwoFactor(ctx context.Context, userID, code string) ([]string, error)
	DisableTwoFactor(ctx context.Context, userID, password, code string) error
	RegenerateRecoveryCodes(ctx context.Context, userID, password, code string) ([]string, error)
	AdminDisableTwoFactor(ctx context.Context, userID string) error
	CompleteTwoFactorLogin(ctx context.Context, in TwoFactorLoginInput) (*TwoFactorLoginResult, error)

	// Sign-in with an outside provider (OpenID Connect).
	OIDCSettings(ctx context.Context) (OIDCSettings, error)
	SaveOIDCSettings(ctx context.Context, in OIDCSettingsInput) error
	LoginOptions(ctx context.Context) LoginOptions
	SignInMethods(ctx context.Context, userID string) (SignInMethods, error)
	BeginOIDC(ctx context.Context, mode, userID, redirect string) (authURL, state string, err error)
	BeginOIDCLink(ctx context.Context, userID, password, code string) (authURL, state string, err error)
	FinishOIDC(ctx context.Context, in OIDCCallbackInput) (*OIDCResult, error)
	UnlinkOIDC(ctx context.Context, userID string) error

	// Guests: join with a code, then keep the account or merge it.
	JoinWithGuestCode(ctx context.Context, in JoinInput) (*JoinResult, error)
	KeepGuestAccount(ctx context.Context, userID string, in KeepGuestInput, ip, userAgent string) (string, error)
	MergeGuest(ctx context.Context, guestID string, in MergeGuestInput, ip, userAgent string) (string, *User, error)
	EndGuest(ctx context.Context, userID, campaignID string)
	GuestCanKeep(ctx context.Context) bool
	EndCampaignGuests(ctx context.Context, campaignID string)

	// Re-authentication for sensitive operations.
	ConfirmReauth(ctx context.Context, userID, sessionToken, password string) error
	IsReauthValid(ctx context.Context, userID, sessionToken string) (bool, error)

	// NoteSeen records that someone used Chronicle by another route than a
	// browser session, such as a sync key.
	NoteSeen(ctx context.Context, userID string)
}

// authService implements AuthService with argon2id hashing and Redis sessions.
type authService struct {
	repo       UserRepository
	redis      *redis.Client
	mail       MailSender
	baseURL    string
	sessionTTL time.Duration
	siteNames  SiteNameSource

	// Registration gate. Both are optional: when nil, registration is open, so
	// a partial or absent wiring can't lock people out of an instance.
	regPolicy     RegistrationPolicy
	inviteChecker RegistrationInviteChecker

	// avatarUploader routes avatar uploads through the media pipeline. Wired
	// in routes.go after the media service exists (ConfigureAvatarUploader);
	// nil only in a test that constructs authService directly.
	avatarUploader AvatarUploader

	// onSessionsRevoked runs whenever all of a user's sessions are destroyed
	// (password reset or change, force sign-out), so credentials kept outside
	// sessions, like a player's notes grants, end with them.
	onSessionsRevoked []func(ctx context.Context, userID string)

	// Account deletion steps, wired from routes.go so auth imports no
	// other plugin (ConfigureAccountDeletion, OnAccountDeleted).
	accountDeletion  AccountDeletionHooks
	onAccountDeleted []func(ctx context.Context, userID string)

	// totpKey encrypts stored authenticator secrets (ConfigureTwoFactor);
	// nil means two-factor can't be turned on.
	totpKey []byte

	// background runs work an answer must not wait for; nil runs it inline.
	background func(func())

	// oidc is provider sign-in (ConfigureOIDC); nil means it's unavailable.
	oidc *oidcRuntime

	// Guest codes (ConfigureGuests, OnGuestMerged); nil codes means guests
	// can't join.
	guestCodes GuestCodes
	// invitations is the door's campaign lookup (ConfigureInvitations).
	invitations   InvitationSource
	onGuestMerged []func(ctx context.Context, campaignID, guestID, targetID string) error
}

// Registration modes. These mirror the settings plugin's canonical constants;
// duplicated here as local literals so auth does not import the settings plugin.
const (
	registrationOpen   = "open"
	registrationInvite = "invite"
	registrationClosed = "closed"
)

// RegistrationPolicy reads the site registration mode. Satisfied by the settings
// service; kept as a local interface so auth stays decoupled from that plugin.
type RegistrationPolicy interface {
	GetRegistrationMode(ctx context.Context) (string, error)
}

// RegistrationInviteChecker reports whether a campaign invite token currently
// permits creating an account: the invite exists, is unaccepted and unexpired,
// and — when email is non-empty — was issued to that email (campaign invites are
// email-scoped). An empty email checks only token liveness (the register-page
// pre-check). Satisfied by an adapter over the campaigns invite service, wired in
// app/routes.go.
type RegistrationInviteChecker interface {
	IsRegistrationInviteValid(ctx context.Context, token, email string) bool
}

// ConfigureRegistrationGate wires the registration-mode policy and invite checker
// into the auth service. Called from routes.go after the settings and invite
// services exist. Mirrors ConfigureMailSender.
func ConfigureRegistrationGate(svc AuthService, policy RegistrationPolicy, checker RegistrationInviteChecker) {
	if s, ok := svc.(*authService); ok {
		s.regPolicy = policy
		s.inviteChecker = checker
	}
}

// NewAuthService creates a new auth service with the given dependencies.
func NewAuthService(repo UserRepository, rdb *redis.Client, sessionTTL time.Duration) AuthService {
	return &authService{
		repo:       repo,
		redis:      rdb,
		sessionTTL: sessionTTL,
		background: goSafely,
	}
}

// resetSendBudget bounds a password reset once its answer has been given.
const resetSendBudget = 2 * time.Minute

// goSafely runs f on its own, and a panic in it ends f alone.
func goSafely(f func()) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				slog.Error("auth: background work panicked", slog.Any("panic", r))
			}
		}()
		f()
	}()
}

// ConfigureMailSender wires a mail sender into the auth service for password
// reset emails. Called from routes.go after both services are initialized.
func ConfigureMailSender(svc AuthService, mail MailSender, baseURL string) {
	if s, ok := svc.(*authService); ok {
		s.mail = mail
		s.baseURL = baseURL
	}
}

// ConfigureAvatarUploader wires the media-backed avatar uploader into the
// auth service. Called from routes.go once the media service exists.
// Mirrors ConfigureMailSender.
func ConfigureAvatarUploader(svc AuthService, uploader AvatarUploader) {
	if s, ok := svc.(*authService); ok {
		s.avatarUploader = uploader
	}
}

// OnSessionsRevoked registers fn to run whenever all of a user's sessions are
// destroyed. Other plugins use it to end their own credentials for that user
// without auth importing them.
func OnSessionsRevoked(svc AuthService, fn func(ctx context.Context, userID string)) {
	if s, ok := svc.(*authService); ok && fn != nil {
		s.onSessionsRevoked = append(s.onSessionsRevoked, fn)
	}
}

// Register creates a new user account. It validates uniqueness, hashes the
// password with argon2id, generates a UUID, and persists the user.
func (s *authService) Register(ctx context.Context, input RegisterInput) (*User, error) {
	// Check if email is already taken before doing expensive hashing.
	exists, err := s.repo.EmailExists(ctx, input.Email)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("checking email: %w", err))
	}
	if exists {
		return nil, apperror.NewConflict("registration failed — please try a different email or log in")
	}

	// The very first user to register becomes the site admin automatically —
	// and that bootstrap must always work, so it is exempt from the gate. Count
	// once and reuse for both decisions.
	userCount, err := s.repo.CountUsers(ctx)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("counting users: %w", err))
	}
	isAdmin := userCount == 0

	// Enforce the site registration gate for everyone after the first user
	// (defense in depth — the register page also gates itself, but the service
	// is the authoritative check). Runs before the expensive hash.
	if userCount > 0 {
		if err := s.checkRegistrationGate(ctx, input.InviteToken, input.Email); err != nil {
			return nil, err
		}
	}

	// Hash the password with argon2id (memory-hard, GPU-resistant).
	hash, err := hashPassword(input.Password)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("hashing password: %w", err))
	}

	user := &User{
		ID:           generateUUID(),
		Email:        strings.ToLower(strings.TrimSpace(input.Email)),
		DisplayName:  strings.TrimSpace(input.DisplayName),
		PasswordHash: hash,
		IsAdmin:      isAdmin,
		CreatedAt:    time.Now().UTC(),
	}

	if err := s.repo.Create(ctx, user); err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("creating user: %w", err))
	}
	// A new account's email is never proven here, invite or not: on a site
	// that can't send email the inviter is handed the invite link, so
	// holding it says nothing about whose inbox the address is.

	slog.Info("user registered",
		slog.String("user_id", user.ID),
		slog.Bool("is_admin", user.IsAdmin),
	)

	return user, nil
}

// markEmailProven records a proof of the account's email. A failure only
// means provider sign-in keeps asking for the password first, so it is
// logged, not returned.
func (s *authService) markEmailProven(ctx context.Context, userID, email string) {
	if err := s.repo.MarkEmailProven(ctx, userID, email); err != nil {
		slog.Warn("recording a proven email", slog.String("user_id", userID), slog.Any("error", err))
	}
}

// registrationMode returns the configured mode, defaulting to "open" when no
// policy is wired (nil ⇒ open, the no-config default). A non-nil error means the
// settings read genuinely failed — the caller fails CLOSED on it, so a lockdown
// control never silently reverts to open during a settings/DB outage.
func (s *authService) registrationMode(ctx context.Context) (string, error) {
	if s.regPolicy == nil {
		return registrationOpen, nil
	}
	return s.regPolicy.GetRegistrationMode(ctx)
}

// gateAllows reports whether a (non-first) registration is permitted under the
// given mode. Invite mode requires a token the checker accepts FOR THIS email —
// campaign invites are email-scoped, so binding the token to the registering
// address makes an invite single-use in practice (a second registration for the
// same address is rejected by the email-uniqueness check, and no other address
// can consume the invite). An empty email checks only token liveness (the
// register-page pre-check, before the visitor has typed an email).
func (s *authService) gateAllows(ctx context.Context, mode, inviteToken, email string) bool {
	switch mode {
	case registrationClosed:
		return false
	case registrationInvite:
		return inviteToken != "" && s.inviteChecker != nil &&
			s.inviteChecker.IsRegistrationInviteValid(ctx, inviteToken, email)
	default: // open (and any unrecognized value — treat as open)
		return true
	}
}

// checkRegistrationGate returns a Forbidden error when the current mode blocks a
// (non-first) registration bearing inviteToken for email. Caller must have
// confirmed there is already at least one user (the first-user bootstrap bypasses
// the gate). Fails CLOSED if the mode can't be read.
func (s *authService) checkRegistrationGate(ctx context.Context, inviteToken, email string) error {
	mode, err := s.registrationMode(ctx)
	if err != nil {
		return apperror.NewForbidden("registration is temporarily unavailable — please try again shortly")
	}
	if s.gateAllows(ctx, mode, inviteToken, email) {
		return nil
	}
	if mode == registrationInvite {
		return apperror.NewForbidden("registration is invite-only — open your invite link and register with the email it was sent to")
	}
	return apperror.NewForbidden("registration is currently closed")
}

// RegistrationStatus reports the mode and whether a registration bearing
// inviteToken would be allowed right now. The first user (empty instance) is
// always allowed regardless of mode. On a settings-read error for a non-first
// user it reports the page as gated (fail closed). email is empty here — the
// page pre-check validates only token liveness; the address is bound at POST.
func (s *authService) RegistrationStatus(ctx context.Context, inviteToken string) (string, bool, error) {
	count, err := s.repo.CountUsers(ctx)
	if err != nil {
		return registrationOpen, false, apperror.NewInternal(fmt.Errorf("counting users: %w", err))
	}
	mode, modeErr := s.registrationMode(ctx)
	if count == 0 {
		// Bootstrap: the first admin can always register, even mid settings outage.
		return mode, true, nil
	}
	if modeErr != nil {
		return registrationClosed, false, nil
	}
	return mode, s.gateAllows(ctx, mode, inviteToken, ""), nil
}

// loginThrottleMax is the maximum number of failed login attempts per email
// before throttling kicks in. Uses progressive delay after this threshold.
const loginThrottleMax = 10

// loginThrottleWindow is how long failed attempt counters persist in Redis.
const loginThrottleWindow = 15 * time.Minute

// loginThrottleMaxDelay caps the progressive delay applied after exceeding
// loginThrottleMax failures. The delay doubles each attempt (2s, 4s, 8s, ...)
// but never exceeds this ceiling. The wait is keyed on the email alone, so
// it has to stay short enough that a stranger's wrong guesses cannot hold
// the real owner's sign-in past a proxy's timeout.
const loginThrottleMaxDelay = 20 * time.Second

// loginFailureKeyPrefix is the Redis key prefix for per-email failure counters.
// Uses SHA-256 of the email to avoid storing plaintext emails in Redis.
const loginFailureKeyPrefix = "login_failures:"

// Login authenticates a user by email and password. On success it creates a
// new session in Redis and returns the session token for the cookie.
//
// Per-email throttling: after 10 failed attempts within 15 minutes, further
// login attempts are rejected regardless of password correctness. This
// defends against credential stuffing from distributed IPs that bypass
// per-IP rate limiting.
func (s *authService) Login(ctx context.Context, input LoginInput) (string, *User, error) {
	email := strings.ToLower(strings.TrimSpace(input.Email))

	// Apply progressive delay when the failure count exceeds the threshold.
	// Instead of hard-rejecting, we slow down attempts to frustrate brute-force
	// attacks while still allowing legitimate users to eventually authenticate.
	if delay := s.loginThrottleDelay(ctx, email); delay > 0 {
		// NOTE: Do not log the email hash or delay here. Logging throttle
		// events leaks whether an account exists (timing side-channel) and
		// reveals failure counts via delay magnitude.
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return "", nil, ctx.Err()
		}
	}

	// Find user by email. Returns apperror.NotFound if no match.
	user, err := s.repo.FindByEmail(ctx, email)
	if err != nil {
		// Don't reveal whether the email exists: the same message, after the
		// same work as a wrong password.
		var appErr *apperror.AppError
		if isNotFound(err, &appErr) {
			passwordMatches(input.Password, "")
			s.recordLoginFailure(ctx, email)
			return "", nil, apperror.NewUnauthorized("invalid email or password")
		}
		return "", nil, apperror.NewInternal(fmt.Errorf("finding user: %w", err))
	}

	// Verify the password against the stored argon2id hash.
	if !passwordMatches(input.Password, user.PasswordHash) {
		s.recordLoginFailure(ctx, email)
		return "", nil, apperror.NewUnauthorized("invalid email or password")
	}

	// Only someone who knows the password learns the account exists but is
	// disabled.
	if user.IsDisabled {
		return "", nil, apperror.NewForbidden("your account has been disabled")
	}

	// Successful login — clear any failure counter.
	s.clearLoginFailures(ctx, email)

	// With password sign-in hidden, only admins may still use it, so a
	// broken provider never locks the site out.
	if opts := s.LoginOptions(ctx); opts.HidePassword && !user.IsAdmin {
		return "", nil, apperror.NewForbidden("use the " + opts.ProviderName + " button to sign in")
	}

	// Two-factor accounts stop here for a code unless this device was
	// remembered; the session is only made once the code checks out.
	if user.TOTPEnabled && !s.isTrustedDevice(ctx, user.ID, input.TrustedDevice) {
		challenge, err := s.startTwoFactorChallenge(ctx, user)
		if err != nil {
			return "", nil, apperror.NewInternal(fmt.Errorf("starting two-factor step: %w", err))
		}
		return "", user, &TwoFactorRequired{Challenge: challenge}
	}

	// Create a new session in Redis with client metadata.
	token, err := s.createSession(ctx, user, input.IP, input.UserAgent)
	if err != nil {
		return "", nil, apperror.NewInternal(fmt.Errorf("creating session: %w", err))
	}

	// Update the user's last login timestamp (fire-and-forget, non-critical).
	if err := s.repo.UpdateLastLogin(ctx, user.ID); err != nil {
		slog.Warn("failed to update last login",
			slog.String("user_id", user.ID),
			slog.Any("error", err),
		)
	}

	slog.Info("user logged in",
		slog.String("user_id", user.ID),
	)

	return token, user, nil
}

// loginFailureKey returns the Redis key for tracking login failures for an email.
// Uses SHA-256 hash to avoid storing plaintext email addresses in Redis.
func loginFailureKey(email string) string {
	h := sha256.Sum256([]byte(email))
	return loginFailureKeyPrefix + hex.EncodeToString(h[:])
}

// loginThrottleDelay returns the progressive delay to apply before processing
// a login attempt for the given email. Returns 0 if the failure count is below
// the threshold. After loginThrottleMax failures, delay doubles each attempt:
// 2s, 4s, 8s, 16s, ... capped at loginThrottleMaxDelay.
// Fails open on Redis errors (logs warning, returns 0).
func (s *authService) loginThrottleDelay(ctx context.Context, email string) time.Duration {
	if s.redis == nil {
		return 0
	}
	count, err := s.redis.Get(ctx, loginFailureKey(email)).Int()
	if err != nil {
		// Key doesn't exist or Redis error — no delay.
		return 0
	}
	if count < loginThrottleMax {
		return 0
	}
	// Progressive backoff: 2^(count - threshold) * 2 seconds.
	exponent := count - loginThrottleMax
	delay := 2 * time.Second
	for i := 0; i < exponent; i++ {
		delay *= 2
		if delay >= loginThrottleMaxDelay {
			return loginThrottleMaxDelay
		}
	}
	return delay
}

// recordLoginFailure increments the failed attempt counter for an email.
// The counter auto-expires after the throttle window.
func (s *authService) recordLoginFailure(ctx context.Context, email string) {
	if s.redis == nil {
		return
	}
	key := loginFailureKey(email)
	pipe := s.redis.Pipeline()
	pipe.Incr(ctx, key)
	pipe.Expire(ctx, key, loginThrottleWindow)
	if _, err := pipe.Exec(ctx); err != nil {
		slog.Warn("failed to record login failure",
			slog.String("key", key),
			slog.Any("error", err),
		)
	}
}

// clearLoginFailures removes the failure counter on successful login.
func (s *authService) clearLoginFailures(ctx context.Context, email string) {
	if s.redis == nil {
		return
	}
	if err := s.redis.Del(ctx, loginFailureKey(email)).Err(); err != nil {
		slog.Warn("failed to clear login failures",
			slog.Any("error", err),
		)
	}
}

// ValidateSession looks up a session token in Redis and returns the session
// data if it exists and hasn't expired. Periodically revalidates the session
// against the database to detect user deletions, disablements, or privilege
// changes (e.g., admin flag revoked, database wiped while Redis persists).
func (s *authService) ValidateSession(ctx context.Context, token string) (*Session, error) {
	key := sessionKeyPrefix + token

	data, err := s.redis.Get(ctx, key).Bytes()
	if err == redis.Nil {
		return nil, apperror.NewUnauthorized("session expired or invalid")
	}
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("reading session from Redis: %w", err))
	}

	var session Session
	if err := json.Unmarshal(data, &session); err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("unmarshaling session: %w", err))
	}

	// Periodically revalidate against the database. Zero-value LastValidated
	// (from sessions created before this field existed) triggers immediately.
	if time.Since(session.LastValidated) > sessionRevalidateInterval {
		if err := s.revalidateSession(ctx, key, token, &session); err != nil {
			return nil, err
		}
	}
	s.noteSeen(ctx, session.UserID)
	if session.GuestCampaignID == "" {
		session.SignInReview = s.HasHeldSignIns(ctx, session.UserID)
	}

	return &session, nil
}

// lastSeenEvery is how often a person's last-seen time is written: once a
// day is plenty to tell months away from present, and keeps it off the hot
// path.
const lastSeenEvery = 24 * time.Hour

// NoteSeen records presence from outside a browser session.
func (s *authService) NoteSeen(ctx context.Context, userID string) {
	s.noteSeen(ctx, userID)
}

// noteSeen records that someone used the site, at most once a day. A Redis
// marker decides who writes; a failure only means the time is a day stale.
func (s *authService) noteSeen(ctx context.Context, userID string) {
	if s.redis == nil || userID == "" {
		return
	}
	set, err := s.redis.SetArgs(ctx, lastSeenKeyPrefix+userID, "1", redis.SetArgs{Mode: "NX", TTL: lastSeenEvery}).Result()
	if err != nil || set != "OK" {
		return
	}
	if err := s.repo.TouchLastSeen(ctx, userID); err != nil {
		slog.Warn("recording last seen", slog.String("user_id", userID), slog.Any("error", err))
		s.redis.Del(ctx, lastSeenKeyPrefix+userID)
	}
}

// revalidateSession checks the database to ensure the session's user still
// exists, is not disabled, and has up-to-date privileges. On failure it
// destroys the session. On success it updates the session in Redis with fresh
// data, preserving the original TTL.
func (s *authService) revalidateSession(ctx context.Context, key, token string, session *Session) error {
	user, err := s.repo.FindByID(ctx, session.UserID)
	if err != nil {
		// Distinguish "user not found" from transient DB errors.
		var appErr *apperror.AppError
		if errorAs(err, &appErr) && appErr.Code == 404 {
			// User was deleted -- destroy the stale session.
			_ = s.DestroySession(ctx, token)
			return apperror.NewUnauthorized("session expired or invalid")
		}
		// Transient DB error -- log and allow the request through with stale
		// data. Revalidation will be retried on the next request since
		// LastValidated was not updated.
		slog.Warn("session revalidation failed, allowing stale session",
			slog.String("user_id", session.UserID),
			slog.Any("error", err),
		)
		return nil
	}

	// User exists but has been disabled.
	if user.IsDisabled {
		_ = s.DestroySession(ctx, token)
		return apperror.NewUnauthorized("session expired or invalid")
	}

	// Sync session fields with current DB state.
	session.IsAdmin = user.IsAdmin
	session.Email = user.Email
	session.Name = user.DisplayName
	session.AvatarPath = derefOrEmpty(user.AvatarPath)
	session.GuestCampaignID = derefOrEmpty(user.GuestCampaignID)
	session.LastValidated = time.Now().UTC()

	data, err := json.Marshal(session)
	if err != nil {
		slog.Warn("failed to marshal updated session",
			slog.String("user_id", session.UserID),
			slog.Any("error", err),
		)
		return nil
	}

	// SetXX + KeepTTL writes only if the key still exists, and never
	// changes its remaining TTL. A plain Set here (after a separate TTL
	// read) could recreate a session that was destroyed -- e.g. by a
	// concurrent logout -- between that read and this write.
	if err := s.redis.SetXX(ctx, key, data, redis.KeepTTL).Err(); err != nil {
		slog.Warn("failed to write revalidated session to Redis",
			slog.String("user_id", session.UserID),
			slog.Any("error", err),
		)
	}

	return nil
}

// DestroySession removes a session from Redis, effectively logging the user out.
// Also removes the token from the user's session tracking set.
func (s *authService) DestroySession(ctx context.Context, token string) error {
	key := sessionKeyPrefix + token

	// Look up the session to get the user ID for set cleanup.
	data, err := s.redis.Get(ctx, key).Bytes()
	if err == nil {
		var session Session
		if jsonErr := json.Unmarshal(data, &session); jsonErr == nil {
			s.redis.SRem(ctx, userSessionsKeyPrefix+session.UserID, token)
		}
	}

	if err := s.redis.Del(ctx, key).Err(); err != nil {
		return apperror.NewInternal(fmt.Errorf("deleting session from Redis: %w", err))
	}

	return nil
}

// createSession generates a random session token, stores the session data in
// Redis with the configured TTL, and returns the token. IP and userAgent are
// stored alongside the session for the admin active sessions view.
func (s *authService) createSession(ctx context.Context, user *User, ip, userAgent string) (string, error) {
	token, err := generateSessionToken()
	if err != nil {
		return "", fmt.Errorf("generating session token: %w", err)
	}

	now := time.Now().UTC()
	session := Session{
		UserID:          user.ID,
		Email:           user.Email,
		Name:            user.DisplayName,
		IsAdmin:         user.IsAdmin,
		AvatarPath:      derefOrEmpty(user.AvatarPath),
		GuestCampaignID: derefOrEmpty(user.GuestCampaignID),
		IP:              ip,
		UserAgent:       userAgent,
		CreatedAt:       now,
		LastValidated:   now,
	}

	data, err := json.Marshal(session)
	if err != nil {
		return "", fmt.Errorf("marshaling session: %w", err)
	}

	key := sessionKeyPrefix + token
	if err := s.redis.Set(ctx, key, data, s.sessionTTL).Err(); err != nil {
		return "", fmt.Errorf("storing session in Redis: %w", err)
	}

	// Track this session token in the user's session set so we can invalidate
	// all sessions on password reset. The set has the same TTL as the session.
	userSetKey := userSessionsKeyPrefix + user.ID
	s.redis.SAdd(ctx, userSetKey, token)
	s.redis.Expire(ctx, userSetKey, s.sessionTTL)

	return token, nil
}

// --- Admin Session Management ---

// ListAllSessions scans Redis for all active sessions and returns them with
// metadata. Used by the admin security dashboard. Suitable for self-hosted
// instances with modest user counts (typically < 1000 sessions).
func (s *authService) ListAllSessions(ctx context.Context) ([]SessionInfo, error) {
	if s.redis == nil {
		return nil, nil
	}

	var sessions []SessionInfo
	var cursor uint64
	for {
		keys, nextCursor, err := s.redis.Scan(ctx, cursor, sessionKeyPrefix+"*", 100).Result()
		if err != nil {
			return nil, apperror.NewInternal(fmt.Errorf("scanning sessions: %w", err))
		}

		for _, key := range keys {
			token := strings.TrimPrefix(key, sessionKeyPrefix)

			data, err := s.redis.Get(ctx, key).Bytes()
			if err != nil {
				continue // Session expired between scan and get.
			}

			var session Session
			if err := json.Unmarshal(data, &session); err != nil {
				continue
			}

			ttl, _ := s.redis.TTL(ctx, key).Result()

			hint := token
			if len(hint) > 8 {
				hint = hint[:8]
			}

			sessions = append(sessions, SessionInfo{
				Token:     token,
				TokenHash: hashToken(token),
				TokenHint: hint,
				UserID:    session.UserID,
				Email:     session.Email,
				Name:      session.Name,
				IsAdmin:   session.IsAdmin,
				IP:        session.IP,
				UserAgent: session.UserAgent,
				CreatedAt: session.CreatedAt,
				TTL:       ttl,
			})
		}

		cursor = nextCursor
		if cursor == 0 {
			break
		}
	}

	return sessions, nil
}

// DestroyAllUserSessions removes all active sessions for a user from Redis.
// Returns the number of sessions destroyed. Used by admin force-logout.
func (s *authService) DestroyAllUserSessions(ctx context.Context, userID string) (int, error) {
	for _, fn := range s.onSessionsRevoked {
		fn(ctx, userID)
	}
	if s.redis == nil {
		return 0, nil
	}
	// A remembered device skips the two-factor code, so it ends with the
	// sessions it was remembered for.
	s.forgetTrustedDevices(ctx, userID)

	userSetKey := userSessionsKeyPrefix + userID
	tokens, err := s.redis.SMembers(ctx, userSetKey).Result()
	if err != nil {
		return 0, apperror.NewInternal(fmt.Errorf("listing user sessions: %w", err))
	}

	for _, token := range tokens {
		s.redis.Del(ctx, sessionKeyPrefix+token)
	}
	s.redis.Del(ctx, userSetKey)

	return len(tokens), nil
}

// --- Password Reset ---

// CanEmailResetLinks reports whether a reset link can be emailed at all, so
// the Forgot password page never promises an email that can't be sent.
func (s *authService) CanEmailResetLinks(ctx context.Context) bool {
	return s.mail != nil && s.mail.IsConfigured(ctx)
}

// InitiatePasswordReset generates a reset token, stores its hash in the DB,
// and sends a reset link via email. Always returns nil to avoid leaking whether
// the email exists, and answers before the work, whose length would tell.
func (s *authService) InitiatePasswordReset(ctx context.Context, email string) error {
	email = strings.ToLower(strings.TrimSpace(email))

	// Per-email rate limit: max 3 reset requests per 15 minutes.
	// Silently succeed when rate-limited to avoid leaking email existence.
	if s.redis != nil {
		rateLimitKey := "reset_rate:" + email
		count, _ := s.redis.Incr(ctx, rateLimitKey).Result()
		if count == 1 {
			s.redis.Expire(ctx, rateLimitKey, 15*time.Minute)
		}
		if count > 3 {
			slog.Debug("password reset rate-limited", slog.String("email_hash", hashEmail(email)))
			return nil
		}
	}

	// Looking the address up, storing the token and sending the mail take
	// longer for an address with an account, so the answer never waits for
	// them.
	if s.background == nil {
		return s.sendPasswordReset(ctx, email)
	}
	s.background(func() {
		bg, cancel := context.WithTimeout(context.WithoutCancel(ctx), resetSendBudget)
		defer cancel()
		if err := s.sendPasswordReset(bg, email); err != nil {
			slog.Error("password reset failed", slog.String("email_hash", hashEmail(email)), slog.Any("error", err))
		}
	})
	return nil
}

// sendPasswordReset stores a reset token for the account at email and mails
// its link. An address with no account is not an error.
func (s *authService) sendPasswordReset(ctx context.Context, email string) error {
	tokenBytes := make([]byte, resetTokenBytes)
	if _, err := rand.Read(tokenBytes); err != nil {
		return apperror.NewInternal(fmt.Errorf("generating reset token: %w", err))
	}
	plainToken := hex.EncodeToString(tokenBytes)
	tokenHash := hashToken(plainToken)
	expiresAt := time.Now().UTC().Add(resetTokenExpiry)

	// Look up user. If not found, log and return nil (don't reveal existence).
	user, err := s.repo.FindByEmail(ctx, email)
	if err != nil {
		slog.Debug("password reset requested for unknown email", slog.String("email_hash", hashEmail(email)))
		return nil
	}

	// Store hashed token in DB.
	if err := s.repo.CreateResetToken(ctx, user.ID, user.Email, tokenHash, expiresAt); err != nil {
		return apperror.NewInternal(fmt.Errorf("storing reset token: %w", err))
	}

	// Send the email with the plaintext token in the link.
	if s.mail != nil && s.mail.IsConfigured(ctx) {
		link := fmt.Sprintf("%s/reset-password?token=%s", s.baseURL, plainToken)
		site := s.siteName(ctx)
		body := fmt.Sprintf(
			"A password reset was requested for your %s account.\n\n"+
				"Click the link below to set a new password:\n%s\n\n"+
				"This link expires in 1 hour. If you did not request this, you can safely ignore this email.",
			site, link,
		)
		if err := s.mail.SendMail(ctx, []string{user.Email}, "Password Reset — "+site, body); err != nil {
			slog.Warn("failed to send password reset email",
				slog.String("user_id", user.ID),
				slog.Any("error", err),
			)
		}
	} else {
		slog.Warn("SMTP not configured; password reset email not sent — user will not receive the reset link",
			slog.String("user_id", user.ID),
		)
	}

	slog.Info("password reset initiated",
		slog.String("user_id", user.ID),
	)

	return nil
}

// ValidateResetToken checks that a reset token is valid, unused, and unexpired.
// Returns the associated email address on success.
func (s *authService) ValidateResetToken(ctx context.Context, token string) (string, error) {
	tokenHash := hashToken(token)

	_, email, expiresAt, usedAt, err := s.repo.FindResetToken(ctx, tokenHash)
	if err != nil {
		return "", apperror.NewBadRequest("this reset link doesn't work any more")
	}
	if usedAt != nil {
		return "", apperror.NewBadRequest("this reset link has already been used")
	}
	if time.Now().UTC().After(expiresAt) {
		return "", apperror.NewBadRequest("this reset link has expired")
	}

	return email, nil
}

// ResetPassword validates the token, hashes the new password, updates the
// user's password, and marks the token as used.
func (s *authService) ResetPassword(ctx context.Context, token, newPassword string) error {
	tokenHash := hashToken(token)

	userID, sentTo, expiresAt, usedAt, err := s.repo.FindResetToken(ctx, tokenHash)
	if err != nil {
		return apperror.NewBadRequest("this reset link doesn't work any more")
	}
	if usedAt != nil {
		return apperror.NewBadRequest("this reset link has already been used")
	}
	if time.Now().UTC().After(expiresAt) {
		return apperror.NewBadRequest("this reset link has expired")
	}

	// Hash the new password.
	hash, err := hashPassword(newPassword)
	if err != nil {
		return apperror.NewInternal(fmt.Errorf("hashing new password: %w", err))
	}

	// Claim the link before changing anything, so two submissions of the
	// same link cannot both set a password.
	claimed, err := s.repo.MarkResetTokenUsed(ctx, tokenHash)
	if err != nil {
		return apperror.NewInternal(fmt.Errorf("claiming reset token: %w", err))
	}
	if !claimed {
		return apperror.NewBadRequest("this reset link has already been used")
	}

	// Update password in DB.
	if err := s.repo.UpdatePassword(ctx, userID, hash); err != nil {
		return apperror.NewInternal(fmt.Errorf("updating password: %w", err))
	}

	// The link was only ever emailed, so using it proves that inbox.
	s.markEmailProven(ctx, userID, sentTo)

	// Invalidate all existing sessions for this user. If an attacker stole a
	// session, the legitimate user resetting their password revokes the attacker's access.
	s.destroyUserSessions(ctx, userID)
	s.protectSignIns(ctx, userID)

	slog.Info("password reset completed", slog.String("user_id", userID))
	return nil
}

// hashToken returns the hex-encoded SHA-256 hash of a plaintext token.
// We store the hash in the DB so a DB leak doesn't expose valid tokens.
func hashToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// destroyUserSessions removes all active sessions for a user from Redis.
// Called on password reset to invalidate any compromised sessions.
func (s *authService) destroyUserSessions(ctx context.Context, userID string) {
	for _, fn := range s.onSessionsRevoked {
		fn(ctx, userID)
	}
	if s.redis == nil {
		return
	}
	s.forgetTrustedDevices(ctx, userID)

	userSetKey := userSessionsKeyPrefix + userID
	tokens, err := s.redis.SMembers(ctx, userSetKey).Result()
	if err != nil {
		slog.Warn("failed to list user sessions for invalidation",
			slog.String("user_id", userID),
			slog.Any("error", err),
		)
		return
	}

	for _, token := range tokens {
		s.redis.Del(ctx, sessionKeyPrefix+token)
	}
	s.redis.Del(ctx, userSetKey)

	if len(tokens) > 0 {
		slog.Info("invalidated user sessions on password reset",
			slog.String("user_id", userID),
			slog.Int("session_count", len(tokens)),
		)
	}
}

// --- User Profile ---

// GetUser retrieves a user by ID. Used by the account settings page.
func (s *authService) GetUser(ctx context.Context, userID string) (*User, error) {
	user, err := s.repo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return user, nil
}

// GetTimezonesByIDs returns each given user's stored timezone in one read.
// Users without one are absent from the map.
func (s *authService) GetTimezonesByIDs(ctx context.Context, userIDs []string) (map[string]string, error) {
	return s.repo.GetTimezonesByIDs(ctx, userIDs)
}

// UpdateTimezone sets the user's IANA timezone. Validates the timezone string
// against Go's timezone database before persisting.
func (s *authService) UpdateTimezone(ctx context.Context, userID, timezone string) error {
	if timezone != "" {
		if _, err := time.LoadLocation(timezone); err != nil {
			return apperror.NewBadRequest("invalid timezone: " + timezone)
		}
	}
	return s.repo.UpdateTimezone(ctx, userID, timezone)
}

// GetViewPrefs returns the person's own viewing choices, defaults filled in.
func (s *authService) GetViewPrefs(ctx context.Context, userID string) (ViewPrefs, error) {
	raw, err := s.repo.GetViewPrefs(ctx, userID)
	if err != nil {
		return DefaultViewPrefs(), err
	}
	return ParseViewPrefs(raw), nil
}

// UpdateViewPrefs merges a partial change into the person's stored choices
// and returns the result. Only this user's row is written; campaign settings
// and other members are never touched.
func (s *authService) UpdateViewPrefs(ctx context.Context, userID string, input UpdateViewPrefsInput) (ViewPrefs, error) {
	cur, err := s.GetViewPrefs(ctx, userID)
	if err != nil {
		return cur, err
	}
	next, err := input.ApplyTo(cur)
	if err != nil {
		return cur, err
	}
	return s.saveViewPrefs(ctx, userID, cur, next)
}

// SetBrushHidden puts the header's Customize brush away in one campaign, or
// brings it back there, for this person only.
func (s *authService) SetBrushHidden(ctx context.Context, userID, campaignID string, hidden bool) (ViewPrefs, error) {
	cur, err := s.GetViewPrefs(ctx, userID)
	if err != nil {
		return cur, err
	}
	next, err := cur.WithBrushHidden(campaignID, hidden)
	if err != nil {
		return cur, err
	}
	return s.saveViewPrefs(ctx, userID, cur, next)
}

// SetStoreHidden puts the top bar's Store icon away in one campaign, or
// brings it back there, for this person only.
func (s *authService) SetStoreHidden(ctx context.Context, userID, campaignID string, hidden bool) (ViewPrefs, error) {
	cur, err := s.GetViewPrefs(ctx, userID)
	if err != nil {
		return cur, err
	}
	next, err := cur.WithStoreHidden(campaignID, hidden)
	if err != nil {
		return cur, err
	}
	return s.saveViewPrefs(ctx, userID, cur, next)
}

func (s *authService) saveViewPrefs(ctx context.Context, userID string, cur, next ViewPrefs) (ViewPrefs, error) {
	raw, err := json.Marshal(next)
	if err != nil {
		return cur, apperror.NewInternal(err)
	}
	if err := s.repo.SetViewPrefs(ctx, userID, raw); err != nil {
		return cur, err
	}
	return next, nil
}

// UpdateDisplayName sets the user's display name with validation.
func (s *authService) UpdateDisplayName(ctx context.Context, userID, displayName string) error {
	displayName = strings.TrimSpace(displayName)
	if displayName == "" {
		return apperror.NewBadRequest("display name is required")
	}
	if len(displayName) < 2 {
		return apperror.NewBadRequest("display name must be at least 2 characters")
	}
	if len(displayName) > 100 {
		return apperror.NewBadRequest("display name must be at most 100 characters")
	}
	return s.repo.UpdateDisplayName(ctx, userID, displayName)
}

// UpdateAvatarPath sets or clears the user's avatar image path.
func (s *authService) UpdateAvatarPath(ctx context.Context, userID string, avatarPath *string) error {
	return s.repo.UpdateAvatarPath(ctx, userID, avatarPath)
}

// UploadAvatar stores fileBytes through the wired media pipeline and
// records the resulting media id as the user's avatar. Once the new avatar
// is safely persisted, the previous one (if any) is deleted so it doesn't
// keep being served forever.
func (s *authService) UploadAvatar(ctx context.Context, userID string, fileBytes []byte, originalName, mimeType string) (string, string, error) {
	if s.avatarUploader == nil {
		return "", "", apperror.NewInternal(fmt.Errorf("avatar uploader not configured"))
	}
	oldAvatarPath := s.currentAvatarPath(ctx, userID)

	mediaID, url, err := s.avatarUploader.UploadAvatar(ctx, userID, fileBytes, originalName, mimeType)
	if err != nil {
		return "", "", err
	}
	if err := s.repo.UpdateAvatarPath(ctx, userID, &mediaID); err != nil {
		return "", "", apperror.NewInternal(fmt.Errorf("updating avatar path: %w", err))
	}
	s.refreshSessionAvatar(ctx, userID, &mediaID)
	s.deleteOldAvatarMedia(ctx, userID, oldAvatarPath, mediaID)
	return mediaID, url, nil
}

// ClearAvatar removes the user's avatar and deletes the underlying media
// file, once the column pointing to it has been cleared.
func (s *authService) ClearAvatar(ctx context.Context, userID string) error {
	oldAvatarPath := s.currentAvatarPath(ctx, userID)

	if err := s.repo.UpdateAvatarPath(ctx, userID, nil); err != nil {
		return apperror.NewInternal(fmt.Errorf("clearing avatar path: %w", err))
	}
	s.refreshSessionAvatar(ctx, userID, nil)
	s.deleteOldAvatarMedia(ctx, userID, oldAvatarPath, "")
	return nil
}

// currentAvatarPath looks up userID's avatar media id before it's
// overwritten or cleared, for deleteOldAvatarMedia to clean up afterward.
// Returns "" on any lookup failure -- a stale/missing read here only means
// the old file (if any) doesn't get cleaned up this time, never that the
// upload or clear the caller is performing gets blocked.
func (s *authService) currentAvatarPath(ctx context.Context, userID string) string {
	user, err := s.repo.FindByID(ctx, userID)
	if err != nil || user.AvatarPath == nil {
		return ""
	}
	return *user.AvatarPath
}

// deleteOldAvatarMedia removes oldAvatarPath's media row and file through
// the wired uploader, once the caller has already persisted the new state
// (a fresh upload's newMediaID, or "" for a clear). Skips a no-op delete
// when the "old" id is empty or unchanged, and is best-effort throughout:
// the avatar_path write already succeeded, so a cleanup failure here only
// leaves an unreferenced file behind, never blocks the caller.
func (s *authService) deleteOldAvatarMedia(ctx context.Context, userID, oldAvatarPath, newMediaID string) {
	if s.avatarUploader == nil || oldAvatarPath == "" || oldAvatarPath == newMediaID {
		return
	}
	if err := s.avatarUploader.DeleteAvatarMedia(ctx, userID, oldAvatarPath); err != nil {
		slog.Warn("auth: failed to delete the replaced avatar's media file",
			slog.String("user_id", userID), slog.String("media_id", oldAvatarPath), slog.Any("error", err))
	}
}

// refreshSessionAvatar patches AvatarPath on every one of userID's active
// sessions in Redis, preserving each session's remaining TTL. Session.
// AvatarPath is otherwise only refreshed by the periodic revalidation in
// ValidateSession (like Name/Email), which can lag up to
// sessionRevalidateInterval; calling this after an upload/clear makes the
// top bar reflect the change on the very next page render instead. Nil-safe
// and best-effort: a failure here costs nothing but that same staleness
// window, never the write to avatar_path (already committed by the caller).
func (s *authService) refreshSessionAvatar(ctx context.Context, userID string, avatarPath *string) {
	if s.redis == nil {
		return
	}
	newPath := ""
	if avatarPath != nil {
		newPath = *avatarPath
	}

	userSetKey := userSessionsKeyPrefix + userID
	tokens, err := s.redis.SMembers(ctx, userSetKey).Result()
	if err != nil {
		slog.Warn("auth: failed to list sessions for avatar refresh; top bar will catch up at the next revalidation",
			slog.String("user_id", userID), slog.Any("error", err))
		return
	}

	for _, token := range tokens {
		key := sessionKeyPrefix + token
		data, err := s.redis.Get(ctx, key).Bytes()
		if err != nil {
			continue // Expired between SMembers and Get.
		}
		var session Session
		if err := json.Unmarshal(data, &session); err != nil {
			continue
		}
		if session.AvatarPath == newPath {
			continue
		}
		session.AvatarPath = newPath

		updated, err := json.Marshal(session)
		if err != nil {
			continue
		}
		// SetXX + KeepTTL writes only if the key still exists, and never
		// changes its remaining TTL. A plain Set here (after a separate
		// TTL read) could recreate a session that was destroyed -- e.g. by
		// a concurrent logout -- between that read and this write.
		if err := s.redis.SetXX(ctx, key, updated, redis.KeepTTL).Err(); err != nil {
			slog.Warn("auth: failed to write avatar-refreshed session",
				slog.String("user_id", userID), slog.Any("error", err))
		}
	}
}

// ChangePassword verifies the current password, sets a new one, and returns
// the token of a fresh session for the calling device. Every older session is
// ended, so without the fresh one the caller would be signed out too. With
// two-factor on, a code is needed as well: a stolen session and password
// alone must not be enough to take the account over.
func (s *authService) ChangePassword(ctx context.Context, userID, currentPassword, newPassword, code, ip, userAgent string) (string, error) {
	user, err := s.repo.FindByID(ctx, userID)
	if err != nil {
		return "", err
	}

	// Verify current password.
	if !verifyPassword(currentPassword, user.PasswordHash) {
		return "", apperror.NewBadRequest("current password is incorrect")
	}

	// Before the code: checking one spends it, and a recovery code works once.
	if len(newPassword) < 8 {
		return "", apperror.NewBadRequest("new password must be at least 8 characters")
	}
	if len(newPassword) > 128 {
		return "", apperror.NewBadRequest("new password must be at most 128 characters")
	}

	if err := s.verifySecondFactorIfOn(ctx, user, code); err != nil {
		return "", err
	}

	// Hash and store.
	hash, err := hashPassword(newPassword)
	if err != nil {
		return "", fmt.Errorf("hashing new password: %w", err)
	}
	if err := s.repo.UpdatePassword(ctx, userID, hash); err != nil {
		return "", err
	}

	// Invalidate all existing sessions so any compromised session is terminated.
	s.destroyUserSessions(ctx, userID)
	token, err := s.createSession(ctx, user, ip, userAgent)
	if err != nil {
		return "", apperror.NewInternal(fmt.Errorf("creating session: %w", err))
	}
	return token, nil
}

// --- Email Change ---

// emailVerifyTokenBytes is the number of random bytes in an email verification token.
const emailVerifyTokenBytes = 32

// emailVerifyExpiry is how long an email verification link stays valid.
const emailVerifyExpiry = 24 * time.Hour

// RequestEmailChange initiates an email change by verifying the user's password,
// checking uniqueness of the new email, generating a verification token, and
// sending a verification link to the NEW email address.
func (s *authService) RequestEmailChange(ctx context.Context, userID, newEmail, currentPassword, code string) error {
	newEmail = strings.ToLower(strings.TrimSpace(newEmail))
	if newEmail == "" {
		return apperror.NewBadRequest("email address is required")
	}

	// Verify current password first.
	user, err := s.repo.FindByID(ctx, userID)
	if err != nil {
		return err
	}
	if !verifyPassword(currentPassword, user.PasswordHash) {
		return apperror.NewBadRequest("current password is incorrect")
	}

	// Don't allow changing to the same email.
	if newEmail == user.Email {
		return apperror.NewBadRequest("this is already your current email address")
	}

	// Check if the new email is already taken.
	exists, err := s.repo.EmailExists(ctx, newEmail)
	if err != nil {
		return apperror.NewInternal(fmt.Errorf("checking email: %w", err))
	}
	if exists {
		return apperror.NewConflict("an account with this email already exists")
	}

	// Last, since a recovery code works once.
	if err := s.verifySecondFactorIfOn(ctx, user, code); err != nil {
		return err
	}

	// Generate verification token.
	tokenBytes := make([]byte, emailVerifyTokenBytes)
	if _, err := rand.Read(tokenBytes); err != nil {
		return apperror.NewInternal(fmt.Errorf("generating verification token: %w", err))
	}
	plainToken := hex.EncodeToString(tokenBytes)
	tokenHash := hashToken(plainToken)
	expiresAt := time.Now().UTC().Add(emailVerifyExpiry)

	// Store pending email and token hash.
	if err := s.repo.SetPendingEmail(ctx, userID, newEmail, tokenHash, expiresAt); err != nil {
		return apperror.NewInternal(fmt.Errorf("storing pending email: %w", err))
	}

	// Send verification email to the NEW address.
	if s.mail != nil && s.mail.IsConfigured(ctx) {
		link := fmt.Sprintf("%s/account/email/verify?token=%s", s.baseURL, plainToken)
		site := s.siteName(ctx)
		body := fmt.Sprintf(
			"An email change was requested for your %s account.\n\n"+
				"Click the link below to confirm your new email address:\n%s\n\n"+
				"This link expires in 24 hours. If you did not request this change, you can safely ignore this email.",
			site, link,
		)
		if err := s.mail.SendMail(ctx, []string{newEmail}, "Verify Your New Email — "+site, body); err != nil {
			slog.Warn("failed to send email verification",
				slog.String("user_id", userID),
				slog.String("new_email_hash", hashEmail(newEmail)),
				slog.Any("error", err),
			)
			return apperror.NewInternal(fmt.Errorf("sending verification email: %w", err))
		}
	} else {
		slog.Warn("SMTP not configured; email verification link not sent",
			slog.String("user_id", userID),
			slog.String("new_email_hash", hashEmail(newEmail)),
		)
		return apperror.NewBadRequest("SMTP is not configured — cannot send verification email")
	}

	// The old address is told too, so a change the owner didn't ask for
	// doesn't go unnoticed. It carries no link; failing to send it never
	// blocks the change.
	if user.Email != "" && !strings.HasSuffix(user.Email, guestEmailDomain) {
		site := s.siteName(ctx)
		notice := fmt.Sprintf(
			"Someone asked to change the email on your %s account to %s.\n\n"+
				"Nothing changes until the link sent to that address is used. "+
				"If this wasn't you, change your password now and sign out of your other devices under Account settings.",
			site, newEmail,
		)
		if err := s.mail.SendMail(ctx, []string{user.Email}, "Email change requested — "+site, notice); err != nil {
			slog.Warn("failed to send email change notice", slog.String("user_id", userID), slog.Any("error", err))
		}
	}

	slog.Info("email change requested",
		slog.String("user_id", userID),
		slog.String("new_email_hash", hashEmail(newEmail)),
	)
	return nil
}

// ConfirmEmailChange validates the verification token and updates the user's email.
// Invalidates all sessions to force re-login with the new email.
func (s *authService) ConfirmEmailChange(ctx context.Context, token string) error {
	tokenHash := hashToken(token)

	userID, pendingEmail, expiresAt, err := s.repo.FindByEmailVerifyToken(ctx, tokenHash)
	if err != nil {
		return apperror.NewBadRequest("this link doesn't work any more")
	}
	if time.Now().UTC().After(expiresAt) {
		return apperror.NewBadRequest("this link has expired")
	}

	// Final uniqueness check (another user could have taken the email in the meantime).
	exists, err := s.repo.EmailExists(ctx, pendingEmail)
	if err != nil {
		return apperror.NewInternal(fmt.Errorf("checking email: %w", err))
	}
	if exists {
		return apperror.NewConflict("this email address is now taken by another account")
	}

	// Update the email and clear pending fields.
	if err := s.repo.ConfirmEmailChange(ctx, userID, pendingEmail); err != nil {
		return apperror.NewInternal(fmt.Errorf("confirming email change: %w", err))
	}

	// Invalidate all sessions — user must re-login with the new email.
	s.destroyUserSessions(ctx, userID)

	slog.Info("email change confirmed",
		slog.String("user_id", userID),
		slog.String("new_email_hash", hashEmail(pendingEmail)),
	)
	return nil
}

// DestroySessionByHash finds a session by the SHA-256 hash of its token
// and destroys it. Prevents exposing raw session tokens in admin UI URLs.
func (s *authService) DestroySessionByHash(ctx context.Context, tokenHash string) error {
	if s.redis == nil {
		return apperror.NewInternal(fmt.Errorf("redis not available"))
	}

	// Scan all sessions to find the one matching the hash.
	var cursor uint64
	for {
		keys, nextCursor, err := s.redis.Scan(ctx, cursor, sessionKeyPrefix+"*", 100).Result()
		if err != nil {
			return apperror.NewInternal(fmt.Errorf("scanning sessions: %w", err))
		}

		for _, key := range keys {
			token := strings.TrimPrefix(key, sessionKeyPrefix)
			if hashToken(token) == tokenHash {
				return s.DestroySession(ctx, token)
			}
		}

		cursor = nextCursor
		if cursor == 0 {
			break
		}
	}

	return apperror.NewNotFound("session not found")
}

// --- Password Hashing (argon2id) ---

// hashPassword creates an argon2id hash of the given password. The output
// format is: $argon2id$v=19$m=65536,t=3,p=4$<salt>$<hash>
// This format is compatible with most argon2 libraries and allows self-
// contained verification without separate salt storage.
func hashPassword(password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generating salt: %w", err)
	}

	hash := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)

	// Encode to the standard PHC string format.
	b64Salt := base64.RawStdEncoding.EncodeToString(salt)
	b64Hash := base64.RawStdEncoding.EncodeToString(hash)

	encoded := fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads, b64Salt, b64Hash)

	return encoded, nil
}

// verifyPassword checks a plaintext password against an argon2id hash string.
// Returns true if the password matches.
func verifyPassword(password, encodedHash string) bool {
	// Parse the encoded hash to extract parameters, salt, and hash.
	parts := strings.Split(encodedHash, "$")
	if len(parts) != 6 {
		return false
	}

	var memory uint32
	var iterations uint32
	var parallelism uint8
	_, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iterations, &parallelism)
	if err != nil {
		return false
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false
	}

	expectedHash, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false
	}

	// Compute the hash of the provided password with the same parameters.
	computedHash := argon2.IDKey([]byte(password), salt, iterations, memory, parallelism, uint32(len(expectedHash)))

	// Constant-time comparison to prevent timing attacks.
	return subtle.ConstantTimeCompare(expectedHash, computedHash) == 1
}

// standInHash is a real hash no password is known for, compared against when
// an account has none.
var standInHash = sync.OnceValue(func() string {
	b := make([]byte, resetTokenBytes)
	_, _ = rand.Read(b)
	h, _ := hashPassword(hex.EncodeToString(b))
	return h
})

// passwordMatches is verifyPassword for sign-in, where the time taken must not
// tell an address with an account from one without. An account that is missing
// or has no password costs the same work and never matches.
func passwordMatches(password, storedHash string) bool {
	if storedHash == "" {
		verifyPassword(password, standInHash())
		return false
	}
	return verifyPassword(password, storedHash)
}

// --- Helpers ---

// generateUUID creates a new v4 UUID string using crypto/rand.
// Format: xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx
func generateUUID() string {
	uuid := make([]byte, 16)
	_, _ = rand.Read(uuid)

	// Set version (4) and variant (RFC 4122) bits.
	uuid[6] = (uuid[6] & 0x0f) | 0x40 // Version 4
	uuid[8] = (uuid[8] & 0x3f) | 0x80 // Variant RFC 4122

	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		uuid[0:4], uuid[4:6], uuid[6:8], uuid[8:10], uuid[10:16])
}

// generateSessionToken creates a cryptographically random hex-encoded token.
func generateSessionToken() (string, error) {
	b := make([]byte, sessionTokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// derefOrEmpty returns *s, or "" if s is nil.
func derefOrEmpty(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// isNotFound checks if an error is an apperror.NotFound type.
func isNotFound(err error, target **apperror.AppError) bool {
	if err == nil {
		return false
	}
	var appErr *apperror.AppError
	if ok := errorAs(err, &appErr); ok && appErr.Code == 404 {
		*target = appErr
		return true
	}
	return false
}

// errorAs is a thin wrapper around type assertion for AppError.
func errorAs(err error, target **apperror.AppError) bool {
	ae, ok := err.(*apperror.AppError)
	if ok {
		*target = ae
	}
	return ok
}

// --- Re-Authentication for Sensitive Operations ---

// reauthKeyPrefix is the Redis key prefix for re-authentication confirmations.
// A confirmation belongs to the session that made it, so another session of
// the same account (a stolen cookie, say) can't ride it.
const reauthKeyPrefix = "reauth_confirmed:"

// reauthFailuresKeyPrefix counts wrong re-confirmation passwords per account,
// across every session and address, so a signed-in session can't be used to
// guess the password.
const reauthFailuresKeyPrefix = "reauth_failures:"

// reauthWindow is how long a re-authentication confirmation remains valid.
// After this window, the admin must re-enter their password for the next
// sensitive operation.
const reauthWindow = 5 * time.Minute

// reauthMaxFailures wrong passwords within reauthLockWindow pause the
// account's re-confirmations until the window runs out.
const (
	reauthMaxFailures = 5
	reauthLockWindow  = 15 * time.Minute
)

// reauthKey names the confirmation for one session. The token is hashed so
// the raw session token never appears in a key name.
func reauthKey(userID, sessionToken string) string {
	return reauthKeyPrefix + userID + ":" + hashToken(sessionToken)
}

// ConfirmReauth validates the user's password and marks this session as
// re-confirmed for the reauthWindow. Each attempt takes its number before the
// password is checked, so parallel guesses can't slip past the limit and the
// expensive hash isn't run once the account is paused.
func (s *authService) ConfirmReauth(ctx context.Context, userID, sessionToken, password string) error {
	if sessionToken == "" {
		return apperror.NewUnauthorized("authentication required")
	}
	failKey := reauthFailuresKeyPrefix + userID
	var attempt *redis.IntCmd
	if _, err := s.redis.TxPipelined(ctx, func(p redis.Pipeliner) error {
		attempt = p.Incr(ctx, failKey)
		p.Expire(ctx, failKey, reauthLockWindow)
		return nil
	}); err != nil {
		return apperror.NewInternal(fmt.Errorf("counting reauth attempts: %w", err))
	}
	if attempt.Val() > reauthMaxFailures {
		return apperror.NewTooManyRequests("too many wrong passwords; try again in 15 minutes")
	}

	user, err := s.repo.FindByID(ctx, userID)
	if err != nil {
		return apperror.NewInternal(fmt.Errorf("finding user for reauth: %w", err))
	}

	if !verifyPassword(password, user.PasswordHash) {
		return apperror.NewUnauthorized("incorrect password")
	}
	s.redis.Del(ctx, failKey)

	if err := s.redis.Set(ctx, reauthKey(userID, sessionToken), "1", reauthWindow).Err(); err != nil {
		return apperror.NewInternal(fmt.Errorf("storing reauth confirmation: %w", err))
	}

	return nil
}

// IsReauthValid reports whether this session re-confirmed its password
// within the reauthWindow.
func (s *authService) IsReauthValid(ctx context.Context, userID, sessionToken string) (bool, error) {
	if sessionToken == "" {
		return false, nil
	}
	exists, err := s.redis.Exists(ctx, reauthKey(userID, sessionToken)).Result()
	if err != nil {
		return false, apperror.NewInternal(fmt.Errorf("checking reauth status: %w", err))
	}
	return exists > 0, nil
}
