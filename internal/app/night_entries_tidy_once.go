package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/sessions"
)

// night_entries_tidy_once.go runs the game-night entry tidy once per site.
// The tidy is for entries made before members started their own; a blank
// entry a member started later looks the same, so a later boot must not
// tidy it away.

// nightEntriesTidyKey is the site setting that records the tidy ran.
const nightEntriesTidyKey = "reconcile.night_entries_tidy"

// nightEntriesTidier is the slice of the night entry service it needs.
type nightEntriesTidier interface {
	TidyBlankEntries(ctx context.Context, now time.Time) (sessions.TidyResult, error)
}

// tidyNightEntriesOnce runs the tidy unless it already ran. The setting is
// written only after a pass with no error, so a failed pass is retried on
// the next boot; the tidy itself is safe to repeat.
func tidyNightEntriesOnce(ctx context.Context, st pageExtrasSettings, svc nightEntriesTidier, now time.Time) (sessions.TidyResult, bool, error) {
	if v, err := st.Get(ctx, nightEntriesTidyKey); err == nil && v == "1" {
		return sessions.TidyResult{}, false, nil
	} else if err != nil {
		var ae *apperror.AppError
		if !errors.As(err, &ae) || ae.Code != 404 {
			return sessions.TidyResult{}, false, fmt.Errorf("reading %s: %w", nightEntriesTidyKey, err)
		}
	}
	res, err := svc.TidyBlankEntries(ctx, now)
	if err != nil {
		return res, true, err
	}
	if err := st.Set(ctx, nightEntriesTidyKey, "1"); err != nil {
		return res, true, fmt.Errorf("recording %s: %w", nightEntriesTidyKey, err)
	}
	return res, true, nil
}
