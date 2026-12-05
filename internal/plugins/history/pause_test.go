package history

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
)

func gateServer(p *Pause) *echo.Echo {
	e := echo.New()
	e.Use(p.Gate())
	ok := func(c *echo.Context) error { return c.String(http.StatusOK, "through") }
	e.GET("/*", ok)
	e.POST("/*", ok)
	return e
}

// While one campaign is closed, its pages get the curtain, htmx is told to
// reload (except from the History page), the API and Foundry get a JSON 503
// they can wait out, and the History page and its progress check still work.
// Other campaigns and the rest of the site carry on.
func TestPauseGate(t *testing.T) {
	p := NewPause()
	e := gateServer(p)
	if !p.Begin("c1") || p.Begin("c1") {
		t.Fatal("Begin should close once and refuse a second close")
	}
	cases := []struct {
		name, method, path string
		hdr                map[string]string
		code               int
		body, refresh      string
	}{
		{"a page gets the curtain", "GET", "/campaigns/c1/entities/e1", nil, 503, "going back in time", ""},
		{"htmx is told to reload", "GET", "/campaigns/c1/entities/e1/fragment", map[string]string{"HX-Request": "true", "HX-Current-URL": "http://x/campaigns/c1/entities/e1"}, 503, "", "true"},
		{"htmx from the History page is not", "GET", "/campaigns/c1/notifications", map[string]string{"HX-Request": "true", "HX-Current-URL": "http://x/campaigns/c1/history?point=a"}, 503, "", ""},
		{"the API gets JSON", "GET", "/api/v1/campaigns/c1/entities", nil, 503, PausedCode, ""},
		{"a socket gets JSON", "GET", "/ws?campaign=c1", nil, 503, PausedCode, ""},
		{"notes app", "POST", "/api/notes-app/campaigns/c1/notes", nil, 503, PausedCode, ""},
		{"the History page passes", "GET", "/campaigns/c1/history", nil, 200, "through", ""},
		{"its progress check passes", "GET", "/campaigns/c1/history/status", nil, 200, "through", ""},
		{"a write on the History page does not", "POST", "/campaigns/c1/history/save-points", nil, 503, "", ""},
		{"an id in capitals is still closed", "POST", "/campaigns/C1/entities/e1", nil, 503, "", ""},
		{"another campaign carries on", "GET", "/campaigns/c2/entities/e1", nil, 200, "through", ""},
		{"the rest of the site carries on", "GET", "/account", nil, 200, "through", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, nil)
			for k, v := range tc.hdr {
				req.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			if rec.Code != tc.code {
				t.Fatalf("code %d, want %d (%s)", rec.Code, tc.code, rec.Body.String())
			}
			if tc.body != "" && !strings.Contains(rec.Body.String(), tc.body) {
				t.Errorf("body %q lacks %q", rec.Body.String(), tc.body)
			}
			if got := rec.Header().Get("HX-Refresh"); got != tc.refresh {
				t.Errorf("HX-Refresh %q, want %q", got, tc.refresh)
			}
			if tc.code == 503 && rec.Header().Get("Retry-After") == "" {
				t.Error("a refusal should say when to retry")
			}
		})
	}
	p.End("c1")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest("GET", "/campaigns/c1/entities/e1", nil))
	if rec.Code != 200 {
		t.Errorf("after End the campaign should open again, got %d", rec.Code)
	}
}

// The curtain names neither the campaign nor anything in it: the gate runs
// before sign-in, so anyone could be asking.
func TestCurtainNamesNothing(t *testing.T) {
	for _, bad := range []string{"{{", "campaign_id", "<script"} {
		if strings.Contains(curtainHTML, bad) {
			t.Errorf("curtain contains %q", bad)
		}
	}
	if !strings.Contains(curtainHTML, `http-equiv="refresh"`) {
		t.Error("the curtain must look again by itself")
	}
}

// WaitIdle waits for a request that slipped in before the close.
func TestPauseWaitIdle(t *testing.T) {
	p := NewPause()
	release := make(chan struct{})
	entered := make(chan struct{})
	e := echo.New()
	e.Use(p.Gate())
	e.GET("/*", func(c *echo.Context) error {
		close(entered)
		<-release
		return c.NoContent(http.StatusOK)
	})
	go e.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/campaigns/c1/entities/e1", nil))
	<-entered
	p.Begin("c1")
	if p.WaitIdle(context.Background(), "c1", 120*time.Millisecond) {
		t.Fatal("a request is still running; WaitIdle should time out")
	}
	close(release)
	if !p.WaitIdle(context.Background(), "c1", 2*time.Second) {
		t.Fatal("once the request ends WaitIdle should return true")
	}
}
