package waiting

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Repository keeps what each person was told and put off.
type Repository interface {
	// States is everything kept in a campaign, by user then line key.
	States(ctx context.Context, campaignID string) (map[string]map[string]State, error)
	// Seen records a line the first time it is there for a person.
	Seen(ctx context.Context, campaignID, userID, key string, at time.Time, wasThere bool) error
	// Gone forgets a line that was fixed, so it counts as new if it returns.
	Gone(ctx context.Context, campaignID, userID, key string) error
	Told(ctx context.Context, campaignID, userID, key string, at time.Time) error
	// ToldIn lists the campaigns where the person was told about a hero of
	// theirs that still isn't ready.
	ToldIn(ctx context.Context, userID string) ([]string, error)
	Hide(ctx context.Context, campaignID, userID, key, mark string, at time.Time) error
	// Rang records a ring and reports whether it is the first, so two servers
	// or two ticks never send one twice.
	Rang(ctx context.Context, campaignID, userID, key string, at time.Time) (bool, error)
	// Started is when the campaign was first looked at, which is now when it
	// never was, and the hero needs its players' pages were last counted for.
	Started(ctx context.Context, campaignID string, now time.Time) (at time.Time, needs string, err error)
	// Counted records the needs every player's heroes were just looked at for.
	Counted(ctx context.Context, campaignID, needs string) error
}

type sqlRepository struct{ db *sql.DB }

// NewRepository creates the MariaDB store.
func NewRepository(db *sql.DB) Repository { return &sqlRepository{db: db} }

func (r *sqlRepository) States(ctx context.Context, campaignID string) (map[string]map[string]State, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT user_id, line_key, first_seen, was_there, told_at, hidden_mark, hidden_at
		 FROM waiting_state WHERE campaign_id = ?`, campaignID)
	if err != nil {
		return nil, fmt.Errorf("list waiting state: %w", err)
	}
	defer rows.Close()
	out := map[string]map[string]State{}
	for rows.Next() {
		var user, key string
		var st State
		var seen, told, hid sql.NullTime
		if err := rows.Scan(&user, &key, &seen, &st.WasThere, &told, &st.HiddenMark, &hid); err != nil {
			return nil, fmt.Errorf("scan waiting state: %w", err)
		}
		st.FirstSeen, st.ToldAt, st.HiddenAt = timePtr(seen), timePtr(told), timePtr(hid)
		if out[user] == nil {
			out[user] = map[string]State{}
		}
		out[user][key] = st
	}
	return out, rows.Err()
}

func timePtr(t sql.NullTime) *time.Time {
	if !t.Valid {
		return nil
	}
	return &t.Time
}

func (r *sqlRepository) exec(ctx context.Context, what, q string, args ...any) error {
	if _, err := r.db.ExecContext(ctx, q, args...); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}

func (r *sqlRepository) Seen(ctx context.Context, campaignID, userID, key string, at time.Time, wasThere bool) error {
	return r.exec(ctx, "record waiting line",
		`INSERT INTO waiting_state (campaign_id, user_id, line_key, first_seen, was_there) VALUES (?, ?, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE was_there = IF(first_seen IS NULL, VALUES(was_there), was_there),
		   first_seen = COALESCE(first_seen, VALUES(first_seen))`,
		campaignID, userID, key, at.UTC(), wasThere)
}

func (r *sqlRepository) Gone(ctx context.Context, campaignID, userID, key string) error {
	return r.exec(ctx, "forget waiting line",
		`DELETE FROM waiting_state WHERE campaign_id = ? AND user_id = ? AND line_key = ?`, campaignID, userID, key)
}

func (r *sqlRepository) Told(ctx context.Context, campaignID, userID, key string, at time.Time) error {
	return r.exec(ctx, "record waiting told",
		`INSERT INTO waiting_state (campaign_id, user_id, line_key, first_seen, told_at) VALUES (?, ?, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE told_at = VALUES(told_at)`, campaignID, userID, key, at.UTC(), at.UTC())
}

func (r *sqlRepository) Hide(ctx context.Context, campaignID, userID, key, mark string, at time.Time) error {
	return r.exec(ctx, "hide waiting line",
		`INSERT INTO waiting_state (campaign_id, user_id, line_key, hidden_mark, hidden_at) VALUES (?, ?, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE hidden_mark = VALUES(hidden_mark), hidden_at = VALUES(hidden_at)`,
		campaignID, userID, key, mark, at.UTC())
}

func (r *sqlRepository) Rang(ctx context.Context, campaignID, userID, key string, at time.Time) (bool, error) {
	res, err := r.db.ExecContext(ctx,
		`INSERT IGNORE INTO waiting_rings (campaign_id, user_id, ring_key, rung_at) VALUES (?, ?, ?, ?)`,
		campaignID, userID, key, at.UTC())
	if err != nil {
		return false, fmt.Errorf("record waiting ring: %w", err)
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (r *sqlRepository) Started(ctx context.Context, campaignID string, now time.Time) (time.Time, string, error) {
	var at time.Time
	var needs string
	err := r.db.QueryRowContext(ctx, `SELECT started_at, needs FROM waiting_started WHERE campaign_id = ?`, campaignID).Scan(&at, &needs)
	if err == nil {
		return at, needs, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return at, "", fmt.Errorf("read waiting start: %w", err)
	}
	at = now.UTC().Truncate(time.Second)
	return at, "", r.exec(ctx, "record waiting start",
		`INSERT IGNORE INTO waiting_started (campaign_id, started_at) VALUES (?, ?)`, campaignID, at)
}

func (r *sqlRepository) Counted(ctx context.Context, campaignID, needs string) error {
	return r.exec(ctx, "record waiting needs", `UPDATE waiting_started SET needs = ? WHERE campaign_id = ?`, needs, campaignID)
}

func (r *sqlRepository) ToldIn(ctx context.Context, userID string) ([]string, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT DISTINCT s.campaign_id FROM waiting_state s
		 JOIN campaign_members m ON m.campaign_id = s.campaign_id AND m.user_id = s.user_id
		 WHERE s.user_id = ? AND s.told_at IS NOT NULL AND s.line_key LIKE 'hero:%' ORDER BY s.campaign_id`, userID)
	if err != nil {
		return nil, fmt.Errorf("list told campaigns: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan told campaign: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
