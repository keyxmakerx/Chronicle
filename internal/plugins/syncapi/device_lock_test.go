package syncapi

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// lockedKeyRequest sends one REST request through RequireAPIKey for a key whose
// stored lock is `stored` (nil: not locked yet), presenting `header`.
func lockedKeyRequest(t *testing.T, stored *string, header string, sendHeader bool) (*httptest.ResponseRecorder, *mockSyncAPIRepo) {
	t.Helper()
	rawKey := "chron_lockkey012345678901234567890123456789012345678901234567"
	hash, err := bcrypt.GenerateFromPassword([]byte(rawKey), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("bcrypt: %v", err)
	}
	repo := &mockSyncAPIRepo{
		findKeyByPrefixFn: func(_ context.Context, prefix string) (*APIKey, error) {
			if prefix != rawKey[:keyPrefixLen] {
				return nil, apperror.NewNotFound("key not found")
			}
			return &APIKey{ID: 300, KeyHash: string(hash), KeyPrefix: prefix, CampaignID: "camp-1",
				UserID: "owner-1", IsActive: true, DeviceFingerprint: stored}, nil
		},
		isIPBlockedFn:      func(context.Context, string) (bool, error) { return false, nil },
		logRequestFn:       func(context.Context, *APIRequestLog) error { return nil },
		logSecurityEventFn: func(context.Context, *SecurityEvent) error { return nil },
	}
	e := echo.New()
	e.HTTPErrorHandler = func(c *echo.Context, err error) {
		var appErr *apperror.AppError
		if stderrors.As(err, &appErr) {
			_ = c.JSON(appErr.Code, map[string]string{"error": appErr.Type, "message": appErr.Message})
			return
		}
		_ = c.JSON(http.StatusInternalServerError, map[string]string{"error": "internal_error"})
	}
	g := e.Group("/x", RequireAPIKey(NewSyncAPIService(repo)))
	g.GET("", func(c *echo.Context) error { return c.NoContent(http.StatusOK) })
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.RemoteAddr = "203.0.113.5:1000"
	req.Header.Set("Authorization", "Bearer "+rawKey)
	if sendHeader {
		req.Header.Set("X-Device-Fingerprint", header)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec, repo
}

func TestRequireAPIKey_OneWorldLock(t *testing.T) {
	mine := "world-aaaa"
	cases := []struct {
		name        string
		stored      *string
		header      string
		sendHeader  bool
		wantStatus  int
		wantBound   []string
		wantPending []pendingCall
	}{
		{"locked, no header is refused and not remembered", &mine, "", false, 403, nil, nil},
		{"locked, same world passes", &mine, "world-aaaa", true, 200, nil, nil},
		{"locked, other world is refused and remembered", &mine, "world-bbbb", true, 403, nil,
			[]pendingCall{{300, "world-bbbb", "203.0.113.5"}}},
		{"not locked, a world locks it", nil, "world-bbbb", true, 200, []string{"world-bbbb"}, nil},
		{"not locked, no header still works", nil, "", false, 200, nil, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec, repo := lockedKeyRequest(t, tc.stored, tc.header, tc.sendHeader)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			if tc.wantStatus == 403 {
				var body map[string]string
				_ = json.Unmarshal(rec.Body.Bytes(), &body)
				if body["error"] != KeyLockedErrorType {
					t.Errorf("error type = %q, want %q", body["error"], KeyLockedErrorType)
				}
			}
			if len(repo.bindCalls) != len(tc.wantBound) || (len(tc.wantBound) > 0 && repo.bindCalls[0] != tc.wantBound[0]) {
				t.Errorf("binds = %v, want %v", repo.bindCalls, tc.wantBound)
			}
			if len(repo.pendingSet) != len(tc.wantPending) || (len(tc.wantPending) > 0 && repo.pendingSet[0] != tc.wantPending[0]) {
				t.Errorf("pending = %v, want %v", repo.pendingSet, tc.wantPending)
			}
		})
	}
}

// Retries from the same refused world must not rewrite the row each time.
func TestCheckDeviceLock_SamePendingNotRewritten(t *testing.T) {
	repo := &mockSyncAPIRepo{logSecurityEventFn: func(context.Context, *SecurityEvent) error { return nil }}
	svc := NewSyncAPIService(repo)
	locked, other := "world-aaaa", "world-bbbb"
	key := &APIKey{ID: 1, DeviceFingerprint: &locked, PendingDeviceFingerprint: &other, PendingDeviceIP: "203.0.113.5"}
	if err := svc.CheckDeviceLock(context.Background(), key, other, "203.0.113.5", "", "rest"); err == nil {
		t.Fatal("want refusal")
	}
	if len(repo.pendingSet) != 0 {
		t.Errorf("rewrote an unchanged pending request: %v", repo.pendingSet)
	}
}

func TestAllowAndDismissPendingDevice(t *testing.T) {
	t.Run("allow uses the stored pending request and clears it", func(t *testing.T) {
		repo := &mockSyncAPIRepo{pendingStored: &pendingCall{1, "world-bbbb", "203.0.113.5"}}
		svc := NewSyncAPIService(repo)
		if err := svc.AllowPendingDevice(context.Background(), 1, PendingDeviceToken("world-bbbb")); err != nil {
			t.Fatalf("allow: %v", err)
		}
		if repo.allowCalls != 1 || repo.pendingStored != nil {
			t.Errorf("allowCalls=%d pending=%v, want one call and pending cleared", repo.allowCalls, repo.pendingStored)
		}
	})
	t.Run("allow with nothing waiting is not found", func(t *testing.T) {
		svc := NewSyncAPIService(&mockSyncAPIRepo{})
		err := svc.AllowPendingDevice(context.Background(), 1, "")
		var appErr *apperror.AppError
		if !stderrors.As(err, &appErr) || appErr.Code != http.StatusNotFound {
			t.Fatalf("err = %v, want not found", err)
		}
	})
	t.Run("allow refuses a request other than the one shown", func(t *testing.T) {
		repo := &mockSyncAPIRepo{pendingStored: &pendingCall{1, "world-cccc", "198.51.100.9"}}
		svc := NewSyncAPIService(repo)
		err := svc.AllowPendingDevice(context.Background(), 1, PendingDeviceToken("world-bbbb"))
		var appErr *apperror.AppError
		if !stderrors.As(err, &appErr) || appErr.Code != http.StatusConflict {
			t.Fatalf("err = %v, want conflict", err)
		}
		if repo.allowCalls != 0 || repo.pendingStored == nil {
			t.Errorf("allowCalls=%d pending=%v, want nothing moved", repo.allowCalls, repo.pendingStored)
		}
	})
	t.Run("dismiss clears pending and leaves the lock", func(t *testing.T) {
		repo := &mockSyncAPIRepo{pendingStored: &pendingCall{1, "world-bbbb", "ip"}}
		svc := NewSyncAPIService(repo)
		if err := svc.DismissPendingDevice(context.Background(), 1); err != nil {
			t.Fatalf("dismiss: %v", err)
		}
		if repo.clearPendingN != 1 || repo.pendingStored != nil || repo.allowCalls != 0 {
			t.Errorf("clear=%d allow=%d pending=%v", repo.clearPendingN, repo.allowCalls, repo.pendingStored)
		}
	})
}

// The live socket applies the same lock as REST.
func TestAuthenticateKeyForWS_OneWorldLock(t *testing.T) {
	svc, rawKey := wsAddressService(t)
	// wsAddressService's key is not locked: any or no identity passes.
	if _, _, _, _, err := svc.AuthenticateKeyForWS(context.Background(), rawKey, "203.0.113.7", "world-aaaa"); err != nil {
		t.Fatalf("unlocked key with identity: %v", err)
	}
	locked := "world-aaaa"
	repo := &mockSyncAPIRepo{logSecurityEventFn: func(context.Context, *SecurityEvent) error { return nil }}
	lockedSvc := NewSyncAPIService(repo)
	key := &APIKey{ID: 5, DeviceFingerprint: &locked}
	for _, tc := range []struct {
		fp   string
		want bool
	}{{"world-aaaa", true}, {"world-bbbb", false}, {"", false}} {
		err := lockedSvc.CheckDeviceLock(context.Background(), key, tc.fp, "203.0.113.7", "", "websocket")
		if (err == nil) != tc.want {
			t.Errorf("fp %q: err = %v, want allowed %v", tc.fp, err, tc.want)
		}
	}
}

type countingBell struct{ rang int }

func (b *countingBell) PendingDevice(context.Context, *APIKey) { b.rang++ }

// A new waiting request rings the owner once; a retry of the same one doesn't.
func TestCheckDeviceLock_RingsOwnerOnNewRequest(t *testing.T) {
	repo := &mockSyncAPIRepo{logSecurityEventFn: func(context.Context, *SecurityEvent) error { return nil }}
	svc := NewSyncAPIService(repo)
	bell := &countingBell{}
	svc.SetPendingDeviceBell(bell)
	locked, other := "world-aaaa", "world-bbbb"
	key := &APIKey{ID: 1, CampaignID: "c1", DeviceFingerprint: &locked}
	_ = svc.CheckDeviceLock(context.Background(), key, other, "203.0.113.5", "", "rest")
	if bell.rang != 1 {
		t.Fatalf("rang %d times on a new request, want 1", bell.rang)
	}
	key.PendingDeviceFingerprint, key.PendingDeviceIP = &other, "203.0.113.5"
	_ = svc.CheckDeviceLock(context.Background(), key, other, "203.0.113.5", "", "rest")
	if bell.rang != 1 {
		t.Errorf("rang again on a retry: %d", bell.rang)
	}
	_ = svc.CheckDeviceLock(context.Background(), key, "", "203.0.113.5", "", "rest")
	if bell.rang != 1 {
		t.Errorf("rang on a request with no identity: %d", bell.rang)
	}
}

// The first world to lock a key drops the sockets already open on it: they
// were let in with no identity, and would otherwise outlive the lock.
func TestCheckDeviceLock_FirstLockDropsOpenSockets(t *testing.T) {
	repo := &mockSyncAPIRepo{findKeyByIDFn: func(_ context.Context, id int) (*APIKey, error) {
		return &APIKey{ID: id, CampaignID: "camp-1"}, nil
	}}
	svc := NewSyncAPIService(repo)
	revoker := &mockConnectionRevoker{}
	svc.SetConnectionRevoker(revoker)
	key := &APIKey{ID: 7, CampaignID: "camp-1"}

	if err := svc.CheckDeviceLock(context.Background(), key, "", "203.0.113.5", "", "websocket"); err != nil {
		t.Fatalf("unlocked key, no identity: %v", err)
	}
	if len(revoker.revokedCampaigns) != 0 {
		t.Fatalf("a request with no identity locks nothing and must drop nothing, dropped %v", revoker.revokedCampaigns)
	}
	if err := svc.CheckDeviceLock(context.Background(), key, "world-aaaa", "203.0.113.5", "", "rest"); err != nil {
		t.Fatalf("first identity locks the key: %v", err)
	}
	if len(repo.bindCalls) != 1 || len(revoker.revokedCampaigns) != 1 || revoker.revokedCampaigns[0] != "camp-1" {
		t.Errorf("binds=%v dropped=%v, want one lock and the campaign's sockets dropped", repo.bindCalls, revoker.revokedCampaigns)
	}
}

// Two worlds racing to lock a key: the one whose lock did not land is judged
// against the lock that did, and is refused if it is another world.
func TestCheckDeviceLock_LosingTheRaceIsJudgedAgainstTheWinner(t *testing.T) {
	winner := "world-aaaa"
	for _, tc := range []struct {
		name string
		fp   string
		ok   bool
	}{
		{"another world is refused", "world-bbbb", false},
		{"the same world passes", "world-aaaa", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockSyncAPIRepo{
				bindLost: true,
				findKeyByIDFn: func(_ context.Context, id int) (*APIKey, error) {
					return &APIKey{ID: id, CampaignID: "camp-1", DeviceFingerprint: &winner}, nil
				},
				logSecurityEventFn: func(context.Context, *SecurityEvent) error { return nil },
			}
			svc := NewSyncAPIService(repo)
			revoker := &mockConnectionRevoker{}
			svc.SetConnectionRevoker(revoker)
			err := svc.CheckDeviceLock(context.Background(), &APIKey{ID: 7, CampaignID: "camp-1"}, tc.fp, "203.0.113.5", "", "websocket")
			if (err == nil) != tc.ok {
				t.Fatalf("err = %v, want allowed %v", err, tc.ok)
			}
			if len(revoker.revokedCampaigns) != 0 {
				t.Errorf("a lock this request did not make must not drop sockets, dropped %v", revoker.revokedCampaigns)
			}
		})
	}
}
