package entity_notes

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

type twoNotes struct{ Service }

func (twoNotes) note(id, author string) Note {
	return Note{ID: id, CampaignID: "camp-1", EntityID: "e1", AuthorUserID: author, Title: "note by " + author}
}
func (s twoNotes) List(context.Context, string, ViewerContext) ([]Note, error) {
	return []Note{s.note("mine", "u1"), s.note("theirs", "u2")}, nil
}
func (s twoNotes) Get(_ context.Context, id string, _ ViewerContext) (*Note, error) {
	n := s.note(id, map[string]string{"mine": "u1", "theirs": "u2"}[id])
	return &n, nil
}

// On a page that shows its notes only to the Director's team, everyone else
// gets just the notes they wrote.
func TestKeptNotes(t *testing.T) {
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
	} {
		for _, kept := range []bool{true, false} {
			h := NewHandler(twoNotes{})
			h.SetEntityGate(mapGate{campaignOf: map[string]string{"e1": "camp-1"}, canView: map[string]bool{"e1": true}, kept: map[string]bool{"e1": kept}})
			ask := func(call func(*echo.Context) error, note string) (string, int) {
				rec := httptest.NewRecorder()
				c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/", nil), rec)
				c.SetPathValues(echo.PathValues{{Name: "id", Value: "camp-1"}, {Name: "eid", Value: "e1"}, {Name: "nid", Value: note}})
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
			body, _ := ask(h.List, "")
			if !strings.Contains(body, "note by u1") || strings.Contains(body, "note by u2") != sees {
				t.Errorf("%s, kept %v: list %s", r.name, kept, body)
			}
			if _, code := ask(h.Get, "mine"); code != http.StatusOK {
				t.Errorf("%s, kept %v: own note %d", r.name, kept, code)
			}
			if _, code := ask(h.Get, "theirs"); (code == http.StatusOK) != sees {
				t.Errorf("%s, kept %v: another's note %d", r.name, kept, code)
			}
		}
	}
}
