// Hand-written SQL for hero threads.
//
// SECURITY: every statement filters on campaign_id, so an id from another
// campaign never reads or changes anything here.
package herothreads

import (
	"context"
	"database/sql"
	"errors"
)

// Repository is the persistence boundary.
type Repository interface {
	// ForHero is one hero's threads in the order they were written.
	ForHero(ctx context.Context, campaignID, heroID string) ([]Thread, error)
	// All is every thread in the campaign, in the order they were written.
	All(ctx context.Context, campaignID string) ([]Thread, error)
	// Get is one thread, or nil when the campaign has none with that id.
	Get(ctx context.Context, campaignID string, id int64) (*Thread, error)

	Add(ctx context.Context, campaignID string, t Thread) (int64, error)
	// SaveWords changes the shared parts: the words, the page and settled.
	SaveWords(ctx context.Context, campaignID string, t Thread) error
	SetPlan(ctx context.Context, campaignID string, id int64, sessionID, date string) error
	SetCameUp(ctx context.Context, campaignID string, id int64, date string) error
	Remove(ctx context.Context, campaignID string, id int64) error
	Follow(ctx context.Context, campaignID string, id int64, entityID string) error
	Unfollow(ctx context.Context, campaignID string, id int64, entityID string) error
}

type sqlRepository struct{ db *sql.DB }

// NewRepository creates a MariaDB-backed repository.
func NewRepository(db *sql.DB) Repository { return &sqlRepository{db: db} }

func (r *sqlRepository) exec(ctx context.Context, q string, args ...any) error {
	_, err := r.db.ExecContext(ctx, q, args...)
	return err
}

func (r *sqlRepository) list(ctx context.Context, where string, args ...any) ([]Thread, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT t.id, t.hero_id, t.body, COALESCE(t.about_entity, ''), t.settled,
		       DATE_FORMAT(t.written_on, '%Y-%m-%d'), COALESCE(DATE_FORMAT(t.came_up_on, '%Y-%m-%d'), ''),
		       t.plan_session, COALESCE(DATE_FORMAT(t.plan_date, '%Y-%m-%d'), ''), COALESCE(f.entity_id, '')
		FROM hero_threads t
		LEFT JOIN hero_thread_follows f ON f.thread_id = t.id
		WHERE t.campaign_id = ?`+where+` ORDER BY t.id, f.entity_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Thread
	for rows.Next() {
		var t Thread
		var follow string
		if err := rows.Scan(&t.ID, &t.HeroID, &t.Body, &t.AboutID, &t.Settled, &t.WrittenOn, &t.CameUpOn,
			&t.PlanSession, &t.PlanDate, &follow); err != nil {
			return nil, err
		}
		if n := len(out); n == 0 || out[n-1].ID != t.ID {
			out = append(out, t)
		}
		if follow != "" {
			last := &out[len(out)-1]
			last.Follows = append(last.Follows, follow)
		}
	}
	return out, rows.Err()
}

func (r *sqlRepository) ForHero(ctx context.Context, campaignID, heroID string) ([]Thread, error) {
	return r.list(ctx, ` AND t.hero_id = ?`, campaignID, heroID)
}

func (r *sqlRepository) All(ctx context.Context, campaignID string) ([]Thread, error) {
	return r.list(ctx, ``, campaignID)
}

func (r *sqlRepository) Get(ctx context.Context, campaignID string, id int64) (*Thread, error) {
	list, err := r.list(ctx, ` AND t.id = ?`, campaignID, id)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

// errGone is a hero that is not in this campaign.
var errGone = errors.New("no such hero")

func (r *sqlRepository) Add(ctx context.Context, campaignID string, t Thread) (int64, error) {
	res, err := r.db.ExecContext(ctx, `
		INSERT INTO hero_threads (campaign_id, hero_id, body, about_entity, settled, written_on, came_up_on)
		SELECT e.campaign_id, e.id, ?, NULLIF(?, ''), ?, ?, NULLIF(?, '') FROM entities e
		WHERE e.id = ? AND e.campaign_id = ?`,
		t.Body, t.AboutID, t.Settled, t.WrittenOn, t.CameUpOn, t.HeroID, campaignID)
	if err != nil {
		return 0, err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return 0, errors.Join(err, errGone)
	}
	return res.LastInsertId()
}

func (r *sqlRepository) SaveWords(ctx context.Context, campaignID string, t Thread) error {
	return r.exec(ctx, `UPDATE hero_threads SET body = ?, about_entity = NULLIF(?, ''), settled = ? WHERE id = ? AND campaign_id = ?`,
		t.Body, t.AboutID, t.Settled, t.ID, campaignID)
}

func (r *sqlRepository) SetPlan(ctx context.Context, campaignID string, id int64, sessionID, date string) error {
	return r.exec(ctx, `UPDATE hero_threads SET plan_session = ?, plan_date = NULLIF(?, '') WHERE id = ? AND campaign_id = ?`,
		sessionID, date, id, campaignID)
}

func (r *sqlRepository) SetCameUp(ctx context.Context, campaignID string, id int64, date string) error {
	return r.exec(ctx, `UPDATE hero_threads SET came_up_on = NULLIF(?, '') WHERE id = ? AND campaign_id = ?`, date, id, campaignID)
}

func (r *sqlRepository) Remove(ctx context.Context, campaignID string, id int64) error {
	return r.exec(ctx, `DELETE FROM hero_threads WHERE id = ? AND campaign_id = ?`, id, campaignID)
}

func (r *sqlRepository) Follow(ctx context.Context, campaignID string, id int64, entityID string) error {
	return r.exec(ctx, `
		INSERT IGNORE INTO hero_thread_follows (thread_id, entity_id, campaign_id)
		SELECT t.id, e.id, t.campaign_id FROM hero_threads t
		INNER JOIN entities e ON e.campaign_id = t.campaign_id AND e.id = ?
		WHERE t.id = ? AND t.campaign_id = ?`, entityID, id, campaignID)
}

func (r *sqlRepository) Unfollow(ctx context.Context, campaignID string, id int64, entityID string) error {
	return r.exec(ctx, `DELETE FROM hero_thread_follows WHERE thread_id = ? AND entity_id = ? AND campaign_id = ?`, id, entityID, campaignID)
}
