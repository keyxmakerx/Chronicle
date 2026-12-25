// Hand-written SQL for the limits and the pause.
//
// SECURITY: only ListOwn and Set take a user id, and it is always the caller's
// own. Combined is the one read across members, and it selects no user id,
// count or order that would tell them apart.
package tablelimits

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/go-sql-driver/mysql"
)

// Repository is the persistence boundary.
type Repository interface {
	// ListOwn returns one member's limits.
	ListOwn(ctx context.Context, campaignID, userID string) ([]Row, error)
	// Set stores one limit; Fine removes it.
	Set(ctx context.Context, campaignID, userID string, r Row) error
	// Combined returns every topic limited by a member who is not the owner,
	// at the strictest level asked for.
	Combined(ctx context.Context, campaignID string) ([]Row, error)
	// OtherMembers counts the members who are not the owner.
	OtherMembers(ctx context.Context, campaignID string) (int, error)

	// AskPause keeps that someone asked, and when.
	AskPause(ctx context.Context, campaignID string, at time.Time) error
	// PauseWaiting reports whether a pause asked for after since is unanswered.
	PauseWaiting(ctx context.Context, campaignID string, since time.Time) (bool, error)
	// SettlePause forgets the pause.
	SettlePause(ctx context.Context, campaignID string) error
}

type sqlRepository struct{ db *sql.DB }

// NewRepository creates a MariaDB-backed repository.
func NewRepository(db *sql.DB) Repository { return &sqlRepository{db: db} }

// dbError drops the database's own words. They can quote the values of the
// failing statement, a member's id and topic among them, and a server error is
// written to the log.
func dbError(op string, err error) error {
	var me *mysql.MySQLError
	if errors.As(err, &me) {
		return fmt.Errorf("%s: database error %d", op, me.Number)
	}
	return fmt.Errorf("%s: %w", op, err)
}

func (s *sqlRepository) rows(ctx context.Context, op, query string, args ...any) ([]Row, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, dbError(op, err)
	}
	defer rows.Close()
	var out []Row
	for rows.Next() {
		var r Row
		if err := rows.Scan(&r.Own, &r.Topic, &r.Level); err != nil {
			return nil, dbError(op, err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, dbError(op, err)
	}
	return out, nil
}

func (s *sqlRepository) ListOwn(ctx context.Context, campaignID, userID string) ([]Row, error) {
	return s.rows(ctx, "list own limits",
		`SELECT own, topic, level FROM table_limits WHERE campaign_id = ? AND user_id = ? ORDER BY own, topic`,
		campaignID, userID)
}

func (s *sqlRepository) Set(ctx context.Context, campaignID, userID string, r Row) error {
	var err error
	if r.Level == Fine {
		_, err = s.db.ExecContext(ctx,
			`DELETE FROM table_limits WHERE campaign_id = ? AND user_id = ? AND own = ? AND topic = ?`,
			campaignID, userID, r.Own, r.Topic)
	} else {
		_, err = s.db.ExecContext(ctx,
			`INSERT INTO table_limits (campaign_id, user_id, own, topic, level) VALUES (?, ?, ?, ?, ?)
			 ON DUPLICATE KEY UPDATE level = VALUES(level)`,
			campaignID, userID, r.Own, r.Topic, int(r.Level))
	}
	if err != nil {
		return dbError("set limit", err)
	}
	return nil
}

func (s *sqlRepository) Combined(ctx context.Context, campaignID string) ([]Row, error) {
	return s.rows(ctx, "list the table's limits",
		`SELECT l.own, MIN(l.topic), MAX(l.level)
		   FROM table_limits l
		   JOIN campaign_members m ON m.campaign_id = l.campaign_id AND m.user_id = l.user_id
		  WHERE l.campaign_id = ? AND m.role <> 'owner'
		  GROUP BY l.own, l.topic`,
		campaignID)
}

func (s *sqlRepository) OtherMembers(ctx context.Context, campaignID string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM campaign_members WHERE campaign_id = ? AND role <> 'owner'`, campaignID).Scan(&n)
	if err != nil {
		return 0, dbError("count members", err)
	}
	return n, nil
}

func (s *sqlRepository) AskPause(ctx context.Context, campaignID string, at time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO table_pauses (campaign_id, asked_at) VALUES (?, ?)
		 ON DUPLICATE KEY UPDATE asked_at = VALUES(asked_at)`, campaignID, at.UTC())
	if err != nil {
		return dbError("ask for a pause", err)
	}
	return nil
}

func (s *sqlRepository) PauseWaiting(ctx context.Context, campaignID string, since time.Time) (bool, error) {
	var yes bool
	err := s.db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM table_pauses WHERE campaign_id = ? AND asked_at > ?)`,
		campaignID, since.UTC()).Scan(&yes)
	if err != nil {
		return false, dbError("read the pause", err)
	}
	return yes, nil
}

func (s *sqlRepository) SettlePause(ctx context.Context, campaignID string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM table_pauses WHERE campaign_id = ?`, campaignID); err != nil {
		return dbError("settle the pause", err)
	}
	return nil
}
