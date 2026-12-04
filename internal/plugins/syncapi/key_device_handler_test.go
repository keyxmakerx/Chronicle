package syncapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// The lock commands are owner-only, act on the stored pending request, and
// ignore any identity the form tries to send.
func TestKeyDeviceRoutes_OwnerOnly(t *testing.T) {
	cases := []struct {
		name       string
		role       campaigns.Role
		path       string
		wantStatus int
		wantAllow  int
		wantClear  int
		wantUnbind int
	}{
		{"player cannot allow", campaigns.RolePlayer, "allow", http.StatusForbidden, 0, 0, 0},
		{"scribe cannot allow", campaigns.RoleScribe, "allow", http.StatusForbidden, 0, 0, 0},
		{"player cannot unlock", campaigns.RolePlayer, "unlock", http.StatusForbidden, 0, 0, 0},
		{"owner allows", campaigns.RoleOwner, "allow", http.StatusNoContent, 1, 0, 0},
		{"owner dismisses", campaigns.RoleOwner, "dismiss", http.StatusNoContent, 0, 1, 0},
		{"owner unlocks", campaigns.RoleOwner, "unlock", http.StatusNoContent, 0, 0, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockSyncAPIRepo{
				pendingStored: &pendingCall{7, "world-bbbb", "203.0.113.5"},
				findKeyByIDFn: func(_ context.Context, id int) (*APIKey, error) {
					return &APIKey{ID: id, CampaignID: "camp-1"}, nil
				},
			}
			h := NewHandler(NewSyncAPIService(repo))
			e := echo.New()
			e.HTTPErrorHandler = func(c *echo.Context, err error) {
				code := http.StatusInternalServerError
				if ae, ok := err.(*apperror.AppError); ok {
					code = ae.Code
				}
				_ = c.NoContent(code)
			}
			role := tc.role
			cg := e.Group("/campaigns/:id", func(next echo.HandlerFunc) echo.HandlerFunc {
				return func(c *echo.Context) error {
					c.Set("campaign_context", &campaigns.CampaignContext{
						Campaign: &campaigns.Campaign{ID: "camp-1"}, MemberRole: role, IsMember: true,
					})
					return next(c)
				}
			})
			registerKeyDeviceRoutes(cg, h)

			form := url.Values{"device_fingerprint": {"world-other"}, "pending": {PendingDeviceToken("world-bbbb")}}
			req := httptest.NewRequest(http.MethodPost, "/campaigns/camp-1/api-keys/7/device/"+tc.path, strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("HX-Request", "true")
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			// An owner's success redirects through HTMX (204 with a header).
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			if repo.allowCalls != tc.wantAllow || repo.clearPendingN != tc.wantClear || repo.unbindCalls != tc.wantUnbind {
				t.Errorf("allow=%d clear=%d unbind=%d, want %d/%d/%d",
					repo.allowCalls, repo.clearPendingN, repo.unbindCalls, tc.wantAllow, tc.wantClear, tc.wantUnbind)
			}
		})
	}
}

// A key from another campaign is not found, whoever asks.
func TestKeyDeviceRoutes_OtherCampaignKey(t *testing.T) {
	repo := &mockSyncAPIRepo{
		findKeyByIDFn: func(_ context.Context, id int) (*APIKey, error) {
			return &APIKey{ID: id, CampaignID: "camp-other"}, nil
		},
	}
	h := NewHandler(NewSyncAPIService(repo))
	e := echo.New()
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	c := e.NewContext(req, httptest.NewRecorder())
	c.SetPathValues(echo.PathValues{{Name: "id", Value: "camp-1"}, {Name: "keyID", Value: "7"}})
	c.Set("campaign_context", &campaigns.CampaignContext{
		Campaign: &campaigns.Campaign{ID: "camp-1"}, MemberRole: campaigns.RoleOwner, IsMember: true,
	})
	err := h.AllowKeyDevice(c)
	if ae, ok := err.(*apperror.AppError); !ok || ae.Code != http.StatusNotFound {
		t.Fatalf("err = %v, want not found", err)
	}
	if repo.allowCalls != 0 {
		t.Error("allowed a key from another campaign")
	}
}
