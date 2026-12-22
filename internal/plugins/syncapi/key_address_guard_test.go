package syncapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

type addressGuardSvc struct {
	SyncAPIService
	blocked bool
	key     *APIKey
}

func (s addressGuardSvc) IsIPBlocked(context.Context, string) (bool, error) { return s.blocked, nil }
func (s addressGuardSvc) AuthenticateKey(context.Context, string) (*APIKey, error) {
	return s.key, nil
}
func (addressGuardSvc) LogSecurityEvent(context.Context, *SecurityEvent) error { return nil }
func (addressGuardSvc) CheckDeviceLock(context.Context, *APIKey, string, string, string, string) error {
	return nil
}
func (addressGuardSvc) NoteKeyUser(context.Context, string)                             {}
func (addressGuardSvc) UpdateKeyLastUsed(context.Context, int, string, string) error { return nil }
func (addressGuardSvc) LogRequest(context.Context, *APIRequestLog) error             { return nil }

// The REST door refuses a blocked address, and an address outside the key's
// own list, before the handler runs.
func TestRequireAPIKey_AddressGuards(t *testing.T) {
	for _, tc := range []struct {
		name    string
		blocked bool
		allow   []string
		wantRun bool
	}{
		{"open key", false, nil, true},
		{"address on the key's list", false, []string{"192.0.2.0/24"}, true},
		{"blocked address", true, nil, false},
		{"address not on the key's list", false, []string{"198.51.100.7"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ran := false
			svc := addressGuardSvc{blocked: tc.blocked, key: &APIKey{ID: 1, IPAllowlist: tc.allow}}
			h := RequireAPIKey(svc)(func(c *echo.Context) error {
				ran = true
				return c.NoContent(http.StatusOK)
			})
			req := httptest.NewRequest(http.MethodGet, "/api/v1/x", nil)
			req.RemoteAddr = "192.0.2.10:4000"
			req.Header.Set("Authorization", "Bearer chron_test_key")
			err := h(echo.New().NewContext(req, httptest.NewRecorder()))
			if ran != tc.wantRun {
				t.Fatalf("handler ran = %v, want %v (err %v)", ran, tc.wantRun, err)
			}
			if !tc.wantRun {
				appErr, ok := err.(*apperror.AppError)
				if !ok || appErr.Code != http.StatusForbidden {
					t.Errorf("err = %v, want 403", err)
				}
			}
		})
	}
}
