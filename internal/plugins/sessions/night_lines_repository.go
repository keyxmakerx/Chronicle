package sessions

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// NightLineRepository stores a night's log besides its entries: the lines
// members jot down (session_night_lines) and the Journal notes they added
// to it (session_night_notes).
type NightLineRepository interface {
	InsertLine(ctx context.Context, row NightLineRow) error
	// GetLine returns one line, or nil when there is none.
	GetLine(ctx context.Context, id string) (*NightLineRow, error)
	// UpdateLine changes the text and/or audience of a line; a nil argument
	// leaves that column as it is.
	UpdateLine(ctx context.Context, id string, bodyHTML, audience *string) error
	DeleteLine(ctx context.Context, id string) error
	// ListLines returns every line of one night, oldest first.
	ListLines(ctx context.Context, sessionID, occurrenceDate string) ([]NightLineRow, error)

	// ListLinesOfSessions and ListNotesOfSessions are ListLines and
	// ListNightNotes for every night of the game nights, in the same order.
	ListLinesOfSessions(ctx context.Context, sessionIDs []string) ([]NightLineRow, error)
	ListNotesOfSessions(ctx context.Context, sessionIDs []string) ([]NightNoteRow, error)

	// InsertNightNote records a note added to a night; false means it was
	// already there.
	InsertNightNote(ctx context.Context, row NightNoteRow) (bool, error)
	// ListNightNotes returns the notes added to one night, oldest first.
	ListNightNotes(ctx context.Context, sessionID, occurrenceDate string) ([]NightNoteRow, error)
	// DeleteNightNote takes one member's note off a night. The note itself
	// is never touched.
	DeleteNightNote(ctx context.Context, sessionID, occurrenceDate, noteID, userID string) error
	// NotesOnNights returns which of noteIDs already belong to a night,
	// as an added note or as a night entry.
	NotesOnNights(ctx context.Context, noteIDs []string) (map[string]bool, error)

	// HeroLineRows returns up to q.Limit lines the viewer may read that name
	// q's hero or may mention them, newest night first; see hero_lines.go.
	HeroLineRows(ctx context.Context, q heroRowQuery) ([]heroRow, error)

	// MoveNightLog points the lines and added notes of one night at another.
	// An added note the target night already has stays where it was.
	MoveNightLog(ctx context.Context, fromSessionID, fromDate, toSessionID, toDate string) error
	// MoveNightLogFrom points the lines and added notes of a session's nights
	// dated fromDate or later at another session.
	MoveNightLogFrom(ctx context.Context, fromSessionID, toSessionID, fromDate string) error
}

// NightLineRow is one stored line.
type NightLineRow struct {
	ID         string
	CampaignID string
	SessionID  string
	Date       string
	UserID     string
	BodyHTML   string
	Audience   string
	CreatedAt  time.Time
	// CharacterID and ItemID are empty for a line that is about no hero.
	CharacterID string
	ItemID      string
}

// lineColumns is what scanLine reads, in order.
const lineColumns = `l.id, l.campaign_id, l.session_id, DATE_FORMAT(l.occurrence_date, '%Y-%m-%d'), l.user_id,
	l.body_html, l.audience, l.created_at, COALESCE(l.character_id, ''), COALESCE(l.item_entity_id, '')`

// scanLine reads lineColumns, then whatever more the query selected.
func scanLine(row interface{ Scan(...any) error }, l *NightLineRow, more ...any) error {
	return row.Scan(append([]any{&l.ID, &l.CampaignID, &l.SessionID, &l.Date, &l.UserID, &l.BodyHTML,
		&l.Audience, &l.CreatedAt, &l.CharacterID, &l.ItemID}, more...)...)
}

func orNull(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// NightNoteRow is one Journal note added to a night.
type NightNoteRow struct {
	SessionID string
	Date      string
	UserID    string
	NoteID    string
}

type nightLineRepository struct {
	db *sql.DB
}

// NewNightLineRepository creates the night lines repository.
func NewNightLineRepository(db *sql.DB) NightLineRepository {
	return &nightLineRepository{db: db}
}

func (r *nightLineRepository) InsertLine(ctx context.Context, row NightLineRow) error {
	// The writer's clock, in UTC, so the stored time does not depend on the
	// database server's zone.
	created := row.CreatedAt.UTC()
	if row.CreatedAt.IsZero() {
		created = time.Now().UTC()
	}
	if _, err := r.db.ExecContext(ctx, `
		INSERT INTO session_night_lines (id, campaign_id, session_id, occurrence_date, user_id, body_html, audience, created_at,
			character_id, item_entity_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		row.ID, row.CampaignID, row.SessionID, row.Date, row.UserID, row.BodyHTML, row.Audience, created,
		orNull(row.CharacterID), orNull(row.ItemID)); err != nil {
		return fmt.Errorf("inserting night line: %w", err)
	}
	return nil
}

func (r *nightLineRepository) GetLine(ctx context.Context, id string) (*NightLineRow, error) {
	var l NightLineRow
	err := scanLine(r.db.QueryRowContext(ctx, `
		SELECT `+lineColumns+`
		FROM session_night_lines l WHERE l.id = ?`, id), &l)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading night line: %w", err)
	}
	return &l, nil
}

func (r *nightLineRepository) UpdateLine(ctx context.Context, id string, bodyHTML, audience *string) error {
	// COALESCE keeps a column whose argument is NULL, so an edit that names
	// one field cannot rewrite the other.
	if _, err := r.db.ExecContext(ctx, `
		UPDATE session_night_lines SET body_html = COALESCE(?, body_html), audience = COALESCE(?, audience)
		WHERE id = ?`, bodyHTML, audience, id); err != nil {
		return fmt.Errorf("updating night line: %w", err)
	}
	return nil
}

func (r *nightLineRepository) DeleteLine(ctx context.Context, id string) error {
	if _, err := r.db.ExecContext(ctx, `DELETE FROM session_night_lines WHERE id = ?`, id); err != nil {
		return fmt.Errorf("deleting night line: %w", err)
	}
	return nil
}

func (r *nightLineRepository) ListLines(ctx context.Context, sessionID, occurrenceDate string) ([]NightLineRow, error) {
	return r.lines(ctx, `l.session_id = ? AND l.occurrence_date = ?`, sessionID, occurrenceDate)
}

func (r *nightLineRepository) ListLinesOfSessions(ctx context.Context, sessionIDs []string) ([]NightLineRow, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	return r.lines(ctx, `l.session_id IN (`+placeholders(len(sessionIDs))+`)`, anys(sessionIDs)...)
}

func (r *nightLineRepository) lines(ctx context.Context, where string, args ...any) ([]NightLineRow, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT `+lineColumns+`
		FROM session_night_lines l
		WHERE `+where+`
		ORDER BY l.created_at, l.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("listing night lines: %w", err)
	}
	defer rows.Close()
	var out []NightLineRow
	for rows.Next() {
		var l NightLineRow
		if err := scanLine(rows, &l); err != nil {
			return nil, fmt.Errorf("scanning night line: %w", err)
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (r *nightLineRepository) InsertNightNote(ctx context.Context, row NightNoteRow) (bool, error) {
	res, err := r.db.ExecContext(ctx, `
		INSERT IGNORE INTO session_night_notes (session_id, occurrence_date, user_id, note_id)
		VALUES (?, ?, ?, ?)`, row.SessionID, row.Date, row.UserID, row.NoteID)
	if err != nil {
		return false, fmt.Errorf("adding note to night: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("adding note to night: %w", err)
	}
	return n == 1, nil
}

func (r *nightLineRepository) ListNightNotes(ctx context.Context, sessionID, occurrenceDate string) ([]NightNoteRow, error) {
	return r.notes(ctx, `session_id = ? AND occurrence_date = ?`, sessionID, occurrenceDate)
}

func (r *nightLineRepository) ListNotesOfSessions(ctx context.Context, sessionIDs []string) ([]NightNoteRow, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	return r.notes(ctx, `session_id IN (`+placeholders(len(sessionIDs))+`)`, anys(sessionIDs)...)
}

func (r *nightLineRepository) notes(ctx context.Context, where string, args ...any) ([]NightNoteRow, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT session_id, DATE_FORMAT(occurrence_date, '%Y-%m-%d'), user_id, note_id
		FROM session_night_notes
		WHERE `+where+`
		ORDER BY created_at, note_id`, args...)
	if err != nil {
		return nil, fmt.Errorf("listing night notes: %w", err)
	}
	defer rows.Close()
	var out []NightNoteRow
	for rows.Next() {
		var n NightNoteRow
		if err := rows.Scan(&n.SessionID, &n.Date, &n.UserID, &n.NoteID); err != nil {
			return nil, fmt.Errorf("scanning night note: %w", err)
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (r *nightLineRepository) DeleteNightNote(ctx context.Context, sessionID, occurrenceDate, noteID, userID string) error {
	if _, err := r.db.ExecContext(ctx, `
		DELETE FROM session_night_notes
		WHERE session_id = ? AND occurrence_date = ? AND note_id = ? AND user_id = ?`,
		sessionID, occurrenceDate, noteID, userID); err != nil {
		return fmt.Errorf("removing note from night: %w", err)
	}
	return nil
}

func (r *nightLineRepository) NotesOnNights(ctx context.Context, noteIDs []string) (map[string]bool, error) {
	out := map[string]bool{}
	for len(noteIDs) > 0 {
		n := min(len(noteIDs), noteBatch)
		args := make([]any, 0, 2*n)
		for _, id := range noteIDs[:n] {
			args = append(args, id)
		}
		args = append(args, args...)
		rows, err := r.db.QueryContext(ctx, `
			SELECT note_id FROM session_night_notes WHERE note_id IN (`+placeholders(n)+`)
			UNION
			SELECT note_id FROM session_night_entries WHERE note_id IN (`+placeholders(n)+`)`, args...)
		if err != nil {
			return nil, fmt.Errorf("finding notes already on a night: %w", err)
		}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return nil, fmt.Errorf("scanning note on a night: %w", err)
			}
			out[id] = true
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
		noteIDs = noteIDs[n:]
	}
	return out, nil
}

func (r *nightLineRepository) MoveNightLog(ctx context.Context, fromSessionID, fromDate, toSessionID, toDate string) error {
	if _, err := r.db.ExecContext(ctx, `
		UPDATE session_night_lines SET session_id = ?, occurrence_date = ?
		WHERE session_id = ? AND occurrence_date = ?`, toSessionID, toDate, fromSessionID, fromDate); err != nil {
		return fmt.Errorf("moving night lines: %w", err)
	}
	// IGNORE: the primary key allows a note once per night.
	if _, err := r.db.ExecContext(ctx, `
		UPDATE IGNORE session_night_notes SET session_id = ?, occurrence_date = ?
		WHERE session_id = ? AND occurrence_date = ?`, toSessionID, toDate, fromSessionID, fromDate); err != nil {
		return fmt.Errorf("moving night notes: %w", err)
	}
	if _, err := r.db.ExecContext(ctx, `
		UPDATE IGNORE session_evenings SET session_id = ?, night_date = ?
		WHERE session_id = ? AND night_date = ?`, toSessionID, toDate, fromSessionID, fromDate); err != nil {
		return fmt.Errorf("moving the night's evening: %w", err)
	}
	return nil
}

func (r *nightLineRepository) MoveNightLogFrom(ctx context.Context, fromSessionID, toSessionID, fromDate string) error {
	if _, err := r.db.ExecContext(ctx, `
		UPDATE session_night_lines SET session_id = ?
		WHERE session_id = ? AND occurrence_date >= ?`, toSessionID, fromSessionID, fromDate); err != nil {
		return fmt.Errorf("handing night lines on: %w", err)
	}
	if _, err := r.db.ExecContext(ctx, `
		UPDATE IGNORE session_night_notes SET session_id = ?
		WHERE session_id = ? AND occurrence_date >= ?`, toSessionID, fromSessionID, fromDate); err != nil {
		return fmt.Errorf("handing night notes on: %w", err)
	}
	if _, err := r.db.ExecContext(ctx, `
		UPDATE IGNORE session_evenings SET session_id = ?
		WHERE session_id = ? AND night_date >= ?`, toSessionID, fromSessionID, fromDate); err != nil {
		return fmt.Errorf("handing evenings on: %w", err)
	}
	return nil
}
