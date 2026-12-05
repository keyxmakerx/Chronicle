package rolltables

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

func ctxFor(role campaigns.Role, dmGrant bool) *campaigns.CampaignContext {
	return &campaigns.CampaignContext{
		Campaign:    &campaigns.Campaign{ID: "camp-1"},
		MemberRole:  role,
		IsMember:    true,
		IsDmGranted: dmGrant,
	}
}

func call(h *Handler, method string, cc *campaigns.CampaignContext, body string) (*httptest.ResponseRecorder, error) {
	e := echo.New()
	req := httptest.NewRequest(method, "/campaigns/camp-1/roll-tables", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetPathValues(echo.PathValues{{Name: "id", Value: "camp-1"}})
	if cc != nil {
		c.Set("campaign_context", cc)
	}
	if method == http.MethodPut {
		return rec, h.Put(c)
	}
	return rec, h.Get(c)
}

const sampleBody = `{"tables":[{"id":"loot","name":"Loot","entries":[{"name":"Gold","brief":"A purse","weight":3}]}]}`

// Reads are open to scribes and the DM team; writes are DM-team only, and a
// refused PUT stores nothing.
func TestHandler_Gating(t *testing.T) {
	tests := []struct {
		name    string
		cc      *campaigns.CampaignContext
		wantGet int
		wantPut int
	}{
		{"player", ctxFor(campaigns.RolePlayer, false), http.StatusForbidden, http.StatusForbidden},
		{"scribe without dm access", ctxFor(campaigns.RoleScribe, false), http.StatusOK, http.StatusForbidden},
		{"no campaign context", nil, http.StatusInternalServerError, http.StatusInternalServerError},
		{"player with dm access", ctxFor(campaigns.RolePlayer, true), http.StatusOK, http.StatusOK},
		{"owner", ctxFor(campaigns.RoleOwner, false), http.StatusOK, http.StatusOK},
	}
	for _, tt := range tests {
		for method, want := range map[string]int{http.MethodGet: tt.wantGet, http.MethodPut: tt.wantPut} {
			t.Run(tt.name+" "+method, func(t *testing.T) {
				repo := newFakeRepo()
				h := NewHandler(NewService(repo))
				rec, err := call(h, method, tt.cc, sampleBody)
				got := rec.Code
				if err != nil {
					got = errCode(err)
				}
				if got != want {
					t.Fatalf("status = %d (err %v), want %d", got, err, want)
				}
				if method == http.MethodPut && want != http.StatusOK && repo.puts != 0 {
					t.Errorf("a refused request wrote")
				}
			})
		}
	}
}

func TestHandler_HappyPath(t *testing.T) {
	h := NewHandler(NewService(newFakeRepo()))
	owner := ctxFor(campaigns.RoleOwner, false)

	rec, err := call(h, http.MethodGet, owner, "")
	if err != nil || rec.Code != http.StatusOK {
		t.Fatalf("empty get: %d %v", rec.Code, err)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"tables":[]}` {
		t.Errorf("empty get body = %s", got)
	}

	rec, err = call(h, http.MethodPut, owner, sampleBody)
	if err != nil || rec.Code != http.StatusOK {
		t.Fatalf("put: %d %v", rec.Code, err)
	}
	want := `{"tables":[{"id":"loot","name":"Loot","entries":[{"name":"Gold","brief":"A purse","weight":3}]}]}`
	if got := strings.TrimSpace(rec.Body.String()); got != want {
		t.Errorf("put body = %s", got)
	}

	rec, _ = call(h, http.MethodGet, owner, "")
	if got := strings.TrimSpace(rec.Body.String()); got != want {
		t.Errorf("get after put = %s", got)
	}
}

func TestHandler_PutInvalidBody(t *testing.T) {
	h := NewHandler(NewService(newFakeRepo()))
	_, err := call(h, http.MethodPut, ctxFor(campaigns.RoleOwner, false), `{"tables":[{"id":"BAD","name":"x","entries":[{"name":"a"}]}]}`)
	if errCode(err) != http.StatusUnprocessableEntity {
		t.Fatalf("code = %d (err %v), want 422", errCode(err), err)
	}
}

// The Rolling tables page is the DM team's: players and scribes are refused,
// and a request with no campaign context fails rather than draws.
func TestHandler_ManageGating(t *testing.T) {
	tests := []struct {
		name string
		cc   *campaigns.CampaignContext
		want int
	}{
		{"player", ctxFor(campaigns.RolePlayer, false), http.StatusForbidden},
		{"scribe without dm access", ctxFor(campaigns.RoleScribe, false), http.StatusForbidden},
		{"no campaign context", nil, http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			req := httptest.NewRequest(http.MethodGet, "/campaigns/camp-1/roll-tables/manage", nil)
			rec := httptest.NewRecorder()
			c := e.NewContext(req, rec)
			if tt.cc != nil {
				c.Set("campaign_context", tt.cc)
			}
			err := NewHandler(NewService(newFakeRepo())).Manage(c)
			if errCode(err) != tt.want {
				t.Fatalf("code = %d (err %v), want %d", errCode(err), err, tt.want)
			}
			if rec.Body.Len() != 0 {
				t.Errorf("a refused request drew something")
			}
		})
	}
}

// A Scribe's read leaves out Director-only tables; the DM team reads them all.
func TestHandler_GetHidesDMOnlyTablesBelowDirector(t *testing.T) {
	body := `{"tables":[` +
		`{"id":"loot","name":"Loot","entries":[{"name":"Gold","weight":1}]},` +
		`{"id":"twists","name":"Twists","visibility":"dm_only","entries":[{"name":"Betrayal","weight":1}]}]}`
	tests := []struct {
		name string
		cc   *campaigns.CampaignContext
		want []string
	}{
		{"scribe", ctxFor(campaigns.RoleScribe, false), []string{"loot"}},
		{"scribe with dm access", ctxFor(campaigns.RoleScribe, true), []string{"loot", "twists"}},
		{"owner", ctxFor(campaigns.RoleOwner, false), []string{"loot", "twists"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := NewHandler(NewService(newFakeRepo()))
			if _, err := call(h, http.MethodPut, ctxFor(campaigns.RoleOwner, false), body); err != nil {
				t.Fatal(err)
			}
			rec, err := call(h, http.MethodGet, tt.cc, "")
			if err != nil {
				t.Fatal(err)
			}
			var doc Document
			if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, tb := range doc.Tables {
				got = append(got, tb.ID)
			}
			if strings.Join(got, ",") != strings.Join(tt.want, ",") {
				t.Errorf("tables = %v, want %v", got, tt.want)
			}
		})
	}
}
