// answered.go reads the requests a player made that the GM has answered, for
// the campaign home's "Since you were last here" block: a shop basket or a
// stash move that waited, and what became of it.

package armory

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"time"
)

// AnsweredRequest is one of the player's requests the GM answered.
type AnsweredRequest struct {
	// What names the request: the item moved, "Coins", or the shop bought
	// from.
	What string
	// Status is MoveApplied, MoveDeclined or MoveFailed.
	Status    string
	DecidedAt time.Time
}

// AnsweredReader reads answered requests straight from their tables.
type AnsweredReader struct{ db *sql.DB }

// NewAnsweredReader creates the reader.
func NewAnsweredReader(db *sql.DB) *AnsweredReader { return &AnsweredReader{db: db} }

// AnsweredSince lists the requests userID made that someone else answered
// after since, newest first, at most limit. Only the player's own requests
// are read, and a move the player made without asking (decided by
// themselves, or never waiting) is not an answer, so it is left out.
func (r *AnsweredReader) AnsweredSince(ctx context.Context, campaignID, userID string, since time.Time, limit int) ([]AnsweredRequest, error) {
	if limit <= 0 {
		return nil, nil
	}
	var out []AnsweredRequest
	read := func(what, q string) error {
		rows, err := r.db.QueryContext(ctx, q, campaignID, userID, since.UTC(), limit)
		if err != nil {
			return fmt.Errorf("reading answered %s: %w", what, err)
		}
		defer rows.Close()
		for rows.Next() {
			var a AnsweredRequest
			if err := rows.Scan(&a.What, &a.Status, &a.DecidedAt); err != nil {
				return fmt.Errorf("scanning answered %s: %w", what, err)
			}
			out = append(out, a)
		}
		return rows.Err()
	}
	if err := read("buys", `SELECT COALESCE(e.name, ''), r.status, r.decided_at
		FROM shop_purchase_requests r LEFT JOIN entities e ON e.id = r.shop_entity_id
		WHERE r.campaign_id = ? AND r.requested_by = ? AND r.status <> 'pending'
		AND r.decided_at > ? AND r.decided_by IS NOT NULL AND r.decided_by <> r.requested_by
		ORDER BY r.decided_at DESC LIMIT ?`); err != nil {
		return nil, err
	}
	if err := read("moves", `SELECT IF(m.kind = 'money', 'Coins', COALESCE(e.name, '')), m.status, m.decided_at
		FROM item_moves m LEFT JOIN entities e ON e.id = m.item_entity_id
		WHERE m.campaign_id = ? AND m.requested_by = ? AND m.status <> 'pending'
		AND m.decided_at > ? AND m.decided_by IS NOT NULL AND m.decided_by <> m.requested_by
		ORDER BY m.decided_at DESC LIMIT ?`); err != nil {
		return nil, err
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].DecidedAt.After(out[j].DecidedAt) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// AnsweredWord is how the block says what became of a request.
func AnsweredWord(status string) string {
	switch status {
	case MoveApplied:
		return "allowed"
	case MoveDeclined:
		return "turned down"
	default:
		return "couldn't go through"
	}
}
