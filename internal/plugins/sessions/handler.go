package sessions

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/email"
	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/notifyprefs"
	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/sanitize"
	"github.com/keyxmakerx/chronicle/internal/timeutil"
)

// MailSender sends email notifications. Wraps the SMTP service interface.
type MailSender interface {
	SendHTMLMail(ctx context.Context, to []string, subject, plainBody, htmlBody string) error
	IsConfigured(ctx context.Context) bool
}

// Handler processes HTTP requests for the sessions plugin.
type Handler struct {
	svc          SessionService
	memberLister campaigns.MemberLister
	eventSource  SessionEventSource
	worldWords   WorldDateWorder
	// calendarFinder sends game-night links to the real-world calendar.
	calendarFinder RealWorldCalendarFinder
	mailer         MailSender
	baseURL        string        // Application base URL for RSVP links (e.g. "https://chronicle.example.com").
	userDir        UserDirectory // Resolves a user's stored IANA timezone for the availability overlay.
	// campaignReader is the one-read source of the co-DM grant set the overlay
	// roster's role column needs. Nil-safe.
	campaignReader CampaignReader
	// recipients drops people who switched an email off. Nil sends to all.
	recipients RecipientFilter
	// sightings records who the party saw on which night. Nil-safe.
	sightings SightingService
	// nightEntries gives each game night its Journal entries. Nil-safe.
	nightEntries NightEntryService
	// mentions hides mentions of pages a reader can't open in the recap.
	mentions sanitize.MentionHider
	// heroes tells the Getting started block whether a member plays a hero.
	heroes HeroChecker
	// placement tells the home blocks whether the owner placed them on a page
	// a guest may open. Nil means only the Guests home counts.
	placement campaigns.BlockPlacementChecker
	// logbook and logbookPages feed the logbook page. Nil-safe.
	logbook      LogbookSource
	logbookPages LogbookPageSource
	// pictures and pictureAudience feed a night's picture. Nil-safe.
	pictures        NightPictureStore
	pictureAudience PictureAudience
	// presence records who was at each night. Nil-safe.
	presence NightPresenceStore
}

// SetPlacementChecker wires the check a guest-facing block asks for a page placement.
func (h *Handler) SetPlacementChecker(p campaigns.BlockPlacementChecker) {
	h.placement = p
}

// SetRecipientFilter wires people's notification choices into the emails.
func (h *Handler) SetRecipientFilter(f RecipientFilter) {
	h.recipients = f
}

// emailWanted reports whether this member still wants this kind of email.
func (h *Handler) emailWanted(ctx context.Context, userID, category string) bool {
	if h.recipients == nil || userID == "" {
		return true
	}
	return len(h.recipients.AllowedRecipients(ctx, []string{userID}, category, notifyprefs.Email)) == 1
}

// NewHandler creates a new sessions Handler.
func NewHandler(svc SessionService) *Handler {
	return &Handler{svc: svc}
}

// SetMemberLister wires a campaign member lister for RSVP invite-all.
func (h *Handler) SetMemberLister(ml campaigns.MemberLister) {
	h.memberLister = ml
}

// SetMailSender wires the SMTP mail sender for RSVP email notifications.
func (h *Handler) SetMailSender(ms MailSender, baseURL string) {
	h.mailer = ms
	h.baseURL = baseURL
}

// ShowSession renders a session detail page.
// GET /campaigns/:id/sessions/:sid
func (h *Handler) ShowSession(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	sessionID := c.Param("sid")

	session, err := h.requireSessionInCampaign(c, sessionID, cc.Campaign.ID)
	if err != nil {
		return err
	}

	csrfToken := middleware.GetCSRFToken(c)
	isOwner := cc.MemberRole >= campaigns.RoleOwner
	isScribe := cc.MemberRole >= campaigns.RoleScribe
	userID := auth.GetUserID(c)

	// ADR-055 rule 3: a linked entity's name must be ABSENT for a viewer who
	// could not see that entity directly — never rendered, not merely hidden
	// by CSS or replaced with a placeholder. The repository join that built
	// session.Entities has no privacy predicate of its own (it can't, without
	// importing the entities plugin's repository — rule 8), so this is the
	// gate.
	ctx := c.Request().Context()
	visibleEntities, err := h.svc.FilterEntitiesForViewer(ctx, cc.Campaign.ID, session.Entities, int(cc.VisibilityRole()), userID)
	if err != nil {
		return err
	}
	session.Entities = visibleEntities

	today := time.Now().In(timeutil.LoadLocation(h.resolveViewerTZ(c, userID))).Format("2006-01-02")
	date := c.QueryParam("date")
	if date == "" {
		date = pageNight(session, today)
	}
	night, err := h.svc.ResolveNight(ctx, session, date)
	if apperror.SafeCode(err) == http.StatusBadRequest {
		// An old link or an open page can name a night the row has since
		// given away. No row records which one continues it, so the page
		// opens on its own default night rather than a guess.
		return c.Redirect(http.StatusSeeOther, fmt.Sprintf("/campaigns/%s/sessions/%s", cc.Campaign.ID, session.ID))
	}
	if err != nil {
		return err
	}
	// The row's own recap is served too: it says whether that date is listed.
	own := *session
	h.serveRecap(c, cc, &own)
	view := night.On(session)
	h.serveRecap(c, cc, view)
	session.Recap, session.RecapHTML = view.Recap, view.RecapHTML

	recap := RecapView{
		Open: cc.IsMember && recapOpen(view, today) && (night.Slot != "" || !movedAway(&own)),
		// Home's "Write it up" lands here with ?write=1 and the editor
		// opens ready to type.
		StartWriting: isScribe && c.QueryParam("write") == "1",
		Played:       isPlayed(own, today),
		Slot:         night.Slot,
	}
	if (session.IsRecurring || len(session.NightRecaps) > 0) && night.Date != "" {
		recap.Query = "?date=" + night.Date
		recap.Label = nightLabel(night.Date)
		base := fmt.Sprintf("/campaigns/%s/sessions/%s?date=", cc.Campaign.ID, session.ID)
		for _, d := range otherRecapNights(&own, night.Date, today, isScribe) {
			recap.Others = append(recap.Others, recapNightLink{Href: base + d + "#session-recap", Label: nightLabel(d)})
		}
	}
	// Mark Complete completes the row's own date, whichever night is shown.
	if t, err := time.Parse("2006-01-02", strPtrVal(own.ScheduledDate)); err == nil && night.Date != strPtrVal(own.ScheduledDate) {
		recap.Completes = t.Format("Jan 2")
	}
	if isScribe && recap.Open {
		recap.Picture = h.nightPicture(ctx, cc.Campaign.ID, session.ID, night.Slot)
		recap.Picture.Query = recap.Query
	}

	return middleware.Render(c, http.StatusOK,
		SessionDetailPage(cc, session, csrfToken, isOwner, isScribe, userID, recap, h.storedTZ(c.Request().Context(), userID), h.nightDateNote(ctx, cc, session)))
}

// CreateSession creates a new session.
// POST /campaigns/:id/sessions
func (h *Handler) CreateSession(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	userID := auth.GetUserID(c)

	name := c.FormValue("name")
	summary := c.FormValue("summary")
	scheduledDate := c.FormValue("scheduled_date")
	scheduledTime := c.FormValue("scheduled_time") // "HH:MM" from the modal's time input.

	// Validate field lengths.
	if err := apperror.ValidateRequired("name", name); err != nil {
		return err
	}
	if err := apperror.ValidateStringLength("name", name, apperror.MaxNameLength); err != nil {
		return err
	}

	var summaryPtr *string
	if summary != "" {
		summaryPtr = &summary
	}
	var datePtr *string
	if scheduledDate != "" {
		datePtr = &scheduledDate
	}
	var timePtr *string
	if scheduledTime != "" {
		timePtr = &scheduledTime
	}
	// The zone the time was picked in, sent only when the calendar planned
	// it; a zone that does not resolve is dropped rather than stored.
	var tzPtr *string
	if tz := c.FormValue("scheduled_tz"); timePtr != nil && tz != "" && timeutil.IsValidLocation(tz) {
		tzPtr = &tz
	}

	// Parse optional calendar date fields.
	var calYear, calMonth, calDay *int
	if y := c.FormValue("calendar_year"); y != "" {
		v, _ := strconv.Atoi(y)
		calYear = &v
	}
	if m := c.FormValue("calendar_month"); m != "" {
		v, _ := strconv.Atoi(m)
		calMonth = &v
	}
	if d := c.FormValue("calendar_day"); d != "" {
		v, _ := strconv.Atoi(d)
		calDay = &v
	}

	// Parse recurrence fields.
	isRecurring := c.FormValue("is_recurring") == "1"
	var recType *string
	if rt := c.FormValue("recurrence_type"); rt != "" && isRecurring {
		recType = &rt
	}
	recInterval := 1
	if ri := c.FormValue("recurrence_interval"); ri != "" {
		if v, err2 := strconv.Atoi(ri); err2 == nil && v > 0 {
			recInterval = v
		}
	}
	var recEndDate *string
	if red := c.FormValue("recurrence_end_date"); red != "" {
		recEndDate = &red
	}

	session, err := h.svc.CreateSession(c.Request().Context(), cc.Campaign.ID, CreateSessionInput{
		Name:               name,
		Summary:            summaryPtr,
		ScheduledDate:      datePtr,
		ScheduledTime:      timePtr,
		ScheduledTZ:        tzPtr,
		CalendarYear:       calYear,
		CalendarMonth:      calMonth,
		CalendarDay:        calDay,
		IsRecurring:        isRecurring,
		RecurrenceType:     recType,
		RecurrenceInterval: recInterval,
		RecurrenceEndDate:  recEndDate,
		CreatedBy:          userID,
	})
	if err != nil {
		if appErr, ok := err.(*apperror.AppError); ok {
			return c.JSON(appErr.Code, map[string]string{"error": appErr.Message})
		}
		return err
	}

	h.inviteEveryone(c, cc, session, userID)

	// If created from the calendar context, trigger a refresh instead of redirect.
	if middleware.IsHTMX(c) && c.FormValue("from") == "calendar" {
		c.Response().Header().Set("HX-Trigger", "sessions-refresh")
		c.Response().Header().Set("HX-Retarget", "#sessions-modal-content")
		c.Response().Header().Set("HX-Reswap", "innerHTML")
		return c.NoContent(http.StatusNoContent)
	}

	return middleware.HTMXRedirect(c, "/campaigns/"+cc.Campaign.ID+"/sessions/"+session.ID)
}

// updateSessionRequest is the wire form of PUT /campaigns/:id/sessions/:sid.
//
// It is a PARTIAL update: absent preserves, explicit null clears, a present
// value replaces (see UpdateSessionInput). patch.Field is
// what makes "absent" and "null" different here — a plain pointer collapses
// them, which would let a {status}-only "Mark Complete" body wipe every other
// field.
//
// It is a named type so the regression test can decode the real templ
// clients' literal request bodies through the real binder.
type updateSessionRequest struct {
	Name                patch.Field[string] `json:"name"`
	Summary             patch.Field[string] `json:"summary"`
	ScheduledDate       patch.Field[string] `json:"scheduled_date"`
	ScheduledTime       patch.Field[string] `json:"scheduled_time"`
	CalendarYear        patch.Field[int]    `json:"calendar_year"`
	CalendarMonth       patch.Field[int]    `json:"calendar_month"`
	CalendarDay         patch.Field[int]    `json:"calendar_day"`
	Status              patch.Field[string] `json:"status"`
	IsRecurring         patch.Field[bool]   `json:"is_recurring"`
	RecurrenceType      patch.Field[string] `json:"recurrence_type"`
	RecurrenceInterval  patch.Field[int]    `json:"recurrence_interval"`
	RecurrenceDayOfWeek patch.Field[int]    `json:"recurrence_day_of_week"`
	RecurrenceEndDate   patch.Field[string] `json:"recurrence_end_date"`
	ScheduledTZ         patch.Field[string] `json:"scheduled_tz"`
}

// toInput maps the wire request onto the service input. Pure field carriage —
// the presence state travels with the value, so no logic belongs here. The
// direct conversion is deliberate: it compiles only while the two structs
// stay field-for-field identical, so a field added to one and not the other
// is a build error rather than a silently-dropped key.
func (r updateSessionRequest) toInput() UpdateSessionInput {
	return UpdateSessionInput(r)
}

// UpdateSessionAPI updates a session.
// PUT /campaigns/:id/sessions/:sid
func (h *Handler) UpdateSessionAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	sessionID := c.Param("sid")

	existing, err := h.requireSessionInCampaign(c, sessionID, cc.Campaign.ID)
	if err != nil {
		return err
	}

	var req updateSessionRequest
	if err := json.NewDecoder(c.Request().Body).Decode(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
	}

	// MoveSession wraps UpdateSession's exact partial update and additionally
	// flags-and-reports responders ONLY when the stored schedule actually
	// changed on a session that already has RSVP responses (a recap save or
	// a Mark Complete leaves nextSession's own meaning — the auto-generated
	// next occurrence, if any — untouched).
	nextSession, responded, err := h.svc.MoveSession(c.Request().Context(), sessionID, req.toInput())
	if err != nil {
		return c.JSON(apperror.SafeCode(err), map[string]string{"error": apperror.SafeMessage(err)})
	}
	after, gErr := h.svc.GetSession(c.Request().Context(), sessionID)
	if len(responded) > 0 {
		msg := "\"" + existing.Name + "\" was moved. Please check your answer."
		link := "/campaigns/" + cc.Campaign.ID + "/sessions/" + sessionID
		if nErr := h.svc.NotifyUsers(c.Request().Context(), responded, cc.Campaign.ID, NotifSessionMoved, msg, link); nErr != nil {
			slog.Error("notifying responded members of a moved session", slog.String("error", nErr.Error()))
		}
		if gErr == nil {
			go h.emailNightChange(context.Background(), mailCampaignOf(cc.Campaign), nightMoved, existing, after, auth.GetUserID(c))
		}
	}
	if gErr == nil && scheduleMoved(existing, after) {
		h.inviteTheRest(c, cc, after, responded)
	}

	// If a recurring session was completed, a new session was auto-generated.
	// Send RSVP emails for the new session.
	if nextSession != nil {
		slog.Info("auto-generated next recurring session",
			slog.String("session_id", nextSession.ID),
			slog.String("campaign_id", cc.Campaign.ID),
		)

		if h.mailer != nil && h.mailer.IsConfigured(c.Request().Context()) && h.memberLister != nil {
			members, mErr := h.memberLister.ListMembers(c.Request().Context(), cc.Campaign.ID)
			if mErr == nil {
				go h.sendRSVPEmails(context.Background(), nextSession, mailCampaignOf(cc.Campaign), members)
			}
		}

		return c.JSON(http.StatusOK, map[string]string{
			"status":          "ok",
			"next_session_id": nextSession.ID,
		})
	}

	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// DeleteSessionAPI soft-deletes a session (co-Director/Owner — see routes.go)
// and, per the operator's "moving or deleting an event that collects RSVPs
// notifies the people who answered" rule, tells everyone who had already
// responded. Their answer is kept, not cleared — RestoreSessionAPI below puts
// it back exactly as it was.
// DELETE /campaigns/:id/sessions/:sid
func (h *Handler) DeleteSessionAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	sessionID := c.Param("sid")

	sess, err := h.requireSessionInCampaign(c, sessionID, cc.Campaign.ID)
	if err != nil {
		return err
	}

	responded, err := h.svc.DeleteSession(c.Request().Context(), sessionID)
	if err != nil {
		return err
	}
	if len(responded) > 0 {
		msg := "\"" + sess.Name + "\" was cancelled."
		link := "/campaigns/" + cc.Campaign.ID + "/game-nights"
		if nErr := h.svc.NotifyUsers(c.Request().Context(), responded, cc.Campaign.ID, NotifSessionCancelled, msg, link); nErr != nil {
			slog.Error("notifying responded members of a cancelled session", slog.String("error", nErr.Error()))
		}
		go h.emailNightChange(context.Background(), mailCampaignOf(cc.Campaign), nightCancelled, nil, sess, auth.GetUserID(c))
	}

	if middleware.IsHTMX(c) {
		// The list offers Undo for the night that just went to the Trash.
		c.Response().Header().Set("HX-Redirect",
			"/campaigns/"+cc.Campaign.ID+"/game-nights?trashed="+url.QueryEscape(sessionID)+"&kind=game-night")
		return c.NoContent(http.StatusNoContent)
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// RestoreSessionAPI undoes a soft delete (co-Director/Owner — see routes.go)
// and tells everyone who had answered before it was cancelled that it's back
// on. The campaign Trash restores through the same service call.
// POST /campaigns/:id/sessions/:sid/restore
func (h *Handler) RestoreSessionAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	sess, err := h.svc.RestoreAndAnnounce(c.Request().Context(), cc.Campaign.ID, c.Param("sid"))
	if err != nil {
		return err
	}
	go h.emailNightChange(context.Background(), mailCampaignOf(cc.Campaign), nightBackOn, nil, sess, auth.GetUserID(c))
	if middleware.IsHTMX(c) {
		c.Response().Header().Set("HX-Redirect",
			"/campaigns/"+cc.Campaign.ID+"/sessions/"+sess.ID)
		return c.NoContent(http.StatusNoContent)
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// nightLabel words a YYYY-MM-DD date for a recap's heading and links.
func nightLabel(date string) string {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date
	}
	return t.Format("Mon, Jan 2, 2006")
}

// GetRecapAPI returns the recap in the page editor's load contract. ?date=
// names a night of a series; without it the row's own date answers.
// GET /campaigns/:id/sessions/:sid/recap[?date=YYYY-MM-DD]
func (h *Handler) GetRecapAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	session, err := h.requireSessionInCampaign(c, c.Param("sid"), cc.Campaign.ID)
	if err != nil {
		return err
	}
	night, err := h.svc.ResolveNight(c.Request().Context(), session, c.QueryParam("date"))
	if err != nil {
		return err
	}
	view := night.On(session)
	hidden := h.serveRecap(c, cc, view)
	body := recapEditorBody(view)
	// Only writers save, so only they need the version of the stored text.
	if cc.MemberRole >= campaigns.RoleScribe {
		body["rev"] = recapRev(night.Recap, night.RecapHTML)
		if hidden {
			body["locked"] = true
		}
	}
	return c.JSON(http.StatusOK, body)
}

// UpdateRecapAPI saves the session recap (post-session write-up visible to all members).
// The page editor sends entry/entry_html; the calendar's plain box sends
// recap/recap_html. A body with both uses the editor's.
// PUT /campaigns/:id/sessions/:sid/recap[?date=YYYY-MM-DD]
func (h *Handler) UpdateRecapAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	sessionID := c.Param("sid")

	stored, err := h.requireSessionInCampaign(c, sessionID, cc.Campaign.ID)
	if err != nil {
		return err
	}
	date := c.QueryParam("date")
	night, err := h.svc.ResolveNight(c.Request().Context(), stored, date)
	if err != nil {
		return recapNotSaved(c, err)
	}
	// Judged on the night being written, not on the row's own date.
	if h.serveRecap(c, cc, night.On(stored)) {
		return apperror.NewForbidden(recapLockedMessage)
	}

	var req struct {
		Recap     *string `json:"recap"`
		RecapHTML *string `json:"recap_html"`
		Entry     *string `json:"entry"`
		EntryHTML *string `json:"entry_html"`
		// BaseRev is the version the writer loaded; absent from clients that
		// don't send one, which then save as before (last save wins).
		BaseRev *int64 `json:"base_rev"`
	}
	if err := json.NewDecoder(c.Request().Body).Decode(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
	}
	if req.Entry != nil || req.EntryHTML != nil {
		req.Recap, req.RecapHTML = req.Entry, req.EntryHTML
	}

	saved, err := h.svc.SaveRecap(c.Request().Context(), sessionID, date, req.Recap, req.RecapHTML, req.BaseRev)
	if err != nil {
		return recapNotSaved(c, err)
	}
	if saved.Clash != nil {
		return h.recapConflict(c, cc, saved)
	}
	return c.JSON(http.StatusOK, map[string]any{"status": "ok", "rev": saved.Rev})
}

// recapConflict answers a save over newer text in the shape the page editor
// reads. The newer text goes back to this writer, so it is served like a read.
func (h *Handler) recapConflict(c *echo.Context, cc *campaigns.CampaignContext, saved RecapSaved) error {
	s := &Session{Recap: saved.Clash.Recap, RecapHTML: saved.Clash.RecapHTML}
	h.serveRecap(c, cc, s)
	entry := ""
	if s.Recap != nil && isEditorDoc(*s.Recap) {
		entry = *s.Recap
	} else {
		entry = clashDoc(strPtrVal(s.RecapHTML))
	}
	return c.JSON(http.StatusConflict, map[string]any{
		"error":      "edit_conflict",
		"rev":        saved.Rev,
		"entry":      entry,
		"entry_html": strPtrVal(s.RecapHTML),
	})
}

// recapNotSaved answers a recap save that failed. A refused date gets the
// "not_saved" shape, whose message an open editor shows as it is, since the
// writer still holds the only copy of the text.
func recapNotSaved(c *echo.Context, err error) error {
	code := apperror.SafeCode(err)
	if code != http.StatusBadRequest {
		return c.JSON(code, map[string]string{"error": apperror.SafeMessage(err)})
	}
	return c.JSON(code, map[string]string{
		"error": "not_saved",
		"message": "Your text was not saved: " + apperror.SafeMessage(err) +
			". Copy your text before you leave this page.",
	})
}

// --- RSVP ---

// RSVPSession updates the current user's attendance status.
// POST /campaigns/:id/sessions/:sid/rsvp
func (h *Handler) RSVPSession(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	sessionID := c.Param("sid")
	userID := auth.GetUserID(c)

	session, err := h.requireSessionInCampaign(c, sessionID, cc.Campaign.ID)
	if err != nil {
		return err
	}

	status := c.FormValue("status")
	// note/occurrenceDate are an OPT-IN extension: a caller that never sends
	// them keeps hitting the exact old path (UpdateRSVP, session_attendees,
	// unchanged for every existing session, recurring or not). Only a caller
	// that explicitly sends one of them engages UpdateRSVPDetailed, so no
	// shipped caller's behavior changes.
	var note patch.Field[string]
	var occurrenceDate *string
	if status == "" {
		var req struct {
			Status         string              `json:"status"`
			Note           patch.Field[string] `json:"note"`
			OccurrenceDate *string             `json:"occurrenceDate"`
		}
		if err := json.NewDecoder(c.Request().Body).Decode(&req); err == nil {
			status = req.Status
			note = req.Note
			occurrenceDate = req.OccurrenceDate
		}
	}

	if err := h.svc.RespondRSVP(c.Request().Context(), session, userID, status, occurrenceDate, note); err != nil {
		return c.JSON(apperror.SafeCode(err), map[string]string{"error": apperror.SafeMessage(err)})
	}

	// A per-occurrence answer has no session_attendees row to re-render from
	// (see UpdateRSVPDetailed's doc comment), so it answers with JSON; the
	// calendar's day card reads that night's roster itself.
	if occurrenceDate == nil && middleware.IsHTMX(c) {
		// Re-render the attendee list.
		attendees, _ := h.svc.ListAttendees(c.Request().Context(), sessionID)
		csrfToken := middleware.GetCSRFToken(c)
		return middleware.Render(c, http.StatusOK,
			AttendeeList(cc, sessionID, attendees, csrfToken, userID, session.AcceptsRSVP()))
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// SetRSVPExcludedAPI is the Director's own "leave myself out of the tally"
// switch (the Director counts like any member, with a
// switch to leave themselves out). Self-only and organizer/owner-only — the
// service enforces that, this handler just passes the caller's own id and
// campaign role through.
// PUT /campaigns/:id/sessions/:sid/rsvp-exclude
func (h *Handler) SetRSVPExcludedAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	sessionID := c.Param("sid")
	userID := auth.GetUserID(c)

	if _, err := h.requireSessionInCampaign(c, sessionID, cc.Campaign.ID); err != nil {
		return err
	}

	var req struct {
		Excluded       bool    `json:"excluded"`
		OccurrenceDate *string `json:"occurrenceDate"`
	}
	if err := json.NewDecoder(c.Request().Body).Decode(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}

	isOwner := cc.MemberRole >= campaigns.RoleOwner
	if err := h.svc.SetExcludedFromCount(c.Request().Context(), sessionID, userID, isOwner, req.Excluded, req.OccurrenceDate); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// --- Entity Linking ---

// LinkEntityAPI links an entity to a session.
// POST /campaigns/:id/sessions/:sid/entities
func (h *Handler) LinkEntityAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	sessionID := c.Param("sid")

	if _, err := h.requireSessionInCampaign(c, sessionID, cc.Campaign.ID); err != nil {
		return err
	}

	var req struct {
		EntityID string `json:"entity_id"`
		Role     string `json:"role"`
	}
	if err := json.NewDecoder(c.Request().Body).Decode(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
	}

	if err := h.requireVisiblePage(c, cc, req.EntityID); err != nil {
		return err
	}
	if err := h.svc.LinkEntity(c.Request().Context(), sessionID, req.EntityID, req.Role, cc.Campaign.ID); err != nil {
		return c.JSON(apperror.SafeCode(err), map[string]string{"error": apperror.SafeMessage(err)})
	}

	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// UnlinkEntityAPI removes an entity link from a session.
// DELETE /campaigns/:id/sessions/:sid/entities/:eid
func (h *Handler) UnlinkEntityAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	sessionID := c.Param("sid")
	entityID := c.Param("eid")

	if _, err := h.requireSessionInCampaign(c, sessionID, cc.Campaign.ID); err != nil {
		return err
	}

	if err := h.requireVisiblePage(c, cc, entityID); err != nil {
		return err
	}
	if err := h.svc.UnlinkEntity(c.Request().Context(), sessionID, entityID); err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "unlink failed"})
	}

	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// requireVisiblePage refuses a page the viewer can't see as not found, so a
// Scribe can't tie or untie a hidden page by its id (ADR-070). It is the same
// check that leaves hidden pages off a game night's list.
func (h *Handler) requireVisiblePage(c *echo.Context, cc *campaigns.CampaignContext, entityID string) error {
	if entityID == "" {
		return apperror.NewBadRequest("entity_id is required")
	}
	seen, err := h.svc.FilterEntitiesForViewer(c.Request().Context(), cc.Campaign.ID,
		[]SessionEntity{{EntityID: entityID}}, cc.VisibilityRole(), auth.GetUserID(c))
	if err != nil {
		return err
	}
	if len(seen) != 1 {
		return apperror.NewNotFound("page not found")
	}
	return nil
}

// --- RSVP Email Notifications ---

// sendRSVPEmails sends each member the game night invite with one-press
// Going, Maybe and Can't make it answers. Runs in a goroutine to avoid
// blocking the HTTP response.
func (h *Handler) sendRSVPEmails(ctx context.Context, session *Session, mc mailCampaign, members []campaigns.CampaignMember) {
	session = h.svc.NightToAsk(ctx, session)
	night := ""
	if session.IsRecurring {
		night = strPtrVal(session.ScheduledDate)
	}
	subject := fmt.Sprintf("Game night: %s — %s", session.Name, mc.Name)
	from := mc.senderAmong(members, session.CreatedBy, h.resolveDisplayName(ctx, session.CreatedBy))
	for _, m := range members {
		if m.Email == "" || !h.emailWanted(ctx, m.UserID, notifyprefs.GameNightInvites) {
			continue
		}
		tokens, err := h.svc.CreateRSVPTokens(ctx, session.ID, m.UserID, night)
		if err != nil {
			slog.Warn("failed to create rsvp tokens", slog.Any("error", err), slog.String("user_id", m.UserID))
			continue
		}
		zone := h.memberZone(ctx, m.UserID)
		line := "The date isn't set yet. Can you make it?"
		if when := memberWhen(session, zone); when != "" {
			line = when + ". Can you make it?"
		}
		msg := h.message(mc, notifyprefs.GameNightInvites, session.Name)
		msg.Lines = []string{line}
		msg.Stub = ticketStub(session, zone)
		msg.Sender = from
		msg.Answers = h.rsvpAnswers(tokens)
		msg.Links = []email.Answer{{Label: "Suggest another time", URL: h.baseURL + "/rsvp/" + tokens.Suggest + "/suggest"}}
		msg.Small = linksExpire
		if err := h.sendMessage(ctx, mc, m.Email, subject, msg); err != nil {
			slog.Warn("failed to send rsvp email",
				slog.Any("error", err),
				slog.String("to", m.Email),
				slog.String("session_id", session.ID),
			)
		}
	}
}

// --- RSVP Token Redemption ---

// RedeemRSVPToken renders the confirm interstitial for a one-click RSVP token.
// GET /rsvp/:token — no auth required, token is the credential. GET is a pure
// read: it validates the token and shows a POST form; ApplyRSVPToken records
// the RSVP, so a mail scanner prefetching the link can't auto-RSVP.
func (h *Handler) RedeemRSVPToken(c *echo.Context) error {
	tokenStr := c.Param("token")
	if tokenStr == "" {
		return middleware.Render(c, http.StatusBadRequest, LinkResultPage("This link doesn't work", "The address is cut short. Open the link from the email again."))
	}
	token, err := h.svc.ValidateRSVPToken(c.Request().Context(), tokenStr)
	if err != nil {
		msg := apperror.UserMessage(err, "This link doesn't work any more.")
		return middleware.Render(c, http.StatusOK, LinkResultPage("Your answer wasn't saved", msg))
	}
	if !h.tokenUserStillBelongs(c.Request().Context(), token) {
		return middleware.Render(c, http.StatusOK, LinkResultPage("Your answer wasn't saved",
			"You're no longer a member of this campaign, so this link can't be used."))
	}
	label := rsvpActionLabel(token.Action)
	return middleware.Render(c, http.StatusOK, LinkConfirmPage("Confirm your answer",
		fmt.Sprintf("You're answering “%s”. Nothing is saved until you press the button.", label),
		fmt.Sprintf("/rsvp/%s", tokenStr), "Confirm: "+label, middleware.GetCSRFToken(c)))
}

// ApplyRSVPToken applies a one-click RSVP and consumes the token.
// POST /rsvp/:token — the state-changing half of the token flow.
func (h *Handler) ApplyRSVPToken(c *echo.Context) error {
	tokenStr := c.Param("token")
	if tokenStr == "" {
		return middleware.Render(c, http.StatusBadRequest, LinkResultPage("This link doesn't work", "The address is cut short. Open the link from the email again."))
	}
	// A link cannot outlive the access that justified it: the token is
	// resolved and the roster re-checked BEFORE anything is applied, exactly
	// as /proposals/respond/:token and /calendar-rsvp/:token do, so a player
	// removed from the campaign cannot still apply a stale RSVP link.
	preToken, err := h.svc.ValidateRSVPToken(c.Request().Context(), tokenStr)
	if err != nil {
		msg := apperror.UserMessage(err, "This link doesn't work any more.")
		return middleware.Render(c, http.StatusOK, LinkResultPage("Your answer wasn't saved", msg))
	}
	if !h.tokenUserStillBelongs(c.Request().Context(), preToken) {
		return middleware.Render(c, http.StatusOK, LinkResultPage("Your answer wasn't saved",
			"You're no longer a member of this campaign, so this link can't be used."))
	}
	token, err := h.svc.ApplyRSVPToken(c.Request().Context(), tokenStr)
	if err != nil {
		msg := apperror.UserMessage(err, "This link doesn't work any more.")
		return middleware.Render(c, http.StatusOK, LinkResultPage("Your answer wasn't saved", msg))
	}
	return middleware.Render(c, http.StatusOK, LinkResultPage("Your answer is saved",
		fmt.Sprintf("You answered “%s”. You can close this page.", rsvpActionLabel(token.Action))))
}

// rsvpActionLabel renders an RSVP action for the confirm interstitial.
func rsvpActionLabel(action string) string {
	switch action {
	case RSVPDeclined:
		return "Can't make it"
	case RSVPTentative:
		return "Maybe"
	default:
		return "Going"
	}
}

// tokenUserStillBelongs reports whether an RSVP token's user is STILL a member
// of the campaign the token's session belongs to.
//
// FAIL-CLOSED throughout: a missing session, a lookup error, a nil member lister
// — all deny. The campaign is derived from the token's own session, never from a
// URL, because the token is the credential and there is no campaign in the path
// on the public /rsvp/:token route.
func (h *Handler) tokenUserStillBelongs(ctx context.Context, token *RSVPToken) bool {
	if token == nil {
		return false
	}
	session, err := h.svc.GetSession(ctx, token.SessionID)
	if err != nil || session == nil {
		return false
	}
	return h.isCampaignMember(ctx, session.CampaignID, token.UserID)
}

// isCampaignMember reports whether userID is currently a member of campaignID.
// FAIL-CLOSED: a nil lister or a lookup error denies. Used by the public
// token routes to enforce current membership before applying.
func (h *Handler) isCampaignMember(ctx context.Context, campaignID, userID string) bool {
	if h.memberLister == nil {
		return false
	}
	members, err := h.memberLister.ListMembers(ctx, campaignID)
	if err != nil {
		return false
	}
	for _, m := range members {
		if m.UserID == userID {
			return true
		}
	}
	return false
}

// --- Calendar feed (operator answer #1: a private, replaceable per-member
// link into the member's own calendar app, on for every campaign by default,
// owner can switch off) ---

// GetFeedSettingsAPI reports whether this campaign's calendar feed is on.
// GET /campaigns/:id/sessions/feed-settings
func (h *Handler) GetFeedSettingsAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	enabled, err := h.svc.IsCalendarFeedEnabled(c.Request().Context(), cc.Campaign.ID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]bool{"enabled": enabled})
}

// SetFeedSettingsAPI is the owner's campaign-wide kill switch.
// PUT /campaigns/:id/sessions/feed-settings
func (h *Handler) SetFeedSettingsAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(c.Request().Body).Decode(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	if err := h.svc.SetCalendarFeedEnabled(c.Request().Context(), cc.Campaign.ID, req.Enabled); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// GetFeedTokenAPI returns (creating on first call) the caller's own private
// feed URL.
// POST /campaigns/:id/sessions/feed/token
func (h *Handler) GetFeedTokenAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	userID := auth.GetUserID(c)
	tok, err := h.svc.GetOrCreateFeedToken(c.Request().Context(), cc.Campaign.ID, userID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]string{"url": "/sessions/feed/" + tok.Token + ".ics"})
}

// ReplaceFeedTokenAPI mints a new token and drops the old one at once — "if
// it gets out, replace it: the old link stops working immediately."
// POST /campaigns/:id/sessions/feed/token/replace
func (h *Handler) ReplaceFeedTokenAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	userID := auth.GetUserID(c)
	tok, err := h.svc.ReplaceFeedToken(c.Request().Context(), cc.Campaign.ID, userID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]string{"url": "/sessions/feed/" + tok.Token + ".ics"})
}

// GameNightFeedICS serves one member's private game-night feed as an ICS
// subscription. Public — the token IS the credential, mirroring /rsvp/:token
// — so an unknown token and a campaign-disabled feed both answer a plain 404
// rather than distinguishing "wrong token" from "turned off" to a stranger.
// GET /sessions/feed/:token(.ics)
func (h *Handler) GameNightFeedICS(c *echo.Context) error {
	tokenStr := strings.TrimSuffix(c.Param("token"), ".ics")
	campaignID, userID, err := h.svc.ResolveFeedToken(c.Request().Context(), tokenStr)
	if err != nil {
		return c.String(http.StatusNotFound, "not found")
	}
	// This token has no expiry (unlike a session RSVP token), so a member
	// removed from the campaign after subscribing must be re-checked on
	// every fetch — otherwise their calendar app keeps pulling every planned
	// session indefinitely. Checked BEFORE any session data is read (see
	// ResolveFeedToken/ListFeedSessions' split), fails closed like every
	// other token route.
	if !h.isCampaignMember(c.Request().Context(), campaignID, userID) {
		return c.String(http.StatusNotFound, "not found")
	}
	sessions, err := h.svc.ListFeedSessions(c.Request().Context(), campaignID)
	if err != nil {
		return c.String(http.StatusNotFound, "not found")
	}
	c.Response().Header().Set("Content-Type", "text/calendar; charset=utf-8")
	c.Response().Header().Set("Cache-Control", "private, no-store")
	return c.String(http.StatusOK, h.svc.BuildFeedICS(sessions))
}

// --- "Suggest another time" (the third RSVP email-link fix: the token is
// consumed only AFTER the suggestion validates, never before) ---

// RedeemSuggestToken shows the suggest-a-time form for an emailed
// "Suggest another time" link. Read-only — nothing is written until the form
// is submitted, matching every other token route's GET-confirm/POST-apply
// split (a mail scanner's background GET must never act).
// GET /rsvp/:token/suggest
func (h *Handler) RedeemSuggestToken(c *echo.Context) error {
	tokenStr := c.Param("token")
	token, err := h.svc.ValidateRSVPToken(c.Request().Context(), tokenStr)
	if err != nil || token.Action != RSVPActionSuggest {
		return middleware.Render(c, http.StatusOK, LinkResultPage("This link doesn't work",
			"This link is invalid, has expired, or has already been used."))
	}
	// Same re-check every other token route in this file makes: a link
	// cannot outlive the access that justified it. Without this, a member
	// removed from the campaign (or a link for a since-deleted session)
	// could still submit a suggestion and notify the organizer.
	if !h.tokenUserStillBelongs(c.Request().Context(), token) {
		return middleware.Render(c, http.StatusOK, LinkResultPage("This link doesn't work",
			"You're no longer a member of this campaign, so this link can't be used."))
	}
	return middleware.Render(c, http.StatusOK, SuggestTimePage(
		fmt.Sprintf("/rsvp/%s/suggest", tokenStr), middleware.GetCSRFToken(c)))
}

// ApplySuggestToken records the suggestion — see
// SessionService.ValidateAndRecordSuggestion for the validate-before-consume
// ordering — and tells the organizer.
// POST /rsvp/:token/suggest
func (h *Handler) ApplySuggestToken(c *echo.Context) error {
	tokenStr := c.Param("token")

	preToken, err := h.svc.ValidateRSVPToken(c.Request().Context(), tokenStr)
	if err != nil || preToken.Action != RSVPActionSuggest {
		return middleware.Render(c, http.StatusOK, LinkResultPage("Your suggestion wasn't sent",
			"This link is invalid, has expired, or has already been used."))
	}
	if !h.tokenUserStillBelongs(c.Request().Context(), preToken) {
		return middleware.Render(c, http.StatusOK, LinkResultPage("Your suggestion wasn't sent",
			"You're no longer a member of this campaign, so this link can't be used."))
	}

	date := c.FormValue("date")
	var timeVal, note *string
	if v := c.FormValue("time"); v != "" {
		timeVal = &v
	}
	if v := c.FormValue("note"); v != "" {
		note = &v
	}

	suggestion, err := h.svc.ValidateAndRecordSuggestion(c.Request().Context(), tokenStr, date, timeVal, note)
	if err != nil {
		msg := apperror.UserMessage(err, "This link doesn't work any more.")
		return middleware.Render(c, http.StatusOK, LinkResultPage("Your suggestion wasn't sent", msg))
	}

	if sess, sErr := h.svc.GetSession(c.Request().Context(), suggestion.SessionID); sErr == nil && sess != nil {
		msg := fmt.Sprintf("A player suggested a different time for %q.", sess.Name)
		link := "/campaigns/" + sess.CampaignID + "/sessions/" + sess.ID
		if nErr := h.svc.NotifyUsers(c.Request().Context(), []string{sess.CreatedBy}, sess.CampaignID,
			NotifSessionRescheduleSuggested, msg, link); nErr != nil {
			slog.Error("notifying organizer of a suggested time", slog.String("error", nErr.Error()))
		}
	}

	return middleware.Render(c, http.StatusOK, LinkResultPage("Your suggestion is sent",
		"Thanks. The organizer has been told. You can close this page."))
}

// --- Helpers ---

// requireSessionInCampaign fetches a session and verifies it belongs to the campaign.
func (h *Handler) requireSessionInCampaign(c *echo.Context, sessionID, campaignID string) (*Session, error) {
	return middleware.RequireInCampaign(c.Request().Context(), h.svc.GetSession, sessionID, campaignID, "session")
}
