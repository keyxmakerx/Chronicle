package sessions

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// Moving one night of a repeating game night. The series keeps its pattern;
// the night is taken out of it (session_occurrence_skips) and a one-off night
// is made on the new day, which invites everyone like any new night. Every
// date walk leaves a skipped night out because the repository fills
// Session.Skipped on the reads those walks use.

// loadSkipped fills Skipped on each repeating session in one query.
func (r *sessionRepository) loadSkipped(ctx context.Context, sessions []Session) error {
	return loadSkippedNights(ctx, r.db, sessions)
}

// loadSkippedNights is loadSkipped for any repository holding the database,
// so every read that feeds a date walk can fill Skipped the same way.
func loadSkippedNights(ctx context.Context, db *sql.DB, sessions []Session) error {
	idx := map[string][]int{}
	var ids []any
	for i := range sessions {
		if !sessions[i].IsRecurring {
			continue
		}
		if _, seen := idx[sessions[i].ID]; !seen {
			ids = append(ids, sessions[i].ID)
		}
		idx[sessions[i].ID] = append(idx[sessions[i].ID], i)
	}
	if len(ids) == 0 {
		return nil
	}
	q := `SELECT session_id, occurrence_date FROM session_occurrence_skips
	      WHERE session_id IN (?` + strings.Repeat(",?", len(ids)-1) + `)`
	rows, err := db.QueryContext(ctx, q, ids...)
	if err != nil {
		return fmt.Errorf("listing skipped nights: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var sid, date string
		if err := rows.Scan(&sid, &date); err != nil {
			return fmt.Errorf("scanning skipped night: %w", err)
		}
		if len(date) > 10 {
			date = date[:10]
		}
		for _, i := range idx[sid] {
			if sessions[i].Skipped == nil {
				sessions[i].Skipped = map[string]bool{}
			}
			sessions[i].Skipped[date] = true
		}
	}
	return rows.Err()
}

// SkipOccurrence takes one night out of a series. movedTo names the one-off
// night made in its place, if any, which takes the recap at recapSlot with it
// in the same transaction. Skipping the same night again only updates where it
// went.
func (r *sessionRepository) SkipOccurrence(ctx context.Context, sessionID, date string, movedTo *string, recapSlot string) error {
	err := r.inTx(ctx, func(tx *sql.Tx) error {
		// First, before the insert's own shared lock on the row, or a recap
		// save waiting on it deadlocks with this.
		if err := lockSession(ctx, tx, sessionID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO session_occurrence_skips (session_id, occurrence_date, moved_to_session_id)
			 VALUES (?, ?, ?)
			 ON DUPLICATE KEY UPDATE moved_to_session_id = VALUES(moved_to_session_id)`,
			sessionID, date, movedTo); err != nil {
			return err
		}
		if movedTo == nil {
			return nil
		}
		var newDate string
		if err := tx.QueryRowContext(ctx,
			`SELECT COALESCE(DATE_FORMAT(scheduled_date, '%Y-%m-%d'), '') FROM sessions WHERE id = ?`,
			*movedTo).Scan(&newDate); err != nil {
			return err
		}
		if err := moveNightPresence(ctx, tx, sessionID, date, *movedTo, newDate); err != nil {
			return err
		}
		return moveNightRecord(ctx, tx, sessionID, recapSlot, *movedTo)
	})
	if err != nil {
		return apperror.NewInternal(fmt.Errorf("skipping a night: %w", err))
	}
	return nil
}

// CarrySkips copies the nights taken out of one series row onto another,
// from fromDate on. Mark Complete hands a series on to a new row, and the
// nights moved off it must stay off.
func (r *sessionRepository) CarrySkips(ctx context.Context, fromID, toID, fromDate string) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT IGNORE INTO session_occurrence_skips (session_id, occurrence_date, moved_to_session_id)
		 SELECT ?, occurrence_date, moved_to_session_id FROM session_occurrence_skips
		 WHERE session_id = ? AND occurrence_date >= ?`,
		toID, fromID, fromDate)
	if err != nil {
		return apperror.NewInternal(fmt.Errorf("carrying skipped nights: %w", err))
	}
	return nil
}

// CarryOccurrenceRSVPs copies the answers given for one series row's nights
// onto another, from fromDate on, notes and all. A player who has already
// answered a later night must not be asked again because an earlier one was
// marked played.
func (r *sessionRepository) CarryOccurrenceRSVPs(ctx context.Context, fromID, toID, fromDate string) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT IGNORE INTO session_occurrence_rsvps
		   (session_id, user_id, occurrence_date, status, note, excluded_from_count, needs_recheck, responded_at)
		 SELECT ?, user_id, occurrence_date, status, note, excluded_from_count, needs_recheck, responded_at
		 FROM session_occurrence_rsvps
		 WHERE session_id = ? AND occurrence_date >= ?`,
		toID, fromID, fromDate)
	if err != nil {
		return apperror.NewInternal(fmt.Errorf("carrying answers to the next row: %w", err))
	}
	return nil
}

// MoveOccurrenceInput is one night of a series moving to another day.
type MoveOccurrenceInput struct {
	OccurrenceDate string // the series night being moved, YYYY-MM-DD
	NewDate        string // where it goes, YYYY-MM-DD
	NewTime        string // "HH:MM"; empty keeps the series' time
	MovedBy        string
}

// MoveOccurrence moves one night of a repeating game night: it makes a
// one-off night on the new day (same name and zone, the series' time unless
// another is given) and takes the old night out of the series. It returns
// the new night; inviting members is the caller's, as for any new night.
func (s *sessionService) MoveOccurrence(ctx context.Context, campaignID, sessionID string, in MoveOccurrenceInput) (*Session, error) {
	series, err := s.repo.FindByID(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if series.CampaignID != campaignID {
		return nil, apperror.NewNotFound("session not found")
	}
	if !series.IsRecurring || series.RecurrenceType == nil {
		return nil, apperror.NewBadRequest("only a repeating game night has single nights to move")
	}
	if series.Status != StatusPlanned {
		return nil, apperror.NewBadRequest("only a planned game night can have a night moved")
	}
	if !isPlainDate(in.OccurrenceDate) || !isPlainDate(in.NewDate) {
		return nil, apperror.NewBadRequest("dates must look like 2026-12-24")
	}
	today := s.today()
	if in.OccurrenceDate < today || in.NewDate < today {
		return nil, apperror.NewBadRequest("a night that has passed can't be moved")
	}
	if len(occurrenceDates(*series, in.OccurrenceDate, in.OccurrenceDate)) == 0 {
		return nil, apperror.NewBadRequest("that night is not part of this game night")
	}
	// Landing on another of the series' own nights would make two the same day.
	if in.NewDate != in.OccurrenceDate && len(occurrenceDates(*series, in.NewDate, in.NewDate)) > 0 {
		return nil, apperror.NewBadRequest("this game night already meets that day")
	}
	newTime := strPtrVal(series.ScheduledTime)
	if in.NewTime != "" {
		if _, err := time.Parse("15:04", in.NewTime); err != nil {
			return nil, apperror.NewBadRequest("time must look like 19:30")
		}
		newTime = in.NewTime
	}
	if in.NewDate == in.OccurrenceDate && newTime == strPtrVal(series.ScheduledTime) {
		return nil, apperror.NewBadRequest("that night is already on that day and time")
	}

	date := in.NewDate
	input := CreateSessionInput{
		Name:          series.Name,
		Summary:       series.Summary,
		ScheduledDate: &date,
		ScheduledTZ:   series.ScheduledTZ,
		CreatedBy:     in.MovedBy,
	}
	if newTime != "" {
		input.ScheduledTime = &newTime
	} else {
		input.ScheduledTZ = nil
	}
	night, err := s.CreateSession(ctx, campaignID, input)
	if err != nil {
		return nil, err
	}
	if err := s.repo.SkipOccurrence(ctx, series.ID, in.OccurrenceDate, &night.ID, recapSlot(series, in.OccurrenceDate)); err != nil {
		// Without the skip the night would show twice; take the new one back.
		_ = s.repo.Delete(ctx, night.ID)
		return nil, err
	}
	// Entries already started for the old night follow it to the new day.
	s.followNight(ctx, campaignID,
		NightRef{SessionID: series.ID, Date: in.OccurrenceDate, Name: series.Name},
		NightRef{SessionID: night.ID, Date: in.NewDate, Name: night.Name})
	return night, nil
}

// isPlainDate reports whether v is a YYYY-MM-DD calendar date.
func isPlainDate(v string) bool {
	_, err := time.Parse("2006-01-02", v)
	return err == nil && len(v) == 10
}
