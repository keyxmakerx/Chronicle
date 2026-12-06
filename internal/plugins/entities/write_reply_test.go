package entities

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/labstack/echo/v5"
)

// replySvc answers the no-op AssignMap, AssignOwner and ClaimEntity paths
// with the stored row, as the real service does.
type replySvc struct{ hiddenPartsSvc }

func (s *replySvc) AssignMap(_ context.Context, _ string, _ *string) (*Entity, error) {
	e := *s.entity
	return &e, nil
}

func (s *replySvc) AssignOwner(_ context.Context, _ string, _ *string) (*Entity, error) {
	e := *s.entity
	return &e, nil
}

func (s *replySvc) ClaimEntity(_ context.Context, _, _ string) (*Entity, error) {
	e := *s.entity
	return &e, nil
}

// TestWriteReplies_ServeTheViewersCopy pins that a write route's answer is
// the page as the caller may read it: a Scribe or a claiming Player never
// gets the Director's secret text or GM-only field values back.
func TestWriteReplies_ServeTheViewersCopy(t *testing.T) {
	const gmValue = "DIRECTOR_ONLY_FIELD_VALUE"
	page := func(owner string) *Entity {
		html := secretHTML
		e := &Entity{ID: "e1", CampaignID: "c1", Name: "Harbor", EntryHTML: &html,
			FieldsData: map[string]any{"gm_notes": gmValue, "title": "Harbormaster"}}
		if owner != "" {
			e.OwnerUserID = &owner
		}
		return e
	}
	et := &EntityType{Fields: []FieldDefinition{{Key: "gm_notes", GMOnly: true}, {Key: "title"}}}
	player := &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "c1"}, MemberRole: campaigns.RolePlayer, IsMember: true}

	cases := []struct {
		name     string
		cc       *campaigns.CampaignContext
		method   string
		body     string
		owner    string
		call     func(h *Handler) func(c *echo.Context) error
		wantGM   bool
		viewEdit EffectivePermission
	}{
		{"scribe assigns a map", scribeCC(false), http.MethodPut, `{"map_id":null}`, "",
			func(h *Handler) func(c *echo.Context) error { return h.requirePageWrite(h.AssignMap) }, false,
			EffectivePermission{CanView: true, CanEdit: true}},
		{"scribe clears the owner", scribeCC(false), http.MethodPut, `{"owner_user_id":null}`, "",
			func(h *Handler) func(c *echo.Context) error { return h.requirePageWrite(h.AssignOwner) }, false,
			EffectivePermission{CanView: true, CanEdit: true}},
		{"player claims their own hero again", player, http.MethodPost, ``, "u1",
			func(h *Handler) func(c *echo.Context) error { return h.ClaimEntity }, false,
			EffectivePermission{CanView: true}},
		{"co-DM assigns a map and gets the stored page", scribeCC(true), http.MethodPut, `{"map_id":null}`, "",
			func(h *Handler) func(c *echo.Context) error { return h.requirePageWrite(h.AssignMap) }, true,
			EffectivePermission{CanView: true, CanEdit: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &replySvc{hiddenPartsSvc{entity: page(tc.owner), access: tc.viewEdit, et: et}}
			h := &Handler{service: svc}
			c, rec := hiddenPartsCtx(tc.cc, tc.method, tc.body)
			if err := tc.call(h)(c); err != nil {
				t.Fatal(err)
			}
			if rec.Code != http.StatusOK {
				t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
			}
			body := rec.Body.String()
			if !strings.Contains(body, "Harbormaster") {
				t.Errorf("visible field missing from the answer: %s", body)
			}
			if got := strings.Contains(body, gmValue); got != tc.wantGM {
				t.Errorf("GM-only value in answer = %v, want %v: %s", got, tc.wantGM, body)
			}
			if got := strings.Contains(body, "The mayor smuggles"); got != tc.wantGM {
				t.Errorf("secret text in answer = %v, want %v: %s", got, tc.wantGM, body)
			}
		})
	}
}
