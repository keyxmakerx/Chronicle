package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
	"github.com/keyxmakerx/chronicle/internal/plugins/sessions"
)

// nightZone answers which time zone a campaign plays a date's game night in:
// that night's own zone, else the zone of the latest night that has one. Nil
// when no night says, and the logs then read the night in UTC.
func nightZone(svc interface {
	ListSessions(ctx context.Context, campaignID string) ([]sessions.Session, error)
}) aiplug.NightZone {
	if svc == nil {
		return nil
	}
	return func(ctx context.Context, campaignID, date string) *time.Location {
		list, err := svc.ListSessions(ctx, campaignID)
		if err != nil {
			slog.Warn("reading game nights for their time zone", slog.Any("error", err))
			return nil
		}
		zone, latest := "", ""
		for _, s := range list {
			if s.ScheduledTZ == nil || *s.ScheduledTZ == "" || s.ScheduledDate == nil {
				continue
			}
			if *s.ScheduledDate == date {
				zone = *s.ScheduledTZ
				break
			}
			if *s.ScheduledDate > latest {
				zone, latest = *s.ScheduledTZ, *s.ScheduledDate
			}
		}
		if zone == "" {
			return nil
		}
		loc, err := time.LoadLocation(zone)
		if err != nil {
			return nil
		}
		return loc
	}
}
