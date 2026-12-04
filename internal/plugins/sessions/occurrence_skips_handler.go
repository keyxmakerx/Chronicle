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
