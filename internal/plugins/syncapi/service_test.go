package syncapi

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"golang.org/x/crypto/bcrypt"
)

// --- Mock Repository ---

// mockSyncAPIRepo implements SyncAPIRepository for testing.
type mockSyncAPIRepo struct {
	createKeyFn               func(ctx context.Context, key *APIKey) error
	findKeyByIDFn             func(ctx context.Context, id int) (*APIKey, error)
	findKeyByPrefixFn         func(ctx context.Context, prefix string) (*APIKey, error)
	listKeysByUserFn          func(ctx context.Context, userID string) ([]APIKey, error)
	listKeysByCampaignFn      func(ctx context.Context, campaignID string) ([]APIKey, error)
	listCampaignIDsWithKeysFn func(ctx context.Context) ([]string, error)
	listAllKeysFn             func(ctx context.Context, limit, offset int) ([]APIKey, int, error)
	updateKeyActiveFn         func(ctx context.Context, id int, active bool) error
	updateKeyLastUsedFn       func(ctx context.Context, id int, ip, moduleVersion string) error
	deleteKeyFn               func(ctx context.Context, id int) error
	logRequestFn              func(ctx context.Context, log *APIRequestLog) error
	listRequestLogsFn         func(ctx context.Context, filter RequestLogFilter) ([]APIRequestLog, int, error)
	getReqTimeSeriesFn        func(ctx context.Context, since time.Time, interval string) ([]TimeSeriesPoint, error)
	getTopIPsFn               func(ctx context.Context, since time.Time, limit int) ([]TopEntry, error)
	getTopPathsFn             func(ctx context.Context, since time.Time, limit int) ([]TopEntry, error)
	getTopKeysFn              func(ctx context.Context, since time.Time, limit int) ([]TopEntry, error)
	logSecurityEventFn        func(ctx context.Context, event *SecurityEvent) error
	listSecurityEventsFn      func(ctx context.Context, filter SecurityEventFilter) ([]SecurityEvent, int, error)
	resolveSecurityEvtFn      func(ctx context.Context, id int64, adminID string) error
	getSecTimeSeriesFn        func(ctx context.Context, since time.Time) ([]TimeSeriesPoint, error)
	addIPBlockFn              func(ctx context.Context, block *IPBlock) error
	removeIPBlockFn           func(ctx context.Context, id int) error
	listIPBlocksFn            func(ctx context.Context) ([]IPBlock, error)
	isIPBlockedFn             func(ctx context.Context, ip string) (bool, error)
	getStatsFn                func(ctx context.Context, since time.Time) (*APIStats, error)
	getCampaignStatsFn        func(ctx context.Context, campaignID string, since time.Time) (*APIStats, error)
	getBeaconFn               func(ctx context.Context, campaignID string) (*CalendarDateBeacon, error)
	upsertBeaconFn            func(ctx context.Context, beacon *CalendarDateBeacon) error
	upsertBeaconCalls         []CalendarDateBeacon
	confirmBeaconFn           func(ctx context.Context, campaignID string, year, month, day int, appliedAt time.Time) error
	confirmBeaconCalls        []confirmBeaconCall

	// Device lock capture: what the service asked the repository to do.
	bindCalls     []string
	bindLost      bool // BindDevice finds the key already locked
	pendingSet    []pendingCall
	pendingStored *pendingCall
	allowCalls    int
	clearPendingN int
	unbindCalls   int
}

// pendingCall is one SetPendingDevice invocation.
type pendingCall struct {
	keyID int
	fp    string
	ip    string
}

// confirmBeaconCall captures one ConfirmCalendarDateBeacon invocation.
type confirmBeaconCall struct {
	campaignID       string
	year, month, day int
	appliedAt        time.Time
}

func (m *mockSyncAPIRepo) CreateKey(ctx context.Context, key *APIKey) error {
	if m.createKeyFn != nil {
		return m.createKeyFn(ctx, key)
	}
	key.ID = 1
	return nil
}

func (m *mockSyncAPIRepo) FindKeyByID(ctx context.Context, id int) (*APIKey, error) {
	var key *APIKey
	if m.findKeyByIDFn != nil {
		k, err := m.findKeyByIDFn(ctx, id)
		if err != nil {
			return nil, err
		}
		key = k
	} else if m.pendingStored != nil {
		key = &APIKey{ID: id}
	} else {
		return nil, apperror.NewNotFound("key not found")
	}
	// The stored waiting request, as the real row carries it.
	if m.pendingStored != nil && key.PendingDeviceFingerprint == nil {
		fp := m.pendingStored.fp
		key.PendingDeviceFingerprint = &fp
	}
	return key, nil
}

func (m *mockSyncAPIRepo) FindKeyByPrefix(ctx context.Context, prefix string) (*APIKey, error) {
	if m.findKeyByPrefixFn != nil {
		return m.findKeyByPrefixFn(ctx, prefix)
	}
	return nil, apperror.NewNotFound("key not found")
}

func (m *mockSyncAPIRepo) ListKeysByUser(ctx context.Context, userID string) ([]APIKey, error) {
	if m.listKeysByUserFn != nil {
		return m.listKeysByUserFn(ctx, userID)
	}
	return nil, nil
}

func (m *mockSyncAPIRepo) ListKeysByCampaign(ctx context.Context, campaignID string) ([]APIKey, error) {
	if m.listKeysByCampaignFn != nil {
		return m.listKeysByCampaignFn(ctx, campaignID)
	}
	return nil, nil
}

func (m *mockSyncAPIRepo) ListCampaignIDsWithKeys(ctx context.Context) ([]string, error) {
	if m.listCampaignIDsWithKeysFn != nil {
		return m.listCampaignIDsWithKeysFn(ctx)
	}
	return nil, nil
}

func (m *mockSyncAPIRepo) ListAllKeys(ctx context.Context, limit, offset int) ([]APIKey, int, error) {
	if m.listAllKeysFn != nil {
		return m.listAllKeysFn(ctx, limit, offset)
	}
	return nil, 0, nil
}

func (m *mockSyncAPIRepo) UpdateKeyActive(ctx context.Context, id int, active bool) error {
	if m.updateKeyActiveFn != nil {
		return m.updateKeyActiveFn(ctx, id, active)
	}
	return nil
}

func (m *mockSyncAPIRepo) UpdateKeyLastUsed(ctx context.Context, id int, ip, moduleVersion string) error {
	if m.updateKeyLastUsedFn != nil {
		return m.updateKeyLastUsedFn(ctx, id, ip, moduleVersion)
	}
	return nil
}

func (m *mockSyncAPIRepo) DeleteKey(ctx context.Context, id int) error {
	if m.deleteKeyFn != nil {
		return m.deleteKeyFn(ctx, id)
	}
	return nil
}

func (m *mockSyncAPIRepo) LogRequest(ctx context.Context, log *APIRequestLog) error {
	if m.logRequestFn != nil {
		return m.logRequestFn(ctx, log)
	}
	return nil
}

func (m *mockSyncAPIRepo) ListRequestLogs(ctx context.Context, filter RequestLogFilter) ([]APIRequestLog, int, error) {
	if m.listRequestLogsFn != nil {
		return m.listRequestLogsFn(ctx, filter)
	}
	return nil, 0, nil
}

func (m *mockSyncAPIRepo) GetRequestTimeSeries(ctx context.Context, since time.Time, interval string) ([]TimeSeriesPoint, error) {
	if m.getReqTimeSeriesFn != nil {
		return m.getReqTimeSeriesFn(ctx, since, interval)
	}
	return nil, nil
}

func (m *mockSyncAPIRepo) GetTopIPs(ctx context.Context, since time.Time, limit int) ([]TopEntry, error) {
	if m.getTopIPsFn != nil {
		return m.getTopIPsFn(ctx, since, limit)
	}
	return nil, nil
}

func (m *mockSyncAPIRepo) GetTopPaths(ctx context.Context, since time.Time, limit int) ([]TopEntry, error) {
	if m.getTopPathsFn != nil {
		return m.getTopPathsFn(ctx, since, limit)
	}
	return nil, nil
}

func (m *mockSyncAPIRepo) GetTopKeys(ctx context.Context, since time.Time, limit int) ([]TopEntry, error) {
	if m.getTopKeysFn != nil {
		return m.getTopKeysFn(ctx, since, limit)
	}
	return nil, nil
}

func (m *mockSyncAPIRepo) LogSecurityEvent(ctx context.Context, event *SecurityEvent) error {
	if m.logSecurityEventFn != nil {
		return m.logSecurityEventFn(ctx, event)
	}
	return nil
}

func (m *mockSyncAPIRepo) ListSecurityEvents(ctx context.Context, filter SecurityEventFilter) ([]SecurityEvent, int, error) {
	if m.listSecurityEventsFn != nil {
		return m.listSecurityEventsFn(ctx, filter)
	}
	return nil, 0, nil
}

func (m *mockSyncAPIRepo) ResolveSecurityEvent(ctx context.Context, id int64, adminID string) error {
	if m.resolveSecurityEvtFn != nil {
		return m.resolveSecurityEvtFn(ctx, id, adminID)
	}
	return nil
}

func (m *mockSyncAPIRepo) GetSecurityTimeSeries(ctx context.Context, since time.Time) ([]TimeSeriesPoint, error) {
	if m.getSecTimeSeriesFn != nil {
		return m.getSecTimeSeriesFn(ctx, since)
	}
	return nil, nil
}

func (m *mockSyncAPIRepo) AddIPBlock(ctx context.Context, block *IPBlock) error {
	if m.addIPBlockFn != nil {
		return m.addIPBlockFn(ctx, block)
	}
	block.ID = 1
	return nil
}

func (m *mockSyncAPIRepo) RemoveIPBlock(ctx context.Context, id int) error {
	if m.removeIPBlockFn != nil {
		return m.removeIPBlockFn(ctx, id)
	}
	return nil
}

func (m *mockSyncAPIRepo) ListIPBlocks(ctx context.Context) ([]IPBlock, error) {
	if m.listIPBlocksFn != nil {
		return m.listIPBlocksFn(ctx)
	}
	return nil, nil
}

func (m *mockSyncAPIRepo) IsIPBlocked(ctx context.Context, ip string) (bool, error) {
	if m.isIPBlockedFn != nil {
		return m.isIPBlockedFn(ctx, ip)
	}
	return false, nil
}

func (m *mockSyncAPIRepo) GetStats(ctx context.Context, since time.Time) (*APIStats, error) {
	if m.getStatsFn != nil {
		return m.getStatsFn(ctx, since)
	}
	return &APIStats{}, nil
}

func (m *mockSyncAPIRepo) GetCampaignStats(ctx context.Context, campaignID string, since time.Time) (*APIStats, error) {
	if m.getCampaignStatsFn != nil {
		return m.getCampaignStatsFn(ctx, campaignID, since)
	}
	return &APIStats{}, nil
}

func (m *mockSyncAPIRepo) BindDevice(ctx context.Context, keyID int, fingerprint string, boundAt time.Time) (bool, error) {
	m.bindCalls = append(m.bindCalls, fingerprint)
	return !m.bindLost, nil
}

func (m *mockSyncAPIRepo) UnbindDevice(ctx context.Context, keyID int) error {
	m.unbindCalls++
	return nil
}

func (m *mockSyncAPIRepo) SetPendingDevice(ctx context.Context, keyID int, fingerprint, ip string, at time.Time) error {
	c := pendingCall{keyID, fingerprint, ip}
	m.pendingSet = append(m.pendingSet, c)
	m.pendingStored = &c
	return nil
}

func (m *mockSyncAPIRepo) AllowPendingDevice(ctx context.Context, keyID int, fingerprint string, at time.Time) (bool, error) {
	m.allowCalls++
	if m.pendingStored == nil || m.pendingStored.fp != fingerprint {
		return false, nil
	}
	m.pendingStored = nil
	return true, nil
}

func (m *mockSyncAPIRepo) ClearPendingDevice(ctx context.Context, keyID int) error {
	m.clearPendingN++
	m.pendingStored = nil
	return nil
}

func (m *mockSyncAPIRepo) GetCalendarDateBeacon(ctx context.Context, campaignID string) (*CalendarDateBeacon, error) {
	if m.getBeaconFn != nil {
		return m.getBeaconFn(ctx, campaignID)
	}
	return nil, nil
}

func (m *mockSyncAPIRepo) UpsertCalendarDateBeacon(ctx context.Context, beacon *CalendarDateBeacon) error {
	m.upsertBeaconCalls = append(m.upsertBeaconCalls, *beacon)
	if m.upsertBeaconFn != nil {
		return m.upsertBeaconFn(ctx, beacon)
	}
	return nil
}

func (m *mockSyncAPIRepo) ConfirmCalendarDateBeacon(ctx context.Context, campaignID string, year, month, day int, appliedAt time.Time) error {
	m.confirmBeaconCalls = append(m.confirmBeaconCalls, confirmBeaconCall{campaignID, year, month, day, appliedAt})
	if m.confirmBeaconFn != nil {
		return m.confirmBeaconFn(ctx, campaignID, year, month, day, appliedAt)
	}
	return nil
}

// --- Test Helpers ---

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

// --- CreateKey Tests ---

func TestCreateKey_Success(t *testing.T) {
	var storedKey *APIKey
	repo := &mockSyncAPIRepo{
		createKeyFn: func(ctx context.Context, key *APIKey) error {
			storedKey = key
			key.ID = 42
			return nil
		},
	}

	svc := NewSyncAPIService(repo)
	result, err := svc.CreateKey(context.Background(), "user-1", CreateAPIKeyInput{
		Name:        "Test Key",
		CampaignID:  "camp-1",
		Permissions: []APIKeyPermission{PermRead, PermWrite},
		RateLimit:   100,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Raw key should start with "chron_" prefix.
	if !strings.HasPrefix(result.RawKey, "chron_") {
		t.Errorf("expected raw key to start with chron_, got %s", result.RawKey[:10])
	}

	// Key should be stored with bcrypt hash.
	if storedKey.KeyHash == "" {
		t.Error("expected key hash to be set")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(storedKey.KeyHash), []byte(result.RawKey)); err != nil {
		t.Error("expected bcrypt hash to match raw key")
	}

	// Prefix should be the first keyPrefixLen chars of the raw key, with
	// enough random chars to make collisions negligible.
	if storedKey.KeyPrefix != result.RawKey[:keyPrefixLen] {
		t.Errorf("expected prefix %s, got %s", result.RawKey[:keyPrefixLen], storedKey.KeyPrefix)
	}

	// Should be active by default.
	if !storedKey.IsActive {
		t.Error("expected key to be active")
	}

	if result.Key.ID != 42 {
		t.Errorf("expected ID 42, got %d", result.Key.ID)
	}
}

func TestCreateKey_EmptyName(t *testing.T) {
	svc := NewSyncAPIService(&mockSyncAPIRepo{})
	_, err := svc.CreateKey(context.Background(), "user-1", CreateAPIKeyInput{
		Name:        "",
		CampaignID:  "camp-1",
		Permissions: []APIKeyPermission{PermRead},
	})
	assertAppError(t, err, 400)
}

func TestCreateKey_EmptyCampaignID(t *testing.T) {
	svc := NewSyncAPIService(&mockSyncAPIRepo{})
	_, err := svc.CreateKey(context.Background(), "user-1", CreateAPIKeyInput{
		Name:        "Test",
		CampaignID:  "",
		Permissions: []APIKeyPermission{PermRead},
	})
	assertAppError(t, err, 400)
}

func TestCreateKey_NoPermissions(t *testing.T) {
	svc := NewSyncAPIService(&mockSyncAPIRepo{})
	_, err := svc.CreateKey(context.Background(), "user-1", CreateAPIKeyInput{
		Name:        "Test",
		CampaignID:  "camp-1",
		Permissions: []APIKeyPermission{},
	})
	assertAppError(t, err, 400)
}

func TestCreateKey_InvalidPermission(t *testing.T) {
	svc := NewSyncAPIService(&mockSyncAPIRepo{})
	_, err := svc.CreateKey(context.Background(), "user-1", CreateAPIKeyInput{
		Name:        "Test",
		CampaignID:  "camp-1",
		Permissions: []APIKeyPermission{"admin"},
	})
	assertAppError(t, err, 400)
}

func TestCreateKey_DefaultRateLimit(t *testing.T) {
	var capturedKey *APIKey
	repo := &mockSyncAPIRepo{
		createKeyFn: func(ctx context.Context, key *APIKey) error {
			capturedKey = key
			key.ID = 1
			return nil
		},
	}

	svc := NewSyncAPIService(repo)
	_, err := svc.CreateKey(context.Background(), "user-1", CreateAPIKeyInput{
		Name:        "Test",
		CampaignID:  "camp-1",
		Permissions: []APIKeyPermission{PermRead},
		RateLimit:   0, // Should take the default.
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if capturedKey.RateLimit != DefaultKeyRateLimit {
		t.Errorf("expected default rate limit %d, got %d", DefaultKeyRateLimit, capturedKey.RateLimit)
	}
}

func TestCreateKey_RateLimitTooHigh(t *testing.T) {
	svc := NewSyncAPIService(&mockSyncAPIRepo{})
	_, err := svc.CreateKey(context.Background(), "user-1", CreateAPIKeyInput{
		Name:        "Test",
		CampaignID:  "camp-1",
		Permissions: []APIKeyPermission{PermRead},
		RateLimit:   1001,
	})
	assertAppError(t, err, 400)
}

func TestCreateKey_RepoError(t *testing.T) {
	repo := &mockSyncAPIRepo{
		createKeyFn: func(ctx context.Context, key *APIKey) error {
			return errors.New("db error")
		},
	}

	svc := NewSyncAPIService(repo)
	_, err := svc.CreateKey(context.Background(), "user-1", CreateAPIKeyInput{
		Name:        "Test",
		CampaignID:  "camp-1",
		Permissions: []APIKeyPermission{PermRead},
	})
	assertAppError(t, err, 500)
}

func TestCreateKey_NameTrimming(t *testing.T) {
	var capturedName string
	repo := &mockSyncAPIRepo{
		createKeyFn: func(ctx context.Context, key *APIKey) error {
			capturedName = key.Name
			key.ID = 1
			return nil
		},
	}

	svc := NewSyncAPIService(repo)
	_, err := svc.CreateKey(context.Background(), "user-1", CreateAPIKeyInput{
		Name:        "  My Key  ",
		CampaignID:  "camp-1",
		Permissions: []APIKeyPermission{PermRead},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if capturedName != "My Key" {
		t.Errorf("expected trimmed name, got %q", capturedName)
	}
}

// --- AuthenticateKey Tests ---

func TestAuthenticateKey_Success(t *testing.T) {
	// Generate a valid key and hash.
	rawKey := "chron_abcdef1234567890abcdef1234567890abcdef1234567890abcdef12345678"
	hash, err := bcrypt.GenerateFromPassword([]byte(rawKey), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("bcrypt hash failed: %v", err)
	}

	repo := &mockSyncAPIRepo{
		findKeyByPrefixFn: func(ctx context.Context, prefix string) (*APIKey, error) {
			if prefix != "chron_abcdef12" {
				t.Errorf("expected prefix chron_abcdef12, got %s", prefix)
			}
			return &APIKey{
				ID:       1,
				KeyHash:  string(hash),
				IsActive: true,
			}, nil
		},
	}

	svc := NewSyncAPIService(repo)
	key, err := svc.AuthenticateKey(context.Background(), rawKey)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if key.ID != 1 {
		t.Errorf("expected key ID 1, got %d", key.ID)
	}
}

func TestAuthenticateKey_ShortKey(t *testing.T) {
	svc := NewSyncAPIService(&mockSyncAPIRepo{})
	_, err := svc.AuthenticateKey(context.Background(), "short")
	assertAppError(t, err, 400)
}

func TestAuthenticateKey_PrefixNotFound(t *testing.T) {
	svc := NewSyncAPIService(&mockSyncAPIRepo{})
	_, err := svc.AuthenticateKey(context.Background(), "chron_nonexistent1234567890")
	assertAppError(t, err, 403)
}

func TestAuthenticateKey_WrongKey(t *testing.T) {
	hash, _ := bcrypt.GenerateFromPassword([]byte("chron_correct_key_here_0000000000000000000000000000000000000000"), bcrypt.DefaultCost)
	repo := &mockSyncAPIRepo{
		findKeyByPrefixFn: func(ctx context.Context, prefix string) (*APIKey, error) {
			return &APIKey{
				ID:       1,
				KeyHash:  string(hash),
				IsActive: true,
			}, nil
		},
	}

	svc := NewSyncAPIService(repo)
	_, err := svc.AuthenticateKey(context.Background(), "chron_wrong_key_here_00000000000000000000000000000000000000000")
	assertAppError(t, err, 403)
}

func TestAuthenticateKey_Deactivated(t *testing.T) {
	rawKey := "chron_test1234567890test1234567890test1234567890test1234567890test"
	hash, _ := bcrypt.GenerateFromPassword([]byte(rawKey), bcrypt.DefaultCost)
	repo := &mockSyncAPIRepo{
		findKeyByPrefixFn: func(ctx context.Context, prefix string) (*APIKey, error) {
			return &APIKey{
				ID:       1,
				KeyHash:  string(hash),
				IsActive: false,
			}, nil
		},
	}

	svc := NewSyncAPIService(repo)
	_, err := svc.AuthenticateKey(context.Background(), rawKey)
	assertAppError(t, err, 403)
}

func TestAuthenticateKey_Expired(t *testing.T) {
	rawKey := "chron_test1234567890test1234567890test1234567890test1234567890test"
	hash, _ := bcrypt.GenerateFromPassword([]byte(rawKey), bcrypt.DefaultCost)
	expired := time.Now().Add(-1 * time.Hour)
	repo := &mockSyncAPIRepo{
		findKeyByPrefixFn: func(ctx context.Context, prefix string) (*APIKey, error) {
			return &APIKey{
				ID:        1,
				KeyHash:   string(hash),
				IsActive:  true,
				ExpiresAt: &expired,
			}, nil
		},
	}

	svc := NewSyncAPIService(repo)
	_, err := svc.AuthenticateKey(context.Background(), rawKey)
	assertAppError(t, err, 403)
}

// TestAuthenticateKey_TrimsWhitespace guards the defensive trim added to
// AuthenticateKey. Clients sometimes append a trailing newline when copying
// tokens into config files; without the trim, this tips the key out of its
// stored prefix range and bcrypt fails.
func TestAuthenticateKey_TrimsWhitespace(t *testing.T) {
	rawKey := "chron_trim12345678trim12345678trim12345678trim12345678trim12345678"
	hash, _ := bcrypt.GenerateFromPassword([]byte(rawKey), bcrypt.DefaultCost)
	repo := &mockSyncAPIRepo{
		findKeyByPrefixFn: func(_ context.Context, prefix string) (*APIKey, error) {
			if prefix != rawKey[:keyPrefixLen] {
				t.Errorf("prefix after trim = %q, want %q", prefix, rawKey[:keyPrefixLen])
			}
			return &APIKey{ID: 1, KeyHash: string(hash), IsActive: true}, nil
		},
	}

	svc := NewSyncAPIService(repo)

	for _, tc := range []struct {
		name  string
		input string
	}{
		{"trailing newline", rawKey + "\n"},
		{"trailing space", rawKey + " "},
		{"leading whitespace", "  " + rawKey},
		{"surrounding crlf", "\r\n" + rawKey + "\r\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			key, err := svc.AuthenticateKey(context.Background(), tc.input)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if key.ID != 1 {
				t.Errorf("expected key ID 1, got %d", key.ID)
			}
		})
	}
}

// TestAuthenticateKey_SharedByRESTAndWS pins that AuthenticateKey (REST) and
// AuthenticateKeyForWS resolve the same raw token through the same lookup,
// guarding against the two paths splitting into parallel implementations
// (the "REST accepts token, WS rejects it" class of bug).
func TestAuthenticateKey_SharedByRESTAndWS(t *testing.T) {
	rawKey := "chron_sharedAB12cd34ef56ab78cd90ef12ab34cd56ef78ab90cd12ef34ab5678"
	hash, err := bcrypt.GenerateFromPassword([]byte(rawKey), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("bcrypt hash failed: %v", err)
	}
	expiry := time.Now().Add(24 * time.Hour).Truncate(time.Second)
	storedKey := &APIKey{
		ID:         42,
		KeyHash:    string(hash),
		KeyPrefix:  rawKey[:keyPrefixLen],
		CampaignID: "camp-abc",
		UserID:     "user-xyz",
		IsActive:   true,
		ExpiresAt:  &expiry,
	}
	var lookedUpFor []string
	repo := &mockSyncAPIRepo{
		findKeyByPrefixFn: func(_ context.Context, prefix string) (*APIKey, error) {
			lookedUpFor = append(lookedUpFor, prefix)
			if prefix != storedKey.KeyPrefix {
				return nil, apperror.NewNotFound("key not found")
			}
			return storedKey, nil
		},
	}
	svc := NewSyncAPIService(repo)
	// AuthenticateKeyForWS also consults the campaign's addon toggle, so this
	// parity test must switch it ON; the gate's own behavior is covered in
	// addon_gate_test.go.
	wsGate := newFakeAddonGate()
	wsGate.enabled[storedKey.CampaignID] = true
	svc.SetAddonGate(wsGate)
	// AuthenticateKeyForWS also confirms the key's creator is still an
	// Owner, so this parity test must wire that too; the check's own
	// behavior is covered in key_owner_gate_test.go.
	svc.SetMemberChecker(&fakeCampaignService{
		getMemberFn: func(_ context.Context, campaignID, userID string) (*campaigns.CampaignMember, error) {
			return &campaigns.CampaignMember{CampaignID: campaignID, UserID: userID, Role: campaigns.RoleOwner}, nil
		},
	})
	ctx := context.Background()

	// REST path: service.AuthenticateKey(rawKey) → *APIKey
	restKey, restErr := svc.AuthenticateKey(ctx, rawKey)
	if restErr != nil {
		t.Fatalf("REST AuthenticateKey returned error: %v", restErr)
	}
	if restKey == nil || restKey.ID != storedKey.ID {
		t.Fatalf("REST AuthenticateKey: got key %+v, want ID %d", restKey, storedKey.ID)
	}

	// WS path: service.AuthenticateKeyForWS(rawKey) → (campaignID, userID, role, expiresAt, err)
	wsCampaign, wsUser, wsRole, wsExpiresAt, wsErr := svc.AuthenticateKeyForWS(ctx, rawKey, "", "")
	if wsErr != nil {
		t.Fatalf("WS AuthenticateKeyForWS returned error: %v", wsErr)
	}
	if wsCampaign != storedKey.CampaignID {
		t.Errorf("WS campaign = %q, want %q", wsCampaign, storedKey.CampaignID)
	}
	if wsUser != storedKey.UserID {
		t.Errorf("WS user = %q, want %q", wsUser, storedKey.UserID)
	}
	if wsRole == 0 {
		t.Errorf("WS role = 0, want owner-level (nonzero)")
	}
	if wsExpiresAt == nil || !wsExpiresAt.Equal(expiry) {
		t.Errorf("WS expiresAt = %v, want %v — the WS path must carry the key's expiry so a "+
			"socket can be cut off once it passes", wsExpiresAt, expiry)
	}

	// Structural assertion: both paths performed the same prefix lookup.
	if len(lookedUpFor) != 2 {
		t.Fatalf("expected 2 prefix lookups (REST + WS), got %d: %v", len(lookedUpFor), lookedUpFor)
	}
	if lookedUpFor[0] != lookedUpFor[1] {
		t.Errorf("REST and WS looked up different prefixes: REST=%q WS=%q", lookedUpFor[0], lookedUpFor[1])
	}
}

// --- ActivateKey / DeactivateKey / RevokeKey Tests ---

func TestActivateKey(t *testing.T) {
	var capturedActive bool
	repo := &mockSyncAPIRepo{
		updateKeyActiveFn: func(ctx context.Context, id int, active bool) error {
			capturedActive = active
			return nil
		},
	}

	svc := NewSyncAPIService(repo)
	err := svc.ActivateKey(context.Background(), 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !capturedActive {
		t.Error("expected active=true")
	}
}

func TestDeactivateKey(t *testing.T) {
	var capturedActive bool
	capturedActive = true // Start as true.
	repo := &mockSyncAPIRepo{
		updateKeyActiveFn: func(ctx context.Context, id int, active bool) error {
			capturedActive = active
			return nil
		},
	}

	svc := NewSyncAPIService(repo)
	err := svc.DeactivateKey(context.Background(), 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if capturedActive {
		t.Error("expected active=false")
	}
}

func TestRevokeKey(t *testing.T) {
	var deletedID int
	repo := &mockSyncAPIRepo{
		deleteKeyFn: func(ctx context.Context, id int) error {
			deletedID = id
			return nil
		},
	}

	svc := NewSyncAPIService(repo)
	err := svc.RevokeKey(context.Background(), 42)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if deletedID != 42 {
		t.Errorf("expected ID 42, got %d", deletedID)
	}
}

// mockConnectionRevoker records RevokeAPIKeyClients calls for assertions.
type mockConnectionRevoker struct {
	revokedCampaigns []string
}

func (m *mockConnectionRevoker) RevokeAPIKeyClients(campaignID string) {
	m.revokedCampaigns = append(m.revokedCampaigns, campaignID)
}

// TestRevokeKey_DropsLiveConnections pins that deleting a key must
// force-disconnect any already-open Foundry socket that authenticated with
// it, not just remove the row a future connect would check.
func TestRevokeKey_DropsLiveConnections(t *testing.T) {
	repo := &mockSyncAPIRepo{
		findKeyByIDFn: func(ctx context.Context, id int) (*APIKey, error) {
			return &APIKey{ID: id, CampaignID: "camp-1"}, nil
		},
	}
	revoker := &mockConnectionRevoker{}

	svc := NewSyncAPIService(repo)
	svc.SetConnectionRevoker(revoker)

	if err := svc.RevokeKey(context.Background(), 42); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(revoker.revokedCampaigns) != 1 || revoker.revokedCampaigns[0] != "camp-1" {
		t.Errorf("revokedCampaigns = %v, want [camp-1] — revoking a key must drop its "+
			"campaign's live Foundry sockets, not just delete the row", revoker.revokedCampaigns)
	}
}

// TestDeactivateKey_DropsLiveConnections pins that pausing a key drops its
// campaign's live Foundry sockets, exactly as RevokeKey does.
func TestDeactivateKey_DropsLiveConnections(t *testing.T) {
	repo := &mockSyncAPIRepo{
		findKeyByIDFn: func(ctx context.Context, id int) (*APIKey, error) {
			return &APIKey{ID: id, CampaignID: "camp-1"}, nil
		},
	}
	revoker := &mockConnectionRevoker{}

	svc := NewSyncAPIService(repo)
	svc.SetConnectionRevoker(revoker)

	if err := svc.DeactivateKey(context.Background(), 42); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(revoker.revokedCampaigns) != 1 || revoker.revokedCampaigns[0] != "camp-1" {
		t.Errorf("revokedCampaigns = %v, want [camp-1] — deactivating a key must drop its "+
			"campaign's live Foundry sockets, not just flip the toggle", revoker.revokedCampaigns)
	}
}

// TestDeactivateKey_UnwiredRevokerStillDeactivates matches RevokeKey's
// fail-open convention: a nil revoker (not yet wired at boot) must not
// block the deactivate itself.
func TestDeactivateKey_UnwiredRevokerStillDeactivates(t *testing.T) {
	var capturedActive bool
	capturedActive = true
	repo := &mockSyncAPIRepo{
		findKeyByIDFn: func(ctx context.Context, id int) (*APIKey, error) {
			return &APIKey{ID: id, CampaignID: "camp-1"}, nil
		},
		updateKeyActiveFn: func(ctx context.Context, id int, active bool) error {
			capturedActive = active
			return nil
		},
	}

	svc := NewSyncAPIService(repo)
	if err := svc.DeactivateKey(context.Background(), 7); err != nil {
		t.Fatalf("unexpected error with no connection revoker wired: %v", err)
	}
	if capturedActive {
		t.Error("expected active=false even with no revoker wired")
	}
}

// TestRevokeKey_UnwiredRevokerStillDeletes matches the fail-open convention:
// a nil (not-yet-wired) revoker must not block the delete itself.
func TestRevokeKey_UnwiredRevokerStillDeletes(t *testing.T) {
	var deletedID int
	repo := &mockSyncAPIRepo{
		findKeyByIDFn: func(ctx context.Context, id int) (*APIKey, error) {
			return &APIKey{ID: id, CampaignID: "camp-1"}, nil
		},
		deleteKeyFn: func(ctx context.Context, id int) error {
			deletedID = id
			return nil
		},
	}

	svc := NewSyncAPIService(repo)
	if err := svc.RevokeKey(context.Background(), 7); err != nil {
		t.Fatalf("unexpected error with no connection revoker wired: %v", err)
	}
	if deletedID != 7 {
		t.Errorf("expected key 7 to be deleted even with no revoker wired, got %d", deletedID)
	}
}

// --- BlockIP Tests ---

func TestBlockIP_Success(t *testing.T) {
	var capturedBlock *IPBlock
	repo := &mockSyncAPIRepo{
		addIPBlockFn: func(ctx context.Context, block *IPBlock) error {
			capturedBlock = block
			block.ID = 1
			return nil
		},
	}

	svc := NewSyncAPIService(repo)
	block, err := svc.BlockIP(context.Background(), "192.168.1.100", "Suspicious activity", "admin-1", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if block.ID != 1 {
		t.Errorf("expected ID 1, got %d", block.ID)
	}
	if capturedBlock.IPAddress != "192.168.1.100" {
		t.Errorf("expected IP 192.168.1.100, got %s", capturedBlock.IPAddress)
	}
	if capturedBlock.BlockedBy != "admin-1" {
		t.Errorf("expected admin-1, got %s", capturedBlock.BlockedBy)
	}
	if capturedBlock.Reason == nil || *capturedBlock.Reason != "Suspicious activity" {
		t.Error("expected reason to be set")
	}
}

func TestBlockIP_EmptyIP(t *testing.T) {
	svc := NewSyncAPIService(&mockSyncAPIRepo{})
	_, err := svc.BlockIP(context.Background(), "", "reason", "admin-1", nil)
	assertAppError(t, err, 400)
}

func TestBlockIP_WhitespaceIP(t *testing.T) {
	svc := NewSyncAPIService(&mockSyncAPIRepo{})
	_, err := svc.BlockIP(context.Background(), "   ", "reason", "admin-1", nil)
	assertAppError(t, err, 400)
}

func TestBlockIP_RejectsNonIP(t *testing.T) {
	for _, in := range []string{"not-an-ip", "10.0.0.0/8", "999.1.1.1", "example.com"} {
		t.Run(in, func(t *testing.T) {
			svc := NewSyncAPIService(&mockSyncAPIRepo{})
			_, err := svc.BlockIP(context.Background(), in, "reason", "admin-1", nil)
			assertAppError(t, err, 400)
		})
	}
}

func TestBlockIP_StoresCanonicalForm(t *testing.T) {
	var got string
	repo := &mockSyncAPIRepo{
		addIPBlockFn: func(ctx context.Context, block *IPBlock) error {
			got = block.IPAddress
			return nil
		},
	}
	svc := NewSyncAPIService(repo)
	if _, err := svc.BlockIP(context.Background(), " 0:0::1 ", "", "admin-1", nil); err != nil {
		t.Fatal(err)
	}
	if got != "::1" {
		t.Fatalf("stored %q, want ::1", got)
	}
}

func TestBlockIP_EmptyReason(t *testing.T) {
	var capturedBlock *IPBlock
	repo := &mockSyncAPIRepo{
		addIPBlockFn: func(ctx context.Context, block *IPBlock) error {
			capturedBlock = block
			block.ID = 1
			return nil
		},
	}

	svc := NewSyncAPIService(repo)
	_, err := svc.BlockIP(context.Background(), "10.0.0.1", "", "admin-1", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if capturedBlock.Reason != nil {
		t.Errorf("expected nil reason for empty input, got %q", *capturedBlock.Reason)
	}
}

func TestBlockIP_RepoError(t *testing.T) {
	repo := &mockSyncAPIRepo{
		addIPBlockFn: func(ctx context.Context, block *IPBlock) error {
			return errors.New("db error")
		},
	}

	svc := NewSyncAPIService(repo)
	_, err := svc.BlockIP(context.Background(), "10.0.0.1", "reason", "admin-1", nil)
	assertAppError(t, err, 500)
}

// --- LogRequest Tests ---

func TestLogRequest_NonCritical(t *testing.T) {
	// LogRequest should never return an error, even if repo fails.
	repo := &mockSyncAPIRepo{
		logRequestFn: func(ctx context.Context, log *APIRequestLog) error {
			return errors.New("db error")
		},
	}

	svc := NewSyncAPIService(repo)
	err := svc.LogRequest(context.Background(), &APIRequestLog{
		Method: "GET", Path: "/api/v1/entities",
	})
	if err != nil {
		t.Errorf("expected nil error (non-critical), got: %v", err)
	}
}

// --- LogSecurityEvent Tests ---

func TestLogSecurityEvent_NonCritical(t *testing.T) {
	repo := &mockSyncAPIRepo{
		logSecurityEventFn: func(ctx context.Context, event *SecurityEvent) error {
			return errors.New("db error")
		},
	}

	svc := NewSyncAPIService(repo)
	err := svc.LogSecurityEvent(context.Background(), &SecurityEvent{
		EventType: EventRateLimit, IPAddress: "10.0.0.1",
	})
	if err != nil {
		t.Errorf("expected nil error (non-critical), got: %v", err)
	}
}

// --- Default Limit Tests ---

func TestListAllKeys_DefaultLimit(t *testing.T) {
	var capturedLimit int
	repo := &mockSyncAPIRepo{
		listAllKeysFn: func(ctx context.Context, limit, offset int) ([]APIKey, int, error) {
			capturedLimit = limit
			return nil, 0, nil
		},
	}

	svc := NewSyncAPIService(repo)
	_, _, _ = svc.ListAllKeys(context.Background(), 0, 0) // limit=0 should default.
	if capturedLimit != 50 {
		t.Errorf("expected default limit 50, got %d", capturedLimit)
	}
}

func TestListRequestLogs_DefaultLimit(t *testing.T) {
	var capturedLimit int
	repo := &mockSyncAPIRepo{
		listRequestLogsFn: func(ctx context.Context, filter RequestLogFilter) ([]APIRequestLog, int, error) {
			capturedLimit = filter.Limit
			return nil, 0, nil
		},
	}

	svc := NewSyncAPIService(repo)
	_, _, _ = svc.ListRequestLogs(context.Background(), RequestLogFilter{Limit: 0})
	if capturedLimit != 50 {
		t.Errorf("expected default limit 50, got %d", capturedLimit)
	}
}

// TestListAllKeys_ClampsLimit guards the upper bound (audit-R2 Finding 3): an
// oversized limit must be capped at maxListLimit before it reaches the query.
func TestListAllKeys_ClampsLimit(t *testing.T) {
	for _, tc := range []struct {
		name  string
		limit int
		want  int
	}{
		{"within bounds preserved", 100, 100},
		{"exact max preserved", maxListLimit, maxListLimit},
		{"over max clamped", 1000, maxListLimit},
		{"overflow clamped", 2147483647, maxListLimit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var captured int
			repo := &mockSyncAPIRepo{
				listAllKeysFn: func(_ context.Context, limit, _ int) ([]APIKey, int, error) {
					captured = limit
					return nil, 0, nil
				},
			}
			_, _, _ = NewSyncAPIService(repo).ListAllKeys(context.Background(), tc.limit, 0)
			if captured != tc.want {
				t.Errorf("limit = %d, want %d", captured, tc.want)
			}
		})
	}
}

// TestListRequestLogs_ClampsLimit mirrors the key-list clamp on the request-log
// path (audit-R2 Finding 3).
func TestListRequestLogs_ClampsLimit(t *testing.T) {
	for _, tc := range []struct {
		name  string
		limit int
		want  int
	}{
		{"within bounds preserved", 100, 100},
		{"exact max preserved", maxListLimit, maxListLimit},
		{"over max clamped", 1000, maxListLimit},
		{"overflow clamped", 2147483647, maxListLimit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var captured int
			repo := &mockSyncAPIRepo{
				listRequestLogsFn: func(_ context.Context, filter RequestLogFilter) ([]APIRequestLog, int, error) {
					captured = filter.Limit
					return nil, 0, nil
				},
			}
			_, _, _ = NewSyncAPIService(repo).ListRequestLogs(context.Background(), RequestLogFilter{Limit: tc.limit})
			if captured != tc.want {
				t.Errorf("limit = %d, want %d", captured, tc.want)
			}
		})
	}
}

func TestGetTopIPs_DefaultLimit(t *testing.T) {
	var capturedLimit int
	repo := &mockSyncAPIRepo{
		getTopIPsFn: func(ctx context.Context, since time.Time, limit int) ([]TopEntry, error) {
			capturedLimit = limit
			return nil, nil
		},
	}

	svc := NewSyncAPIService(repo)
	_, _ = svc.GetTopIPs(context.Background(), time.Now(), 0)
	if capturedLimit != 10 {
		t.Errorf("expected default limit 10, got %d", capturedLimit)
	}
}

// --- Model Tests ---

func TestAPIKey_IsExpired(t *testing.T) {
	tests := []struct {
		name      string
		expiresAt *time.Time
		want      bool
	}{
		{"nil expiry (no expiration)", nil, false},
		{"future expiry", timePtr(time.Now().Add(1 * time.Hour)), false},
		{"past expiry", timePtr(time.Now().Add(-1 * time.Hour)), true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			key := &APIKey{ExpiresAt: tt.expiresAt}
			if got := key.IsExpired(); got != tt.want {
				t.Errorf("IsExpired() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAPIKey_HasPermission(t *testing.T) {
	key := &APIKey{Permissions: []APIKeyPermission{PermRead, PermSync}}

	if !key.HasPermission(PermRead) {
		t.Error("expected HasPermission(read) = true")
	}
	if !key.HasPermission(PermSync) {
		t.Error("expected HasPermission(sync) = true")
	}
	if key.HasPermission(PermWrite) {
		t.Error("expected HasPermission(write) = false")
	}
}

func TestAPIKey_HasPermission_Empty(t *testing.T) {
	key := &APIKey{Permissions: nil}
	if key.HasPermission(PermRead) {
		t.Error("expected no permissions on nil slice")
	}
}

// timePtr returns a pointer to a time value.
func timePtr(t time.Time) *time.Time {
	return &t
}

// TestAuthenticateKey_PrefixLengths pins that a new long-prefix key is found
// by its long prefix, and a pre-existing 8-char-prefix key is still found by
// the fallback, with the repository error for anything else passed through.
func TestAuthenticateKey_PrefixLengths(t *testing.T) {
	rawKey := "chron_0123456789abcdef0123456789abcdef"
	hash, err := bcrypt.GenerateFromPassword([]byte(rawKey), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name       string
		storedAs   string
		repoErr    error
		wantErr    bool
		wantLookup []string
	}{
		{"long prefix", rawKey[:keyPrefixLen], nil, false, []string{rawKey[:keyPrefixLen]}},
		{"legacy 8-char prefix", rawKey[:legacyKeyPrefixLen], nil, false,
			[]string{rawKey[:keyPrefixLen], rawKey[:legacyKeyPrefixLen]}},
		{"unknown", "", nil, true, []string{rawKey[:keyPrefixLen], rawKey[:legacyKeyPrefixLen]}},
		{"repo failure is not retried", "", errors.New("db down"), true, []string{rawKey[:keyPrefixLen]}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var looked []string
			repo := &mockSyncAPIRepo{
				findKeyByPrefixFn: func(_ context.Context, prefix string) (*APIKey, error) {
					looked = append(looked, prefix)
					if tc.repoErr != nil {
						return nil, tc.repoErr
					}
					if prefix != tc.storedAs {
						return nil, apperror.NewNotFound("key not found")
					}
					return &APIKey{ID: 1, KeyHash: string(hash), KeyPrefix: prefix, IsActive: true}, nil
				},
			}
			_, err := NewSyncAPIService(repo).AuthenticateKey(context.Background(), rawKey)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if strings.Join(looked, ",") != strings.Join(tc.wantLookup, ",") {
				t.Errorf("lookups = %v, want %v", looked, tc.wantLookup)
			}
		})
	}
}
