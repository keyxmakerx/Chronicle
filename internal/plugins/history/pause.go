package history

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/labstack/echo/v5"
)

// RetryAfterSeconds is what a refused client is told to wait while its
// campaign goes back.
const RetryAfterSeconds = "15"

// PausedCode is the error code an API caller reads to tell a campaign going
// back from any other refusal (the Foundry module waits instead of failing).
const PausedCode = "campaign_rewinding"

// campaignInPath finds the campaign a request is for, in every address shape
// that reads or changes a campaign: pages, the API, the notes app, the AI
// connection and the bestiary's copy-into-campaign routes.
var campaignInPath = []*regexp.Regexp{
	regexp.MustCompile(`^/campaigns/([^/?#]+)`),
	regexp.MustCompile(`^/api/v1/campaigns/([^/?#]+)`),
	regexp.MustCompile(`^/api/notes-app/campaigns/([^/?#]+)`),
	regexp.MustCompile(`^/api/ai/campaigns/([^/?#]+)`),
	regexp.MustCompile(`^/bestiary/[^/]+/(?:fork|import)/([^/?#]+)`),
}

// historyPath is what the gate lets through while a campaign is closed: the
// History page and its progress check, which the Director watches while
// going back runs. Both only read, and the handlers still check who asks.
var historyPath = regexp.MustCompile(`^/campaigns/[^/]+/history(/status)?$`)

// Pause closes one campaign at a time while it goes back. Requests for any
// other campaign, and for the rest of the site, carry on.
//
// The state lives in this process only. Going back is one database
// transaction, so if Chronicle stops halfway nothing has changed and there is
// nothing to keep closed after a restart.
type Pause struct {
	mu       sync.Mutex
	paused   map[string]bool
	inFlight map[string]int
}

// NewPause returns a gate with every campaign open.
func NewPause() *Pause {
	return &Pause{paused: map[string]bool{}, inFlight: map[string]int{}}
}

// Begin closes a campaign. It returns false if it was already closed, so two
// presses of Go back never run twice.
func (p *Pause) Begin(campaignID string) bool {
	campaignID = strings.ToLower(campaignID)
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.paused[campaignID] {
		return false
	}
	p.paused[campaignID] = true
	return true
}

// End opens a campaign again.
func (p *Pause) End(campaignID string) {
	campaignID = strings.ToLower(campaignID)
	p.mu.Lock()
	delete(p.paused, campaignID)
	p.mu.Unlock()
}

// Paused reports whether a campaign is closed.
func (p *Pause) Paused(campaignID string) bool {
	if p == nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.paused[strings.ToLower(campaignID)]
}

// WaitIdle waits until no request for the campaign is still running, or until
// max has passed. A request that slipped in just before the close finishes
// before anything is put back, so its write is not lost halfway.
func (p *Pause) WaitIdle(ctx context.Context, campaignID string, max time.Duration) bool {
	campaignID = strings.ToLower(campaignID)
	deadline := time.Now().Add(max)
	for {
		p.mu.Lock()
		n := p.inFlight[campaignID]
		p.mu.Unlock()
		if n == 0 {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// campaignOf returns the campaign a request is for, or "". Ids are matched
// without regard to case, as the database matches them, so an id typed in
// capitals is still closed.
func campaignOf(r *http.Request) string {
	path := r.URL.Path
	if path == "/ws" {
		return strings.ToLower(r.URL.Query().Get("campaign"))
	}
	for _, re := range campaignInPath {
		if m := re.FindStringSubmatch(path); m != nil {
			return strings.ToLower(m[1])
		}
	}
	return ""
}

// Gate is the global middleware. While a campaign is closed every request for
// it is refused, except the History page and its progress check:
//   - a page gets the curtain, which looks again by itself every few seconds;
//   - an htmx request is told to reload, so the page turns into the curtain
//     (unless it came from the History page);
//   - the API gets a 503 with PausedCode and Retry-After.
//
// The curtain names neither the campaign nor the save point: the gate runs
// before sign-in is checked, so anyone could be asking.
func (p *Pause) Gate() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if p == nil {
				return next(c)
			}
			r := c.Request()
			id := campaignOf(r)
			if id == "" {
				return next(c)
			}
			p.mu.Lock()
			closed := p.paused[id]
			if !closed {
				p.inFlight[id]++
			}
			p.mu.Unlock()
			if !closed {
				defer func() {
					p.mu.Lock()
					if p.inFlight[id]--; p.inFlight[id] <= 0 {
						delete(p.inFlight, id)
					}
					p.mu.Unlock()
				}()
				return next(c)
			}
			if r.Method == http.MethodGet && historyPath.MatchString(r.URL.Path) {
				return next(c)
			}
			return refuse(c)
		}
	}
}

func refuse(c *echo.Context) error {
	r := c.Request()
	h := c.Response().Header()
	h.Set("Retry-After", RetryAfterSeconds)
	h.Set("Cache-Control", "no-store")
	switch {
	case r.Header.Get("HX-Request") == "true":
		// A page that would only reload into the curtain is told to; the
		// History page stays, or its own small requests would reload it
		// every second.
		if !onHistoryPage(r) {
			h.Set("HX-Refresh", "true")
		}
		return c.NoContent(http.StatusServiceUnavailable)
	case r.URL.Path == "/ws" || strings.HasPrefix(r.URL.Path, "/api/") || wantsJSON(r):
		return c.JSON(http.StatusServiceUnavailable, map[string]string{
			"error":   PausedCode,
			"message": "This campaign is going back to a save point. Try again in a moment.",
		})
	}
	return c.HTML(http.StatusServiceUnavailable, curtainHTML)
}

// onHistoryPage reports an htmx request sent from the History page.
func onHistoryPage(r *http.Request) bool {
	u, err := url.Parse(r.Header.Get("HX-Current-URL"))
	return err == nil && historyPath.MatchString(u.Path)
}

func wantsJSON(r *http.Request) bool {
	a := r.Header.Get("Accept")
	return strings.Contains(a, "application/json") && !strings.Contains(a, "text/html")
}

// curtainHTML is the page players see for the moment the campaign is going
// back. It stands alone (no app layout, no database) and looks again every
// five seconds, so it turns back into the page they were on by itself.
const curtainHTML = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="refresh" content="5">
<title>Back in a moment</title>
<style>
:root{color-scheme:light dark;--bg:#f6f5f2;--text:#1f2328;--muted:#6b6760;--line:#e2dfd8;--accent:#6366f1}
@media (prefers-color-scheme:dark){:root{--bg:#18171c;--text:#ece9e3;--muted:#a8a29e;--line:#34323b;--accent:#a5b4fc}}
*{box-sizing:border-box}
body{margin:0;min-height:100vh;display:grid;place-items:center;background:var(--bg);color:var(--text);font:16px/1.5 system-ui,-apple-system,"Segoe UI",sans-serif;padding:24px}
main{max-width:460px;text-align:center}
.mark{font-size:30px;line-height:1;margin:0 0 10px}
h1{font:600 24px/1.25 Georgia,"Iowan Old Style",serif;margin:0 0 8px}
p{margin:0;color:var(--muted)}
.bar{height:4px;width:280px;max-width:100%;margin:20px auto 8px;background:var(--line);border-radius:2px;overflow:hidden}
.bar i{display:block;height:100%;width:40%;background:var(--accent);border-radius:2px;animation:slide 1.6s ease-in-out infinite}
@keyframes slide{from{transform:translateX(-100%)}to{transform:translateX(250%)}}
@media (prefers-reduced-motion:reduce){.bar i{animation:none;width:100%;opacity:.5}}
small{color:var(--muted);font-size:13px}
</style>
</head>
<body>
<main>
<p class="mark" aria-hidden="true">&#10226;</p>
<h1>This campaign is going back in time</h1>
<p>Your game master is taking it back to a save point. This page comes back by itself in a moment; you don&rsquo;t need to do anything.</p>
<div class="bar" aria-hidden="true"><i></i></div>
<small>Usually under a minute</small>
</main>
</body>
</html>`
