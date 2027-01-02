package sessions

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// EveningRow is what one night's row holds; the zero value is a night nobody
// has touched.
type EveningRow struct {
	Notes   eveningNotes
	EndedAt *time.Time
}

// EveningRepository keeps the Director's notes on ending a night.
type EveningRepository interface {
	// Get returns the night's row, or the zero value when there is none.
	Get(ctx context.Context, sessionID, date string) (EveningRow, error)
	// Change reads the night's row under a lock, lets fn change it and
	// stores it, making it when there is none.
	Change(ctx context.Context, sessionID, date string, fn func(*EveningRow)) error
}

type eveningRepository struct{ db *sql.DB }

// NewEveningRepository creates a MariaDB-backed evening repository.
func NewEveningRepository(db *sql.DB) EveningRepository { return &eveningRepository{db: db} }

type rowScanner interface{ Scan(dest ...any) error }

func scanEvening(r rowScanner) (EveningRow, error) {
	var notes string
	var ended sql.NullTime
	if err := r.Scan(&notes, &ended); err != nil {
		return EveningRow{}, err
	}
	var out EveningRow
	if err := json.Unmarshal([]byte(notes), &out.Notes); err != nil {
		return EveningRow{}, fmt.Errorf("reading evening notes: %w", err)
	}
	if ended.Valid {
		t := ended.Time.UTC()
		out.EndedAt = &t
	}
	return out, nil
}

func (r *eveningRepository) Get(ctx context.Context, sessionID, date string) (EveningRow, error) {
	row, err := scanEvening(r.db.QueryRowContext(ctx,
		`SELECT notes, ended_at FROM session_evenings WHERE session_id = ? AND night_date = ?`, sessionID, date))
	if errors.Is(err, sql.ErrNoRows) {
		return EveningRow{}, nil
	}
	if err != nil {
		return EveningRow{}, fmt.Errorf("reading evening: %w", err)
	}
	return row, nil
}

func (r *eveningRepository) Change(ctx context.Context, sessionID, date string, fn func(*EveningRow)) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("changing evening: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	// The row is made first, so two first changes at once queue on its key
	// instead of both finding nothing to lock.
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO session_evenings (session_id, night_date, notes) VALUES (?, ?, '{}')
		 ON DUPLICATE KEY UPDATE session_id = VALUES(session_id)`, sessionID, date); err != nil {
		return fmt.Errorf("making evening: %w", err)
	}
	row, err := scanEvening(tx.QueryRowContext(ctx,
		`SELECT notes, ended_at FROM session_evenings WHERE session_id = ? AND night_date = ? FOR UPDATE`, sessionID, date))
	if err != nil {
		return fmt.Errorf("locking evening: %w", err)
	}
	fn(&row)
	notes, err := json.Marshal(row.Notes)
	if err != nil {
		return fmt.Errorf("writing evening notes: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE session_evenings SET notes = ?, ended_at = ? WHERE session_id = ? AND night_date = ?`,
		string(notes), row.EndedAt, sessionID, date); err != nil {
		return fmt.Errorf("storing evening: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("storing evening: %w", err)
	}
	return nil
}
