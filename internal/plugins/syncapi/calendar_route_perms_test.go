package syncapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/calendar"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// newCalendarRouteFixture mounts the real /api/v1 route table with a calendar
// handler, so the key, permission and add-on middleware run as in production.
func newCalendarRouteFixture(t *testing.T, perms []APIKeyPermission, repo *mockSyncAPIRepo) (*echo.Echo, string) {
	t.Helper()
	rawKey := "chron_calp0123456789012345678901234567890123456789012345678901"
	hash, err := bcrypt.GenerateFromPassword([]byte(rawKey), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	repo.findKeyByPrefixFn = func(_ context.Context, prefix string) (*APIKey, error) {
		if prefix != rawKey[:keyPrefixLen] {
			return nil, apperror.NewNotFound("key not found")
		}
		return &APIKey{ID: 9, KeyHash: string(hash), KeyPrefix: prefix, CampaignID: "camp-1",
			UserID: "gm-user", Permissions: perms, RateLimit: 60, IsActive: true}, nil
	}
	repo.isIPBlockedFn = func(context.Context, string) (bool, error) { return false, nil }
	repo.logRequestFn = func(context.Context, *APIRequestLog) error { return nil }
	repo.logSecurityEventFn = func(context.Context, *SecurityEvent) error { return nil }
	syncSvc := NewSyncAPIService(repo)
	campSvc := &fakeCampaignService{getMemberFn: func(_ context.Context, cid, uid string) (*campaigns.CampaignMember, error) {
		return &campaigns.CampaignMember{CampaignID: cid, UserID: uid, Role: campaigns.RoleOwner}, nil
	}, getByIDFn: func(_ context.Context, id string) (*campaigns.Campaign, error) {
		return &campaigns.Campaign{ID: id}, nil
	}}
	e := echo.New()
	e.HTTPErrorHandler = func(c *echo.Context, err error) {
		var ae *apperror.AppError
		if errors.As(err, &ae) {
			_ = c.JSON(ae.Code, map[string]string{"error": ae.Type})
			return
		}
		_ = c.JSON(http.StatusInternalServerError, map[string]string{"error": "internal"})
	}
	api := NewAPIHandler(syncSvc, nil, campSvc, nil)
	calAPI := NewCalendarAPIHandler(syncSvc, nil, campSvc)
	RegisterAPIRoutes(e, api, calAPI, nil, nil, nil, nil, nil, nil, nil, syncSvc,
		slugChecker{SyncAPIAddonSlug: true, calendar.PluginSlug: true}, &fakeAuthService{}, campSvc)
	return e, rawKey
}

// A read-only key must not write the applied-date marker; the key the Foundry
// connect line mints (read, write, sync) still can.
func TestConfirmDateRoute_NeedsWritePermission(t *testing.T) {
	cases := []struct {
		name  string
		perms []APIKeyPermission
		want  int
	}{
		{"read-only key", []APIKeyPermission{PermRead}, http.StatusForbidden},
		{"write key", []APIKeyPermission{PermRead, PermWrite}, http.StatusNoContent},
		{"connect-line key", []APIKeyPermission{PermRead, PermWrite, PermSync}, http.StatusNoContent},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockSyncAPIRepo{}
			e, key := newCalendarRouteFixture(t, tc.perms, repo)
			req := httptest.NewRequest(http.MethodPost, "/api/v1/campaigns/camp-1/calendar/date/confirm",
				strings.NewReader(`{"year":2026,"month":7,"day":18}`))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+key)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("code = %d (%s), want %d", rec.Code, rec.Body.String(), tc.want)
			}
			if tc.want == http.StatusForbidden && len(repo.confirmBeaconCalls) != 0 {
				t.Fatal("a refused request still wrote the marker")
			}
		})
	}
}
