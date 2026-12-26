package sessions

import "context"

// NightPlayedListener hears that a person marked a planned game night played.
// Implemented in internal/app, so this plugin never imports who listens. A
// backup restore does not reach it.
type NightPlayedListener interface {
	NightPlayed(ctx context.Context, campaignID string) error
}

// SetNightPlayedListener wires the listener.
func (s *sessionService) SetNightPlayedListener(l NightPlayedListener) { s.played = l }
