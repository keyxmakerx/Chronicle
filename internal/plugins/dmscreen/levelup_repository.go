package dmscreen

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
)

type levelUpRepository struct {
	db *sql.DB
}

// NewLevelUpRepository returns the MariaDB-backed level-up store.
func NewLevelUpRepository(db *sql.DB) LevelUpRepository {
	return &levelUpRepository{db: db}
}

// Start withdraws the heroes' earlier live rows and writes the night in one
// transaction: a failure part-way leaves the earlier level-ups as they were.
func (r *levelUpRepository) Start(ctx context.Context, n *LevelUpNight) error {
	extras, err := json.Marshal(n.Extras)
	if err != nil {
		return fmt.Errorf("encoding level-up extras: %w", err)
	}
	if n.Extras == nil {
		extras = []byte("[]")
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("starting a level-up: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var by any
	if n.CreatedBy != "" {
		by = n.CreatedBy
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO dm_screen_level_up_nights (id, campaign_id, extras, check_picks, created_by) VALUES (?, ?, ?, ?, ?)`,
		n.ID, n.CampaignID, string(extras), n.CheckPicks, by); err != nil {
		return fmt.Errorf("storing the level-up night: %w", err)
	}
	for _, it := range n.Items {
		if _, err := tx.ExecContext(ctx,
			`UPDATE dm_screen_level_ups SET status = ?
			  WHERE campaign_id = ? AND entity_id = ? AND status IN (?, ?)`,
			LevelUpWithdrawn, n.CampaignID, it.EntityID, LevelUpOpen, LevelUpWaiting); err != nil {
			return fmt.Errorf("withdrawing the earlier level-up: %w", err)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO dm_screen_level_ups (id, night_id, campaign_id, entity_id, from_level, to_level, status)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			it.ID, n.ID, n.CampaignID, it.EntityID, it.From, it.To, it.Status); err != nil {
			return fmt.Errorf("storing a level-up: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("starting a level-up: %w", err)
	}
	return nil
}

func (r *levelUpRepository) Withdraw(ctx context.Context, campaignID, id string) (bool, error) {
	res, err := r.db.ExecContext(ctx,
		`UPDATE dm_screen_level_ups SET status = ?
		  WHERE id = ? AND campaign_id = ? AND status IN (?, ?)`,
		LevelUpWithdrawn, id, campaignID, LevelUpOpen, LevelUpWaiting)
	if err != nil {
		return false, fmt.Errorf("withdrawing a level-up: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("withdrawing a level-up: %w", err)
	}
	return n > 0, nil
}

// Live reads the campaign's open and waiting rows through idx_dm_lu_campaign.
func (r *levelUpRepository) Live(ctx context.Context, campaignID string) ([]LevelUpItem, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, entity_id, from_level, to_level, status
		   FROM dm_screen_level_ups
		  WHERE campaign_id = ? AND status IN (?, ?)`,
		campaignID, LevelUpOpen, LevelUpWaiting)
	if err != nil {
		return nil, fmt.Errorf("reading live level-ups: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []LevelUpItem
	for rows.Next() {
		var it LevelUpItem
		if err := rows.Scan(&it.ID, &it.EntityID, &it.From, &it.To, &it.Status); err != nil {
			return nil, fmt.Errorf("reading live level-ups: %w", err)
		}
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading live level-ups: %w", err)
	}
	return out, nil
}
