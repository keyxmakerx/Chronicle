package syncapi

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// CORSOriginLister provides CORS origins for the admin dashboard display.
type CORSOriginLister interface {
	GetCORSOrigins(ctx context.Context) ([]string, error)
}

// Handler handles sync API HTTP requests for both the management UI
// (key management, dashboards) and the actual sync API endpoints.
type Handler struct {
	activity         ActivityRecorder
	service          SyncAPIService
	syncMapSvc       SyncMappingService
	corsOriginLister CORSOriginLister
	baseURL          string
}

// NewHandler creates a new sync API handler.
func NewHandler(service SyncAPIService) *Handler {
	return &Handler{service: service}
}

// SetSyncMappingService injects the sync mapping service for owner dashboard sync status.
func (h *Handler) SetSyncMappingService(svc SyncMappingService) {
	h.syncMapSvc = svc
}

// SetCORSOriginLister injects the CORS origin provider for the admin dashboard.
func (h *Handler) SetCORSOriginLister(lister CORSOriginLister) {
	h.corsOriginLister = lister
}

// SetBaseURL sets the Chronicle server base URL for connection details display.
func (h *Handler) SetBaseURL(url string) {
	h.baseURL = url
}

// --- Campaign Owner: API Key Management ---

// KeysPage renders the API keys management page for a campaign (GET /campaigns/:id/api-keys).
func (h *Handler) KeysPage(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewForbidden("campaign context required")
	}

	keys, err := h.service.ListKeysByCampaign(c.Request().Context(), cc.Campaign.ID)
	if err != nil {
		return err
	}

	since := time.Now().Add(-24 * time.Hour)
	stats, _ := h.service.GetCampaignStats(c.Request().Context(), cc.Campaign.ID, since)

	csrfToken := middleware.GetCSRFToken(c)
	return middleware.Render(c, http.StatusOK, OwnerKeysPageTempl(cc.Campaign.ID, keys, stats, csrfToken))
}

// IntegrationsKeysFragment renders the API keys section as an HTMX fragment
// for the Settings > API keys tab. Includes connection status, key cards,
// and the inline key creation form.
// GET /campaigns/:id/integrations/keys
func (h *Handler) IntegrationsKeysFragment(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewForbidden("campaign context required")
	}

	ctx := c.Request().Context()
	keys, err := h.service.ListKeysByCampaign(ctx, cc.Campaign.ID)
	if err != nil {
		return err
	}

	since := time.Now().Add(-24 * time.Hour)
	stats, _ := h.service.GetCampaignStats(ctx, cc.Campaign.ID, since)

	csrfToken := middleware.GetCSRFToken(c)
	return middleware.Render(c, http.StatusOK, IntegrationsKeysFragmentTempl(cc.Campaign.ID, keys, stats, csrfToken, h.baseURL))
}

// CreateKey handles POST /campaigns/:id/api-keys to create a new API key.
func (h *Handler) CreateKey(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewForbidden("campaign context required")
	}

	userID := auth.GetUserID(c)

	// Parse permissions from form checkboxes.
	var perms []APIKeyPermission
	for _, p := range c.Request().Form["permissions"] {
		perms = append(perms, APIKeyPermission(p))
	}
	if len(perms) == 0 {
		// Fallback: check individual values.
		if c.FormValue("perm_read") == "on" {
			perms = append(perms, PermRead)
		}
		if c.FormValue("perm_write") == "on" {
			perms = append(perms, PermWrite)
		}
		if c.FormValue("perm_sync") == "on" {
			perms = append(perms, PermSync)
		}
	}

	rateLimit := DefaultKeyRateLimit
	if rl := c.FormValue("rate_limit"); rl != "" {
		if v, err := strconv.Atoi(rl); err == nil && v >= 1 && v <= 10000 {
			rateLimit = v
		}
	}

	var ipAllowlist []string
	if ips := strings.TrimSpace(c.FormValue("ip_allowlist")); ips != "" {
		for _, ip := range strings.Split(ips, "\n") {
			if trimmed := strings.TrimSpace(ip); trimmed != "" {
				ipAllowlist = append(ipAllowlist, trimmed)
			}
		}
	}

	var expiresAt *time.Time
	if exp := c.FormValue("expires_at"); exp != "" {
		if t, err := time.Parse("2006-01-02", exp); err == nil {
			expiresAt = &t
		}
	}

	input := CreateAPIKeyInput{
		Name:        c.FormValue("name"),
		VTTTag:      c.FormValue("vtt_tag"),
		CampaignID:  cc.Campaign.ID,
		Permissions: perms,
		IPAllowlist: ipAllowlist,
		RateLimit:   rateLimit,
		ExpiresAt:   expiresAt,
	}

	result, err := h.service.CreateKey(c.Request().Context(), userID, input)
	if err != nil {
		return err
	}

	// Render the key creation result showing the plaintext key once.
	// For HTMX requests, return just the content fragment to avoid injecting
	// a full page (with duplicate navbar) inside the existing layout.
	if middleware.IsHTMX(c) {
		return middleware.Render(c, http.StatusOK, KeyCreatedFragmentTempl(cc.Campaign.ID, result))
	}
	csrfToken := middleware.GetCSRFToken(c)
	return middleware.Render(c, http.StatusOK, KeyCreatedTempl(cc.Campaign.ID, result, csrfToken))
}

// ToggleKey handles PUT /campaigns/:id/api-keys/:keyID/toggle.
func (h *Handler) ToggleKey(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewForbidden("campaign context required")
	}

	keyID, err := strconv.Atoi(c.Param("keyID"))
	if err != nil {
		return apperror.NewBadRequest("invalid key ID")
	}

	ctx := c.Request().Context()

	// IDOR protection: verify key belongs to this campaign.
	key, err := h.service.GetKey(ctx, keyID)
	if err != nil || key.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("api key not found")
	}

	action := c.FormValue("action")
	if action == "activate" {
		if err := h.service.ActivateKey(ctx, keyID); err != nil {
			return err
		}
	} else {
		if err := h.service.DeactivateKey(ctx, keyID); err != nil {
			return err
		}
	}

	// When toggled from the API keys tab, re-render the inline fragment.
	if c.Request().Header.Get("HX-Target") == "integrations-keys" {
		return h.IntegrationsKeysFragment(c)
	}
	return middleware.HTMXRedirect(c, "/campaigns/"+cc.Campaign.ID+"/api-keys")
}

// RevokeKey handles DELETE /campaigns/:id/api-keys/:keyID.
func (h *Handler) RevokeKey(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewForbidden("campaign context required")
	}

	keyID, err := strconv.Atoi(c.Param("keyID"))
	if err != nil {
		return apperror.NewBadRequest("invalid key ID")
	}

	ctx := c.Request().Context()

	// IDOR protection: verify key belongs to this campaign.
	key, err := h.service.GetKey(ctx, keyID)
	if err != nil || key.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("api key not found")
	}

	if err := h.service.RevokeKey(ctx, keyID); err != nil {
		return err
	}

	// When revoked from the API keys tab, re-render the inline fragment.
	if c.Request().Header.Get("HX-Target") == "integrations-keys" {
		return h.IntegrationsKeysFragment(c)
	}
	return middleware.HTMXRedirect(c, "/campaigns/"+cc.Campaign.ID+"/api-keys")
}

// deviceLockAction handles the three owner commands on a key's Foundry-world
// lock. None reads an identity from the request: Allow acts on the request
// the server stored when the other world was refused, and only if it is still
// the one the owner was shown.
func (h *Handler) deviceLockAction(c *echo.Context, act func(ctx context.Context, keyID int) error) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewForbidden("campaign context required")
	}
	keyID, err := strconv.Atoi(c.Param("keyID"))
	if err != nil {
		return apperror.NewBadRequest("invalid key ID")
	}
	ctx := c.Request().Context()

	// IDOR protection: verify key belongs to this campaign.
	key, err := h.service.GetKey(ctx, keyID)
	if err != nil || key.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("api key not found")
	}
	if err := act(ctx, keyID); err != nil {
		return err
	}
	if c.Request().Header.Get("HX-Target") == "integrations-keys" {
		return h.IntegrationsKeysFragment(c)
	}
	return middleware.HTMXRedirect(c, "/campaigns/"+cc.Campaign.ID+"/api-keys")
}

// AllowKeyDevice moves the key's lock to the world that was refused most
// recently (POST /campaigns/:id/api-keys/:keyID/device/allow).
func (h *Handler) AllowKeyDevice(c *echo.Context) error {
	shown := c.FormValue("pending")
	return h.deviceLockAction(c, func(ctx context.Context, keyID int) error {
		return h.service.AllowPendingDevice(ctx, keyID, shown)
	})
}

// DismissKeyDevice forgets the waiting request and leaves the lock as it is
// (POST /campaigns/:id/api-keys/:keyID/device/dismiss).
func (h *Handler) DismissKeyDevice(c *echo.Context) error {
	return h.deviceLockAction(c, h.service.DismissPendingDevice)
}

// UnlockKeyDevice clears the lock so the next world to connect locks the key
// (POST /campaigns/:id/api-keys/:keyID/device/unlock).
func (h *Handler) UnlockKeyDevice(c *echo.Context) error {
	return h.deviceLockAction(c, h.service.UnbindDevice)
}

// SyncStatusEmbed returns an HTMX fragment showing Foundry sync health for a campaign.
// Displays active keys, last sync time, and request stats.
// GET /campaigns/:id/sync-status
func (h *Handler) SyncStatusEmbed(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewForbidden("campaign context required")
	}

	keys, err := h.service.ListKeysByCampaign(c.Request().Context(), cc.Campaign.ID)
	if err != nil {
		return err
	}

	since := time.Now().Add(-24 * time.Hour)
	stats, _ := h.service.GetCampaignStats(c.Request().Context(), cc.Campaign.ID, since)

	return middleware.Render(c, http.StatusOK, SyncStatusFragment(cc.Campaign.ID, keys, stats))
}

// SyncOverviewFragment returns an HTMX fragment showing the sync summary card.
// With embed=1 it is the lighter version that sits inside the Foundry page's
// Connection card instead of a card of its own.
// GET /campaigns/:id/api-keys/sync-overview
func (h *Handler) SyncOverviewFragment(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewForbidden("campaign context required")
	}

	embed := c.QueryParam("embed") == "1"
	if h.syncMapSvc == nil {
		if embed {
			return middleware.Render(c, http.StatusOK, SyncOverviewInlineTempl(nil))
		}
		return middleware.Render(c, http.StatusOK, SyncOverviewEmptyTempl())
	}

	summary, err := h.syncMapSvc.GetSyncSummary(c.Request().Context(), cc.Campaign.ID)
	if err != nil {
		summary = &SyncSummary{}
	}

	if embed {
		return middleware.Render(c, http.StatusOK, SyncOverviewInlineTempl(summary))
	}
	return middleware.Render(c, http.StatusOK, SyncOverviewCardTempl(summary))
}

// SyncMappingsFragment returns an HTMX fragment with the paginated sync mappings table.
// GET /campaigns/:id/api-keys/sync-mappings?search=&type=&sort=&offset=0
func (h *Handler) SyncMappingsFragment(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewForbidden("campaign context required")
	}

	if h.syncMapSvc == nil {
		return middleware.Render(c, http.StatusOK, SyncMappingsEmptyTempl())
	}

	offset, _ := strconv.Atoi(c.QueryParam("offset"))
	if offset < 0 {
		offset = 0
	}

	opts := SyncMappingListOptions{
		Search: strings.TrimSpace(c.QueryParam("search")),
		Type:   strings.TrimSpace(c.QueryParam("type")),
		Sort:   strings.TrimSpace(c.QueryParam("sort")),
		Limit:  25,
		Offset: offset,
	}

	rows, total, err := h.syncMapSvc.ListMappingsWithNames(c.Request().Context(), cc.Campaign.ID, opts)
	if err != nil {
		rows = []SyncMappingRow{}
	}

	return middleware.Render(c, http.StatusOK, SyncMappingsTableTempl(cc.Campaign.ID, rows, total, opts))
}

// --- Campaign Member: Calendar Sync Beacon ---
//
// Unlike every other handler in this file, this one is NOT owner-gated —
// see RegisterCampaignRoutes in routes.go, which mounts it directly on the
// member-access `cg` group with no RequireRole. Mirrors foundry_vtt's
// /foundry-presence: "what Foundry last SAW" is diagnostic sync info, not
// sensitive state, so any campaign member may read it.

// CalendarSyncBeaconResponse is the JSON shape returned by the
// GET /campaigns/:id/calendar-sync-beacon member-read endpoint. Date is
// omitted (empty string) when no beacon has been recorded yet for this
// campaign.
//
// AppliedDate/AppliedAt are the "applied" half: the date the module
// reported via POST /calendar/date/confirm after actually applying it,
// independent of whether a served-date GET has ever landed for this
// campaign. Both omitted when no confirm has landed yet, so older modules
// that never call confirm see a degrading-cleanly fallback.
type CalendarSyncBeaconResponse struct {
	Date     string     `json:"last_served_date,omitempty"`
	ServedAt *time.Time `json:"last_served_at,omitempty"`

	AppliedDate string     `json:"last_applied_date,omitempty"`
	AppliedAt   *time.Time `json:"last_applied_at,omitempty"`
}

// GetCalendarSyncBeacon returns the served-date beacon: the date a
// Bearer-authed Foundry module last SAW when it polled
// GET /api/v1/campaigns/:id/calendar/date (calendar_api_handler.go
// GetCurrentDate, which writes the beacon). The chip computes freshness
// client-side from ServedAt (same convention as the presence signal's
// last_seen), so this always returns the raw stored value rather than
// pre-filtering by age here.
//
// GET /campaigns/:id/calendar-sync-beacon
func (h *Handler) GetCalendarSyncBeacon(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewForbidden("campaign context required")
	}

	beacon, err := h.service.GetCalendarDateBeacon(c.Request().Context(), cc.Campaign.ID)
	if err != nil {
		return err
	}
	if beacon == nil {
		return c.JSON(http.StatusOK, CalendarSyncBeaconResponse{})
	}

	resp := CalendarSyncBeaconResponse{}
	// Month == 0 is the "never served" sentinel a confirm-created row can
	// leave in place (repository.go ConfirmCalendarDateBeacon's insert
	// branch) — a real served date's month is always 1-12, so this can
	// never collide with a legitimate served value.
	if beacon.Month != 0 {
		servedAt := beacon.ServedAt
		resp.Date = fmt.Sprintf("%04d-%02d-%02d", beacon.Year, beacon.Month, beacon.Day)
		resp.ServedAt = &servedAt
	}
	if beacon.AppliedAt != nil {
		resp.AppliedDate = fmt.Sprintf("%04d-%02d-%02d", *beacon.AppliedYear, *beacon.AppliedMonth, *beacon.AppliedDay)
		resp.AppliedAt = beacon.AppliedAt
	}
	return c.JSON(http.StatusOK, resp)
}

// --- Admin: API Monitoring Dashboard ---

// AdminDashboard renders the admin API monitoring page (GET /admin/api).
func (h *Handler) AdminDashboard(c *echo.Context) error {
	ctx := c.Request().Context()
	since := time.Now().Add(-24 * time.Hour)

	stats, _ := h.service.GetStats(ctx, since)
	requestSeries, _ := h.service.GetRequestTimeSeries(ctx, since, "hour")
	securitySeries, _ := h.service.GetSecurityTimeSeries(ctx, since)
	topIPs, _ := h.service.GetTopIPs(ctx, since, 10)
	topPaths, _ := h.service.GetTopPaths(ctx, since, 10)
	topKeys, _ := h.service.GetTopKeys(ctx, since, 10)

	// Same window as the stats and the page copy ("last 24 hours").
	secFilter := SecurityEventFilter{Limit: 20, Since: &since}
	secEvents, _, _ := h.service.ListSecurityEvents(ctx, secFilter)

	ipBlocks, _ := h.service.ListIPBlocks(ctx)

	keys, totalKeys, _ := h.service.ListAllKeys(ctx, 20, 0)

	// Fetch per-campaign sync stats if sync mapping service is available.
	var campaignSyncStats []CampaignSyncStats
	if h.syncMapSvc != nil {
		// The table is optional on this page, so a failure leaves it empty
		// rather than failing the dashboard; logged so it is never silent.
		var err error
		if campaignSyncStats, err = h.syncMapSvc.ListCampaignSyncStats(ctx); err != nil {
			slog.Warn("admin dashboard: per-campaign sync stats failed", slog.Any("error", err))
		}
	}

	// Fetch CORS origins for the whitelist display.
	var corsOrigins []string
	if h.corsOriginLister != nil {
		corsOrigins, _ = h.corsOriginLister.GetCORSOrigins(ctx)
	}

	csrfToken := middleware.GetCSRFToken(c)

	data := AdminDashboardData{
		Stats:             stats,
		RequestSeries:     requestSeries,
		SecuritySeries:    securitySeries,
		TopIPs:            topIPs,
		TopPaths:          topPaths,
		TopKeys:           topKeys,
		SecurityEvents:    secEvents,
		IPBlocks:          ipBlocks,
		APIKeys:           keys,
		TotalKeys:         totalKeys,
		CampaignSyncStats: campaignSyncStats,
		CORSOrigins:       corsOrigins,
		CSRFToken:         csrfToken,
	}

	return middleware.Render(c, http.StatusOK, AdminAPIDashboardTempl(data))
}

// AdminRequestLogs returns paginated request logs (GET /admin/api/logs).
func (h *Handler) AdminRequestLogs(c *echo.Context) error {
	ctx := c.Request().Context()

	filter := RequestLogFilter{Limit: 50}
	if v := c.QueryParam("ip"); v != "" {
		filter.IPAddress = &v
	}
	if v := c.QueryParam("key_id"); v != "" {
		if id, err := strconv.Atoi(v); err == nil {
			filter.APIKeyID = &id
		}
	}
	if v := c.QueryParam("offset"); v != "" {
		if off, err := strconv.Atoi(v); err == nil {
			filter.Offset = off
		}
	}

	logs, total, err := h.service.ListRequestLogs(ctx, filter)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, map[string]any{
		"logs":  logs,
		"total": total,
	})
}

// AdminSecurityEvents returns paginated security events (GET /admin/api/security).
func (h *Handler) AdminSecurityEvents(c *echo.Context) error {
	ctx := c.Request().Context()

	filter := SecurityEventFilter{Limit: 50}
	if v := c.QueryParam("type"); v != "" {
		et := SecurityEventType(v)
		filter.EventType = &et
	}
	if v := c.QueryParam("resolved"); v != "" {
		resolved := v == "true"
		filter.Resolved = &resolved
	}
	if v := c.QueryParam("offset"); v != "" {
		if off, err := strconv.Atoi(v); err == nil {
			filter.Offset = off
		}
	}

	events, total, err := h.service.ListSecurityEvents(ctx, filter)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, map[string]any{
		"events": events,
		"total":  total,
	})
}

// ResolveEvent handles PUT /admin/api/security/:eventID/resolve.
func (h *Handler) ResolveEvent(c *echo.Context) error {
	eventID, err := strconv.ParseInt(c.Param("eventID"), 10, 64)
	if err != nil {
		return apperror.NewBadRequest("invalid event ID")
	}

	adminID := auth.GetUserID(c)
	if err := h.service.ResolveSecurityEvent(c.Request().Context(), eventID, adminID); err != nil {
		return err
	}

	h.recordActivity(c, "apialert.resolved", "api_alert", strconv.FormatInt(eventID, 10), "")

	return middleware.HTMXRedirect(c, "/admin/api")
}

// BlockIP handles POST /admin/api/ip-blocks to add an IP block.
func (h *Handler) BlockIP(c *echo.Context) error {
	adminID := auth.GetUserID(c)

	var expiresAt *time.Time
	if exp := c.FormValue("expires_at"); exp != "" {
		if t, err := time.Parse("2006-01-02", exp); err == nil {
			expiresAt = &t
		}
	}

	_, err := h.service.BlockIP(c.Request().Context(),
		c.FormValue("ip_address"),
		c.FormValue("reason"),
		adminID,
		expiresAt,
	)
	if err != nil {
		return err
	}

	h.recordActivity(c, "ipblock.changed", "ip_block", "", c.FormValue("ip_address"))

	return middleware.HTMXRedirect(c, "/admin/api")
}

// UnblockIP handles DELETE /admin/api/ip-blocks/:blockID.
func (h *Handler) UnblockIP(c *echo.Context) error {
	blockID, err := strconv.Atoi(c.Param("blockID"))
	if err != nil {
		return apperror.NewBadRequest("invalid block ID")
	}

	// Read the address first so the log names it; the row is gone afterwards.
	var addr string
	if blocks, lerr := h.service.ListIPBlocks(c.Request().Context()); lerr == nil {
		for _, b := range blocks {
			if b.ID == blockID {
				addr = b.IPAddress
				break
			}
		}
	}

	if err := h.service.UnblockIP(c.Request().Context(), blockID); err != nil {
		return err
	}

	h.recordActivity(c, "ipblock.changed", "ip_block", strconv.Itoa(blockID), addr)

	return middleware.HTMXRedirect(c, "/admin/api")
}

// AdminToggleKey handles PUT /admin/api/keys/:keyID/toggle — admin can activate/deactivate any key.
func (h *Handler) AdminToggleKey(c *echo.Context) error {
	keyID, err := strconv.Atoi(c.Param("keyID"))
	if err != nil {
		return apperror.NewBadRequest("invalid key ID")
	}

	action := c.FormValue("action")
	ctx := c.Request().Context()
	keyName := h.keyLabel(c, keyID)

	if action == "activate" {
		if err := h.service.ActivateKey(ctx, keyID); err != nil {
			return err
		}
	} else {
		if err := h.service.DeactivateKey(ctx, keyID); err != nil {
			return err
		}
	}

	h.recordActivity(c, "apikey.changed", "api_key", strconv.Itoa(keyID), keyName)

	return middleware.HTMXRedirect(c, "/admin/api")
}

// keyLabel is the key's name for the activity log, or "" when it cannot be
// read; the log then falls back to a generic label.
func (h *Handler) keyLabel(c *echo.Context, keyID int) string {
	k, err := h.service.GetKey(c.Request().Context(), keyID)
	if err != nil || k == nil {
		return ""
	}
	return k.Name
}

// AdminRevokeKey handles DELETE /admin/api/keys/:keyID — admin can revoke any key.
func (h *Handler) AdminRevokeKey(c *echo.Context) error {
	keyID, err := strconv.Atoi(c.Param("keyID"))
	if err != nil {
		return apperror.NewBadRequest("invalid key ID")
	}

	// Read the name before revoking; the key may not be readable afterwards.
	keyName := h.keyLabel(c, keyID)

	if err := h.service.RevokeKey(c.Request().Context(), keyID); err != nil {
		return err
	}

	h.recordActivity(c, "apikey.changed", "api_key", strconv.Itoa(keyID), keyName)

	return middleware.HTMXRedirect(c, "/admin/api")
}

// --- Dashboard data struct ---

// AdminDashboardData holds all data for the admin API monitoring dashboard.
type AdminDashboardData struct {
	Stats             *APIStats
	RequestSeries     []TimeSeriesPoint
	SecuritySeries    []TimeSeriesPoint
	TopIPs            []TopEntry
	TopPaths          []TopEntry
	TopKeys           []TopEntry
	SecurityEvents    []SecurityEvent
	IPBlocks          []IPBlock
	APIKeys           []APIKey
	TotalKeys         int
	CampaignSyncStats []CampaignSyncStats
	CORSOrigins       []string
	CSRFToken         string
}
