package components

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/timeutil"
)

func TestDateRendersTimeWithFallback(t *testing.T) {
	at := time.Date(2026, time.November, 18, 15, 4, 0, 0, time.UTC)
	var b bytes.Buffer
	if err := Date(at, timeutil.DateLong).Render(context.Background(), &b); err != nil {
		t.Fatal(err)
	}
	got := b.String()
	for _, frag := range []string{`datetime="2026-11-18T15:04:00Z"`, `data-date="long"`, `>18 November 2026</time>`} {
		if !strings.Contains(got, frag) {
			t.Errorf("output %q missing %q", got, frag)
		}
	}
}

func TestDayIsOneDayForEveryReader(t *testing.T) {
	for _, tc := range []struct{ date, want string }{
		{"2026-12-05", `<time datetime="2026-12-05" data-date="day-long">5 December</time>`},
		{"soon", ""},
	} {
		var b bytes.Buffer
		if err := Day(tc.date, timeutil.DateDayLong).Render(context.Background(), &b); err != nil {
			t.Fatal(err)
		}
		if got := b.String(); got != tc.want {
			t.Errorf("Day(%q) = %q, want %q", tc.date, got, tc.want)
		}
	}
}
