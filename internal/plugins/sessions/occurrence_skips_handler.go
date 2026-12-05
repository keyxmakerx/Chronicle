package sessions

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// inviteEveryone invites every campaign member to a new night, rings their
// bell and sends the RSVP emails when mail is set up.
func (h *Handler) inviteEveryone(c *echo.Context, cc *campaigns.CampaignContext, session *Session, userID string) {
	if h.memberLister != nil {
		members, err := h.memberLister.ListMembers(c.Request().Context(), cc.Campaign.ID)
		if err == nil {
			var userIDs []string
			for _, m := range members {
				userIDs = append(userIDs, m.UserID)
			}
			_ = h.svc.InviteAll(c.Request().Context(), session.ID, userIDs)

			// The bell and banner tell players even where no email is set up.
			name := h.resolveDisplayName(c.Request().Context(), userID)
			if nErr := h.svc.NotifySessionScheduled(c.Request().Context(), session, userID, name, userIDs); nErr != nil {
				slog.Error("notifying members of a scheduled session", slog.String("error", nErr.Error()))
			}

			// Send RSVP emails if SMTP is configured.
			if h.mailer != nil && h.mailer.IsConfigured(c.Request().Context()) {
				go h.sendRSVPEmails(context.Background(), session, mailCampaignOf(cc.Campaign), members)
			}
		}
	}
}

// scheduleMoved reports whether an edit moved a night to another day, time
// or zone.
func scheduleMoved(before, after *Session) bool {
	return strPtrVal(before.ScheduledDate) != strPtrVal(after.ScheduledDate) ||
		strPtrVal(before.ScheduledTime) != strPtrVal(after.ScheduledTime) ||
		strPtrVal(before.ScheduledTZ) != strPtrVal(after.ScheduledTZ)
}

// membersNotIn is the members whose ids are not in skip.
func membersNotIn(members []campaigns.CampaignMember, skip []string) []campaigns.CampaignMember {
	out := make([]campaigns.CampaignMember, 0, len(members))
	gone := make(map[string]bool, len(skip))
	for _, id := range skip {
		gone[id] = true
	}
	for _, m := range members {
		if !gone[m.UserID] {
			out = append(out, m)
		}
	}
	return out
}

// moveInvitees splits a moved night's fresh invitation by channel. The
// "check your answer" bell went to responded and the changed-night email to
// goingOrMaybe, and only when someone had responded; the mover already
// knows. It returns who gets the "are you coming?" bell and who the RSVP
// email.
func moveInvitees(members []campaigns.CampaignMember, mover string, responded, goingOrMaybe []string) ([]string, []campaigns.CampaignMember) {
	belled, mailed := []string{mover}, []string{mover}
	if len(responded) > 0 {
		belled = append(belled, responded...)
		mailed = append(mailed, goingOrMaybe...)
	}
	var ids []string
	for _, m := range membersNotIn(members, belled) {
		ids = append(ids, m.UserID)
	}
	return ids, membersNotIn(members, mailed)
}

// inviteTheRest treats a moved night as a fresh invitation for everyone the
// move's own notices don't reach, so each member hears once per channel:
// the "are you coming?" bell goes to whoever didn't get the "check your
// answer" bell (responded), and the RSVP email to whoever didn't get the
// changed-night email (going or maybe). A night already over is left alone.
func (h *Handler) inviteTheRest(c *echo.Context, cc *campaigns.CampaignContext, after *Session, responded []string) {
	if h.memberLister == nil || after.Status != StatusPlanned {
		return
	}
	ctx := c.Request().Context()
	aud, err := h.svc.NightChangeAudience(ctx, after)
	if err != nil || aud == nil {
		return
	}
	members, err := h.memberLister.ListMembers(ctx, cc.Campaign.ID)
	if err != nil {
		slog.Warn("listing members to invite to a moved night", slog.Any("error", err), slog.String("session_id", after.ID))
		return
	}
	userID := auth.GetUserID(c)
	ids, rest := moveInvitees(members, userID, responded, aud.UserIDs)
	if len(ids) > 0 {
		if nErr := h.svc.NotifySessionScheduled(ctx, aud.Night, userID, h.resolveDisplayName(ctx, userID), ids); nErr != nil {
			slog.Error("notifying members of a moved night", slog.String("error", nErr.Error()))
		}
	}
	if len(rest) > 0 && h.mailer != nil && h.mailer.IsConfigured(ctx) {
		go h.sendRSVPEmails(context.Background(), aud.Night, mailCampaignOf(cc.Campaign), rest)
	}
}

// MoveOccurrenceAPI moves one night of a repeating game night to another day
// ("This night only" when a night is dragged on the calendar). The body
// names the series night, the new date and an "HH:MM" time, which may be
// empty to keep the series' time. Answers {"id": <new night>}.
func (h *Handler) MoveOccurrenceAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	sessionID := c.Param("sid")
	if _, err := h.requireSessionInCampaign(c, sessionID, cc.Campaign.ID); err != nil {
		return err
	}
	var req struct {
		OccurrenceDate string `json:"occurrenceDate"`
		Date           string `json:"date"`
		Time           string `json:"time"`
	}
	if err := json.NewDecoder(c.Request().Body).Decode(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
	}
	userID := auth.GetUserID(c)
	night, err := h.svc.MoveOccurrence(c.Request().Context(), cc.Campaign.ID, sessionID, MoveOccurrenceInput{
		OccurrenceDate: req.OccurrenceDate, NewDate: req.Date, NewTime: req.Time, MovedBy: userID,
	})
	if err != nil {
		return c.JSON(apperror.SafeCode(err), map[string]string{"error": apperror.SafeMessage(err)})
	}
	h.inviteEveryone(c, cc, night, userID)
	return c.JSON(http.StatusOK, map[string]string{"id": night.ID})
}
