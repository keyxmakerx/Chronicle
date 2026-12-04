package syncapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// An address that keeps sending wrong keys is refused with 429 before the key
// lookup and the alert-row write; another address is unaffected.
func TestRequireAPIKey_FailedKeyLimit(t *testing.T) {
	lookups, events := 0, 0
	repo := &mockSyncAPIRepo{
		findKeyByPrefixFn: func(context.Context, string) (*APIKey, error) {
			lookups++
			return nil, apperror.NewNotFound("key not found")
		},
		isIPBlockedFn:      func(context.Context, string) (bool, error) { return false, nil },
		logSecurityEventFn: func(context.Context, *SecurityEvent) error { events++; return nil },
	}
	mw := RequireAPIKey(NewSyncAPIService(repo))
	h := mw(func(c *echo.Context) error { return c.NoContent(http.StatusOK) })

	call := func(remote string) int {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = remote
		req.Header.Set("Authorization", "Bearer chron_wrongkey0123456789012345678901234567890123456789012345")
		c := echo.New().NewContext(req, httptest.NewRecorder())
		if err := h(c); err != nil {
			return statusOf(err)
		}
		return http.StatusOK
	}

	const attacker, other = "198.51.100.77:4000", "198.51.100.78:4000"
	for i := 0; i < failedKeyMax; i++ {
		if got := call(attacker); got != http.StatusUnauthorized {
			t.Fatalf("attempt %d = %d, want 401", i+1, got)
		}
	}
	lookupsBefore, eventsBefore := lookups, events
	if got := call(attacker); got != http.StatusTooManyRequests {
		t.Fatalf("attempt over the limit = %d, want 429", got)
	}
	if lookups != lookupsBefore || events != eventsBefore {
		t.Fatalf("a throttled attempt still did work: lookups %d->%d, events %d->%d", lookupsBefore, lookups, eventsBefore, events)
	}
	if got := call(other); got != http.StatusUnauthorized {
		t.Fatalf("another address = %d, want 401", got)
	}
}

func TestFailedKeyLimiter_WindowReopens(t *testing.T) {
	l := &failedKeyLimiter{entries: map[string]*rateLimitWindow{}}
	t0 := time.Now()
	for i := 0; i < failedKeyMax; i++ {
		l.record("ip", t0)
	}
	if over, _ := l.exhausted("ip", t0.Add(time.Minute)); !over {
		t.Fatal("limit should hold inside the window")
	}
	if over, _ := l.exhausted("ip", t0.Add(failedKeyWindow+time.Second)); over {
		t.Fatal("limit should reopen after the window")
	}
}
