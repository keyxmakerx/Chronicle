// Hand-written SQL for the encounter_practice_runs table.
//
// SECURITY: every query is keyed by campaign AND user, so a practice is only
// ever read, changed or ended by the person who started it, in the campaign
// the route resolved. Nothing here touches encounter_runs or the pools.
package encounters

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// PracticeRepository is the persistence boundary for practice fights.
type PracticeRepository interface {
	// GetPractice returns the person's practice. A practice nobody has
	// touched for a day is cleared first and reads as none.
	GetPractice(ctx context.Context, campaignID, userID string) (r RunRow, found bool, err error)
	// CreatePractice stores a new practice at version 1; ok is false when
	// the person already has one.
	CreatePractice(ctx context.Context, campaignID, userID string, data []byte) (ok bool, err error)
	// ReplacePractice stores a new practice over any the person has, bumping
	// the version so a screen still showing the old one reloads.
	ReplacePractice(ctx context.Context, campaignID, userID string, data []byte) error
	// UpdatePractice writes the practice if the stored version is still
	// expected and bumps it; ok is false on a lost race or once it ended.
	UpdatePractice(ctx context.Context, campaignID, userID string, data []byte, expected int) (ok bool, err error)
	// EndPractice deletes the practice and returns it as it was; ended is
	// false when there was none.
	EndPractice(ctx context.Context, campaignID, userID string) (r RunRow, ended bool, err error)
}

type sqlPracticeRepository struct{ db *sql.DB }

// NewPracticeRepository creates a MariaDB-backed practice repository.
func NewPracticeRepository(db *sql.DB) PracticeRepository { return &sqlPracticeRepository{db: db} }

func (s *sqlPracticeRepository) GetPractice(ctx context.Context, campaignID, userID string) (RunRow, bool, error) {
	// Cleared on read instead of by a job: only its owner can see it, so no
	// one else can notice it linger.
	if _, err := s.db.ExecContext(ctx,
		`DELETE FROM encounter_practice_runs
		 WHERE campaign_id = ? AND user_id = ? AND updated_at < NOW() - INTERVAL 1 DAY`,
		campaignID, userID); err != nil {
		return RunRow{}, false, fmt.Errorf("clear old practice: %w", err)
	}
	var r RunRow
	var data string
	err := s.db.QueryRowContext(ctx,
		`SELECT data, version FROM encounter_practice_runs WHERE campaign_id = ? AND user_id = ?`,
		campaignID, userID).Scan(&data, &r.Version)
	if errors.Is(err, sql.ErrNoRows) {
		return RunRow{}, false, nil
	}
	if err != nil {
		return RunRow{}, false, fmt.Errorf("get practice: %w", err)
	}
	r.Data = []byte(data)
	return r, true, nil
}

func (s *sqlPracticeRepository) CreatePractice(ctx context.Context, campaignID, userID string, data []byte) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT IGNORE INTO encounter_practice_runs (campaign_id, user_id, data, version) VALUES (?, ?, ?, 1)`,
		campaignID, userID, string(data))
	if err != nil {
		return false, fmt.Errorf("insert practice: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("insert practice: %w", err)
	}
	return n == 1, nil
}

func (s *sqlPracticeRepository) ReplacePractice(ctx context.Context, campaignID, userID string, data []byte) error {
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO encounter_practice_runs (campaign_id, user_id, data, version) VALUES (?, ?, ?, 1)
		 ON DUPLICATE KEY UPDATE data = VALUES(data), version = version + 1`,
		campaignID, userID, string(data)); err != nil {
		return fmt.Errorf("replace practice: %w", err)
	}
	return nil
}

func (s *sqlPracticeRepository) UpdatePractice(ctx context.Context, campaignID, userID string, data []byte, expected int) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE encounter_practice_runs SET data = ?, version = version + 1
		 WHERE campaign_id = ? AND user_id = ? AND version = ?`,
		string(data), campaignID, userID, expected)
	if err != nil {
		return false, fmt.Errorf("update practice: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("update practice: %w", err)
	}
	return n == 1, nil
}

func (s *sqlPracticeRepository) EndPractice(ctx context.Context, campaignID, userID string) (RunRow, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return RunRow{}, false, fmt.Errorf("end practice: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var r RunRow
	var data string
	err = tx.QueryRowContext(ctx,
		`SELECT data, version FROM encounter_practice_runs WHERE campaign_id = ? AND user_id = ? FOR UPDATE`,
		campaignID, userID).Scan(&data, &r.Version)
	if errors.Is(err, sql.ErrNoRows) {
		return RunRow{}, false, nil
	}
	if err != nil {
		return RunRow{}, false, fmt.Errorf("end practice: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM encounter_practice_runs WHERE campaign_id = ? AND user_id = ?`, campaignID, userID); err != nil {
		return RunRow{}, false, fmt.Errorf("end practice: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return RunRow{}, false, fmt.Errorf("end practice: %w", err)
	}
	r.Data = []byte(data)
	return r, true, nil
}
