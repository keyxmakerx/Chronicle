package calendar

import (
	"context"
	"database/sql"
	"fmt"
)

// MoonRevealRepository stores the days a hidden moon is shown to players, in
// calendar_moon_reveals. Every write is scoped to the moon's calendar, so an
// id from another calendar changes nothing.
type MoonRevealRepository interface {
	// RevealsFor returns the reveals of the calendar's moons, by moon id,
	// oldest first.
	RevealsFor(ctx context.Context, calendarID string) (map[int][]MoonReveal, error)
	// AddReveal stores a reveal on a moon and returns its id; false when the
	// moon is not in the calendar.
	AddReveal(ctx context.Context, calendarID string, moonID int, r MoonReveal) (int, bool, error)
	// DeleteReveal removes one reveal of a moon; false when there was none.
	DeleteReveal(ctx context.Context, calendarID string, moonID, id int) (bool, error)
}

type moonRevealRepo struct{ db *sql.DB }

// NewMoonRevealRepository returns the MariaDB moon reveal store.
func NewMoonRevealRepository(db *sql.DB) MoonRevealRepository { return &moonRevealRepo{db: db} }

func (r *moonRevealRepo) RevealsFor(ctx context.Context, calendarID string) (map[int][]MoonReveal, error) {
	return loadMoonReveals(ctx, r.db, calendarID)
}

// loadMoonReveals reads the calendar's reveals by moon id through ex.
func loadMoonReveals(ctx context.Context, ex dbExecutor, calendarID string) (map[int][]MoonReveal, error) {
	rows, err := ex.QueryContext(ctx,
		`SELECT id, moon_id, kind, start_year, start_month, start_day, end_year, end_month, end_day, event_id
		 FROM calendar_moon_reveals WHERE calendar_id = ? ORDER BY id`, calendarID)
	if err != nil {
		return nil, fmt.Errorf("list moon reveals: %w", err)
	}
	defer rows.Close()
	out := map[int][]MoonReveal{}
	for rows.Next() {
		var rv MoonReveal
		var moonID int
		var sy, sm, sd, ey, em, ed sql.NullInt64
		var eventID sql.NullString
		if err := rows.Scan(&rv.ID, &moonID, &rv.Kind, &sy, &sm, &sd, &ey, &em, &ed, &eventID); err != nil {
			return nil, fmt.Errorf("scan moon reveal: %w", err)
		}
		if sy.Valid && sm.Valid && sd.Valid {
			rv.Start = &DayDate{Year: int(sy.Int64), Month: int(sm.Int64), Day: int(sd.Int64)}
		}
		if ey.Valid && em.Valid && ed.Valid {
			rv.End = &DayDate{Year: int(ey.Int64), Month: int(em.Int64), Day: int(ed.Int64)}
		}
		if eventID.Valid {
			rv.EventID = &eventID.String
		}
		out[moonID] = append(out[moonID], rv)
	}
	return out, rows.Err()
}

func (r *moonRevealRepo) AddReveal(ctx context.Context, calendarID string, moonID int, rv MoonReveal) (int, bool, error) {
	var sy, sm, sd, ey, em, ed any
	if rv.Start != nil {
		sy, sm, sd = rv.Start.Year, rv.Start.Month, rv.Start.Day
	}
	if rv.End != nil {
		ey, em, ed = rv.End.Year, rv.End.Month, rv.End.Day
	}
	var eventID any
	if rv.EventID != nil {
		eventID = *rv.EventID
	}
	// Selecting from calendar_moons makes the insert a no-op for a moon that
	// is not in this calendar, whatever the caller checked.
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO calendar_moon_reveals
		   (calendar_id, moon_id, kind, start_year, start_month, start_day, end_year, end_month, end_day, event_id)
		 SELECT ?, id, ?, ?, ?, ?, ?, ?, ?, ? FROM calendar_moons WHERE id = ? AND calendar_id = ?`,
		calendarID, rv.Kind, sy, sm, sd, ey, em, ed, eventID, moonID, calendarID)
	if err != nil {
		return 0, false, fmt.Errorf("add moon reveal: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil || n == 0 {
		return 0, false, err
	}
	id, err := res.LastInsertId()
	return int(id), true, err
}

func (r *moonRevealRepo) DeleteReveal(ctx context.Context, calendarID string, moonID, id int) (bool, error) {
	res, err := r.db.ExecContext(ctx,
		`DELETE FROM calendar_moon_reveals WHERE id = ? AND moon_id = ? AND calendar_id = ?`, id, moonID, calendarID)
	if err != nil {
		return false, fmt.Errorf("delete moon reveal: %w", err)
	}
	n, err := res.RowsAffected()
	return n > 0, err
}
