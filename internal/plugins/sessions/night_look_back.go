package sessions

import (
	"context"
	"log/slog"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// LookBackFinder says how many calendar events wait for the owner now that a
// night is over, and the page that lists them; 0 when none do. Implemented
// in internal/app, so this plugin never imports the calendar.
type LookBackFinder interface {
	NightLookBack(ctx context.Context, campaignID, userID string) (count int, url string, err error)
}

// SetLookBackFinder wires the finder.
func (h *Handler) SetLookBackFinder(f LookBackFinder) { h.lookBack = f }

// fillLookBack adds the events waiting after a played night to the page. Only
// the owner is asked, and a failed read leaves the line out.
func (h *Handler) fillLookBack(ctx context.Context, cc *campaigns.CampaignContext, session *Session, userID string, recap *RecapView) {
	if h.lookBack == nil || session.Status != StatusCompleted || cc.MemberRole < campaigns.RoleOwner {
		return
	}
	n, url, err := h.lookBack.NightLookBack(ctx, cc.Campaign.ID, userID)
	if err != nil {
		slog.Warn("sessions: events to look back on not read", slog.String("session_id", session.ID), slog.Any("error", err))
		return
	}
	recap.LookBackCount, recap.LookBackURL = n, url
}
