package sessions

// Game-night RSVP business logic: soft delete/restore with
// "needs to check again" flagging, per-occurrence RSVPs on a recurring
// session, the Director's own tally-exclusion switch, the "suggest another
// time" validate-before-consume flow, and the private calendar feed.
//
// Division of labor matches this plugin's existing pattern (see
// ConfirmProposalWinner's own doc comment): this file enumerates WHO needs
// telling and returns their ids; the HANDLER is the one that calls
// NotifyUsers / sends email, because member-directory and notification
// wording are handler-layer, campaign-facing concerns.

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/timeutil"
)

// --- InviteAllWithStatus ---------------------------------------------------

// InviteAllWithStatus is InviteAll generalized to any starting status. Used
// to carry a confirmed proposal's winning-option yes-voters in as
// "carried_yes" (they still owe an explicit confirm) rather than plain
// "invited".
func (s *sessionService) InviteAllWithStatus(ctx context.Context, sessionID string, userIDs []string, status string) error {
	for _, userID := range userIDs {
		if err := s.repo.AddAttendee(ctx, sessionID, userID, status); err != nil {
			return apperror.NewInternal(fmt.Errorf("inviting user %s as %s: %w", userID, status, err))
		}
	}
	return nil
}

// --- soft delete / restore / move, with needs-recheck flagging -----------

// cancelOrDeleteSession is DeleteSession's body, named to make its actual
// effect (soft-delete, not destroy) obvious at the call site.
//
// A recurring session's responses live in session_occurrence_rsvps (one row
// per night) rather than session_attendees, so BOTH stores are checked and
// flagged; a manual/non-recurring session only ever populates the first.
func (s *sessionService) cancelOrDeleteSession(ctx context.Context, id string) ([]string, error) {
	session, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}

	responded, err := s.respondedUserIDs(ctx, session)
	if err != nil {
		return nil, err
	}
	if err := s.flagNeedsRecheck(ctx, session); err != nil {
		return nil, err
	}

	if err := s.repo.SoftDeleteSession(ctx, id); err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("deleting session: %w", err))
	}
	// Answers stay flagged either way, but nobody is told a night that has
	// already been played is cancelled.
	if _, upcoming := upcomingNight(session, s.today()); !upcoming {
		return nil, nil
	}
	return responded, nil
}

// RestoreSession undoes a soft delete and returns the same "who had
// responded" set as DeleteSession, for a symmetrical re-notify ("this session
// is back on"). changed is false when another restore got there first; the
// caller must then announce nothing, or the night's people hear it twice.
func (s *sessionService) RestoreSession(ctx context.Context, id string) (*Session, []string, bool, error) {
	changed, err := s.repo.RestoreSession(ctx, id)
	if err != nil {
		return nil, nil, false, apperror.NewInternal(fmt.Errorf("restoring session: %w", err))
	}
	session, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, nil, false, err
	}
	if !changed {
		return session, nil, false, nil
	}
	if _, upcoming := upcomingNight(session, s.today()); !upcoming {
		return session, nil, true, nil
	}
	responded, err := s.respondedUserIDs(ctx, session)
	if err != nil {
		return nil, nil, false, err
	}
	return session, responded, true, nil
}

// RestoreAndAnnounce restores a deleted session of this campaign and tells
// everyone who had answered before it was cancelled that it's back on, so a
// stale "cancelled" notification isn't the last word they saw.
func (s *sessionService) RestoreAndAnnounce(ctx context.Context, campaignID, id string) (*Session, error) {
	// FindByID filters deleted sessions out, so the campaign check reads
	// through the one path that can see them.
	existing, err := s.repo.FindByIDIncludingDeleted(ctx, id)
	if err != nil {
		return nil, err
	}
	if existing.CampaignID != campaignID {
		return nil, apperror.NewNotFound("session not found")
	}
	if _, err := s.repo.FindByID(ctx, id); err == nil {
		return nil, apperror.NewNotFound("that game night isn't in the Trash")
	}
	sess, responded, changed, err := s.RestoreSession(ctx, id)
	if err != nil {
		return nil, err
	}
	if !changed {
		// Two restores passed the check above together; the other one won
		// and is announcing it.
		return nil, apperror.NewNotFound("that game night isn't in the Trash")
	}
	if len(responded) > 0 {
		msg := "\"" + sess.Name + "\" is back on."
		link := "/campaigns/" + campaignID + "/sessions/" + sess.ID
		if nErr := s.NotifyUsers(ctx, responded, campaignID, NotifSessionRestored, msg, link); nErr != nil {
			slog.Error("notifying responded members of a restored session", slog.String("error", nErr.Error()))
		}
	}
	return sess, nil
}

// NightChangeAudience says who a cancel, move or back-on email goes to. A
// night that is over gets none, and a repeating series is announced by its
// next night, to those who answered a night still to come, so a long-time
// player's old answers neither earn them a notice nor put the series' first
// date in it.
func (s *sessionService) NightChangeAudience(ctx context.Context, sess *Session) (*NightAudience, error) {
	today := s.today()
	date, upcoming := upcomingNight(sess, today)
	if !upcoming {
		return nil, nil
	}
	ids, err := s.repo.ListGoingOrMaybeUserIDs(ctx, sess.ID, today)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("listing going or maybe: %w", err))
	}
	night := *sess
	if sess.IsRecurring && date != "" {
		night.ScheduledDate = &date
	}
	return &NightAudience{UserIDs: ids, Night: &night}, nil
}

// ListTrashedSessions lists the campaign's deleted sessions for the Trash.
func (s *sessionService) ListTrashedSessions(ctx context.Context, campaignID string) ([]TrashedSession, error) {
	return s.repo.ListDeleted(ctx, campaignID)
}

// PurgeTrashedSessions removes for good sessions deleted before cutoff.
func (s *sessionService) PurgeTrashedSessions(ctx context.Context, cutoff time.Time) (int, error) {
	return s.repo.PurgeDeletedBefore(ctx, cutoff)
}

// MoveSession performs UpdateSession's exact partial update, then — only when
// the stored schedule actually changed AND the session already carries
// responses — flags those responses "needs to check again" (never clears
// them) and returns who to notify. It never fires on an edit that leaves the
// schedule untouched (e.g. a recap save or a Mark Complete), because nobody
// needs to re-check an answer to a night that didn't move.
func (s *sessionService) MoveSession(ctx context.Context, id string, input UpdateSessionInput) (*Session, []string, error) {
	before, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	was := *before

	// Judged on the date being saved. A person's edit is refused here rather
	// than in UpdateSession, which a backup restore also writes through and
	// which must put back any status the backup holds.
	saved := &Session{ScheduledDate: input.ScheduledDate.Ptr(before.ScheduledDate), ScheduledTZ: input.ScheduledTZ.Ptr(before.ScheduledTZ)}
	if before.Status == StatusPlanned && input.Status.Val("") == StatusCompleted && notYetPlayed(saved, s.now()) {
		return nil, nil, apperror.NewConflict(nightStillAheadMessage)
	}

	next, err := s.UpdateSession(ctx, id, input)
	if err != nil {
		return nil, nil, err
	}
	if s.played != nil && was.Status == StatusPlanned && input.Status.Val("") == StatusCompleted {
		// The night is saved, so what follows from it must not fail the edit.
		if err := s.played.NightPlayed(ctx, was.CampaignID); err != nil {
			slog.Warn("sessions: night played not passed on", slog.String("session_id", id), slog.Any("error", err))
		}
	}

	after, err := s.repo.FindByID(ctx, id)
	if err != nil {
		// The row is gone (e.g. a "Mark Complete" that generated a NEXT
		// occurrence still leaves the original row in place, so this really
		// only happens on a genuine lookup failure) — nothing to flag.
		return next, nil, nil
	}
	if !scheduleMoved(&was, after) {
		return next, nil, nil
	}
	// Correcting the date of a night already played asks nobody anything.
	_, wasAhead := upcomingNight(&was, s.today())
	if _, isAhead := upcomingNight(after, s.today()); !wasAhead && !isAhead {
		return next, nil, nil
	}

	responded, err := s.respondedUserIDs(ctx, after)
	if err != nil {
		return next, nil, err
	}
	if err := s.flagNeedsRecheck(ctx, after); err != nil {
		return next, nil, err
	}
	return next, responded, nil
}

// respondedUserIDs collects who has already answered a session, from BOTH
// stores it might use. A recurring session's answers are NOT exclusively in
// session_occurrence_rsvps: the shipped RSVP control (a bare {status} POST)
// still writes to session_attendees regardless of IsRecurring — only a
// caller that explicitly sends note/occurrenceDate engages the per-occurrence
// path (see UpdateRSVPDetailed) — so checking occurrence rows alone would
// silently miss every answer given through the ordinary RSVP buttons on a
// recurring session, and a cancel/delete would notify nobody.
func (s *sessionService) respondedUserIDs(ctx context.Context, session *Session) ([]string, error) {
	attendeeIDs, err := s.repo.ListRespondedUserIDs(ctx, session.ID)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("listing responders: %w", err))
	}
	if !session.IsRecurring {
		return attendeeIDs, nil
	}
	occurrenceIDs, err := s.repo.ListAllOccurrenceRespondedUserIDs(ctx, session.ID)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("listing occurrence responders: %w", err))
	}
	seen := make(map[string]bool, len(attendeeIDs)+len(occurrenceIDs))
	out := make([]string, 0, len(attendeeIDs)+len(occurrenceIDs))
	for _, id := range attendeeIDs {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, id := range occurrenceIDs {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out, nil
}

// flagNeedsRecheck marks every existing answer "needs to check again" in
// BOTH stores — see respondedUserIDs' doc comment for why a recurring
// session's answers are not exclusively in the per-occurrence table.
func (s *sessionService) flagNeedsRecheck(ctx context.Context, session *Session) error {
	if err := s.repo.MarkSeriesNeedsRecheck(ctx, session.ID); err != nil {
		return apperror.NewInternal(fmt.Errorf("flagging responses: %w", err))
	}
	if !session.IsRecurring {
		return nil
	}
	if err := s.repo.MarkAllOccurrencesNeedsRecheck(ctx, session.ID); err != nil {
		return apperror.NewInternal(fmt.Errorf("flagging occurrence responses: %w", err))
	}
	return nil
}

func strPtrVal(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// --- per-occurrence RSVP + notes + tally exclusion ------------------------

// notePatchToRepoNote converts the service-boundary patch.Field into the
// repository's plain *string note contract: nil means the caller never
// mentioned a note at all (repo methods that accept it treat that as
// "preserve"), a non-nil pointer means the caller means to set-or-clear it
// (an explicit null becomes a pointer to "", which every repo note-setter
// treats as a clear).
func notePatchToRepoNote(note patch.Field[string]) *string {
	if !note.Present() {
		return nil
	}
	if note.IsNull() {
		empty := ""
		return &empty
	}
	v, _ := note.Get()
	return &v
}

// nextUpcomingOccurrenceDate returns the next occurrence date on/after today
// for a recurring session, or "" when the series has none left, counting
// occurrences from the series start with occurrenceAt so monthly dates do not
// drift. It jumps straight to the last night before today
// (occurrenceIndexBefore), so a series that began decades ago costs the same
// as one that began last week; the walk after the jump is capped so a
// pathological recurrence config can never spin unbounded.
func nextUpcomingOccurrenceDate(session *Session, today string) string {
	if session.ScheduledDate == nil || *session.ScheduledDate == "" || session.RecurrenceType == nil {
		return ""
	}
	// A played row stands for its own night; the later ones are on the row
	// that took the series over.
	if session.Status == StatusCompleted {
		if d := *session.ScheduledDate; d >= today && !session.Skipped[d] {
			return d
		}
		return ""
	}
	end := strPtrVal(session.RecurrenceEndDate)
	first := 0
	if *session.ScheduledDate < today {
		first = occurrenceIndexBefore(session, today)
	}
	for i := first; i <= first+520; i++ {
		cur := occurrenceAt(session, i)
		if cur == "" || (end != "" && cur > end) {
			return ""
		}
		if cur >= today && !session.Skipped[cur] {
			return cur
		}
	}
	return ""
}

// nextNightToAnswer is the night an answer that names none is for: the next
// one still ahead or being played. today() holds a night's day open until it
// has ended everywhere, so the morning after a game it is still last night's,
// and an answer given then means the next one.
func (s *sessionService) nextNightToAnswer(session *Session) string {
	date := nextUpcomingOccurrenceDate(session, s.today())
	if !nightEnded(session, date, s.now()) {
		return date
	}
	day, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date
	}
	return nextUpcomingOccurrenceDate(session, day.AddDate(0, 0, 1).Format("2006-01-02"))
}

// nightEnded reports whether a series' night on date is over: 12 hours after
// it starts, or 30 hours after its day does when it has no time.
func nightEnded(session *Session, date string, now time.Time) bool {
	return NightOver(date, strPtrVal(session.ScheduledTime), strPtrVal(session.ScheduledTZ), now)
}

// NightOver is nightEnded for a caller that holds a night rather than its
// series, so every list moves on to the next date at the same moment.
func NightOver(date, hhmm, tz string, now time.Time) bool {
	at, ok := nightInstant(date, hhmm, tz)
	if !ok {
		return false
	}
	// An untimed night's instant is already the end of its day.
	over := 12 * time.Hour
	if hhmm == "" {
		over = untimedNight - 24*time.Hour
	}
	return !now.Before(at.Add(over))
}

// isSeries reports whether a session's answers are asked date by date.
func isSeries(s *Session) bool {
	return s.IsRecurring && s.RecurrenceType != nil && strPtrVal(s.ScheduledDate) != ""
}

// answersAsk reports whether an answer for the named date settles the
// session's "are you coming?" ask. A series asks about its next night only,
// so an answer about a later one leaves the ask standing. "" names the next.
func (s *sessionService) answersAsk(session *Session, date string) bool {
	return date == "" || !isSeries(session) || date == s.nextNightToAnswer(session)
}

// mailedNight is the night of a series a mailed link answers: the one its
// email named, whenever it is pressed. ok is false when the series no longer
// has that night, because an old email must not answer another one. A link
// made before nights were kept answers the one that was next when it was
// mailed. "" is a one-off night, or a series with no dates.
func mailedNight(session *Session, token *RSVPToken) (night string, ok bool) {
	if !session.IsRecurring {
		// A series since turned into one night is that night only if its date is.
		return "", token.Night == "" || token.Night == strPtrVal(session.ScheduledDate)
	}
	if token.Night == "" {
		return nextUpcomingOccurrenceDate(session, nightsToday(token.CreatedAt)), true
	}
	return token.Night, len(occurrenceDates(*session, token.Night, token.Night)) > 0
}

// NightToAsk is the game night an invite email should name: for a series, a
// copy dated its next night to answer, since the row holds only its first and
// that can be over or moved off it. The row is read again for the nights
// moved off it, which a session just made or already re-dated doesn't carry.
func (s *sessionService) NightToAsk(ctx context.Context, session *Session) *Session {
	if !session.IsRecurring {
		return session
	}
	row, err := s.repo.FindByID(ctx, session.ID)
	if err != nil || row == nil {
		return session
	}
	date := s.nextNightToAnswer(row)
	if date == "" {
		return session
	}
	night := *session
	night.ScheduledDate = &date
	return &night
}

// nightAnswered is the night of a series an answer is for: the one named,
// which must be one of its nights, or the next one when none is named.
func (s *sessionService) nightAnswered(session *Session, occurrenceDate *string) (string, error) {
	if named := strPtrVal(occurrenceDate); named != "" {
		if len(occurrenceDates(*session, named, named)) == 0 {
			return "", apperror.NewBadRequest("that date is not one of this game night's dates")
		}
		return named, nil
	}
	date := s.nextNightToAnswer(session)
	if date == "" {
		return "", apperror.NewBadRequest("this game night has no night left to answer for")
	}
	return date, nil
}

// UpdateRSVPDetailed is the game-night-aware sibling of UpdateRSVP (which is
// untouched — this does not replace it, and the two share no code, so
// UpdateRSVP's existing test coverage keeps proving its exact prior
// behavior). A non-recurring session's answer still lands in
// session_attendees exactly as before; a recurring session's lands in
// session_occurrence_rsvps, keyed to the given night (or the next upcoming
// one when the caller doesn't say which).
func (s *sessionService) UpdateRSVPDetailed(ctx context.Context, sessionID, userID, status string, occurrenceDate *string, note patch.Field[string]) error {
	switch status {
	case RSVPAccepted, RSVPDeclined, RSVPTentative:
		// Valid — same accepted set as UpdateRSVP. "invited" and
		// "carried_yes" are system-assigned states, never a member-submitted
		// value, exactly like today's "invited" restriction.
	default:
		return apperror.NewBadRequest("invalid RSVP status: must be accepted, declined, or tentative")
	}

	noteVal := notePatchToRepoNote(note)
	// Matches session_attendees.note / session_occurrence_rsvps.note
	// VARCHAR(140) — reject an over-length note here, before any write,
	// rather than letting the column reject it after the status write has
	// already committed.
	if noteVal != nil && utf8.RuneCountInString(*noteVal) > 140 {
		return apperror.NewValidation("the note must be at most 140 characters")
	}
	if occurrenceDate != nil && *occurrenceDate != "" {
		if _, err := time.Parse("2006-01-02", *occurrenceDate); err != nil {
			return apperror.NewValidation("occurrenceDate must be a valid YYYY-MM-DD date")
		}
	}

	session, err := s.repo.FindByID(ctx, sessionID)
	if err != nil {
		return err
	}

	if session.IsRecurring {
		occDate, err := s.nightAnswered(session, occurrenceDate)
		if err != nil {
			return err
		}
		return s.repo.UpsertOccurrenceRSVP(ctx, sessionID, userID, occDate, status, noteVal)
	}

	if err := s.repo.UpdateAttendeeStatus(ctx, sessionID, userID, status); err != nil {
		return err
	}
	if noteVal != nil {
		if err := s.repo.SetAttendeeNote(ctx, sessionID, userID, noteVal); err != nil {
			return err
		}
	}
	return nil
}

// ListOccurrenceAttendees returns one night's roster for a recurring session.
func (s *sessionService) ListOccurrenceAttendees(ctx context.Context, sessionID, occurrenceDate string) ([]OccurrenceRSVP, error) {
	rsvps, err := s.repo.ListOccurrenceRSVPs(ctx, sessionID, occurrenceDate)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("listing occurrence rsvps: %w", err))
	}
	return rsvps, nil
}

// SetExcludedFromCount is the Director's own "I still count as a member of
// the table, but leave me out of the going/total tally" switch (operator
// answer #3: "The Director counts in a game night's answers like any member,
// with a switch to leave themselves out."). Self-only and organizer/owner-only
// by design — this is not a way to exclude ANOTHER member's answer from the
// count, which would misrepresent who is actually coming.
func (s *sessionService) SetExcludedFromCount(ctx context.Context, sessionID, userID string, isCampaignOwner, excluded bool, occurrenceDate *string) error {
	session, err := s.repo.FindByID(ctx, sessionID)
	if err != nil {
		return err
	}
	if session.CreatedBy != userID && !isCampaignOwner {
		return apperror.NewForbidden("only the session organizer or the campaign owner may set this")
	}

	if session.IsRecurring {
		occDate, err := s.nightAnswered(session, occurrenceDate)
		if err != nil {
			return err
		}
		return s.repo.SetOccurrenceExcluded(ctx, sessionID, userID, occDate, excluded)
	}
	return s.repo.SetAttendeeExcluded(ctx, sessionID, userID, excluded)
}

// --- "suggest another time" ------------------------------------------------

// ValidateAndRecordSuggestion validates the suggested date/time BEFORE
// consuming the suggestion token, so a bad submission (malformed or past
// date) does not burn the single-use link.
//
// Order, mirroring ApplyRSVPToken's own consume-then-apply reasoning but with
// validation moved in FRONT of consumption:
//  1. resolve the token and check it exists, is unexpired, unused, and is
//     actually a "suggest" action token — a read, nothing written yet.
//  2. validate the submitted date/time — a read, nothing written yet.
//  3. ONLY once both pass, mark the token used (the same atomic
//     `used_at IS NULL` guard every other token route relies on).
//  4. record the suggestion.
//
// A failure at step 1 or 2 leaves the token untouched, so the member can
// correct their input and resubmit the SAME link. A lost race at step 3
// (ErrRSVPTokenSpent) stops before step 4, so a spent token can never gain a
// second suggestion row.
func (s *sessionService) ValidateAndRecordSuggestion(ctx context.Context, tokenStr, suggestedDate string, suggestedTime, note *string) (*RescheduleSuggestion, error) {
	token, err := s.repo.FindRSVPToken(ctx, tokenStr)
	if err != nil {
		return nil, err
	}
	if token.Action != RSVPActionSuggest {
		return nil, apperror.NewBadRequest("this link cannot be used to suggest a different time")
	}
	if token.UsedAt != nil {
		return nil, apperror.NewBadRequest("this link has already been used")
	}
	if time.Now().UTC().After(token.ExpiresAt) {
		return nil, apperror.NewBadRequest("this link has expired")
	}

	parsedDate, err := time.Parse("2006-01-02", strings.TrimSpace(suggestedDate))
	if err != nil {
		return nil, apperror.NewValidation("please enter a valid date")
	}
	today := time.Now().UTC().Truncate(24 * time.Hour)
	if parsedDate.Before(today) {
		return nil, apperror.NewValidation("the suggested date can't be in the past")
	}
	// Normalize (trim) BEFORE both validating and storing — the earlier
	// version validated a trimmed copy but stored the caller's raw,
	// untrimmed pointer, so a value like " 19:00 " passed validation here and
	// then failed the VARCHAR(5) column write AFTER the token was already
	// consumed, which is exactly the bug this method exists to avoid.
	var cleanTime *string
	if suggestedTime != nil {
		if t := strings.TrimSpace(*suggestedTime); t != "" {
			if _, err := time.Parse("15:04", t); err != nil {
				return nil, apperror.NewValidation("please enter a valid time")
			}
			cleanTime = &t
		}
	}
	var cleanNote *string
	if note != nil {
		if n := strings.TrimSpace(*note); n != "" {
			// Matches session_reschedule_suggestions.note VARCHAR(140) — an
			// over-length note must fail HERE, before the token is
			// consumed, not as a column-width error after it.
			if utf8.RuneCountInString(n) > 140 {
				return nil, apperror.NewValidation("the note must be at most 140 characters")
			}
			cleanNote = &n
		}
	}

	if err := s.repo.MarkRSVPTokenUsed(ctx, tokenStr); err != nil {
		if err == ErrRSVPTokenSpent {
			return nil, err
		}
		return nil, apperror.NewInternal(fmt.Errorf("marking suggestion token used: %w", err))
	}

	suggestion := &RescheduleSuggestion{
		SessionID:     token.SessionID,
		UserID:        token.UserID,
		SuggestedDate: parsedDate.Format("2006-01-02"),
		SuggestedTime: cleanTime,
		Note:          cleanNote,
		CreatedAt:     time.Now().UTC(),
	}
	if err := s.repo.CreateRescheduleSuggestion(ctx, suggestion); err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("recording suggestion: %w", err))
	}
	return suggestion, nil
}

// --- calendar feed ----------------------------------------------------------

func (s *sessionService) GetOrCreateFeedToken(ctx context.Context, campaignID, userID string) (*CalendarFeedToken, error) {
	tok, err := s.repo.GetOrCreateFeedToken(ctx, campaignID, userID)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("getting feed token: %w", err))
	}
	return tok, nil
}

func (s *sessionService) ReplaceFeedToken(ctx context.Context, campaignID, userID string) (*CalendarFeedToken, error) {
	tok, err := s.repo.ReplaceFeedToken(ctx, campaignID, userID)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("replacing feed token: %w", err))
	}
	return tok, nil
}

func (s *sessionService) IsCalendarFeedEnabled(ctx context.Context, campaignID string) (bool, error) {
	enabled, err := s.repo.IsCalendarFeedEnabled(ctx, campaignID)
	if err != nil {
		return false, apperror.NewInternal(fmt.Errorf("reading feed settings: %w", err))
	}
	return enabled, nil
}

func (s *sessionService) SetCalendarFeedEnabled(ctx context.Context, campaignID string, enabled bool) error {
	if err := s.repo.SetCalendarFeedEnabled(ctx, campaignID, enabled); err != nil {
		return apperror.NewInternal(fmt.Errorf("setting feed enabled: %w", err))
	}
	return nil
}

// ResolveFeedToken is the read behind the public feed route's credential
// check: the token IS the credential (mirrors /rsvp/:token), so a missing or
// unknown token and a campaign-disabled feed both fail the SAME way —
// apperror.NewNotFound — so the route can return one plain 404 either way
// rather than distinguishing "wrong token" from "turned off" to an
// unauthenticated caller.
//
// Deliberately does NOT list any session data: a feed token has no natural
// expiry, so the HANDLER must re-check that the token's user is STILL a
// campaign member before calling ListFeedSessions, or a removed member's
// subscribed calendar app would keep pulling every planned session's name,
// date and time. Splitting the credential check from the data read keeps
// that failure mode away from the data entirely.
func (s *sessionService) ResolveFeedToken(ctx context.Context, tokenStr string) (campaignID, userID string, err error) {
	tok, err := s.repo.FindFeedToken(ctx, tokenStr)
	if err != nil {
		return "", "", err
	}
	enabled, err := s.repo.IsCalendarFeedEnabled(ctx, tok.CampaignID)
	if err != nil {
		return "", "", apperror.NewInternal(fmt.Errorf("reading feed settings: %w", err))
	}
	if !enabled {
		return "", "", apperror.NewNotFound("this campaign's calendar feed is turned off")
	}
	return tok.CampaignID, tok.UserID, nil
}

// ListFeedSessions returns campaignID's upcoming nights to render as an ICS
// feed, one per night of a series. Call only AFTER ResolveFeedToken has
// succeeded AND the caller has re-checked the token's user is still a campaign member — see
// ResolveFeedToken's doc comment.
func (s *sessionService) ListFeedSessions(ctx context.Context, campaignID string) ([]Session, error) {
	// A generous forward window (2 years) plus everything already past that
	// is still planned: an ICS feed subscriber's calendar app re-fetches
	// periodically, so this does not need to be exhaustive, only sufficient
	// for a subscribed app to show "what's next".
	start := s.today()
	end := time.Now().UTC().AddDate(2, 0, 0).Format("2006-01-02")
	list, err := s.repo.ListByDateRange(ctx, campaignID, start, end)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("listing feed sessions: %w", err))
	}
	// A series becomes one entry per night: the row holds only its first
	// date, and nights moved off it or past its end must not appear.
	nights := make([]Session, 0, len(list))
	for _, sess := range list {
		for _, date := range occurrenceDates(sess, start, end) {
			night := sess
			night.ScheduledDate = &date
			nights = append(nights, night)
		}
	}
	return nights, nil
}

// BuildFeedICS renders a minimal, valid RFC 5545 VCALENDAR/VEVENT block, one
// VEVENT per session. No third-party ICS library is imported anywhere in this
// repo (checked go.mod), matching the project's low-dependency style, so this
// is hand-built rather than pulling one in for ~20 lines of text.
//
// DTSTART/DTEND are computed in UTC from ScheduledDate + ScheduledTime +
// ScheduledTZ; a session with no ScheduledTZ falls back to UTC (documented
// here rather than guessing a campaign zone, since a session is not
// necessarily tied to one calendar row). A session with no ScheduledTime
// becomes an all-day VEVENT (DTSTART;VALUE=DATE), and a session with no
// ScheduledDate at all is skipped — there is nothing to put on a calendar.
func (s *sessionService) BuildFeedICS(sessions []Session) string {
	var b strings.Builder
	b.WriteString("BEGIN:VCALENDAR\r\n")
	b.WriteString("VERSION:2.0\r\n")
	b.WriteString("PRODID:-//Chronicle//Game Nights//EN\r\n")
	b.WriteString("CALSCALE:GREGORIAN\r\n")
	now := time.Now().UTC().Format("20060102T150405Z")
	for _, sess := range sessions {
		if sess.ScheduledDate == nil || *sess.ScheduledDate == "" {
			continue
		}
		b.WriteString("BEGIN:VEVENT\r\n")
		uid := sess.ID
		if sess.IsRecurring {
			uid += "-" + *sess.ScheduledDate // each night of a series is its own entry
		}
		fmt.Fprintf(&b, "UID:session-%s@chronicle\r\n", uid)
		fmt.Fprintf(&b, "DTSTAMP:%s\r\n", now)
		switch {
		case sess.ScheduledTime == nil || *sess.ScheduledTime == "":
			day := strings.ReplaceAll(*sess.ScheduledDate, "-", "")
			fmt.Fprintf(&b, "DTSTART;VALUE=DATE:%s\r\n", day)
		case sess.ScheduledTZ != nil && *sess.ScheduledTZ != "":
			// A known zone converts cleanly to a real UTC instant.
			loc := timeutil.LoadLocation(*sess.ScheduledTZ)
			start, err := time.ParseInLocation("2006-01-02 15:04", *sess.ScheduledDate+" "+*sess.ScheduledTime, loc)
			if err != nil {
				day := strings.ReplaceAll(*sess.ScheduledDate, "-", "")
				fmt.Fprintf(&b, "DTSTART;VALUE=DATE:%s\r\n", day)
				break
			}
			end := start.Add(3 * time.Hour) // no stored duration; a typical session-length default
			fmt.Fprintf(&b, "DTSTART:%s\r\n", start.UTC().Format("20060102T150405Z"))
			fmt.Fprintf(&b, "DTEND:%s\r\n", end.UTC().Format("20060102T150405Z"))
		default:
			// No stored zone (every pre-Part-C session, and any manual
			// session whose creator's zone wasn't captured): a session with
			// a time but no zone is NOT UTC — treating it as UTC would put
			// e.g. a Chicago Director's "7:00 PM" at 2:00 PM for a subscriber
			// six hours east. RFC 5545 "floating" time (no Z, no TZID) is the
			// honest representation: each subscriber's calendar app shows it
			// at face value, in ITS OWN local time, same as the organizer
			// typed it — no worse than the UTC guess, and never confidently
			// wrong by a fixed offset.
			start, err := time.Parse("2006-01-02 15:04", *sess.ScheduledDate+" "+*sess.ScheduledTime)
			if err != nil {
				day := strings.ReplaceAll(*sess.ScheduledDate, "-", "")
				fmt.Fprintf(&b, "DTSTART;VALUE=DATE:%s\r\n", day)
				break
			}
			end := start.Add(3 * time.Hour)
			fmt.Fprintf(&b, "DTSTART:%s\r\n", start.Format("20060102T150405"))
			fmt.Fprintf(&b, "DTEND:%s\r\n", end.Format("20060102T150405"))
		}
		fmt.Fprintf(&b, "SUMMARY:%s\r\n", icsEscape(sess.Name))
		b.WriteString("END:VEVENT\r\n")
	}
	b.WriteString("END:VCALENDAR\r\n")
	return b.String()
}

// icsEscape escapes the handful of characters RFC 5545 requires escaped in a
// TEXT value, so an operator-authored session name can't break the feed's
// line structure.
func icsEscape(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `,`, `\,`, `;`, `\;`, "\r\n", `\n`, "\n", `\n`, "\r", `\n`)
	return r.Replace(s)
}
