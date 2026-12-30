package sessions

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// SessionRepository defines the data access contract for session operations.
type SessionRepository interface {
	Create(ctx context.Context, campaignID string, s *Session) error
	// SkipOccurrence takes one night out of a repeating series (see
	// occurrence_skips.go).
	SkipOccurrence(ctx context.Context, sessionID, date string, movedTo *string, recapSlot string) error
	// CarrySkips copies a series row's skipped nights from fromDate on to
	// the row that continues it.
	CarrySkips(ctx context.Context, fromID, toID, fromDate string) error
	// CarryOccurrenceRSVPs copies the answers already given for a series
	// row's nights from fromDate on to the row that continues the series.
	CarryOccurrenceRSVPs(ctx context.Context, fromID, toID, fromDate string) error
	// The dated recaps of a series' later nights; see night_recaps.go.
	GetNightRecap(ctx context.Context, sessionID, date string) (*DatedRecap, error)
	ListNightRecaps(ctx context.Context, sessionID string) ([]DatedRecap, error)
	UpsertNightRecap(ctx context.Context, sessionID, date string, recap, recapHTML *string) error
	HandOnNightRecaps(ctx context.Context, fromID, toID, nextDate string) error
	SaveNightRecap(ctx context.Context, id string, night NightTarget, recap, recapHTML *string, base *int64) (RecapSaved, error)
	FindByID(ctx context.Context, id string) (*Session, error)
	// FindByIDIncludingDeleted is FindByID without the deleted_at filter —
	// used only to confirm a soft-deleted session's campaign before
	// restoring it.
	FindByIDIncludingDeleted(ctx context.Context, id string) (*Session, error)
	ListByCampaign(ctx context.Context, campaignID string) ([]Session, error)
	// ListLinkedEventIDs is every calendar event that has a night in the
	// campaign, a night in the Trash included: its link outlives deleting it,
	// so the event is not offered for a second night.
	ListLinkedEventIDs(ctx context.Context, campaignID string) ([]string, error)
	// ListDismissedEventIDs is the events whose "Not this one" was pressed.
	ListDismissedEventIDs(ctx context.Context, campaignID string) ([]string, error)
	// DismissEvent records "Not this one" for an event. Idempotent.
	DismissEvent(ctx context.Context, campaignID, eventID, userID string) error
	// RestoreEvent undoes "Not this one". Idempotent, scoped to the campaign.
	RestoreEvent(ctx context.Context, campaignID, eventID string) error
	ListByDateRange(ctx context.Context, campaignID, startDate, endDate string) ([]Session, error)
	// ListPlayedByDateRange returns the one-off sessions marked played
	// (status completed) whose date lies in [startDate, endDate].
	ListPlayedByDateRange(ctx context.Context, campaignID, startDate, endDate string) ([]Session, error)
	// ListPlannedByWorldDateRange returns planned sessions whose in-world
	// date (calendar_year/month/day) lies in [from, to] inclusive, soonest
	// first, up to limit rows (limit<=0: no cap). Only ID, CampaignID, Name
	// and the Calendar* fields are populated.
	// A non-empty calendarID restricts the result to sessions whose date is on
	// that calendar; "" means every calendar.
	ListPlannedByWorldDateRange(ctx context.Context, campaignID, calendarID string, from, to WorldDate, limit int) ([]Session, error)
	// ListCampaignIDsWithUnstampedWorldDates is every campaign holding a
	// session with a complete in-world date but no calendar id. Backs the
	// boot reconciler.
	ListCampaignIDsWithUnstampedWorldDates(ctx context.Context) ([]string, error)
	// StampWorldDateCalendar sets calendar_id on a campaign's sessions that
	// have a complete in-world date and no calendar id, returning how many.
	// Rows already stamped are never touched, so it is safe to repeat.
	StampWorldDateCalendar(ctx context.Context, campaignID, calendarID string) (int64, error)
	// RemapMonthPositions rewrites calendar_month on the campaign's sessions
	// dated on calendarID, old position -> new, in one statement so a swap
	// reads every old value before any is replaced. Returns rows changed.
	RemapMonthPositions(ctx context.Context, campaignID, calendarID string, remap map[int]int) (int64, error)
	SearchByCampaign(ctx context.Context, campaignID, query string) ([]Session, error)
	// Update saves the row's editable fields, never its recap. merge, when
	// set, sees the row as locked for this write, may correct s from it, and
	// says how recaps must be refiled for a new own date; that happens in the
	// same transaction.
	Update(ctx context.Context, s *Session, merge func(stored Session) *RecapRekey) error
	UpdateRecap(ctx context.Context, id string, recap, recapHTML *string) error
	Delete(ctx context.Context, id string) error

	// Attendee management.
	AddAttendee(ctx context.Context, sessionID, userID, status string) error
	UpdateAttendeeStatus(ctx context.Context, sessionID, userID, status string) error
	RemoveAttendee(ctx context.Context, sessionID, userID string) error
	ListAttendees(ctx context.Context, sessionID string) ([]Attendee, error)
	// SetAttendeeNote sets or clears a single attendee's note. Only ever
	// called when the caller means to touch the note (the service simply
	// skips the call otherwise), so there is no "leave alone" state here.
	SetAttendeeNote(ctx context.Context, sessionID, userID string, note *string) error
	// SetAttendeeExcluded is the Director's own "leave myself out of the
	// tally" switch for a non-recurring session's single attendee row.
	SetAttendeeExcluded(ctx context.Context, sessionID, userID string, excluded bool) error
	// MarkSeriesNeedsRecheck bulk-flags every ANSWERED (non-invited)
	// session_attendees row for a moved/cancelled non-recurring session.
	MarkSeriesNeedsRecheck(ctx context.Context, sessionID string) error
	// ListRespondedUserIDs returns user ids with a non-"invited" answer on a
	// non-recurring session — who to notify on a move/cancel/restore.
	ListRespondedUserIDs(ctx context.Context, sessionID string) ([]string, error)

	// Soft delete. A soft-deleted session is excluded from every other read
	// in this file (FindByID, the list/search/date-range queries); both
	// methods are idempotent no-ops when the row is already in the target
	// state, matching this file's existing same-state-resubmit convention.
	SoftDeleteSession(ctx context.Context, id string) error
	// RestoreSession reports whether it brought the session back, so of two
	// restores racing for the same night only one announces it.
	RestoreSession(ctx context.Context, id string) (bool, error)
	// ListDeleted lists a campaign's soft-deleted sessions, newest first,
	// for the campaign Trash.
	ListDeleted(ctx context.Context, campaignID string) ([]TrashedSession, error)
	// PurgeDeletedBefore hard-deletes sessions soft-deleted before cutoff.
	PurgeDeletedBefore(ctx context.Context, cutoff time.Time) (int, error)

	// Per-occurrence RSVPs for a RECURRING session (session_occurrence_rsvps).
	// See game_night_repository.go.
	UpsertOccurrenceRSVP(ctx context.Context, sessionID, userID, occurrenceDate, status string, note *string) error
	ListOccurrenceRSVPs(ctx context.Context, sessionID, occurrenceDate string) ([]OccurrenceRSVP, error)
	SetOccurrenceExcluded(ctx context.Context, sessionID, userID, occurrenceDate string, excluded bool) error
	// MarkOccurrenceNeedsRecheck bulk-flags every answered row for ONE night.
	MarkOccurrenceNeedsRecheck(ctx context.Context, sessionID, occurrenceDate string) error
	ListOccurrenceRespondedUserIDs(ctx context.Context, sessionID, occurrenceDate string) ([]string, error)
	// MarkAllOccurrencesNeedsRecheck / ListAllOccurrenceRespondedUserIDs are
	// the whole-series equivalents of the two methods above, needed when a
	// RECURRING session itself (not one specific night) is moved, cancelled
	// or restored — every night's answer is flagged, not just one.
	MarkAllOccurrencesNeedsRecheck(ctx context.Context, sessionID string) error
	ListAllOccurrenceRespondedUserIDs(ctx context.Context, sessionID string) ([]string, error)
	// ListGoingOrMaybeUserIDs returns who answered Going or Maybe to the
	// session or to a night on or after fromDate (YYYY-MM-DD): who a cancel,
	// move or back-on email goes to. Answers to nights already played are
	// left out. Deleted sessions included, since a cancel reads it after.
	ListGoingOrMaybeUserIDs(ctx context.Context, sessionID, fromDate string) ([]string, error)

	// "Suggest another time" (session_reschedule_suggestions).
	CreateRescheduleSuggestion(ctx context.Context, s *RescheduleSuggestion) error

	// Calendar feed credentials + the campaign-wide kill switch (see
	// game_night_repository.go).
	GetOrCreateFeedToken(ctx context.Context, campaignID, userID string) (*CalendarFeedToken, error)
	ReplaceFeedToken(ctx context.Context, campaignID, userID string) (*CalendarFeedToken, error)
	FindFeedToken(ctx context.Context, token string) (*CalendarFeedToken, error)
	IsCalendarFeedEnabled(ctx context.Context, campaignID string) (bool, error)
	SetCalendarFeedEnabled(ctx context.Context, campaignID string, enabled bool) error

	// Entity linking.
	LinkEntity(ctx context.Context, sessionID, entityID, role string) error
	UnlinkEntity(ctx context.Context, sessionID, entityID string) error
	ListSessionEntities(ctx context.Context, sessionID string) ([]SessionEntity, error)

	// RSVP tokens for email-based responses.
	CreateRSVPToken(ctx context.Context, token *RSVPToken) error
	FindRSVPToken(ctx context.Context, tokenStr string) (*RSVPToken, error)
	MarkRSVPTokenUsed(ctx context.Context, tokenStr string) error

	// Availability scheduler. Recurring per-member blocks + per-date
	// exceptions live in their own tables (member_availability,
	// availability_exceptions) — see availability_repository.go.
	ListUserAvailability(ctx context.Context, campaignID, userID string) ([]AvailabilityBlock, error)
	ListCampaignAvailability(ctx context.Context, campaignID string) ([]AvailabilityBlock, error)
	ReplaceUserAvailability(ctx context.Context, campaignID, userID, tz string, blocks []AvailabilityBlock) error
	// ListAnsweredUserIDs is the answered-or-not store: who has saved a
	// pattern at all, keyed by user id. Absence of blocks means
	// "unavailable", so without this the roster cannot tell silence from a "no".
	ListAnsweredUserIDs(ctx context.Context, campaignID string) (map[string]time.Time, error)
	// TouchAvailabilityAnswered moves a member's answered stamp to at
	// without touching their hours; false when they never answered.
	TouchAvailabilityAnswered(ctx context.Context, campaignID, userID string, at time.Time) (bool, error)
	// The one-time "which zone are your hours in?" answer: hours rewritten
	// under a zone, or the zone kept, and whether it was answered.
	RewriteAvailabilityZone(ctx context.Context, campaignID, userID, tz string, blocks []AvailabilityBlock, relabelExceptionsFrom string) error
	ConfirmAvailabilityZone(ctx context.Context, campaignID, userID string) error
	AvailabilityZoneConfirmed(ctx context.Context, campaignID, userID string) (bool, error)
	ListUserExceptions(ctx context.Context, campaignID, userID string) ([]AvailabilityException, error)
	ListCampaignExceptionsInRange(ctx context.Context, campaignID, startDate, endDate string) ([]AvailabilityException, error)
	AddException(ctx context.Context, e *AvailabilityException) error
	CountUserExceptions(ctx context.Context, campaignID, userID string) (int, error)
	ReplaceDayExceptions(ctx context.Context, campaignID, userID, onDate string, excs []AvailabilityException) error
	DeleteException(ctx context.Context, campaignID, userID, exceptionID string) error

	// Slot proposals + responses + tokens. Own tables (slot_proposals,
	// slot_proposal_options, slot_proposal_responses, slot_proposal_tokens) —
	// never session_attendees — see proposals_repository.go.
	CreateProposal(ctx context.Context, p *SlotProposal, options []SlotProposalOption) error
	GetProposal(ctx context.Context, campaignID, proposalID string) (*SlotProposal, []SlotProposalOption, error)
	// FindProposalByID loads a proposal by id alone (no campaign scope) for the
	// emailed-token redeem path; SetProposalWinnerAndClose marks the winner +
	// closes the proposal atomically.
	FindProposalByID(ctx context.Context, proposalID string) (*SlotProposal, error)
	SetProposalWinnerAndClose(ctx context.Context, proposalID, winningOptionID string) error
	ListProposals(ctx context.Context, campaignID string) ([]SlotProposal, error)
	ListProposalOptions(ctx context.Context, proposalID string) ([]SlotProposalOption, error)
	FindOption(ctx context.Context, optionID string) (*SlotProposalOption, error)
	UpsertProposalResponse(ctx context.Context, r *SlotProposalResponse) error
	ListProposalResponses(ctx context.Context, proposalID string) ([]SlotProposalResponse, error)
	CreateProposalToken(ctx context.Context, token *SlotProposalToken) error
	FindProposalToken(ctx context.Context, tokenStr string) (*SlotProposalToken, error)
	MarkProposalTokenUsed(ctx context.Context, tokenStr string) error

	// Scheduler-scoped notifications. Own table (notifications); see
	// notifications_repository.go.
	CreateNotification(ctx context.Context, n *Notification) error
	MergeUnreadNotification(ctx context.Context, n *Notification) error
	// FindUnreadNotification is the user's newest unread notification of the
	// type and link; nil when there is none.
	FindUnreadNotification(ctx context.Context, userID, ntype, link string) (*Notification, error)
	// RewriteUnreadNotification replaces a row's payload and time while it is
	// still unread and still holds payload was; false when it no longer does.
	RewriteUnreadNotification(ctx context.Context, id string, was, payload *string, at time.Time) (bool, error)
	// LatestCampaignNotificationAt is when the campaign last sent a
	// notification of ntype to anyone; the zero time when never.
	LatestCampaignNotificationAt(ctx context.Context, campaignID, ntype string) (time.Time, error)
	ListNotifications(ctx context.Context, userID string, limit int) ([]Notification, error)
	// ListUnreadNotificationsOfType returns the user's unread notifications
	// of one type, newest first, capped at limit.
	ListUnreadNotificationsOfType(ctx context.Context, userID, ntype string, limit int) ([]Notification, error)

	// ListCampaignIDsUsingGameNights is every campaign that has planned a
	// session, painted hours or opened a proposal.
	ListCampaignIDsUsingGameNights(ctx context.Context) ([]string, error)
	CountUnreadNotifications(ctx context.Context, userID string) (int, error)
	// ReadCampaignAsks marks read what a campaign still asks a person who left it.
	ReadCampaignAsks(ctx context.Context, campaignID, userID string) error
	MarkNotificationRead(ctx context.Context, userID, notificationID string) error
	MarkAllNotificationsRead(ctx context.Context, userID string) error
	// MoveUnreadNotificationLink re-addresses unread notifications of a type.
	MoveUnreadNotificationLink(ctx context.Context, ntype, from, to string) error
	// MarkNotificationsReadForLink marks the user's unread notifications of
	// one type that point at link read.
	MarkNotificationsReadForLink(ctx context.Context, userID, ntype, link string) error
}

// sessionRepository implements SessionRepository with MariaDB queries.
type sessionRepository struct {
	db *sql.DB
}

// NewSessionRepository creates a new session repository.
func NewSessionRepository(db *sql.DB) SessionRepository {
	return &sessionRepository{db: db}
}

// Create inserts a new session.
func (r *sessionRepository) Create(ctx context.Context, campaignID string, s *Session) error {
	query := `INSERT INTO sessions
		(id, campaign_id, name, summary, scheduled_date, scheduled_time, scheduled_tz, calendar_id, calendar_year, calendar_month,
		 calendar_day, status, is_recurring, recurrence_type, recurrence_interval,
		 recurrence_day_of_week, recurrence_end_date, recurrence_day_of_month, sort_order, created_by, created_at, updated_at, calendar_event_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

	_, err := r.db.ExecContext(ctx, query,
		s.ID, campaignID, s.Name, s.Summary, s.ScheduledDate, s.ScheduledTime, s.ScheduledTZ,
		s.CalendarID, s.CalendarYear, s.CalendarMonth, s.CalendarDay,
		s.Status, s.IsRecurring, s.RecurrenceType, s.RecurrenceInterval,
		s.RecurrenceDayOfWeek, s.RecurrenceEndDate, s.RecurrenceDayOfMonth,
		s.SortOrder, s.CreatedBy, s.CreatedAt, s.UpdatedAt, s.CalendarEventID,
	)
	if err != nil {
		// The unique key on the event link is the only thing that can refuse
		// a fresh id, and it means another request just made this event's night.
		var me *mysql.MySQLError
		if errors.As(err, &me) && me.Number == 1062 && strings.Contains(me.Message, "uq_sessions_calendar_event") {
			return apperror.NewConflict("this event already has a game night")
		}
		if isMissingEventLink(err, "fk_sessions_calendar_event") {
			return apperror.NewNotFound("that event is no longer on the calendar")
		}
		return fmt.Errorf("inserting session: %w", err)
	}
	return nil
}

// FindByID retrieves a session by its UUID.
func (r *sessionRepository) FindByID(ctx context.Context, id string) (*Session, error) {
	// deleted_at IS NULL: a soft-deleted session reads as gone here. To check
	// a deleted session's campaign before restoring it, use
	// FindByIDIncludingDeleted; this method always answers 404 for one.
	query := `SELECT s.id, s.campaign_id, s.name, s.summary, s.notes, s.notes_html,
	                 s.recap, s.recap_html,
	                 s.scheduled_date, s.scheduled_time, s.scheduled_tz, s.calendar_id, s.calendar_year, s.calendar_month, s.calendar_day,
	                 s.status, s.is_recurring, s.recurrence_type, s.recurrence_interval,
	                 s.recurrence_day_of_week, s.recurrence_end_date, s.recurrence_day_of_month,
	                 s.sort_order, s.created_by, s.created_at, s.updated_at,
	                 u.display_name, s.calendar_event_id
	          FROM sessions s
	          LEFT JOIN users u ON u.id = s.created_by
	          WHERE s.id = ? AND s.deleted_at IS NULL`

	s := &Session{}
	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&s.ID, &s.CampaignID, &s.Name, &s.Summary, &s.Notes, &s.NotesHTML,
		&s.Recap, &s.RecapHTML,
		&s.ScheduledDate, &s.ScheduledTime, &s.ScheduledTZ, &s.CalendarID, &s.CalendarYear, &s.CalendarMonth, &s.CalendarDay,
		&s.Status, &s.IsRecurring, &s.RecurrenceType, &s.RecurrenceInterval,
		&s.RecurrenceDayOfWeek, &s.RecurrenceEndDate, &s.RecurrenceDayOfMonth,
		&s.SortOrder, &s.CreatedBy, &s.CreatedAt, &s.UpdatedAt,
		&s.CreatorName, &s.CalendarEventID,
	)
	if err == sql.ErrNoRows {
		return nil, apperror.NewNotFound("session not found")
	}
	if err != nil {
		return nil, fmt.Errorf("querying session by id: %w", err)
	}
	s.normalizeDates()
	one := []Session{*s}
	if err := r.loadSkipped(ctx, one); err != nil {
		return nil, err
	}
	return &one[0], nil
}

// FindByIDIncludingDeleted is FindByID without the deleted_at filter — the
// one read path that CAN see a soft-deleted session, so the restore flow can
// confirm which campaign it belongs to (IDOR scoping) before restoring it.
// Every other read in this file must keep filtering deleted_at IS NULL.
func (r *sessionRepository) FindByIDIncludingDeleted(ctx context.Context, id string) (*Session, error) {
	query := `SELECT s.id, s.campaign_id, s.name, s.summary, s.notes, s.notes_html,
	                 s.recap, s.recap_html,
	                 s.scheduled_date, s.scheduled_time, s.scheduled_tz, s.calendar_id, s.calendar_year, s.calendar_month, s.calendar_day,
	                 s.status, s.is_recurring, s.recurrence_type, s.recurrence_interval,
	                 s.recurrence_day_of_week, s.recurrence_end_date, s.recurrence_day_of_month,
	                 s.sort_order, s.created_by, s.created_at, s.updated_at,
	                 u.display_name, s.calendar_event_id
	          FROM sessions s
	          LEFT JOIN users u ON u.id = s.created_by
	          WHERE s.id = ?`

	s := &Session{}
	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&s.ID, &s.CampaignID, &s.Name, &s.Summary, &s.Notes, &s.NotesHTML,
		&s.Recap, &s.RecapHTML,
		&s.ScheduledDate, &s.ScheduledTime, &s.ScheduledTZ, &s.CalendarID, &s.CalendarYear, &s.CalendarMonth, &s.CalendarDay,
		&s.Status, &s.IsRecurring, &s.RecurrenceType, &s.RecurrenceInterval,
		&s.RecurrenceDayOfWeek, &s.RecurrenceEndDate, &s.RecurrenceDayOfMonth,
		&s.SortOrder, &s.CreatedBy, &s.CreatedAt, &s.UpdatedAt,
		&s.CreatorName, &s.CalendarEventID,
	)
	if err == sql.ErrNoRows {
		return nil, apperror.NewNotFound("session not found")
	}
	if err != nil {
		return nil, fmt.Errorf("querying session by id (including deleted): %w", err)
	}
	s.normalizeDates()
	return s, nil
}

// ListByCampaign returns all sessions for a campaign: upcoming first, soonest
// first; then completed and cancelled, newest first, so last week's recap is
// at the top of its group rather than at the bottom of the page. Undated
// sessions end each group.
func (r *sessionRepository) ListByCampaign(ctx context.Context, campaignID string) ([]Session, error) {
	query := `SELECT s.id, s.campaign_id, s.name, s.summary,
	                 s.scheduled_date, s.scheduled_time, s.scheduled_tz, s.calendar_id, s.calendar_year, s.calendar_month, s.calendar_day,
	                 s.status, s.is_recurring, s.recurrence_type, s.recurrence_interval,
	                 s.recurrence_day_of_week, s.recurrence_end_date, s.recurrence_day_of_month,
	                 s.sort_order, s.created_by, s.created_at, s.updated_at,
	                 u.display_name, s.calendar_event_id
	          FROM sessions s
	          LEFT JOIN users u ON u.id = s.created_by
	          WHERE s.campaign_id = ? AND s.deleted_at IS NULL
	          ORDER BY CASE s.status
	              WHEN 'planned' THEN 0
	              WHEN 'completed' THEN 1
	              WHEN 'cancelled' THEN 2
	          END,
	          s.scheduled_date IS NULL,
	          CASE WHEN s.status = 'planned' THEN s.scheduled_date END ASC,
	          s.scheduled_date DESC,
	          s.sort_order ASC, s.created_at DESC`

	rows, err := r.db.QueryContext(ctx, query, campaignID)
	if err != nil {
		return nil, fmt.Errorf("listing sessions: %w", err)
	}
	defer rows.Close()

	var sessions []Session
	for rows.Next() {
		var s Session
		if err := rows.Scan(
			&s.ID, &s.CampaignID, &s.Name, &s.Summary,
			&s.ScheduledDate, &s.ScheduledTime, &s.ScheduledTZ, &s.CalendarID, &s.CalendarYear, &s.CalendarMonth, &s.CalendarDay,
			&s.Status, &s.IsRecurring, &s.RecurrenceType, &s.RecurrenceInterval,
			&s.RecurrenceDayOfWeek, &s.RecurrenceEndDate, &s.RecurrenceDayOfMonth,
			&s.SortOrder, &s.CreatedBy, &s.CreatedAt, &s.UpdatedAt,
			&s.CreatorName, &s.CalendarEventID,
		); err != nil {
			return nil, fmt.Errorf("scanning session row: %w", err)
		}
		s.normalizeDates()
		sessions = append(sessions, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return sessions, r.loadSkipped(ctx, sessions)
}

// SearchByCampaign returns sessions matching a name query for a campaign.
func (r *sessionRepository) SearchByCampaign(ctx context.Context, campaignID, query string) ([]Session, error) {
	q := `SELECT s.id, s.campaign_id, s.name, s.summary,
	             s.scheduled_date, s.scheduled_time, s.scheduled_tz, s.calendar_id, s.calendar_year, s.calendar_month, s.calendar_day,
	             s.status, s.is_recurring, s.recurrence_type, s.recurrence_interval,
	             s.recurrence_day_of_week, s.recurrence_end_date, s.recurrence_day_of_month,
	             s.sort_order, s.created_by, s.created_at, s.updated_at,
	             u.display_name
	      FROM sessions s
	      LEFT JOIN users u ON u.id = s.created_by
	      WHERE s.campaign_id = ? AND s.deleted_at IS NULL AND s.name LIKE ?
	      ORDER BY s.name
	      LIMIT 10`

	escaped := strings.NewReplacer("%", "\\%", "_", "\\_").Replace(query)
	rows, err := r.db.QueryContext(ctx, q, campaignID, "%"+escaped+"%")
	if err != nil {
		return nil, fmt.Errorf("search sessions: %w", err)
	}
	defer rows.Close()

	var sessions []Session
	for rows.Next() {
		var s Session
		if err := rows.Scan(
			&s.ID, &s.CampaignID, &s.Name, &s.Summary,
			&s.ScheduledDate, &s.ScheduledTime, &s.ScheduledTZ, &s.CalendarID, &s.CalendarYear, &s.CalendarMonth, &s.CalendarDay,
			&s.Status, &s.IsRecurring, &s.RecurrenceType, &s.RecurrenceInterval,
			&s.RecurrenceDayOfWeek, &s.RecurrenceEndDate, &s.RecurrenceDayOfMonth,
			&s.SortOrder, &s.CreatedBy, &s.CreatedAt, &s.UpdatedAt,
			&s.CreatorName,
		); err != nil {
			return nil, fmt.Errorf("scanning session search row: %w", err)
		}
		s.normalizeDates()
		sessions = append(sessions, s)
	}
	return sessions, rows.Err()
}

// Update updates a session's editable fields. merge is given the row as it is
// under the row lock, with only those fields set, so that the caller can redo
// its edit on what is stored now rather than write back what it loaded. The
// recap columns are left to their own targeted writes.
func (r *sessionRepository) Update(ctx context.Context, s *Session, merge func(stored Session) *RecapRekey) error {
	query := `UPDATE sessions SET
		name = ?, summary = ?, notes = ?, notes_html = ?,
		scheduled_date = ?, scheduled_time = ?, scheduled_tz = ?, calendar_id = ?, calendar_year = ?, calendar_month = ?, calendar_day = ?,
		status = ?, is_recurring = ?, recurrence_type = ?, recurrence_interval = ?,
		recurrence_day_of_week = ?, recurrence_end_date = ?, recurrence_day_of_month = ?, updated_at = ?
		WHERE id = ?`

	return r.inTx(ctx, func(tx *sql.Tx) error {
		var st Session
		err := tx.QueryRowContext(ctx,
			`SELECT name, summary, notes, notes_html,
			        DATE_FORMAT(scheduled_date, '%Y-%m-%d'), scheduled_time, scheduled_tz, calendar_id, calendar_year, calendar_month, calendar_day,
			        status, is_recurring, recurrence_type, recurrence_interval,
			        recurrence_day_of_week, DATE_FORMAT(recurrence_end_date, '%Y-%m-%d'), recurrence_day_of_month
			 FROM sessions WHERE id = ? AND deleted_at IS NULL FOR UPDATE`, s.ID).
			Scan(&st.Name, &st.Summary, &st.Notes, &st.NotesHTML,
				&st.ScheduledDate, &st.ScheduledTime, &st.ScheduledTZ, &st.CalendarID, &st.CalendarYear, &st.CalendarMonth, &st.CalendarDay,
				&st.Status, &st.IsRecurring, &st.RecurrenceType, &st.RecurrenceInterval,
				&st.RecurrenceDayOfWeek, &st.RecurrenceEndDate, &st.RecurrenceDayOfMonth)
		if errors.Is(err, sql.ErrNoRows) {
			return apperror.NewNotFound("session not found")
		}
		if err != nil {
			return fmt.Errorf("locking session: %w", err)
		}
		var rekey *RecapRekey
		if merge != nil {
			rekey = merge(st)
		}
		if _, err := tx.ExecContext(ctx, query,
			s.Name, s.Summary, s.Notes, s.NotesHTML,
			s.ScheduledDate, s.ScheduledTime, s.ScheduledTZ, s.CalendarID, s.CalendarYear, s.CalendarMonth, s.CalendarDay,
			s.Status, s.IsRecurring, s.RecurrenceType, s.RecurrenceInterval,
			s.RecurrenceDayOfWeek, s.RecurrenceEndDate, s.RecurrenceDayOfMonth, time.Now().UTC(), s.ID,
		); err != nil {
			return fmt.Errorf("updating session: %w", err)
		}
		if rekey != nil {
			// A single night that moves takes who was there with it; a
			// series' dates keep their own.
			if !rekey.KeepOnDate {
				if err := moveNightPresence(ctx, tx, s.ID, rekey.Was, s.ID, rekey.Now); err != nil {
					return err
				}
			}
			return applyRekey(ctx, tx, s.ID, *rekey)
		}
		return nil
	})
}

// recapPostedSet stamps recap_posted_at when a write turns an empty recap into
// a written one, and keeps it on every other write. It must come before the
// `recap_html = ?` assignment in the same UPDATE: MariaDB assigns left to
// right, so after that assignment recap_html already holds the new value and
// the "was empty" test could never be true. Its two arguments are the new
// recap HTML and the time.
const recapPostedSet = `recap_posted_at = IF(TRIM(COALESCE(recap_html, '')) = '' AND TRIM(COALESCE(?, '')) <> '', ?, recap_posted_at),`

// execer is the database or a transaction on it.
type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// updateOwnRecap writes the recap columns of the sessions row. Inside a
// transaction that has locked the row, its existence needs no other check.
func updateOwnRecap(ctx context.Context, db execer, id string, recap, recapHTML *string) error {
	_, err := execOwnRecap(ctx, db, id, recap, recapHTML)
	return err
}

func execOwnRecap(ctx context.Context, db execer, id string, recap, recapHTML *string) (sql.Result, error) {
	now := time.Now().UTC()
	result, err := db.ExecContext(ctx,
		`UPDATE sessions SET `+recapPostedSet+` recap = ?, recap_html = ?, updated_at = ? WHERE id = ?`,
		recapHTML, now, recap, recapHTML, now, id,
	)
	if err != nil {
		return nil, fmt.Errorf("updating session recap: %w", err)
	}
	return result, nil
}

// UpdateRecap saves the post-session recap content.
func (r *sessionRepository) UpdateRecap(ctx context.Context, id string, recap, recapHTML *string) error {
	result, err := execOwnRecap(ctx, r.db, id, recap, recapHTML)
	if err != nil {
		return err
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		return apperror.NewNotFound("session not found")
	}
	return nil
}

// Delete removes a session by ID.
func (r *sessionRepository) Delete(ctx context.Context, id string) error {
	result, err := r.db.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("deleting session: %w", err)
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		return apperror.NewNotFound("session not found")
	}
	return nil
}

// --- Attendee Management ---

// AddAttendee invites a user to a session. Signature unchanged from before the
// game-night migration — note/excluded_from_count are never touched here, so
// re-inviting a member (e.g. a roster refresh) can never clobber a note they
// already set or an exclusion they already chose for themselves.
func (r *sessionRepository) AddAttendee(ctx context.Context, sessionID, userID, status string) error {
	query := `INSERT INTO session_attendees (session_id, user_id, status)
	          VALUES (?, ?, ?)
	          ON DUPLICATE KEY UPDATE status = VALUES(status), responded_at = NOW()`

	_, err := r.db.ExecContext(ctx, query, sessionID, userID, status)
	if err != nil {
		return fmt.Errorf("adding attendee: %w", err)
	}
	return nil
}

// UpdateAttendeeStatus records a user's RSVP status, CREATING the attendee row
// if they do not have one yet (an upsert rather than a bare UPDATE, since
// MariaDB's RowsAffected counts changed rows, not matched rows, and a member
// who joined after the session was created would otherwise have no row and no
// way to RSVP).
//
// MEMBERSHIP IS THE CALLER'S TO ENFORCE, and both callers do: the in-app route
// rides campaigns.RequireRole(RolePlayer), and the emailed-token path rechecks
// the roster in the handler (isCampaignMember) exactly as the proposal and
// calendar-RSVP token paths do. This method must never be reachable from a path
// that has not established membership, or it will mint attendee rows for
// non-members.
// needs_recheck is reset to 0 here: submitting ANY answer (even re-submitting
// the same one) is the member looking again, which is exactly what the flag
// asked them to do. The note column is deliberately absent from this SET
// clause — changing status must never touch a note set through the separate
// SetAttendeeNote call.
func (r *sessionRepository) UpdateAttendeeStatus(ctx context.Context, sessionID, userID, status string) error {
	query := `INSERT INTO session_attendees (session_id, user_id, status, responded_at)
	          VALUES (?, ?, ?, NOW())
	          ON DUPLICATE KEY UPDATE status = VALUES(status), needs_recheck = 0, responded_at = NOW()`

	if _, err := r.db.ExecContext(ctx, query, sessionID, userID, status); err != nil {
		return fmt.Errorf("updating attendee status: %w", err)
	}
	return nil
}

// RemoveAttendee removes a user from a session's attendee list.
func (r *sessionRepository) RemoveAttendee(ctx context.Context, sessionID, userID string) error {
	_, err := r.db.ExecContext(ctx,
		`DELETE FROM session_attendees WHERE session_id = ? AND user_id = ?`,
		sessionID, userID,
	)
	if err != nil {
		return fmt.Errorf("removing attendee: %w", err)
	}
	return nil
}

// ListAttendees returns all attendees for a session with user display data.
func (r *sessionRepository) ListAttendees(ctx context.Context, sessionID string) ([]Attendee, error) {
	query := `SELECT sa.id, sa.session_id, sa.user_id, sa.status, sa.responded_at,
	                 sa.note, sa.excluded_from_count, sa.needs_recheck,
	                 u.display_name, u.avatar_path
	          FROM session_attendees sa
	          INNER JOIN users u ON u.id = sa.user_id
	          WHERE sa.session_id = ?
	          ORDER BY FIELD(sa.status, 'accepted', 'carried_yes', 'tentative', 'invited', 'declined'),
	                   u.display_name`

	rows, err := r.db.QueryContext(ctx, query, sessionID)
	if err != nil {
		return nil, fmt.Errorf("listing attendees: %w", err)
	}
	defer rows.Close()

	var attendees []Attendee
	for rows.Next() {
		var a Attendee
		if err := rows.Scan(
			&a.ID, &a.SessionID, &a.UserID, &a.Status, &a.RespondedAt,
			&a.Note, &a.ExcludedFromCount, &a.NeedsRecheck,
			&a.DisplayName, &a.AvatarPath,
		); err != nil {
			return nil, fmt.Errorf("scanning attendee row: %w", err)
		}
		attendees = append(attendees, a)
	}
	return attendees, rows.Err()
}

// --- Entity Linking ---

// LinkEntity links an entity to a session with a role.
func (r *sessionRepository) LinkEntity(ctx context.Context, sessionID, entityID, role string) error {
	query := `INSERT INTO session_entities (session_id, entity_id, role)
	          VALUES (?, ?, ?)
	          ON DUPLICATE KEY UPDATE role = VALUES(role)`

	_, err := r.db.ExecContext(ctx, query, sessionID, entityID, role)
	if err != nil {
		return fmt.Errorf("linking entity: %w", err)
	}
	return nil
}

// UnlinkEntity removes an entity from a session.
func (r *sessionRepository) UnlinkEntity(ctx context.Context, sessionID, entityID string) error {
	_, err := r.db.ExecContext(ctx,
		`DELETE FROM session_entities WHERE session_id = ? AND entity_id = ?`,
		sessionID, entityID,
	)
	if err != nil {
		return fmt.Errorf("unlinking entity: %w", err)
	}
	return nil
}

// ListSessionEntities returns all entities linked to a session.
func (r *sessionRepository) ListSessionEntities(ctx context.Context, sessionID string) ([]SessionEntity, error) {
	query := `SELECT se.id, se.session_id, se.entity_id, se.role,
	                 e.name, e.slug
	          FROM session_entities se
	          INNER JOIN entities e ON e.id = se.entity_id AND e.deleted_at IS NULL
	          WHERE se.session_id = ?
	          ORDER BY FIELD(se.role, 'key', 'encountered', 'mentioned'), e.name`

	rows, err := r.db.QueryContext(ctx, query, sessionID)
	if err != nil {
		return nil, fmt.Errorf("listing session entities: %w", err)
	}
	defer rows.Close()

	var entities []SessionEntity
	for rows.Next() {
		var se SessionEntity
		if err := rows.Scan(
			&se.ID, &se.SessionID, &se.EntityID, &se.Role,
			&se.EntityName, &se.EntitySlug,
		); err != nil {
			return nil, fmt.Errorf("scanning session entity row: %w", err)
		}
		entities = append(entities, se)
	}
	return entities, rows.Err()
}

// --- Date Range Queries (for calendar integration) ---

// ListPlannedByWorldDateRange backs the calendar's anchor-move warning. The
// bounds compare as (year, month, day) tuples, which is chronological order
// for any calendar since month and day are 1-based positions within a year.
// Sessions missing any part of the in-world date are excluded: they have no
// world date for an anchor move to re-map.
func (r *sessionRepository) ListPlannedByWorldDateRange(ctx context.Context, campaignID, calendarID string, from, to WorldDate, limit int) ([]Session, error) {
	// A month/day is a position inside one calendar, so a night at "month 3"
	// of another calendar is not a night on this one. Rows with no calendar
	// id are excluded when a calendar is named: the boot reconciler stamps
	// them, and until then their calendar is unknown.
	query := `SELECT s.id, s.campaign_id, s.name, s.calendar_year, s.calendar_month, s.calendar_day
	          FROM sessions s
	          WHERE s.campaign_id = ?
	            AND (? = '' OR s.calendar_id = ?)
	            AND s.deleted_at IS NULL
	            AND s.status = 'planned'
	            AND s.calendar_year IS NOT NULL AND s.calendar_month IS NOT NULL AND s.calendar_day IS NOT NULL
	            AND (s.calendar_year, s.calendar_month, s.calendar_day) >= (?, ?, ?)
	            AND (s.calendar_year, s.calendar_month, s.calendar_day) <= (?, ?, ?)
	          ORDER BY s.calendar_year, s.calendar_month, s.calendar_day, s.sort_order, s.created_at`
	args := []any{campaignID, calendarID, calendarID, from.Year, from.Month, from.Day, to.Year, to.Month, to.Day}
	if limit > 0 {
		query += ` LIMIT ?`
		args = append(args, limit)
	}

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("listing sessions by world date range: %w", err)
	}
	defer rows.Close()

	var sessions []Session
	for rows.Next() {
		var s Session
		if err := rows.Scan(&s.ID, &s.CampaignID, &s.Name, &s.CalendarYear, &s.CalendarMonth, &s.CalendarDay); err != nil {
			return nil, fmt.Errorf("scanning world-dated session row: %w", err)
		}
		sessions = append(sessions, s)
	}
	return sessions, rows.Err()
}

// ListByDateRange returns sessions in a campaign that fall within a date range.
// Used by the calendar to display sessions on the grid. Includes both exact
// date matches and recurring sessions that would fall in the range.
func (r *sessionRepository) ListByDateRange(ctx context.Context, campaignID, startDate, endDate string) ([]Session, error) {
	return r.listDated(ctx, `s.status = 'planned'
	            AND (
	              (s.scheduled_date BETWEEN ? AND ?)
	              OR (s.is_recurring = 1 AND s.scheduled_date <= ?
	                  AND (s.recurrence_end_date IS NULL OR s.recurrence_end_date >= ?))
	            )`, campaignID, startDate, endDate, endDate, startDate)
}

// ListPlayedByDateRange returns sessions marked played in a date range, so
// the calendar can keep a played night on its day. A repeating session marked
// played is the one night on its own date (see occurrenceDates).
func (r *sessionRepository) ListPlayedByDateRange(ctx context.Context, campaignID, startDate, endDate string) ([]Session, error) {
	return r.listDated(ctx, `s.status = 'completed'
	            AND s.scheduled_date BETWEEN ? AND ?`, campaignID, startDate, endDate)
}

// listDated runs the shared dated-session read with the given filter, whose
// placeholders take args after the campaign id.
func (r *sessionRepository) listDated(ctx context.Context, filter, campaignID string, args ...any) ([]Session, error) {
	query := `SELECT s.id, s.campaign_id, s.name, s.summary,
	                 s.scheduled_date, s.scheduled_time, s.scheduled_tz, s.calendar_id, s.calendar_year, s.calendar_month, s.calendar_day,
	                 s.status, s.is_recurring, s.recurrence_type, s.recurrence_interval,
	                 s.recurrence_day_of_week, s.recurrence_end_date, s.recurrence_day_of_month,
	                 s.sort_order, s.created_by, s.created_at, s.updated_at,
	                 u.display_name
	          FROM sessions s
	          LEFT JOIN users u ON u.id = s.created_by
	          WHERE s.campaign_id = ?
	            AND s.deleted_at IS NULL
	            AND ` + filter + `
	          ORDER BY s.scheduled_date ASC, s.sort_order ASC`

	rows, err := r.db.QueryContext(ctx, query, append([]any{campaignID}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("listing sessions by date range: %w", err)
	}
	defer rows.Close()

	var sessions []Session
	for rows.Next() {
		var s Session
		if err := rows.Scan(
			&s.ID, &s.CampaignID, &s.Name, &s.Summary,
			&s.ScheduledDate, &s.ScheduledTime, &s.ScheduledTZ, &s.CalendarID, &s.CalendarYear, &s.CalendarMonth, &s.CalendarDay,
			&s.Status, &s.IsRecurring, &s.RecurrenceType, &s.RecurrenceInterval,
			&s.RecurrenceDayOfWeek, &s.RecurrenceEndDate, &s.RecurrenceDayOfMonth,
			&s.SortOrder, &s.CreatedBy, &s.CreatedAt, &s.UpdatedAt,
			&s.CreatorName,
		); err != nil {
			return nil, fmt.Errorf("scanning session date range row: %w", err)
		}
		s.normalizeDates()
		sessions = append(sessions, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return sessions, r.loadSkipped(ctx, sessions)
}

// --- RSVP Token Management ---

// CreateRSVPToken inserts a new RSVP token.
func (r *sessionRepository) CreateRSVPToken(ctx context.Context, token *RSVPToken) error {
	query := `INSERT INTO session_rsvp_tokens (token, session_id, user_id, action, occurrence_date, expires_at, created_at)
	          VALUES (?, ?, ?, ?, NULLIF(?, ''), ?, ?)`

	_, err := r.db.ExecContext(ctx, query,
		token.Token, token.SessionID, token.UserID, token.Action, token.Night,
		token.ExpiresAt, token.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("creating rsvp token: %w", err)
	}
	return nil
}

// FindRSVPToken retrieves an RSVP token by its token string.
func (r *sessionRepository) FindRSVPToken(ctx context.Context, tokenStr string) (*RSVPToken, error) {
	query := `SELECT id, token, session_id, user_id, action,
	                 COALESCE(DATE_FORMAT(occurrence_date, '%Y-%m-%d'), ''), used_at, expires_at, created_at
	          FROM session_rsvp_tokens WHERE token = ?`

	t := &RSVPToken{}
	err := r.db.QueryRowContext(ctx, query, tokenStr).Scan(
		&t.ID, &t.Token, &t.SessionID, &t.UserID, &t.Action, &t.Night,
		&t.UsedAt, &t.ExpiresAt, &t.CreatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, apperror.NewNotFound("this link doesn't work any more. You can still answer in the logbook.")
	}
	if err != nil {
		return nil, fmt.Errorf("finding rsvp token: %w", err)
	}
	return t, nil
}

// ErrRSVPTokenSpent is returned by MarkRSVPTokenUsed when the token had already
// been consumed — i.e. this caller LOST the race for a single-use link. It is a
// normal outcome, not an internal error: the winner already applied the action.
var ErrRSVPTokenSpent = apperror.NewBadRequest("this RSVP link has already been used")

// MarkRSVPTokenUsed consumes an RSVP token. The `used_at IS NULL` predicate
// is what makes consumption ATOMIC: two concurrent POSTs of the same emailed
// link race on this one UPDATE and exactly one sees a non-zero RowsAffected,
// enforcing the single-use promise the email makes.
func (r *sessionRepository) MarkRSVPTokenUsed(ctx context.Context, tokenStr string) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE session_rsvp_tokens SET used_at = NOW() WHERE token = ? AND used_at IS NULL`, tokenStr)
	if err != nil {
		return fmt.Errorf("marking rsvp token used: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		// The driver can't report; the UPDATE itself succeeded, so don't fail a
		// redemption on a diagnostic gap.
		return nil
	}
	if n == 0 {
		return ErrRSVPTokenSpent
	}
	return nil
}

// ListCampaignIDsUsingGameNights is every campaign that has a session (even
// a deleted one), painted hours or a proposal.
func (r *sessionRepository) ListCampaignIDsUsingGameNights(ctx context.Context) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT campaign_id FROM sessions
		UNION SELECT campaign_id FROM member_availability
		UNION SELECT campaign_id FROM slot_proposals`)
	if err != nil {
		return nil, fmt.Errorf("listing campaigns using game nights: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scanning campaign id: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// ListCampaignIDsWithUnstampedWorldDates is every campaign with a session
// (deleted ones included, since a restore brings them back) whose in-world
// date is complete but names no calendar.
func (r *sessionRepository) ListCampaignIDsWithUnstampedWorldDates(ctx context.Context) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT DISTINCT campaign_id FROM sessions
		WHERE calendar_id IS NULL
		  AND calendar_year IS NOT NULL AND calendar_month IS NOT NULL AND calendar_day IS NOT NULL`)
	if err != nil {
		return nil, fmt.Errorf("listing campaigns with unstamped world dates: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scanning campaign id: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// StampWorldDateCalendar records calendarID on every still-unstamped,
// fully world-dated session of the campaign. The calendar_id IS NULL guard is
// what makes a repeat run (and a run racing a save that stamped the row
// itself) a no-op.
func (r *sessionRepository) StampWorldDateCalendar(ctx context.Context, campaignID, calendarID string) (int64, error) {
	res, err := r.db.ExecContext(ctx, `
		UPDATE sessions SET calendar_id = ?
		WHERE campaign_id = ? AND calendar_id IS NULL
		  AND calendar_year IS NOT NULL AND calendar_month IS NOT NULL AND calendar_day IS NOT NULL`,
		calendarID, campaignID)
	if err != nil {
		return 0, fmt.Errorf("stamping world-dated sessions with calendar: %w", err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}
