package tags

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// A tag marked Director-only is the Director's to rename, show or delete: a
// writer who is not served it must not be able to expose its name by
// changing it, and must not learn it exists.

type dmOnlyTagService struct {
	TagService
	stored  Tag
	updates []UpdateTagInput
	deleted bool
}

func (s *dmOnlyTagService) GetByID(context.Context, int) (*Tag, error) {
	t := s.stored
	return &t, nil
}

func (s *dmOnlyTagService) Update(_ context.Context, id int, in UpdateTagInput) (*Tag, error) {
	s.updates = append(s.updates, in)
	return &Tag{ID: id, CampaignID: "camp-1", Name: in.Name}, nil
}

func (s *dmOnlyTagService) Delete(context.Context, int) error {
	s.deleted = true
	return nil
}

func TestWebTagWrites_DirectorOnlyTags(t *testing.T) {
	scribe := &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "camp-1"}, MemberRole: campaigns.RoleScribe, IsMember: true}
	coDM := &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "camp-1"}, MemberRole: campaigns.RoleScribe, IsDmGranted: true, IsMember: true}
	owner := &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "camp-1"}, MemberRole: campaigns.RoleOwner, IsMember: true}

	cases := []struct {
		name   string
		cc     *campaigns.CampaignContext
		hidden bool // the stored tag is Director-only
		op     string
		body   string
		want   int
	}{
		{"scribe un-hides a Director-only tag", scribe, true, "update", `{"dmOnly":false}`, http.StatusNotFound},
		{"scribe renames a Director-only tag", scribe, true, "update", `{"name":"Revealed"}`, http.StatusNotFound},
		{"scribe deletes a Director-only tag", scribe, true, "delete", ``, http.StatusNotFound},
		{"scribe renames a public tag", scribe, false, "update", `{"name":"Inn"}`, http.StatusOK},
		{"scribe deletes a public tag", scribe, false, "delete", ``, http.StatusOK},
		{"co-DM un-hides a Director-only tag", coDM, true, "update", `{"dmOnly":false}`, http.StatusOK},
		{"co-DM deletes a Director-only tag", coDM, true, "delete", ``, http.StatusOK},
		{"owner renames a Director-only tag", owner, true, "update", `{"name":"Renamed"}`, http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &dmOnlyTagService{stored: Tag{ID: 1, CampaignID: "camp-1", Name: "Secret", DmOnly: tc.hidden}}
			h := NewHandler(svc)
			e := echo.New()
			method := http.MethodPut
			if tc.op == "delete" {
				method = http.MethodDelete
			}
			req := httptest.NewRequest(method, "/campaigns/camp-1/tags/1", strings.NewReader(tc.body))
			req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
			rec := httptest.NewRecorder()
			c := e.NewContext(req, rec)
			c.SetPathValues(echo.PathValues{{Name: "id", Value: "camp-1"}, {Name: "tagId", Value: "1"}})
			c.Set("campaign_context", tc.cc)

			var err error
			if tc.op == "delete" {
				err = h.DeleteTag(c)
			} else {
				err = h.UpdateTag(c)
			}
			got := rec.Code
			if err != nil {
				got = apperror.SafeCode(err)
			}
			if got != tc.want {
				t.Fatalf("status = %d (err %v), want %d", got, err, tc.want)
			}
			if tc.want != http.StatusOK && (len(svc.updates) > 0 || svc.deleted) {
				t.Fatal("refused request still wrote")
			}
		})
	}
}

func (s *dmOnlyTagService) Create(_ context.Context, campaignID, name, _ string, dmOnly bool) (*Tag, error) {
	s.stored = Tag{ID: 2, CampaignID: campaignID, Name: name, DmOnly: dmOnly}
	return &s.stored, nil
}

// A tag asked for as hidden is made hidden or refused, never made public.
func TestCreateTag_Hidden(t *testing.T) {
	for _, tt := range []struct {
		name    string
		granted bool
		want    int
	}{{"scribe", false, http.StatusForbidden}, {"co-DM", true, http.StatusCreated}} {
		svc := &dmOnlyTagService{}
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"Traitor","color":"#112233","dmOnly":true}`))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := echo.New().NewContext(req, rec)
		c.Set("campaign_context", &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "camp-1"}, MemberRole: campaigns.RoleScribe, IsDmGranted: tt.granted, IsMember: true})
		got := 0
		if err := NewHandler(svc).CreateTag(c); err != nil {
			got = apperror.SafeCode(err)
		} else {
			got = rec.Code
		}
		if got != tt.want || svc.stored.DmOnly != tt.granted {
			t.Errorf("%s: status %d, stored %+v; want %d", tt.name, got, svc.stored, tt.want)
		}
	}
}
