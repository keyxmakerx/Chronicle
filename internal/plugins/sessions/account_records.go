package sessions

// What a game night holds about one person, when their account changes: a
// guest merged into an account, or an account deleted. Leaving a campaign
// changes none of it, as with their answers and shared notes.

import (
	"context"
	"database/sql"
	"fmt"
)

// ReassignNightRecords hands a merged guest's answers, lines, added notes,
// Journal entries and attendance in one campaign to the account they merged
// into. Where the account already has a row of its own for the same night,
// that one stands and the guest's goes, except that an answer the guest gave
// fills an account's row that holds none. It is safe to run twice.
func (r *sessionRepository) ReassignNightRecords(ctx context.Context, campaignID, fromUserID, toUserID string) (int64, error) {
	var moved int64
	err := r.inTx(ctx, func(tx *sql.Tx) error {
		moved = 0
		run := func(q string, args ...any) error {
			res, err := tx.ExecContext(ctx, q, args...)
			if err != nil {
				return fmt.Errorf("moving a guest's game-night records: %w", err)
			}
			n, err := res.RowsAffected()
			moved += n
			return err
		}
		// A placeholder the account holds is no answer: one the guest gave
		// goes into it before the account's row stands.
		for _, table := range []struct{ name, night string }{
			{"session_attendees", ""},
			{"session_occurrence_rsvps", " AND g.occurrence_date = a.occurrence_date"},
		} {
			if err := run(`UPDATE `+table.name+` a
				JOIN `+table.name+` g ON g.session_id = a.session_id`+table.night+`
				JOIN sessions s ON s.id = a.session_id
				SET a.status = g.status, a.needs_recheck = g.needs_recheck,
				    a.responded_at = g.responded_at, a.note = COALESCE(a.note, g.note)
				WHERE s.campaign_id = ? AND a.user_id = ? AND g.user_id = ?
				  AND a.status IN (?, ?) AND g.status NOT IN (?, ?)`,
				campaignID, toUserID, fromUserID,
				RSVPInvited, RSVPCarriedYes, RSVPInvited, RSVPCarriedYes); err != nil {
				return err
			}
		}
		// The table names are fixed here, never input.
		for _, table := range []string{
			"session_attendees", "session_occurrence_rsvps", "session_night_presence",
			"session_night_entries", "session_night_notes",
		} {
			mine := `session_id IN (SELECT id FROM sessions WHERE campaign_id = ?) AND user_id = ?`
			if err := run(`UPDATE IGNORE `+table+` SET user_id = ? WHERE `+mine, toUserID, campaignID, fromUserID); err != nil {
				return err
			}
			if err := run(`DELETE FROM `+table+` WHERE `+mine, campaignID, fromUserID); err != nil {
				return err
			}
		}
		if err := run(`UPDATE session_night_presence SET set_by = ?
			WHERE set_by = ? AND session_id IN (SELECT id FROM sessions WHERE campaign_id = ?)`,
			toUserID, fromUserID, campaignID); err != nil {
			return err
		}
		return run(`UPDATE session_night_lines SET user_id = ? WHERE campaign_id = ? AND user_id = ?`,
			toUserID, campaignID, fromUserID)
	})
	return moved, err
}

// DeletePrivateNightLines removes a deleted account's lines that the whole
// party can't read, as its private notes are removed.
func (r *sessionRepository) DeletePrivateNightLines(ctx context.Context, userID string) (int64, error) {
	res, err := r.db.ExecContext(ctx,
		`DELETE FROM session_night_lines WHERE user_id = ? AND audience <> ?`, userID, AudienceParty)
	if err != nil {
		return 0, fmt.Errorf("deleting private night lines: %w", err)
	}
	return res.RowsAffected()
}

// ReadCampaignAsks marks read the questions one campaign is still asking a
// person who has left it. A series' ask is never settled by an answer, so it
// would otherwise come back every week.
func (r *sessionRepository) ReadCampaignAsks(ctx context.Context, campaignID, userID string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE notifications SET read_at = UTC_TIMESTAMP()
		 WHERE campaign_id = ? AND user_id = ? AND type IN (?, ?) AND read_at IS NULL`,
		campaignID, userID, NotifSessionScheduled, NotifProposalCreated)
	if err != nil {
		return fmt.Errorf("clearing a former member's asks: %w", err)
	}
	return nil
}
