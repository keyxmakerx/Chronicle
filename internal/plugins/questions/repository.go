// Hand-written SQL for the page_questions table.
//
// SECURITY: every statement filters on campaign_id, so a question id from
// another campaign never reads, changes or deletes a row here.
package questions

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// Repository is the persistence boundary for questions.
type Repository interface {
	// ListForPage returns a page's questions, oldest first.
	ListForPage(ctx context.Context, campaignID, entityID string) ([]Row, error)
	// Get returns one question; found is false when there is none.
	Get(ctx context.Context, campaignID, id string) (r Row, found bool, err error)
	// Create inserts a new question at version 1.
	Create(ctx context.Context, r Row, userID string) error
	// Update writes the question if the stored version is still expected and
	// bumps it. ok is false on a lost race or a missing row.
	Update(ctx context.Context, campaignID, id, name string, shown bool, data []byte, expected int, userID string) (ok bool, err error)
	// Delete removes one question; ok is false when there was none.
	Delete(ctx context.Context, campaignID, id string) (ok bool, err error)
}

type sqlRepository struct{ db *sql.DB }

// NewRepository creates a MariaDB-backed repository.
func NewRepository(db *sql.DB) Repository { return &sqlRepository{db: db} }

const rowColumns = `q.id, q.campaign_id, q.entity_id, q.name, q.shown, q.data, q.version, q.updated_at`

func scanRow(sc interface{ Scan(...any) error }) (Row, error) {
	var r Row
	var data string
	if err := sc.Scan(&r.ID, &r.CampaignID, &r.EntityID, &r.Name, &r.Shown, &data, &r.Version, &r.UpdatedAt); err != nil {
		return Row{}, err
	}
	r.Data = []byte(data)
	return r, nil
}

func (s *sqlRepository) ListForPage(ctx context.Context, campaignID, entityID string) ([]Row, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+rowColumns+` FROM page_questions q
		 WHERE q.entity_id = ? AND q.campaign_id = ?
		 ORDER BY q.created_at, q.id`,
		entityID, campaignID)
	if err != nil {
		return nil, fmt.Errorf("list page questions: %w", err)
	}
	defer rows.Close()
	var out []Row
	for rows.Next() {
		r, err := scanRow(rows)
		if err != nil {
			return nil, fmt.Errorf("scan question: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *sqlRepository) Get(ctx context.Context, campaignID, id string) (Row, bool, error) {
	r, err := scanRow(s.db.QueryRowContext(ctx,
		`SELECT `+rowColumns+` FROM page_questions q WHERE q.id = ? AND q.campaign_id = ?`,
		id, campaignID))
	if errors.Is(err, sql.ErrNoRows) {
		return Row{}, false, nil
	}
	if err != nil {
		return Row{}, false, fmt.Errorf("get question: %w", err)
	}
	return r, true, nil
}

func nullable(userID string) any {
	if userID == "" {
		return nil
	}
	return userID
}

func (s *sqlRepository) Create(ctx context.Context, r Row, userID string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO page_questions (id, campaign_id, entity_id, name, shown, data, version, created_by, updated_by)
		 VALUES (?, ?, ?, ?, ?, ?, 1, ?, ?)`,
		r.ID, r.CampaignID, r.EntityID, r.Name, r.Shown, string(r.Data), nullable(userID), nullable(userID))
	if err != nil {
		return fmt.Errorf("insert question: %w", err)
	}
	return nil
}

func (s *sqlRepository) Update(ctx context.Context, campaignID, id, name string, shown bool, data []byte, expected int, userID string) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE page_questions SET name = ?, shown = ?, data = ?, version = version + 1, updated_by = ?
		 WHERE id = ? AND campaign_id = ? AND version = ?`,
		name, shown, string(data), nullable(userID), id, campaignID, expected)
	if err != nil {
		return false, fmt.Errorf("update question: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("update question: %w", err)
	}
	return n == 1, nil
}

func (s *sqlRepository) Delete(ctx context.Context, campaignID, id string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM page_questions WHERE id = ? AND campaign_id = ?`, id, campaignID)
	if err != nil {
		return false, fmt.Errorf("delete question: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("delete question: %w", err)
	}
	return n == 1, nil
}
