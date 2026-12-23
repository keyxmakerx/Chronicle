package settings

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/sitelook"
)

// SettingsService handles business logic for site settings and storage limits.
// It parses string values from the database into typed structs and resolves
// the override chain (per-campaign > per-user > global) for effective limits.
type SettingsService interface {
	// TrashRetentionDays is how long deleted world pages wait in a Trash.
	TrashRetentionDays(ctx context.Context) int
	// UpdateTrashRetentionDays saves it; only TrashRetentionChoices pass.
	UpdateTrashRetentionDays(ctx context.Context, days int) error

	// SiteTrashRetentionDays is how long a deleted campaign or a file clean-up
	// waits in the site Trash.
	SiteTrashRetentionDays(ctx context.Context) (int, error)
	// UpdateSiteTrashRetentionDays saves it; only SiteTrashRetentionChoices pass.
	UpdateSiteTrashRetentionDays(ctx context.Context, days int) error

	// LongTermTrashMonths is how long removed pages and players' old values
	// stay packed after the Trash; 0 is off.
	LongTermTrashMonths(ctx context.Context) int
	// UpdateLongTermTrashMonths saves it; only LongTermTrashChoices pass.
	UpdateLongTermTrashMonths(ctx context.Context, months int) error

	// GetStorageLimits returns the parsed global storage limits.
	GetStorageLimits(ctx context.Context) (*GlobalStorageLimits, error)

	// UpdateStorageLimits validates and persists updated global storage limits.
	UpdateStorageLimits(ctx context.Context, limits *GlobalStorageLimits) error

	// GetEffectiveLimits resolves the final storage limits for a given user and
	// campaign. Override priority: per-campaign > per-user > global. A value of
	// 0 at any tier means unlimited (no cap enforced).
	GetEffectiveLimits(ctx context.Context, userID, campaignID string) (*EffectiveLimits, error)

	// GetUserLimit returns the per-user storage override, or nil if none exists.
	GetUserLimit(ctx context.Context, userID string) (*UserStorageLimit, error)

	// SetUserLimit validates and upserts a per-user storage override.
	SetUserLimit(ctx context.Context, limit *UserStorageLimit) error

	// DeleteUserLimit removes a per-user storage override.
	DeleteUserLimit(ctx context.Context, userID string) error

	// GetCampaignLimit returns the per-campaign storage override, or nil if none exists.
	GetCampaignLimit(ctx context.Context, campaignID string) (*CampaignStorageLimit, error)

	// SetCampaignLimit validates and upserts a per-campaign storage override.
	SetCampaignLimit(ctx context.Context, limit *CampaignStorageLimit) error

	// DeleteCampaignLimit removes a per-campaign storage override.
	DeleteCampaignLimit(ctx context.Context, campaignID string) error

	// ListUserLimits returns all per-user overrides with display names.
	ListUserLimits(ctx context.Context) ([]UserStorageLimitWithName, error)

	// ListCampaignLimits returns all per-campaign overrides with campaign names.
	ListCampaignLimits(ctx context.Context) ([]CampaignStorageLimitWithName, error)

	// SetUserBypass sets a temporary bypass on a user's storage limits.
	SetUserBypass(ctx context.Context, userID string, maxUpload *int64, expiresAt time.Time, reason, grantedBy string) error

	// ClearUserBypass removes the temporary bypass from a user's storage limits.
	ClearUserBypass(ctx context.Context, userID string) error

	// SetCampaignBypass sets a temporary bypass on a campaign's storage limits.
	SetCampaignBypass(ctx context.Context, campaignID string, maxStorage *int64, maxFiles *int, expiresAt time.Time, reason, grantedBy string) error

	// ClearCampaignBypass removes the temporary bypass from a campaign's storage limits.
	ClearCampaignBypass(ctx context.Context, campaignID string) error

	// GetCORSOrigins returns the list of additional CORS origins from the database.
	// Returns an empty slice if no origins are configured.
	GetCORSOrigins(ctx context.Context) ([]string, error)

	// UpdateCORSOrigins replaces the CORS origin whitelist with the given origins.
	// Each origin must be a valid URL scheme+host (e.g., "http://localhost:30000").
	UpdateCORSOrigins(ctx context.Context, origins []string) error

	// GetRegistrationMode returns the site registration mode ("open", "invite",
	// "closed"), defaulting to "open" when unset or invalid.
	GetRegistrationMode(ctx context.Context) (string, error)

	// UpdateRegistrationMode validates and persists the site registration mode.
	UpdateRegistrationMode(ctx context.Context, mode string) error

	// GetClientIPHeader returns which header is believed for the visitor's
	// address, defaulting to "auto" when unset or invalid.
	GetClientIPHeader(ctx context.Context) (string, error)

	// UpdateClientIPHeader validates and persists that choice.
	UpdateClientIPHeader(ctx context.Context, mode string) error

	// MaxUploadCeiling is the largest per-file upload size any request could
	// be allowed: the site limit and every per-person override or active
	// bypass. A limit of 0 at a tier means "use fallback", as the upload
	// route resolves it. It lets a size cap run before anyone is signed in.
	MaxUploadCeiling(ctx context.Context, fallback int64) (int64, error)

	// GetSiteLook returns the saved site look. A site that never saved one
	// gets the zero value (Configured false), which renders as before. Reads
	// are cached briefly because every page render asks for it.
	GetSiteLook(ctx context.Context) (sitelook.Settings, error)

	// UpdateSiteLook validates and persists the site look and returns the
	// normalised values that were stored.
	UpdateSiteLook(ctx context.Context, in sitelook.Settings) (sitelook.Settings, error)
}

// settingsService implements SettingsService.
type settingsService struct {
	repo SettingsRepository

	// siteLook caches the site look: the layout reads it on every render, and
	// it changes only when an admin saves. The TTL bounds staleness if another
	// instance wrote it; a local save drops the cache at once.
	siteLookMu     sync.Mutex
	siteLook       sitelook.Settings
	siteLookExpiry time.Time
}

// siteLookTTL is how long a cached site look is trusted.
const siteLookTTL = 15 * time.Second

// NewSettingsService creates a new settings service.
func NewSettingsService(repo SettingsRepository) SettingsService {
	return &settingsService{repo: repo}
}

// GetStorageLimits reads all storage-related settings and parses them into
// a typed struct. Missing or unparseable values fall back to safe defaults.
func (s *settingsService) GetStorageLimits(ctx context.Context) (*GlobalStorageLimits, error) {
	all, err := s.repo.GetAll(ctx)
	if err != nil {
		return nil, err
	}

	return &GlobalStorageLimits{
		MaxUploadSize:          parseInt64(all[KeyMaxUploadSize], 10485760),
		MaxStoragePerUser:      parseInt64(all[KeyMaxStoragePerUser], 0),
		MaxStoragePerCampaign:  parseInt64(all[KeyMaxStoragePerCampaign], 0),
		MaxFilesPerCampaign:    parseInt(all[KeyMaxFilesPerCampaign], 0),
		RateLimitUploadsPerMin: parseInt(all[KeyRateLimitUploadsPerMin], 30),
	}, nil
}

// UpdateStorageLimits validates the limits and persists each one as a
// separate key-value row. Negative values are rejected.
func (s *settingsService) UpdateStorageLimits(ctx context.Context, limits *GlobalStorageLimits) error {
	if limits.MaxUploadSize < 0 {
		return apperror.NewBadRequest("max upload size cannot be negative")
	}
	if limits.MaxStoragePerUser < 0 {
		return apperror.NewBadRequest("max storage per user cannot be negative")
	}
	if limits.MaxStoragePerCampaign < 0 {
		return apperror.NewBadRequest("max storage per campaign cannot be negative")
	}
	if limits.MaxFilesPerCampaign < 0 {
		return apperror.NewBadRequest("max files per campaign cannot be negative")
	}
	if limits.RateLimitUploadsPerMin < 0 {
		return apperror.NewBadRequest("rate limit cannot be negative")
	}

	// Persist each setting individually so partial updates work.
	settings := map[string]string{
		KeyMaxUploadSize:          strconv.FormatInt(limits.MaxUploadSize, 10),
		KeyMaxStoragePerUser:      strconv.FormatInt(limits.MaxStoragePerUser, 10),
		KeyMaxStoragePerCampaign:  strconv.FormatInt(limits.MaxStoragePerCampaign, 10),
		KeyMaxFilesPerCampaign:    strconv.Itoa(limits.MaxFilesPerCampaign),
		KeyRateLimitUploadsPerMin: strconv.Itoa(limits.RateLimitUploadsPerMin),
	}

	for key, value := range settings {
		if err := s.repo.Set(ctx, key, value); err != nil {
			return fmt.Errorf("persisting %s: %w", key, err)
		}
	}
	return nil
}

// GetEffectiveLimits resolves the final limits for a user+campaign context.
// Override priority: an unexpired bypass, then the campaign's own limit, then
// the person's, then the site's. A NULL field inherits from the next tier. For
// storage and file counts 0 means no cap; for the upload size it means the
// server's own configured limit applies.
func (s *settingsService) GetEffectiveLimits(ctx context.Context, userID, campaignID string) (*EffectiveLimits, error) {
	global, err := s.GetStorageLimits(ctx)
	if err != nil {
		return nil, err
	}

	// Start with global defaults.
	effective := &EffectiveLimits{
		MaxUploadSize:   global.MaxUploadSize,
		MaxTotalStorage: global.MaxStoragePerUser,
		MaxFiles:        global.MaxFilesPerCampaign,
	}
	// The storage total counted against a campaign is the campaign's; the
	// per-person figure covers only uploads that belong to no campaign.
	if campaignID != "" {
		effective.MaxTotalStorage = global.MaxStoragePerCampaign
	}

	// Layer per-user overrides if a userID was provided.
	var userLimit *UserStorageLimit
	if userID != "" {
		userLimit, err = s.repo.GetUserLimit(ctx, userID)
		if err != nil {
			return nil, err
		}
		if userLimit != nil {
			if userLimit.MaxUploadSize != nil {
				effective.MaxUploadSize = *userLimit.MaxUploadSize
			}
			if userLimit.MaxTotalStorage != nil {
				effective.MaxTotalStorage = *userLimit.MaxTotalStorage
			}
		}
	}

	// Layer per-campaign overrides if a campaignID was provided.
	var campaignLimit *CampaignStorageLimit
	if campaignID != "" {
		campaignLimit, err = s.repo.GetCampaignLimit(ctx, campaignID)
		if err != nil {
			return nil, err
		}
		if campaignLimit != nil {
			if campaignLimit.MaxTotalStorage != nil {
				effective.MaxTotalStorage = *campaignLimit.MaxTotalStorage
			}
			if campaignLimit.MaxFiles != nil {
				effective.MaxFiles = *campaignLimit.MaxFiles
			}
		}
	}

	// Apply active bypasses as the highest-priority overrides.
	// Bypasses are time-limited and auto-expire; only apply if not expired.
	if userLimit.HasActiveBypass() {
		if userLimit.BypassMaxUpload != nil {
			effective.MaxUploadSize = *userLimit.BypassMaxUpload
		}
	}
	if campaignLimit.HasActiveBypass() {
		if campaignLimit.BypassMaxStorage != nil {
			effective.MaxTotalStorage = *campaignLimit.BypassMaxStorage
		}
		if campaignLimit.BypassMaxFiles != nil {
			effective.MaxFiles = *campaignLimit.BypassMaxFiles
		}
	}

	return effective, nil
}

// --- Per-User Limit Pass-Through ---

// GetUserLimit delegates to the repository.
func (s *settingsService) GetUserLimit(ctx context.Context, userID string) (*UserStorageLimit, error) {
	if userID == "" {
		return nil, apperror.NewBadRequest("user ID is required")
	}
	return s.repo.GetUserLimit(ctx, userID)
}

// SetUserLimit validates and upserts a per-user override.
func (s *settingsService) SetUserLimit(ctx context.Context, limit *UserStorageLimit) error {
	if limit.UserID == "" {
		return apperror.NewBadRequest("user ID is required")
	}
	// Validate that override values are non-negative when set.
	if limit.MaxUploadSize != nil && *limit.MaxUploadSize < 0 {
		return apperror.NewBadRequest("max upload size cannot be negative")
	}
	if limit.MaxTotalStorage != nil && *limit.MaxTotalStorage < 0 {
		return apperror.NewBadRequest("max total storage cannot be negative")
	}
	return s.repo.SetUserLimit(ctx, limit)
}

// DeleteUserLimit removes a per-user override.
func (s *settingsService) DeleteUserLimit(ctx context.Context, userID string) error {
	if userID == "" {
		return apperror.NewBadRequest("user ID is required")
	}
	return s.repo.DeleteUserLimit(ctx, userID)
}

// --- Per-Campaign Limit Pass-Through ---

// GetCampaignLimit delegates to the repository.
func (s *settingsService) GetCampaignLimit(ctx context.Context, campaignID string) (*CampaignStorageLimit, error) {
	if campaignID == "" {
		return nil, apperror.NewBadRequest("campaign ID is required")
	}
	return s.repo.GetCampaignLimit(ctx, campaignID)
}

// SetCampaignLimit validates and upserts a per-campaign override.
func (s *settingsService) SetCampaignLimit(ctx context.Context, limit *CampaignStorageLimit) error {
	if limit.CampaignID == "" {
		return apperror.NewBadRequest("campaign ID is required")
	}
	if limit.MaxTotalStorage != nil && *limit.MaxTotalStorage < 0 {
		return apperror.NewBadRequest("max total storage cannot be negative")
	}
	if limit.MaxFiles != nil && *limit.MaxFiles < 0 {
		return apperror.NewBadRequest("max files cannot be negative")
	}
	return s.repo.SetCampaignLimit(ctx, limit)
}

// DeleteCampaignLimit removes a per-campaign override.
func (s *settingsService) DeleteCampaignLimit(ctx context.Context, campaignID string) error {
	if campaignID == "" {
		return apperror.NewBadRequest("campaign ID is required")
	}
	return s.repo.DeleteCampaignLimit(ctx, campaignID)
}

// --- Admin List Views ---

// ListUserLimits returns all per-user overrides with display names.
func (s *settingsService) ListUserLimits(ctx context.Context) ([]UserStorageLimitWithName, error) {
	return s.repo.ListUserLimits(ctx)
}

// ListCampaignLimits returns all per-campaign overrides with campaign names.
func (s *settingsService) ListCampaignLimits(ctx context.Context) ([]CampaignStorageLimitWithName, error) {
	return s.repo.ListCampaignLimits(ctx)
}

// --- Temporary Bypass Methods ---

// SetUserBypass validates and sets a temporary bypass on a user's storage limits.
func (s *settingsService) SetUserBypass(ctx context.Context, userID string, maxUpload *int64, expiresAt time.Time, reason, grantedBy string) error {
	if userID == "" {
		return apperror.NewBadRequest("user ID is required")
	}
	if grantedBy == "" {
		return apperror.NewBadRequest("granted_by is required")
	}
	if expiresAt.Before(time.Now()) {
		return apperror.NewBadRequest("expiration must be in the future")
	}
	if maxUpload != nil && *maxUpload < 0 {
		return apperror.NewBadRequest("bypass max upload cannot be negative")
	}
	return s.repo.SetUserBypass(ctx, userID, maxUpload, expiresAt, reason, grantedBy)
}

// ClearUserBypass removes the temporary bypass from a user's storage limits.
func (s *settingsService) ClearUserBypass(ctx context.Context, userID string) error {
	if userID == "" {
		return apperror.NewBadRequest("user ID is required")
	}
	return s.repo.ClearUserBypass(ctx, userID)
}

// SetCampaignBypass validates and sets a temporary bypass on a campaign's storage limits.
func (s *settingsService) SetCampaignBypass(ctx context.Context, campaignID string, maxStorage *int64, maxFiles *int, expiresAt time.Time, reason, grantedBy string) error {
	if campaignID == "" {
		return apperror.NewBadRequest("campaign ID is required")
	}
	if grantedBy == "" {
		return apperror.NewBadRequest("granted_by is required")
	}
	if expiresAt.Before(time.Now()) {
		return apperror.NewBadRequest("expiration must be in the future")
	}
	if maxStorage != nil && *maxStorage < 0 {
		return apperror.NewBadRequest("bypass max storage cannot be negative")
	}
	if maxFiles != nil && *maxFiles < 0 {
		return apperror.NewBadRequest("bypass max files cannot be negative")
	}
	return s.repo.SetCampaignBypass(ctx, campaignID, maxStorage, maxFiles, expiresAt, reason, grantedBy)
}

// ClearCampaignBypass removes the temporary bypass from a campaign's storage limits.
func (s *settingsService) ClearCampaignBypass(ctx context.Context, campaignID string) error {
	if campaignID == "" {
		return apperror.NewBadRequest("campaign ID is required")
	}
	return s.repo.ClearCampaignBypass(ctx, campaignID)
}

// --- Registration Gate ---

// GetRegistrationMode returns the site registration mode ("open", "invite", or
// "closed"). Defaults to "open" when the setting is unset or holds an
// unrecognized value, so a fresh install (and any misconfiguration) fails open —
// registration keeps working until an admin deliberately restricts it.
func (s *settingsService) GetRegistrationMode(ctx context.Context) (string, error) {
	raw, err := s.repo.Get(ctx, KeyRegistrationMode)
	if err != nil {
		var appErr *apperror.AppError
		if errors.As(err, &appErr) && appErr.Code == 404 {
			return RegistrationOpen, nil
		}
		return RegistrationOpen, err
	}
	if !IsValidRegistrationMode(raw) {
		return RegistrationOpen, nil
	}
	return raw, nil
}

// UpdateRegistrationMode validates and persists the site registration mode.
func (s *settingsService) UpdateRegistrationMode(ctx context.Context, mode string) error {
	if !IsValidRegistrationMode(mode) {
		return apperror.NewBadRequest("registration mode must be open, invite, or closed")
	}
	return s.repo.Set(ctx, KeyRegistrationMode, mode)
}

// --- Visitor address header ---

// GetClientIPHeader returns the saved header choice. An install that never
// picked, or holds an unrecognised value, reads as "auto".
func (s *settingsService) GetClientIPHeader(ctx context.Context) (string, error) {
	raw, err := s.repo.Get(ctx, KeyClientIPHeader)
	if err != nil {
		var appErr *apperror.AppError
		if errors.As(err, &appErr) && appErr.Code == 404 {
			return ClientIPAuto, nil
		}
		return ClientIPAuto, err
	}
	if !IsValidClientIPHeader(raw) {
		return ClientIPAuto, nil
	}
	return raw, nil
}

// UpdateClientIPHeader validates and persists the header choice.
func (s *settingsService) UpdateClientIPHeader(ctx context.Context, mode string) error {
	if !IsValidClientIPHeader(mode) {
		return apperror.NewBadRequest("visitor address header must be auto, x-real-ip, x-forwarded-for or direct")
	}
	return s.repo.Set(ctx, KeyClientIPHeader, mode)
}

// MaxUploadCeiling returns the largest per-file upload size the upload route
// could resolve for anyone, mirroring GetEffectiveLimits: the site limit,
// each person's own limit, and each unexpired bypass, where 0 at any tier
// resolves to fallback.
func (s *settingsService) MaxUploadCeiling(ctx context.Context, fallback int64) (int64, error) {
	global, err := s.GetStorageLimits(ctx)
	if err != nil {
		return 0, err
	}
	resolve := func(v int64) int64 {
		if v <= 0 {
			return fallback
		}
		return v
	}
	ceiling := resolve(global.MaxUploadSize)

	users, err := s.repo.ListUserLimits(ctx)
	if err != nil {
		return 0, err
	}
	for i := range users {
		u := &users[i].UserStorageLimit
		if u.MaxUploadSize != nil {
			ceiling = max(ceiling, resolve(*u.MaxUploadSize))
		}
		if u.HasActiveBypass() && u.BypassMaxUpload != nil {
			ceiling = max(ceiling, resolve(*u.BypassMaxUpload))
		}
	}
	return ceiling, nil
}

// --- CORS Origin Management ---

// GetCORSOrigins reads the comma-separated CORS origin list from site_settings.
func (s *settingsService) GetCORSOrigins(ctx context.Context) ([]string, error) {
	raw, err := s.repo.Get(ctx, KeyCORSAllowedOrigins)
	if err != nil {
		// Not found is fine — no origins configured yet.
		var appErr *apperror.AppError
		if errors.As(err, &appErr) && appErr.Code == 404 {
			return nil, nil
		}
		return nil, err
	}
	if raw == "" {
		return nil, nil
	}
	var origins []string
	for _, o := range strings.Split(raw, ",") {
		o = strings.TrimSpace(o)
		if o != "" {
			origins = append(origins, o)
		}
	}
	return origins, nil
}

// UpdateCORSOrigins validates and persists the CORS origin whitelist.
func (s *settingsService) UpdateCORSOrigins(ctx context.Context, origins []string) error {
	// Validate each origin is a reasonable URL (scheme + host).
	var cleaned []string
	for _, o := range origins {
		o = strings.TrimSpace(o)
		if o == "" {
			continue
		}
		// Strip trailing slash for consistency.
		o = strings.TrimRight(o, "/")
		// Auto-prepend https:// if no scheme provided — most users will paste
		// bare hostnames like "vtt.example.com" rather than full origins.
		if !strings.HasPrefix(o, "http://") && !strings.HasPrefix(o, "https://") {
			o = "https://" + o
		}
		// Strip any trailing path components — CORS origins are scheme+host+port only.
		// Find the start of the authority (after "://") to avoid matching scheme slashes.
		schemeEnd := strings.Index(o, "://")
		if schemeEnd >= 0 {
			authorityStart := schemeEnd + 3
			if idx := strings.Index(o[authorityStart:], "/"); idx >= 0 {
				o = o[:authorityStart+idx]
			}
		}
		cleaned = append(cleaned, o)
	}
	value := strings.Join(cleaned, ",")
	return s.repo.Set(ctx, KeyCORSAllowedOrigins, value)
}

// --- Parsing Helpers ---

// parseInt64 parses a string to int64, returning the fallback on failure.
func parseInt64(s string, fallback int64) int64 {
	if s == "" {
		return fallback
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return fallback
	}
	return v
}

// parseInt parses a string to int, returning the fallback on failure.
func parseInt(s string, fallback int) int {
	if s == "" {
		return fallback
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return fallback
	}
	return v
}

// --- Trash retention ---

// TrashRetentionDays returns how long deleted world pages stay in a Trash.
// An unset, unreadable or unexpected value gives the default, never a
// shorter period, so a bad row can't purge pages early.
func (s *settingsService) TrashRetentionDays(ctx context.Context) int {
	raw, err := s.repo.Get(ctx, KeyTrashRetentionDays)
	if err != nil {
		return DefaultTrashRetentionDays
	}
	days, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || !IsValidTrashRetention(days) {
		return DefaultTrashRetentionDays
	}
	return days
}

// UpdateTrashRetentionDays validates and saves the Trash retention.
func (s *settingsService) UpdateTrashRetentionDays(ctx context.Context, days int) error {
	if !IsValidTrashRetention(days) {
		return apperror.NewBadRequest("trash retention must be 30, 60, 90, 180 or 365 days")
	}
	return s.repo.Set(ctx, KeyTrashRetentionDays, strconv.Itoa(days))
}

// SiteTrashRetentionDays returns how long the site Trash keeps things. Only an
// unset setting means the default. A read failure or an unusable stored value
// is an error, never a guess: the purger deletes for good, and a guess shorter
// than what the admin configured would remove things early.
func (s *settingsService) SiteTrashRetentionDays(ctx context.Context) (int, error) {
	raw, err := s.repo.Get(ctx, KeySiteTrashRetentionDays)
	if err != nil {
		var appErr *apperror.AppError
		if errors.As(err, &appErr) && appErr.Code == http.StatusNotFound {
			return DefaultSiteTrashRetentionDays, nil
		}
		return 0, fmt.Errorf("reading the trash retention setting: %w", err)
	}
	days, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || !IsValidSiteTrashRetention(days) {
		return 0, fmt.Errorf("the trash retention setting holds an unusable value %q", raw)
	}
	return days, nil
}

// UpdateSiteTrashRetentionDays validates and saves the site Trash retention.
func (s *settingsService) UpdateSiteTrashRetentionDays(ctx context.Context, days int) error {
	if !IsValidSiteTrashRetention(days) {
		return apperror.NewBadRequest("trash retention must be 7, 14, 30 or 90 days")
	}
	return s.repo.Set(ctx, KeySiteTrashRetentionDays, strconv.Itoa(days))
}

// LongTermTrashMonths returns the Long-term trash length. An unset,
// unreadable or unexpected value gives the default. Each pack's end date is
// fixed when it is made, so a wrong read never removes anything early; it
// only decides how long the next month's pack is kept.
func (s *settingsService) LongTermTrashMonths(ctx context.Context) int {
	raw, err := s.repo.Get(ctx, KeyLongTermTrashMonths)
	if err != nil {
		return DefaultLongTermTrashMonths
	}
	m, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || !IsValidLongTermTrash(m) {
		return DefaultLongTermTrashMonths
	}
	return m
}

// UpdateLongTermTrashMonths validates and saves the Long-term trash length.
func (s *settingsService) UpdateLongTermTrashMonths(ctx context.Context, months int) error {
	if !IsValidLongTermTrash(months) {
		return apperror.NewBadRequest("long-term trash must be off, 3, 6, 12 or 24 months")
	}
	return s.repo.Set(ctx, KeyLongTermTrashMonths, strconv.Itoa(months))
}

// IsValidLongTermTrash reports whether months is one of the offered choices.
func IsValidLongTermTrash(months int) bool {
	for _, m := range LongTermTrashChoices {
		if m == months {
			return true
		}
	}
	return false
}

// IsValidSiteTrashRetention reports whether days is one of the offered choices.
func IsValidSiteTrashRetention(days int) bool {
	for _, d := range SiteTrashRetentionChoices {
		if d == days {
			return true
		}
	}
	return false
}

// IsValidTrashRetention reports whether days is one of the offered choices.
func IsValidTrashRetention(days int) bool {
	for _, d := range TrashRetentionChoices {
		if d == days {
			return true
		}
	}
	return false
}

// --- Site look ---

// GetSiteLook reads the site look from site_settings, through a short cache.
func (s *settingsService) GetSiteLook(ctx context.Context) (sitelook.Settings, error) {
	s.siteLookMu.Lock()
	defer s.siteLookMu.Unlock()
	if time.Now().Before(s.siteLookExpiry) {
		return s.siteLook, nil
	}
	all, err := s.repo.GetAll(ctx)
	if err != nil {
		return sitelook.Settings{}, err
	}
	_, saved := all[KeySiteName]
	look := sitelook.Settings{
		Configured: saved,
		Name:       all[KeySiteName],
		Logo:       all[KeySiteLogo],
		Look:       all[KeySiteLook],
		Background: all[KeySiteSigninBackground],
		Picture:    all[KeySiteSigninPicture],
		Welcome:    all[KeySiteWelcome],
		Move:       all[KeySiteMove] == "1",
		// On unless the admin turned it off, so the box starts ticked.
		LogoAsFavicon: all[KeySiteLogoFavicon] != "0",
	}
	// Stored values were validated on save, but the table is editable by
	// hand: anything no longer valid falls back to the unconfigured look
	// rather than reaching a page.
	if saved {
		if v, verr := sitelook.Validate(look); verr == nil {
			look = v
		} else {
			look = sitelook.Settings{}
		}
	}
	s.siteLook, s.siteLookExpiry = look, time.Now().Add(siteLookTTL)
	return look, nil
}

// UpdateSiteLook validates and persists the site look, one row per value.
func (s *settingsService) UpdateSiteLook(ctx context.Context, in sitelook.Settings) (sitelook.Settings, error) {
	v, err := sitelook.Validate(in)
	if err != nil {
		return sitelook.Settings{}, err
	}
	favicon := "0"
	if v.LogoAsFavicon {
		favicon = "1"
	}
	move := "0"
	if v.Move {
		move = "1"
	}
	rows := []struct{ key, value string }{
		{KeySiteMove, move},
		{KeySiteLogo, v.Logo},
		{KeySiteLogoFavicon, favicon},
		{KeySiteLook, v.Look},
		{KeySiteSigninBackground, v.Background},
		{KeySiteSigninPicture, v.Picture},
		{KeySiteWelcome, v.Welcome},
		// The name goes last: its presence is what marks the look as saved,
		// so a failure part-way leaves the site unconfigured, not half-set.
		{KeySiteName, v.Name},
	}
	for _, r := range rows {
		if err := s.repo.Set(ctx, r.key, r.value); err != nil {
			return sitelook.Settings{}, fmt.Errorf("persisting %s: %w", r.key, err)
		}
	}
	s.siteLookMu.Lock()
	s.siteLookExpiry = time.Time{}
	s.siteLookMu.Unlock()
	return v, nil
}
