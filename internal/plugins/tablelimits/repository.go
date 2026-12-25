// Hand-written SQL for the limits and the pause.
//
// SECURITY: ListOwn and Set take the caller's own user id. CopyToMember takes
// a guest's and the account they just proved is theirs. Combined is the one read across members, and it selects no user id,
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
	// OtherMembers returns the user ids of the members who are not the owner,
	// to tell a lone player that a list without names still names them.
	OtherMembers(ctx context.Context, campaignID string) ([]string, error)
	// CopyToMember adds one member's limits to another member's, the stricter
	// answer winning. It does nothing when the target is not a member.
	CopyToMember(ctx context.Context, campaignID, fromUserID, toUserID string) error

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
		`SELECT l.own, l.topic, MAX(l.level)
		   FROM table_limits l
		   JOIN campaign_members m ON m.campaign_id = l.campaign_id AND m.user_id = l.user_id
		  WHERE l.campaign_id = ? AND m.role <> 'owner'
		  GROUP BY l.own, l.topic`,
		campaignID)
}

func (s *sqlRepository) OtherMembers(ctx context.Context, campaignID string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT user_id FROM campaign_members WHERE campaign_id = ? AND role <> 'owner'`, campaignID)
	if err != nil {
		return nil, dbError("list members", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, dbError("list members", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, dbError("list members", err)
	}
	return ids, nil
}

func (s *sqlRepository) CopyToMember(ctx context.Context, campaignID, fromUserID, toUserID string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO table_limits (campaign_id, user_id, own, topic, level)
		 SELECT l.campaign_id, m.user_id, l.own, l.topic, l.level
		   FROM table_limits l
		   JOIN campaign_members m ON m.campaign_id = l.campaign_id AND m.user_id = ?
		  WHERE l.campaign_id = ? AND l.user_id = ?
		 ON DUPLICATE KEY UPDATE level = GREATEST(table_limits.level, VALUES(level))`,
		toUserID, campaignID, fromUserID)
	if err != nil {
		return dbError("move limits", err)
	}
	return nil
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
