package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/plugins/settings"
)

type rateSettings struct {
	rate int
	err  error
}

func (r *rateSettings) GetStorageLimits(context.Context) (*settings.GlobalStorageLimits, error) {
	if r.err != nil {
		return nil, r.err
	}
	return &settings.GlobalStorageLimits{RateLimitUploadsPerMin: r.rate}, nil
}

// The uploads-per-minute setting is followed, and a failed read keeps the
// last value.
func TestUploadRateFollowsSetting(t *testing.T) {
	src := &rateSettings{rate: 5}
	rate := uploadRate(src, time.Nanosecond)
	if got := rate(); got != 5 {
		t.Fatalf("got %d, want 5", got)
	}
	src.err = errors.New("db down")
	time.Sleep(time.Millisecond)
	if got := rate(); got != 5 {
		t.Fatalf("after a failed read got %d, want 5", got)
	}
}
