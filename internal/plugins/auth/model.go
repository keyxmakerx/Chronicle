// Package auth handles user authentication, session management, and password
// security for Chronicle. It provides registration, login, logout, and session
// validation via random session tokens stored in Redis.
//
// This is a CORE plugin -- always enabled, cannot be disabled.
package auth

import (
	"time"
)

// User represents a registered Chronicle user. This is the domain model used
// throughout the application. Database scanning and JSON marshaling use this
// struct directly.
type User struct {
	ID           string  `json:"id"`
	Email        string  `json:"email"`
	DisplayName  string  `json:"display_name"`
	PasswordHash string  `json:"-"` // Never expose in JSON responses.
	AvatarPath   *string `json:"avatar_path,omitempty"`
	IsAdmin      bool    `json:"is_admin"`
	IsDisabled   bool    `json:"is_disabled"`
	TOTPSecret   *string `json:"-"` // Never expose.
	TOTPEnabled  bool    `json:"totp_enabled"`
	Timezone     *string `json:"timezone,omitempty"` // IANA timezone (e.g. "America/New_York"). Nil = UTC.
	// GuestCampaignID is set while the account is a guest: joined with a
	// guest code, fenced to that one campaign, with no email or password.
	GuestCampaignID *string    `json:"guest_campaign_id,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	LastLoginAt     *time.Time `json:"last_login_at,omitempty"`
	// EmailProven says the email was shown to reach the account's owner (see
	// MarkEmailProven). Provider sign-in links an account by email only when
	// it is set. Read by FindByID and FindByEmail only.
	EmailProven bool `json:"-"`
}

// --- Request DTOs (bound from HTTP requests) ---

// RegisterRequest holds the data submitted by the registration form.
type RegisterRequest struct {
	Email       string `json:"email" form:"email" validate:"required,email,max=255"`
	DisplayName string `json:"display_name" form:"display_name" validate:"required,min=2,max=100"`
	Password    string `json:"password" form:"password" validate:"required,min=8,max=128"`
	Confirm     string `json:"confirm" form:"confirm" validate:"required,eqfield=Password"`
}

// LoginRequest holds the data submitted by the login form.
type LoginRequest struct {
	Email    string `json:"email" form:"email" validate:"required,email"`
	Password string `json:"password" form:"password" validate:"required"`
}

// --- Service Input DTOs (passed from handler to service) ---

// RegisterInput is the validated input for creating a new user.
type RegisterInput struct {
	Email       string
	DisplayName string
	Password    string
	// InviteToken carries a campaign invite token when the registration came
	// through the invite-accept flow. In invite-only mode it is the only way a
	// non-first user may register; ignored in open mode.
	InviteToken string
}

// LoginInput is the validated input for authenticating a user.
type LoginInput struct {
	Email     string
	Password  string
	IP        string // Client IP for session tracking.
	UserAgent string // Client User-Agent for session tracking.
	// TrustedDevice is the remembered-device cookie, which skips the code
	// step for the person it was issued to.
	TrustedDevice string
}

// --- Session ---

// Session represents an authenticated user session stored in Redis.
// The session ID is the key, and this struct is the value (JSON-encoded).
// LastValidated tracks when the session was last checked against the database
// to detect user deletions, disablements, or privilege changes that occurred
// outside the normal service layer. Zero-value triggers immediate revalidation
// (backwards-compatible with sessions created before this field existed).
type Session struct {
	UserID  string `json:"user_id"`
	Email   string `json:"email"`
	Name    string `json:"name"`
	IsAdmin bool   `json:"is_admin"`
	// AvatarPath is the user's avatar media id (empty if unset). Cached here
	// like Name/Email so the top bar can render it without a DB hit on every
	// page; it carries the same eventual-consistency lag as those fields —
	// refreshed at login and by the periodic revalidation below.
	AvatarPath string `json:"avatar_path,omitempty"`
	// GuestCampaignID fences a guest's session to their one campaign.
	GuestCampaignID string    `json:"guest_campaign_id,omitempty"`
	IP              string    `json:"ip,omitempty"`
	UserAgent       string    `json:"user_agent,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	LastValidated   time.Time `json:"last_validated"`
	// SignInReview is set on each validation, never stored, when linked
	// provider sign-ins are on hold; RequireAuth then sends the person to the
	// review page. Computed per request so a Keep or Remove takes effect at
	// once without rewriting the stored session.
	SignInReview bool `json:"-"`
}

// SessionInfo extends Session with metadata for the admin active sessions view.
type SessionInfo struct {
	Token     string        `json:"-"`          // Full token (for termination). Never expose in UI.
	TokenHash string        `json:"-"`          // SHA-256 hash of token for safe URL references.
	TokenHint string        `json:"token_hint"` // First 8 chars for display.
	UserID    string        `json:"user_id"`
	Email     string        `json:"email"`
	Name      string        `json:"name"`
	IsAdmin   bool          `json:"is_admin"`
	IP        string        `json:"ip"`
	UserAgent string        `json:"user_agent"`
	CreatedAt time.Time     `json:"created_at"`
	TTL       time.Duration `json:"ttl"` // Remaining time-to-live.
}
