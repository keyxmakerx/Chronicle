package syncapi

import (
	"context"
	"fmt"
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
	var callWith func(remote, key string) int

	const staleKey = "chron_wrongkey0123456789012345678901234567890123456789012345"
	call := func(remote string) int { return callWith(remote, staleKey) }
	callWith = func(remote, key string) int {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = remote
		req.Header.Set("Authorization", "Bearer "+key)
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
	// A different key from the same address still reaches the key check, so a
	// stale key in one browser doesn't lock out others on that network.
	if got := callWith(attacker, "chron_otherkey9876543210987654321098765432109876543210987654"); got != http.StatusUnauthorized {
		t.Fatalf("another key from the same address = %d, want 401 (checked, not throttled)", got)
	}
}

// Trying many different keys from one address is still bounded.
func TestFailedKeyLimiter_AddressCap(t *testing.T) {
	l := &failedKeyLimiter{entries: map[string]*rateLimitWindow{}}
	t0 := time.Now()
	for i := 0; i < failedAddressMax; i++ {
		l.record("ip", fmt.Sprintf("key%04d", i), t0)
	}
	if over, _ := l.exhausted("ip", "fresh-key", t0); !over {
		t.Fatal("an address that tried many keys should be refused")
	}
	if over, _ := l.exhausted("ip2", "fresh-key", t0); over {
		t.Fatal("another address should not be refused")
	}
}

func TestFailedKeyLimiter_WindowReopens(t *testing.T) {
	l := &failedKeyLimiter{entries: map[string]*rateLimitWindow{}}
	t0 := time.Now()
	for i := 0; i < failedKeyMax; i++ {
		l.record("ip", "k", t0)
	}
	if over, _ := l.exhausted("ip", "k", t0.Add(time.Minute)); !over {
		t.Fatal("limit should hold inside the window")
	}
	if over, _ := l.exhausted("ip", "k", t0.Add(failedKeyWindow+time.Second)); over {
		t.Fatal("limit should reopen after the window")
	}
}
