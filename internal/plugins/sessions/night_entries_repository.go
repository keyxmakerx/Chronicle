package sessions

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// NightEntryRepository stores which Journal note is whose entry for which
// game night (session_night_entries).
type NightEntryRepository interface {
	// InsertNightEntry records an entry; one already recorded for that
	// night and member is left as it is.
	InsertNightEntry(ctx context.Context, row NightEntryRow) error
	// ListNightEntries returns every entry recorded for one night.
	// ListEntriesOfSessions returns every night's entries of the game nights,
	// each night's in ListNightEntries' order.
	ListEntriesOfSessions(ctx context.Context, sessionIDs []string) ([]NightEntryRow, error)
	ListNightEntries(ctx context.Context, sessionID, occurrenceDate string) ([]NightEntryRow, error)
	// MoveNightEntries points the entries of one night at another, and
	// returns the ones it moved. An entry the target night already has for
	// that member stays where it was. Asking again moves nothing.
	MoveNightEntries(ctx context.Context, fromSessionID, fromDate, toSessionID, toDate string) ([]NightEntryRow, error)
	// MoveNightEntriesFrom points every entry of a session's nights dated
	// fromDate or later at another session.
	MoveNightEntriesFrom(ctx context.Context, fromSessionID, toSessionID, fromDate string) error
	// ListEntryNights returns every recorded entry with the session it is
	// recorded on, deleted sessions included, for the tidy.
	ListEntryNights(ctx context.Context) ([]EntryNightState, error)
	// DeleteNightEntry removes the record of one member's entry for a night.
	DeleteNightEntry(ctx context.Context, sessionID, date, userID string) error
	// ListNightEntriesByNote returns the entries among noteIDs that belong
	// to a live game night of the campaign, with the night's name and time.
	ListNightEntriesByNote(ctx context.Context, campaignID string, noteIDs []string) ([]NightEntryNight, error)
	// ListBellNights returns, across every campaign, the sessions that are
	// planned or completed and may have a night in [from, to].
	ListBellNights(ctx context.Context, from, to string) ([]Session, error)
	// ClaimNightBell records that one bell item goes to userID for one night;
	// false means it was already claimed and must not be sent again.
	ClaimNightBell(ctx context.Context, sessionID, date, userID, kind string) (bool, error)
}

// NightEntryRow is one recorded entry.
type NightEntryRow struct {
	SessionID string
	Date      string
	UserID    string
	NoteID    string
}

// EntryNightState is a recorded entry with the state of the session it is
// recorded on, as the tidy needs it.
type EntryNightState struct {
	NightEntryRow
	// Deleted is whether the session was deleted (a cancelled night).
	Deleted bool
	// Session carries what the night's dates and state need, and its campaign.
	Session Session
}

// NightEntryNight is an entry with the night it belongs to.
type NightEntryNight struct {
	NightEntryRow
	Name string
	Time string
	TZ   string
}

type nightEntryRepository struct {
	db *sql.DB
}

// NewNightEntryRepository creates the night entries repository.
func NewNightEntryRepository(db *sql.DB) NightEntryRepository {
	return &nightEntryRepository{db: db}
}

func (r *nightEntryRepository) InsertNightEntry(ctx context.Context, row NightEntryRow) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT IGNORE INTO session_night_entries (session_id, occurrence_date, user_id, note_id)
		VALUES (?, ?, ?, ?)`, row.SessionID, row.Date, row.UserID, row.NoteID)
	if err != nil {
		return fmt.Errorf("recording night entry: %w", err)
	}
	return nil
}

func (r *nightEntryRepository) ListNightEntries(ctx context.Context, sessionID, occurrenceDate string) ([]NightEntryRow, error) {
	return r.list(ctx, `
		SELECT session_id, DATE_FORMAT(occurrence_date, '%Y-%m-%d'), user_id, note_id
		FROM session_night_entries
		WHERE session_id = ? AND occurrence_date = ?
		ORDER BY created_at, user_id`, sessionID, occurrenceDate)
}

func (r *nightEntryRepository) ListEntriesOfSessions(ctx context.Context, sessionIDs []string) ([]NightEntryRow, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	return r.list(ctx, `
		SELECT session_id, DATE_FORMAT(occurrence_date, '%Y-%m-%d'), user_id, note_id
		FROM session_night_entries
		WHERE session_id IN (`+placeholders(len(sessionIDs))+`)
		ORDER BY created_at, user_id`, anys(sessionIDs)...)
}

func (r *nightEntryRepository) MoveNightEntries(ctx context.Context, fromSessionID, fromDate, toSessionID, toDate string) ([]NightEntryRow, error) {
	before, err := r.ListNightEntries(ctx, fromSessionID, fromDate)
	if err != nil || len(before) == 0 {
		return nil, err
	}
	// IGNORE leaves an entry in place when the member already has one on the
	// target night: the primary key allows one per night and member.
	if _, err := r.db.ExecContext(ctx, `
		UPDATE IGNORE session_night_entries SET session_id = ?, occurrence_date = ?
		WHERE session_id = ? AND occurrence_date = ?`, toSessionID, toDate, fromSessionID, fromDate); err != nil {
		return nil, fmt.Errorf("moving night entries: %w", err)
	}
	after, err := r.ListNightEntries(ctx, toSessionID, toDate)
	if err != nil {
		return nil, err
	}
	at := make(map[string]bool, len(after))
	for _, a := range after {
		at[a.NoteID] = true
	}
	var moved []NightEntryRow
	for _, b := range before {
		if at[b.NoteID] {
			b.SessionID, b.Date = toSessionID, toDate
			moved = append(moved, b)
		}
	}
	return moved, nil
}

func (r *nightEntryRepository) MoveNightEntriesFrom(ctx context.Context, fromSessionID, toSessionID, fromDate string) error {
	if _, err := r.db.ExecContext(ctx, `
		UPDATE IGNORE session_night_entries SET session_id = ?
		WHERE session_id = ? AND occurrence_date >= ?`, toSessionID, fromSessionID, fromDate); err != nil {
		return fmt.Errorf("handing night entries on: %w", err)
	}
	return nil
}

func (r *nightEntryRepository) DeleteNightEntry(ctx context.Context, sessionID, date, userID string) error {
	if _, err := r.db.ExecContext(ctx, `
		DELETE FROM session_night_entries WHERE session_id = ? AND occurrence_date = ? AND user_id = ?`,
		sessionID, date, userID); err != nil {
		return fmt.Errorf("deleting night entry record: %w", err)
	}
	return nil
}

func (r *nightEntryRepository) ListEntryNights(ctx context.Context) ([]EntryNightState, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT e.session_id, DATE_FORMAT(e.occurrence_date, '%Y-%m-%d'), e.user_id, e.note_id,
		       s.campaign_id, s.name, s.scheduled_date, s.status, s.deleted_at IS NOT NULL,
		       s.is_recurring, s.recurrence_type, s.recurrence_interval, s.recurrence_day_of_week,
		       s.recurrence_end_date, s.recurrence_day_of_month
		FROM session_night_entries e
		JOIN sessions s ON s.id = e.session_id
		ORDER BY e.session_id, e.occurrence_date, e.user_id`)
	if err != nil {
		return nil, fmt.Errorf("listing entries with their nights: %w", err)
	}
	defer rows.Close()
	var out []EntryNightState
	var series []Session
	for rows.Next() {
		var e EntryNightState
		s := &e.Session
		if err := rows.Scan(&e.SessionID, &e.Date, &e.UserID, &e.NoteID,
			&s.CampaignID, &s.Name, &s.ScheduledDate, &s.Status, &e.Deleted,
			&s.IsRecurring, &s.RecurrenceType, &s.RecurrenceInterval, &s.RecurrenceDayOfWeek,
			&s.RecurrenceEndDate, &s.RecurrenceDayOfMonth); err != nil {
			return nil, fmt.Errorf("scanning entry night: %w", err)
		}
		s.ID = e.SessionID
		s.normalizeDates()
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Skipped nights are what tells a series' moved-away night from a live one.
	for i := range out {
		if i == 0 || out[i].SessionID != out[i-1].SessionID {
			series = append(series, out[i].Session)
		}
	}
	if err := loadSkippedNights(ctx, r.db, series); err != nil {
		return nil, err
	}
	skipped := make(map[string]map[string]bool, len(series))
	for _, s := range series {
		skipped[s.ID] = s.Skipped
	}
	for i := range out {
		out[i].Session.Skipped = skipped[out[i].SessionID]
	}
	return out, nil
}

func (r *nightEntryRepository) list(ctx context.Context, query string, args ...any) ([]NightEntryRow, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("listing night entries: %w", err)
	}
	defer rows.Close()
	var out []NightEntryRow
	for rows.Next() {
		var e NightEntryRow
		if err := rows.Scan(&e.SessionID, &e.Date, &e.UserID, &e.NoteID); err != nil {
			return nil, fmt.Errorf("scanning night entry: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// noteBatch bounds the ids bound in one query; the Journal asks about every
// note the viewer can see.
const noteBatch = 1000

func (r *nightEntryRepository) ListNightEntriesByNote(ctx context.Context, campaignID string, noteIDs []string) ([]NightEntryNight, error) {
	var out []NightEntryNight
	for len(noteIDs) > 0 {
		n := min(len(noteIDs), noteBatch)
		part, err := r.byNote(ctx, campaignID, noteIDs[:n])
		if err != nil {
			return nil, err
		}
		out = append(out, part...)
		noteIDs = noteIDs[n:]
	}
	return out, nil
}

func (r *nightEntryRepository) byNote(ctx context.Context, campaignID string, noteIDs []string) ([]NightEntryNight, error) {
	args := []any{campaignID}
	for _, id := range noteIDs {
		args = append(args, id)
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT e.session_id, DATE_FORMAT(e.occurrence_date, '%Y-%m-%d'), e.user_id, e.note_id,
		       s.name, COALESCE(s.scheduled_time, ''), COALESCE(s.scheduled_tz, '')
		FROM session_night_entries e
		JOIN sessions s ON s.id = e.session_id
		WHERE s.campaign_id = ? AND s.deleted_at IS NULL
		  AND e.note_id IN (`+placeholders(len(noteIDs))+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("listing night entries by note: %w", err)
	}
	defer rows.Close()
	var out []NightEntryNight
	for rows.Next() {
		var e NightEntryNight
		if err := rows.Scan(&e.SessionID, &e.Date, &e.UserID, &e.NoteID, &e.Name, &e.Time, &e.TZ); err != nil {
			return nil, fmt.Errorf("scanning night entry: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (r *nightEntryRepository) ListBellNights(ctx context.Context, from, to string) ([]Session, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, campaign_id, name, scheduled_date, scheduled_time, scheduled_tz, status,
		       is_recurring, recurrence_type, recurrence_interval, recurrence_day_of_week, recurrence_end_date, recurrence_day_of_month
		FROM sessions
		WHERE deleted_at IS NULL AND status IN ('planned', 'completed')
		  AND ((scheduled_date BETWEEN ? AND ?)
		       OR (is_recurring = 1 AND scheduled_date <= ?
		           AND (recurrence_end_date IS NULL OR recurrence_end_date >= ?)))`,
		from, to, to, from)
	if err != nil {
		return nil, fmt.Errorf("listing nights for bells: %w", err)
	}
	defer rows.Close()
	var out []Session
	for rows.Next() {
		var s Session
		if err := rows.Scan(&s.ID, &s.CampaignID, &s.Name, &s.ScheduledDate, &s.ScheduledTime, &s.ScheduledTZ, &s.Status,
			&s.IsRecurring, &s.RecurrenceType, &s.RecurrenceInterval, &s.RecurrenceDayOfWeek, &s.RecurrenceEndDate, &s.RecurrenceDayOfMonth); err != nil {
			return nil, fmt.Errorf("scanning night for bells: %w", err)
		}
		s.normalizeDates()
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, loadSkippedNights(ctx, r.db, out)
}

func (r *nightEntryRepository) ClaimNightBell(ctx context.Context, sessionID, date, userID, kind string) (bool, error) {
	res, err := r.db.ExecContext(ctx, `
		INSERT IGNORE INTO session_night_bells (session_id, occurrence_date, user_id, kind)
		VALUES (?, ?, ?, ?)`, sessionID, date, userID, kind)
	if err != nil {
		return false, fmt.Errorf("claiming night bell: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("claiming night bell: %w", err)
	}
	return n == 1, nil
}

// placeholders is "?, ?, ?" for n values.
func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?, ", n), ", ")
}
