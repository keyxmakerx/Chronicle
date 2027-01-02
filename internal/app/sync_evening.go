package app

import (
	"context"
	"encoding/json"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/sessions"
	"github.com/keyxmakerx/chronicle/internal/plugins/syncapi"
)

// syncEveningAdapter lets the Foundry module end a game night. The sync
// handler has already checked the key is the owner's or a co-DM's; the
// service checks the role again. evenings is attached once the fight and
// test logs exist; a call before that is not found.
type syncEveningAdapter struct {
	evenings *sessions.EveningService
	sessions sessions.SessionService
	camps    campaigns.CampaignService
	// announce tells the members about the next night of a series.
	announce func(ctx context.Context, camp *campaigns.Campaign, next *sessions.Session)
}

var _ syncapi.EveningSyncService = (*syncEveningAdapter)(nil)

func (a *syncEveningAdapter) Tonight(ctx context.Context, campaignID string, v syncapi.BoardViewer) (any, error) {
	if a.evenings == nil {
		return nil, errNoEvening
	}
	ev, err := a.evenings.Tonight(ctx, campaignID, permissions.RequestViewer(v.VisibilityRole, v.UserID))
	return map[string]any{"evening": ev}, err
}

var errNoEvening = apperror.NewNotFound("ending a game night is not available")

func (a *syncEveningAdapter) Evening(ctx context.Context, campaignID, sessionID, do string, bv syncapi.BoardViewer, body json.RawMessage) (any, error) {
	if a.evenings == nil {
		return nil, errNoEvening
	}
	var req sessions.EveningRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return nil, apperror.NewBadRequest("invalid request body")
	}
	sess, err := a.sessions.GetSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	// A night of another campaign answers as a missing one.
	if sess.CampaignID != campaignID {
		return nil, apperror.NewNotFound("session not found")
	}
	if req.Date == "" && sess.ScheduledDate != nil {
		req.Date = *sess.ScheduledDate
	}
	v := permissions.RequestViewer(bv.VisibilityRole, bv.UserID)
	var ev *sessions.Evening
	switch do {
	case syncapi.EveningRead:
		ev, err = a.evenings.Read(ctx, sess, req.Date, v)
	case syncapi.EveningSave:
		ev, err = a.evenings.Save(ctx, sess, req.Date, v, req.EveningInput)
	case syncapi.EveningAnswer:
		ev, err = a.evenings.Answer(ctx, sess, req.Date, v, req.Key, req.Answer)
	case syncapi.EveningKeepPlaying:
		ev, err = a.evenings.KeepPlaying(ctx, sess, req.Date, v)
	case syncapi.EveningEnd:
		out, err := a.evenings.End(ctx, sess, req.Date, v)
		if err != nil {
			return nil, err
		}
		if out.Next != nil {
			if camp, err := a.camps.GetByID(ctx, campaignID); err == nil {
				a.announce(ctx, camp, out.Next)
			}
		}
		return out, nil
	default:
		return nil, apperror.NewBadRequest("unknown call")
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{"evening": ev}, nil
}
