package aiplug

import (
	"context"
	"time"
)

// NightZone is the time zone a campaign plays the game night of one date
// (YYYY-MM-DD) in, or nil when it is not known.
type NightZone func(ctx context.Context, campaignID, date string) *time.Location

// Night reads the `night` key: the span from noon on that date, where the
// table plays, to noon the next day. A UTC day splits an evening game in the
// Americas in two, so a log read by game night needs the table's own day.
// ok is false when the record has no `night`.
func Night(ctx context.Context, campaignID string, r Record, zone NightZone) (from, to time.Time, ok bool, err error) {
	if !r.Has("night") {
		return from, to, false, nil
	}
	d := r.Date("night")
	t, perr := time.Parse("2006-01-02", d)
	if perr != nil {
		return from, to, false, BadRequestf("night: %q is not a day written YYYY-MM-DD", d)
	}
	loc := time.UTC
	if zone != nil {
		if l := zone(ctx, campaignID, d); l != nil {
			loc = l
		}
	}
	from = time.Date(t.Year(), t.Month(), t.Day(), 12, 0, 0, 0, loc)
	to = time.Date(t.Year(), t.Month(), t.Day()+1, 12, 0, 0, 0, loc)
	return from.UTC(), to.UTC(), true, nil
}
