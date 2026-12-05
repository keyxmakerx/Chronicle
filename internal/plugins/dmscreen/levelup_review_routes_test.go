package dmscreen

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// echoWithMessages is storyRoutes with an error handler that sends the
// message, as the app's own does for a JSON caller.
func echoWithMessages(r *storyRig) *echo.Echo {
	e := storyRoutes(r)
	e.HTTPErrorHandler = func(c *echo.Context, err error) {
		if ae, ok := err.(*apperror.AppError); ok {
			_ = c.JSON(ae.Code, map[string]string{"message": ae.Message})
			return
		}
		_ = c.NoContent(http.StatusInternalServerError)
	}
	return e
}

func TestLevelUpReviewRoutes(t *testing.T) {
	const allow = "/campaigns/c1/dm-screen/level-ups/lu1/allow"
	const change = "/campaigns/c1/dm-screen/level-ups/lu1/change"
	tests := []struct {
		name         string
		user         string
		method, path string
		body         string
		want         int
	}{
		{"owner allows", "own", http.MethodPost, allow, "", http.StatusNoContent},
		{"co-DM allows", "codm", http.MethodPost, allow, "", http.StatusNoContent},
		{"player refused", "p1", http.MethodPost, allow, "", http.StatusForbidden},
		{"the hero's own player refused", "p1", http.MethodPost, change, `{"note":"x"}`, http.StatusForbidden},
		{"scribe refused", "scr", http.MethodPost, allow, "", http.StatusForbidden},
		{"signed out", "", http.MethodPost, allow, "", http.StatusSeeOther},
		{"another campaign", "own", http.MethodPost, "/campaigns/c2/dm-screen/level-ups/lu1/allow", "", http.StatusNotFound},
		{"unknown level-up", "own", http.MethodPost, "/campaigns/c1/dm-screen/level-ups/nope/allow", "", http.StatusNotFound},
		{"owner changes", "own", http.MethodPost, change, `{"note":"Pick another skill."}`, http.StatusNoContent},
		{"co-DM changes", "codm", http.MethodPost, change, `{"note":"Pick another skill."}`, http.StatusNoContent},
		{"change without a note", "own", http.MethodPost, change, `{"note":""}`, http.StatusUnprocessableEntity},
		{"change with a note too long", "own", http.MethodPost, change, `{"note":"` + strings.Repeat("a", maxReviewNote+1) + `"}`, http.StatusUnprocessableEntity},
		{"change with bad json", "own", http.MethodPost, change, `{`, http.StatusBadRequest},
		{"change with a huge body", "own", http.MethodPost, change, `{"note":"` + strings.Repeat("a", maxReviewBody) + `"}`, http.StatusBadRequest},
		{"change unknown level-up", "own", http.MethodPost, "/campaigns/c1/dm-screen/level-ups/nope/change", `{"note":"x"}`, http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := storyRoutes(newReviewRig().storyRig)
			if got := callAs(e, tt.method, tt.path, tt.user, false, tt.body); got != tt.want {
				t.Errorf("status = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestLevelUpReviewRoutes_AskThePanelToRefresh(t *testing.T) {
	for path, body := range map[string]string{
		"/campaigns/c1/dm-screen/level-ups/lu1/allow":  "",
		"/campaigns/c1/dm-screen/level-ups/lu1/change": `{"note":"Another skill."}`,
	} {
		e := storyRoutes(newReviewRig().storyRig)
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: "chronicle_session", Value: "tok-own"})
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Header().Get("HX-Trigger") != "dms-refresh" || rec.Header().Get("HX-Reswap") != "none" {
			t.Errorf("%s: headers = %v", path, rec.Header())
		}
	}
}

func TestLevelUpReviewRoutes_ConflictsSayWhy(t *testing.T) {
	r := newReviewRig()
	r.dhold.held, r.dhold.heldSide = true, "foundry"
	e := echoWithMessages(r.storyRig)
	req := httptest.NewRequest(http.MethodPost, "/campaigns/c1/dm-screen/level-ups/lu1/allow", nil)
	req.Header.Set("Accept", "application/json")
	req.AddCookie(&http.Cookie{Name: "chronicle_session", Value: "tok-own"})
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "This hero is being levelled in Foundry right now.") {
		t.Errorf("got %d %s", rec.Code, rec.Body.String())
	}
}
