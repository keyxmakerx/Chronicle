package syncapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

type dmScreenRoleCampaigns struct {
	campaigns.CampaignService
	role campaigns.Role
}

func (s *dmScreenRoleCampaigns) GetMember(_ context.Context, campaignID, userID string) (*campaigns.CampaignMember, error) {
	return &campaigns.CampaignMember{CampaignID: campaignID, UserID: userID, Role: s.role}, nil
}

type fakeDMScreen struct {
	gotUser, gotCampaign, gotEntity string
	gotRole                         int
	gotOpen                         *bool
	gotRespite                      *DMScreenRespite
	gotUndo                         []DMScreenRespiteUndo
	gotHand                         string
}

func (f *fakeDMScreen) Respite(_ context.Context, campaignID, userID string, role int) (any, error) {
	f.gotCampaign, f.gotUser, f.gotRole = campaignID, userID, role
	return map[string]any{"heroes": []any{}}, nil
}

func (f *fakeDMScreen) TakeRespite(_ context.Context, campaignID, userID string, role int, in DMScreenRespite) (any, error) {
	f.gotCampaign, f.gotUser, f.gotRole, f.gotRespite = campaignID, userID, role, &in
	return map[string]any{"rested": []string{"Tyne"}}, nil
}

func (f *fakeDMScreen) UndoRespite(_ context.Context, campaignID, userID string, role int, undo []DMScreenRespiteUndo) (any, error) {
	f.gotCampaign, f.gotUser, f.gotRole, f.gotUndo = campaignID, userID, role, undo
	return map[string]any{"restored": []string{"Tyne"}}, nil
}

func (f *fakeDMScreen) Hands(_ context.Context, campaignID, userID string, role int) (any, error) {
	f.gotCampaign, f.gotUser, f.gotRole = campaignID, userID, role
	return map[string]any{"hands": []any{}}, nil
}

func (f *fakeDMScreen) SetHand(_ context.Context, campaignID, userID string, role int, playerID string, up, goAhead bool) error {
	f.gotCampaign, f.gotUser, f.gotRole = campaignID, userID, role
	f.gotHand = fmt.Sprintf("%s up=%v go=%v", playerID, up, goAhead)
	return nil
}

func (f *fakeDMScreen) Screen(_ context.Context, campaignID, userID string, role int) (any, error) {
	f.gotCampaign, f.gotUser, f.gotRole = campaignID, userID, role
	return map[string]any{"campaign_id": campaignID}, nil
}

func (f *fakeDMScreen) Reveal(_ context.Context, entityID, campaignID, userID string, role int) (string, error) {
	f.gotEntity, f.gotCampaign, f.gotUser, f.gotRole = entityID, campaignID, userID, role
	return "Zaltar", nil
}

func (f *fakeDMScreen) SetDowntime(_ context.Context, campaignID, userID string, role int, open bool) (any, error) {
	f.gotCampaign, f.gotUser, f.gotRole, f.gotOpen = campaignID, userID, role, &open
	return map[string]any{"open": open, "applied": 0, "failed": 0}, nil
}

func dmScreenContext(method, body string, keyID int, params ...string) (*echo.Context, *httptest.ResponseRecorder) {
	e := echo.New()
	req := httptest.NewRequest(method, "/api/v1/campaigns/camp-1/dm-screen", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	names, values := []string{"id"}, []string{"camp-1"}
	for i := 0; i+1 < len(params); i += 2 {
		names, values = append(names, params[i]), append(values, params[i+1])
	}
	c.SetPathValues(pathValuesOf(names, values))
	c.Set(apiKeyContextKey, &APIKey{ID: keyID, CampaignID: "camp-1", UserID: "user-1", IsActive: true})
	return c, rec
}

func dmStatusOf(t *testing.T, err error) int {
	t.Helper()
	var ae *apperror.AppError
	if !errors.As(err, &ae) {
		t.Fatalf("expected an AppError, got %v", err)
	}
	return ae.Code
}

func TestDMScreenAPI_NotWiredIs404(t *testing.T) {
	h := NewAPIHandler(nil, nil, &dmScreenRoleCampaigns{role: campaigns.RoleOwner}, nil)
	c, _ := dmScreenContext(http.MethodGet, "", synthKeySessionID)
	if got := dmStatusOf(t, h.GetDMScreen(c)); got != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", got)
	}
}

// The provider decides access, so the handler must hand it the caller's real
// role: the live membership for a browser session, Owner for a Bearer key.
func TestDMScreenAPI_PassesCallerRole(t *testing.T) {
	cases := []struct {
		name   string
		keyID  int
		member campaigns.Role
		want   int
	}{
		{"session scribe", synthKeySessionID, campaigns.RoleScribe, 2},
		{"session player", synthKeySessionID, campaigns.RolePlayer, 1},
		{"bearer key", 42, campaigns.RoleOwner, 3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeDMScreen{}
			h := NewAPIHandler(nil, nil, &dmScreenRoleCampaigns{role: tc.member}, nil)
			h.SetDMScreen(f)
			c, rec := dmScreenContext(http.MethodGet, "", tc.keyID)
			if err := h.GetDMScreen(c); err != nil {
				t.Fatal(err)
			}
			if rec.Code != http.StatusOK || f.gotRole != tc.want || f.gotUser != "user-1" || f.gotCampaign != "camp-1" {
				t.Fatalf("code %d role %d user %q campaign %q", rec.Code, f.gotRole, f.gotUser, f.gotCampaign)
			}
		})
	}
}

func TestDMScreenAPI_Reveal(t *testing.T) {
	f := &fakeDMScreen{}
	h := NewAPIHandler(nil, nil, &dmScreenRoleCampaigns{role: campaigns.RoleScribe}, nil)
	h.SetDMScreen(f)
	c, rec := dmScreenContext(http.MethodPost, "", synthKeySessionID, "entityID", "ent-9")
	if err := h.RevealDMScreenCharacter(c); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if f.gotEntity != "ent-9" || got["name"] != "Zaltar" || got["revealed"] != true || got["id"] != "ent-9" {
		t.Fatalf("entity %q, body %v", f.gotEntity, got)
	}
}

func TestDMScreenAPI_Downtime(t *testing.T) {
	cases := []struct {
		name       string
		body       string
		wantStatus int
		wantOpen   *bool
	}{
		{"open", `{"open":true}`, http.StatusOK, ptrBool(true)},
		{"close", `{"open":false}`, http.StatusOK, ptrBool(false)},
		{"missing field is refused, not read as close", `{}`, http.StatusBadRequest, nil},
		{"not json", `open`, http.StatusBadRequest, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeDMScreen{}
			h := NewAPIHandler(nil, nil, &dmScreenRoleCampaigns{role: campaigns.RoleOwner}, nil)
			h.SetDMScreen(f)
			c, rec := dmScreenContext(http.MethodPost, tc.body, synthKeySessionID)
			err := h.SetDMScreenDowntime(c)
			if tc.wantStatus != http.StatusOK {
				if got := dmStatusOf(t, err); got != tc.wantStatus {
					t.Fatalf("status = %d, want %d", got, tc.wantStatus)
				}
				if f.gotOpen != nil {
					t.Fatal("provider must not be called on a bad body")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if rec.Code != http.StatusOK || f.gotOpen == nil || *f.gotOpen != *tc.wantOpen {
				t.Fatalf("code %d open %v", rec.Code, f.gotOpen)
			}
		})
	}
}

func ptrBool(b bool) *bool { return &b }

// The three respite routes hand the provider the caller's own role, so it can
// refuse a player or scribe, and never call it on a body they can't read.
func TestDMScreenAPI_Respite(t *testing.T) {
	newH := func(role campaigns.Role) (*APIHandler, *fakeDMScreen) {
		f := &fakeDMScreen{}
		h := NewAPIHandler(nil, nil, &dmScreenRoleCampaigns{role: role}, nil)
		h.SetDMScreen(f)
		return h, f
	}

	h, f := newH(campaigns.RolePlayer)
	c, _ := dmScreenContext(http.MethodGet, "", synthKeySessionID)
	if err := h.GetDMScreenRespite(c); err != nil || f.gotRole != 1 || f.gotCampaign != "camp-1" || f.gotUser != "user-1" {
		t.Fatalf("preview: err %v role %d campaign %q user %q", err, f.gotRole, f.gotCampaign, f.gotUser)
	}

	h, f = newH(campaigns.RoleOwner)
	c, _ = dmScreenContext(http.MethodPost, `{"leave":["h1"],"moveDate":true}`, 42)
	if err := h.TakeDMScreenRespite(c); err != nil {
		t.Fatal(err)
	}
	if f.gotRole != 3 || f.gotRespite == nil || !f.gotRespite.MoveDate || len(f.gotRespite.Leave) != 1 || f.gotRespite.Leave[0] != "h1" {
		t.Fatalf("take: role %d input %+v", f.gotRole, f.gotRespite)
	}

	c, _ = dmScreenContext(http.MethodPost, `{"undo":[{"hero":"h1","before":{"xp":1},"after":{"xp":4}}]}`, 42)
	if err := h.UndoDMScreenRespite(c); err != nil {
		t.Fatal(err)
	}
	if len(f.gotUndo) != 1 || f.gotUndo[0].Hero != "h1" || f.gotUndo[0].Before["xp"] != 1 || f.gotUndo[0].After["xp"] != 4 {
		t.Fatalf("undo: %+v", f.gotUndo)
	}

	h, f = newH(campaigns.RoleOwner)
	c, _ = dmScreenContext(http.MethodPost, `nope`, 42)
	if got := dmStatusOf(t, h.TakeDMScreenRespite(c)); got != http.StatusBadRequest || f.gotRespite != nil {
		t.Fatalf("bad take body: status %d, provider called %v", got, f.gotRespite != nil)
	}
	c, _ = dmScreenContext(http.MethodPost, `nope`, 42)
	if got := dmStatusOf(t, h.UndoDMScreenRespite(c)); got != http.StatusBadRequest || f.gotUndo != nil {
		t.Fatalf("bad undo body: status %d", got)
	}
}

func TestDMScreenAPI_Hands(t *testing.T) {
	cases := []struct {
		name, body string
		wantStatus int
		wantHand   string
	}{
		{"up", `{"up":true}`, http.StatusNoContent, "p-1 up=true go=false"},
		{"answered", `{"up":false,"go":true}`, http.StatusNoContent, "p-1 up=false go=true"},
		{"a missing field is refused, not read as lowered", `{}`, http.StatusBadRequest, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeDMScreen{}
			h := NewAPIHandler(nil, nil, &dmScreenRoleCampaigns{role: campaigns.RoleOwner}, nil)
			h.SetDMScreen(f)
			c, rec := dmScreenContext(http.MethodPut, tc.body, synthKeySessionID, "userID", "p-1")
			err := h.SetDMScreenHand(c)
			if tc.wantStatus == http.StatusNoContent {
				if err != nil || rec.Code != tc.wantStatus || f.gotRole != 3 {
					t.Fatalf("err %v code %d role %d", err, rec.Code, f.gotRole)
				}
			} else if got := dmStatusOf(t, err); got != tc.wantStatus {
				t.Fatalf("status = %d, want %d", got, tc.wantStatus)
			}
			if f.gotHand != tc.wantHand {
				t.Fatalf("hand %q, want %q", f.gotHand, tc.wantHand)
			}
		})
	}
}
