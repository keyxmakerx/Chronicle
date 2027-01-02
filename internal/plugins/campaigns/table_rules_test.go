package campaigns

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
)

// tableRulesService records the rules Game & features stores.
type tableRulesService struct {
	deskStubService
	saved *TableRules
}

func (s *tableRulesService) UpdateTableRules(_ context.Context, _ string, rules TableRules) error {
	s.saved = &rules
	return nil
}

func tableRulesRequest(h *Handler, role Role, riding string, htmx bool) (*httptest.ResponseRecorder, error) {
	e := echo.New()
	form := url.Values{"riding": {riding}}
	req := httptest.NewRequest(http.MethodPost, "/campaigns/c1/extensions/table-rules", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if htmx {
		req.Header.Set("HX-Request", "true")
	}
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetPathValues(echo.PathValues{{Name: "id", Value: "c1"}})
	c.Set(contextKeyCampaign, &CampaignContext{Campaign: &Campaign{ID: "c1", Name: "Therin", Settings: "{}"}, MemberRole: role, IsMember: true})
	auth.SetSession(c, &auth.Session{UserID: "u1"})
	return rec, h.SaveTableRules(c)
}

func TestSaveTableRules(t *testing.T) {
	cases := []struct {
		name     string
		role     Role
		riding   string
		htmx     bool
		refused  bool
		wantSame bool
		has, not []string
	}{
		{"same size redraws the card with the house-rule hint", RoleOwner, "same", true, false, true,
			[]string{`id="table-rules"`, `value="same" selected`, "Changed from the book", "Saved."}, nil},
		{"the book's rule hides the hint", RoleOwner, "book", true, false, false,
			[]string{`value="book" selected`, "Saved."}, []string{"Changed from the book"}},
		{"without HTMX a save goes back to the card", RoleOwner, "same", false, false, true, nil, nil},
		{"an unknown choice is refused", RoleOwner, "huge", true, true, false, nil, nil},
		{"a scribe cannot save", RoleScribe, "same", true, true, false, nil, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &tableRulesService{}
			h := NewHandler(svc)
			told := 0
			h.SetTableRulesChanged(func(id string) {
				if id == "c1" {
					told++
				}
			})
			rec, err := tableRulesRequest(h, tc.role, tc.riding, tc.htmx)
			if want := map[bool]int{true: 0, false: 1}[tc.refused]; told != want {
				t.Fatalf("Foundry told %d times, want %d", told, want)
			}
			if tc.refused {
				if err == nil || svc.saved != nil {
					t.Fatalf("want a refusal and nothing stored, got err=%v saved=%+v", err, svc.saved)
				}
				return
			}
			if err != nil || svc.saved == nil || svc.saved.RideSameSize != tc.wantSame {
				t.Fatalf("err=%v saved=%+v", err, svc.saved)
			}
			if !tc.htmx {
				if rec.Code != http.StatusSeeOther || !strings.HasSuffix(rec.Header().Get("Location"), "/extensions#table-rules") {
					t.Fatalf("code=%d location=%q", rec.Code, rec.Header().Get("Location"))
				}
				return
			}
			body := rec.Body.String()
			for _, w := range tc.has {
				if !strings.Contains(body, w) {
					t.Errorf("card lacks %q:\n%s", w, body)
				}
			}
			for _, w := range tc.not {
				if strings.Contains(body, w) {
					t.Errorf("card has %q", w)
				}
			}
		})
	}
}

func TestTableRulesIsBook(t *testing.T) {
	if !(*TableRules)(nil).IsBook() || !(&TableRules{}).IsBook() || (&TableRules{RideSameSize: true}).IsBook() {
		t.Fatal("IsBook must be true only for nil and the zero rules")
	}
}

func TestAISettings_TableRules(t *testing.T) {
	cases := []struct {
		settings, want string
	}{
		{`{"system_id":"drawsteel"}`, "Riding: a mount must be bigger than its rider (the book's rule)."},
		{`{"system_id":"drawsteel","table_rules":{"ride_same_size":true}}`, "Riding: a mount may be the same size as its rider, or bigger. Changed from the book"},
	}
	for _, tc := range cases {
		s := NewAISettings(fakeAICampaigns{Campaign{Name: "Therin", Settings: tc.settings}}, nil)
		// A player's key reads the rules too: they are what the players play by.
		_, text, err := s.Answer(context.Background(), "c", aiplug.Actor{UserID: "p", Role: 1}, aiplug.Record{})
		if err != nil || !strings.Contains(text, tc.want) {
			t.Errorf("err=%v, answer lacks %q:\n%s", err, tc.want, text)
		}
	}
}
