package posts

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// keptPosts is one public post, and counts what is written.
type keptPosts struct {
	PostService
	writes int
}

func (s *keptPosts) post() Post {
	return Post{ID: "p1", CampaignID: "camp-1", EntityID: "e1", Name: "KEPTPOST"}
}
func (s *keptPosts) ListByEntity(context.Context, string, string, bool) ([]Post, error) {
	return []Post{s.post()}, nil
}
func (s *keptPosts) GetByID(context.Context, string) (*Post, error) { p := s.post(); return &p, nil }
func (s *keptPosts) Create(context.Context, string, string, string, string, CreatePostRequest) (*Post, error) {
	s.writes++
	p := s.post()
	return &p, nil
}
func (s *keptPosts) Update(context.Context, string, UpdatePostRequest) (*Post, error) {
	s.writes++
	p := s.post()
	return &p, nil
}
func (s *keptPosts) Delete(context.Context, string) error { s.writes++; return nil }
func (s *keptPosts) Reorder(context.Context, string, string, []string) error {
	s.writes++
	return nil
}

// Posts a page shows only to the Director's team are neither sent to, nor
// changed by, anyone below it.
func TestKeptPosts(t *testing.T) {
	for _, r := range []struct {
		name    string
		role    campaigns.Role
		granted bool
		sees    bool
	}{
		{"owner", campaigns.RoleOwner, false, true},
		{"co-DM", campaigns.RolePlayer, true, true},
		{"scribe", campaigns.RoleScribe, false, false},
		{"player", campaigns.RolePlayer, false, false},
		{"visitor", campaigns.RoleNone, false, false},
	} {
		for _, kept := range []bool{true, false} {
			svc := &keptPosts{}
			h := NewHandler(svc)
			h.SetEntityGate(fakeEntityGate{campaignOf: map[string]string{"e1": "camp-1"}, canView: map[string]bool{"e1": true}, kept: map[string]bool{"e1": kept}})
			ask := func(call func(*echo.Context) error, body string) (string, int) {
				rec := httptest.NewRecorder()
				c := echo.New().NewContext(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)), rec)
				c.SetPathValues(echo.PathValues{{Name: "id", Value: "camp-1"}, {Name: "eid", Value: "e1"}, {Name: "pid", Value: "p1"}})
				c.Set("campaign_context", &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "camp-1"}, MemberRole: r.role, IsDmGranted: r.granted})
				auth.SetSession(c, &auth.Session{UserID: "u1"})
				if err := call(c); err != nil {
					var ae *apperror.AppError
					if !errors.As(err, &ae) {
						t.Fatal(err)
					}
					return "", ae.Code
				}
				return rec.Body.String(), rec.Code
			}
			sees := r.sees || !kept
			if body, code := ask(h.ListPosts, ""); code != http.StatusOK || strings.Contains(body, "KEPTPOST") != sees {
				t.Errorf("%s, kept %v: list %d %s", r.name, kept, code, body)
			}
			want := http.StatusOK
			if !sees {
				want = http.StatusNotFound
			}
			if _, code := ask(h.GetPostText, ""); code != want {
				t.Errorf("%s, kept %v: one post %d, want %d", r.name, kept, code, want)
			}
			for name, call := range map[string]func(*echo.Context) error{"create": h.CreatePost, "update": h.UpdatePost, "delete": h.DeletePost, "reorder": h.ReorderPosts} {
				before := svc.writes
				_, code := ask(call, `{"name":"x"}`)
				if sees && code == http.StatusForbidden && r.role >= campaigns.RoleScribe {
					t.Errorf("%s, kept %v: %s refused", r.name, kept, name)
				}
				if !sees && (code != http.StatusForbidden || svc.writes != before) {
					t.Errorf("%s, kept %v: %s answered %d after %d writes, want refused", r.name, kept, name, code, svc.writes-before)
				}
			}
		}
	}
}
