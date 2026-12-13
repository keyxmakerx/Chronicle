package homebrew

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

type sqlTryStore struct{ db *sql.DB }

// NewTryStore returns the MariaDB store of a test's retry state.
func NewTryStore(db *sql.DB) TryStore { return &sqlTryStore{db: db} }

func (s *sqlTryStore) Get(ctx context.Context, k TryKey) (Try, bool, error) {
	var t Try
	err := s.db.QueryRowContext(ctx, `SELECT tried_at, allowed FROM homebrew_test_tries
		WHERE campaign_id = ? AND recipe_id = ? AND step_key = ? AND hero_key = ?`,
		k.CampaignID, k.RecipeID, k.Step, k.Hero).Scan(&t.At, &t.Allowed)
	if err == sql.ErrNoRows {
		return Try{}, false, nil
	}
	if err != nil {
		return Try{}, false, fmt.Errorf("get test try: %w", err)
	}
	return t, true, nil
}

func (s *sqlTryStore) Record(ctx context.Context, k TryKey, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO homebrew_test_tries (campaign_id, recipe_id, step_key, hero_key, tried_at, allowed)
		VALUES (?, ?, ?, ?, ?, 0)
		ON DUPLICATE KEY UPDATE tried_at = VALUES(tried_at), allowed = 0`,
		k.CampaignID, k.RecipeID, k.Step, k.Hero, at.UTC())
	if err != nil {
		return fmt.Errorf("record test try: %w", err)
	}
	return nil
}

func (s *sqlTryStore) Allow(ctx context.Context, k TryKey) (bool, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE homebrew_test_tries SET allowed = 1
		WHERE campaign_id = ? AND recipe_id = ? AND step_key = ? AND hero_key = ?`,
		k.CampaignID, k.RecipeID, k.Step, k.Hero)
	if err != nil {
		return false, fmt.Errorf("allow test try: %w", err)
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (s *sqlTryStore) DeleteRecipe(ctx context.Context, campaignID, recipeID string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM homebrew_test_tries WHERE campaign_id = ? AND recipe_id = ?`, campaignID, recipeID); err != nil {
		return fmt.Errorf("delete test tries: %w", err)
	}
	return nil
}
