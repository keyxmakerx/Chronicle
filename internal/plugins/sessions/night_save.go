package sessions

// Saving to one night while the game night may be changing under the request.
// Which record a date belongs to is only settled with the sessions row locked;
// a row that no longer matches what the date was checked against is checked
// again, as if the save had arrived after the change.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// NightTarget is a night a save was asked for, with what the row said when the
// date was accepted.
type NightTarget struct {
	date      string // "" for the row's own
	own       string
	status    string
	recurring bool
}

// targetOf is the target of a save for date, already accepted against s.
func targetOf(s *Session, date string) NightTarget {
	return NightTarget{date: date, own: strPtrVal(s.ScheduledDate), status: s.Status, recurring: s.IsRecurring}
}

// errNightChanged means the row changed between accepting a date and writing.
var errNightChanged = errors.New("the game night changed while saving")

// nightChangedMessage refuses a save whose game night changed twice over.
const nightChangedMessage = "this game night was changed while you were saving"

// saveNight accepts a night and writes to it, doing both once more if the row
// changed in between.
func saveNight(accept func() (NightTarget, error), write func(NightTarget) error) error {
	for tries := 1; ; tries++ {
		night, err := accept()
		if err != nil {
			return err
		}
		err = write(night)
		if !errors.Is(err, errNightChanged) {
			return err
		}
		if tries == 2 {
			return apperror.NewBadRequest(nightChangedMessage)
		}
	}
}

// lockSession takes the game night's row for the rest of the transaction.
// Everything that files recaps takes it before touching anything else, so two
// of them queue instead of deadlocking.
func lockSession(ctx context.Context, tx *sql.Tx, id string) error {
	var got string
	err := tx.QueryRowContext(ctx, `SELECT id FROM sessions WHERE id = ? FOR UPDATE`, id).Scan(&got)
	if errors.Is(err, sql.ErrNoRows) {
		return apperror.NewNotFound("session not found")
	}
	if err != nil {
		return fmt.Errorf("locking a game night: %w", err)
	}
	return nil
}

// writeNight runs write in a transaction holding the game night's row, with
// the slot the night has at that moment (see recapSlot).
func writeNight(ctx context.Context, db *sql.DB, id string, night NightTarget,
	write func(tx *sql.Tx, slot string) error) error {
	return inTx(ctx, db, func(tx *sql.Tx) error {
		var own, status string
		var recurring bool
		err := tx.QueryRowContext(ctx,
			`SELECT COALESCE(DATE_FORMAT(scheduled_date, '%Y-%m-%d'), ''), status, is_recurring
			 FROM sessions WHERE id = ? FOR UPDATE`, id).Scan(&own, &status, &recurring)
		if errors.Is(err, sql.ErrNoRows) {
			return apperror.NewNotFound("session not found")
		}
		if err != nil {
			return fmt.Errorf("locking a game night: %w", err)
		}
		if night.date == "" {
			return write(tx, "")
		}
		if own != night.own || status != night.status || recurring != night.recurring {
			return errNightChanged
		}
		slot := recapSlot(&Session{ScheduledDate: &own}, night.date)
		if slot != "" {
			// A night moved off the series meanwhile has no record to write to.
			var gone bool
			if err := tx.QueryRowContext(ctx,
				`SELECT EXISTS(SELECT 1 FROM session_occurrence_skips WHERE session_id = ? AND occurrence_date = ?)
				   AND NOT EXISTS(SELECT 1 FROM session_night_recaps WHERE session_id = ? AND night_date = ?)`,
				id, slot, id, slot).Scan(&gone); err != nil {
				return fmt.Errorf("checking a night is still there: %w", err)
			}
			if gone {
				return errNightChanged
			}
		}
		return write(tx, slot)
	})
}
