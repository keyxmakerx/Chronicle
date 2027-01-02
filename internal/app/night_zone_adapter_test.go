package app

import (
	"context"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/sessions"
)

type zoneNights []sessions.Session

func (z zoneNights) ListSessions(context.Context, string) ([]sessions.Session, error) { return z, nil }

func TestNightZone(t *testing.T) {
	night := func(date, tz string) sessions.Session {
		s := sessions.Session{ScheduledDate: &date}
		if tz != "" {
			s.ScheduledTZ = &tz
		}
		return s
	}
	list := zoneNights{night("2026-12-05", "America/Chicago"), night("2026-12-12", ""), night("2026-12-19", "Europe/Paris")}
	tests := []struct {
		name string
		list zoneNights
		date string
		want string
	}{
		{"the night's own zone", list, "2026-12-05", "America/Chicago"},
		{"a night without one takes the latest", list, "2026-12-12", "Europe/Paris"},
		{"no night says", zoneNights{night("2026-12-12", "")}, "2026-12-12", ""},
		{"a zone nobody knows", zoneNights{night("2026-12-12", "Moon/Base")}, "2026-12-12", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ""
			if loc := nightZone(tt.list)(context.Background(), "c1", tt.date); loc != nil {
				got = loc.String()
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
