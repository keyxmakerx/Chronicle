package dmscreen

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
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

const recordSelect = `SELECT u.id, u.campaign_id, u.night_id, u.entity_id, u.from_level, u.to_level, u.status,
        n.extras, n.check_picks, u.picks, u.review_note, u.later_at
   FROM dm_screen_level_ups u
   JOIN dm_screen_level_up_nights n ON n.id = u.night_id`

func scanRecord(row interface{ Scan(...any) error }) (*LevelUpRecord, error) {
	var rec LevelUpRecord
	var extras, picks, note sql.NullString
	var later sql.NullTime
	if err := row.Scan(&rec.ID, &rec.CampaignID, &rec.NightID, &rec.EntityID, &rec.From, &rec.To, &rec.Status,
		&extras, &rec.CheckPicks, &picks, &note, &later); err != nil {
		return nil, err
	}
	if extras.Valid && extras.String != "" {
		if err := json.Unmarshal([]byte(extras.String), &rec.Extras); err != nil {
			return nil, fmt.Errorf("decoding level-up extras: %w", err)
		}
	}
	if picks.Valid && picks.String != "" {
		var p LevelUpPicks
		if err := json.Unmarshal([]byte(picks.String), &p); err != nil {
			return nil, fmt.Errorf("decoding level-up picks: %w", err)
		}
		rec.Picks = &p
	}
	rec.ReviewNote = note.String
	if later.Valid {
		t := later.Time
		rec.LaterAt = &t
	}
	return &rec, nil
}

// Get reads one row by its primary key, scoped to the campaign.
func (r *levelUpRepository) Get(ctx context.Context, campaignID, id string) (*LevelUpRecord, error) {
	rec, err := scanRecord(r.db.QueryRowContext(ctx, recordSelect+` WHERE u.id = ? AND u.campaign_id = ?`, id, campaignID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading a level-up: %w", err)
	}
	return rec, nil
}

// LiveForHero reads through idx_dm_lu_entity; Start keeps it to one live row.
func (r *levelUpRepository) LiveForHero(ctx context.Context, campaignID, entityID string) (*LevelUpRecord, error) {
	rec, err := scanRecord(r.db.QueryRowContext(ctx,
		recordSelect+` WHERE u.entity_id = ? AND u.campaign_id = ? AND u.status IN (?, ?)
		  ORDER BY u.created_at DESC LIMIT 1`,
		entityID, campaignID, LevelUpOpen, LevelUpWaiting))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading a hero's level-up: %w", err)
	}
	return rec, nil
}

// Settle is a compare-and-set on status: the UPDATE matches only while the
// row still has the status the caller read.
func (r *levelUpRepository) Settle(ctx context.Context, campaignID, id, from, to string, picks *LevelUpPicks) (bool, error) {
	var stored any
	if picks != nil {
		b, err := json.Marshal(picks)
		if err != nil {
			return false, fmt.Errorf("encoding level-up picks: %w", err)
		}
		stored = string(b)
	}
	res, err := r.db.ExecContext(ctx,
		`UPDATE dm_screen_level_ups SET status = ?, picks = ?
		  WHERE id = ? AND campaign_id = ? AND status = ?`,
		to, stored, id, campaignID, from)
	if err != nil {
		return false, fmt.Errorf("settling a level-up: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("settling a level-up: %w", err)
	}
	return n > 0, nil
}

func (r *levelUpRepository) MarkLater(ctx context.Context, campaignID, id string) error {
	if _, err := r.db.ExecContext(ctx,
		`UPDATE dm_screen_level_ups SET later_at = CURRENT_TIMESTAMP(3)
		  WHERE id = ? AND campaign_id = ? AND status IN (?, ?)`,
		id, campaignID, LevelUpOpen, LevelUpWaiting); err != nil {
		return fmt.Errorf("putting a level-up away: %w", err)
	}
	return nil
}

// Waiting reads the campaign's waiting rows through idx_dm_lu_campaign,
// oldest first, so the block keeps a stable order across redraws.
func (r *levelUpRepository) Waiting(ctx context.Context, campaignID string) ([]LevelUpRecord, error) {
	return r.records(ctx, "waiting level-ups",
		recordSelect+` WHERE u.campaign_id = ? AND u.status = ? ORDER BY u.updated_at, u.id`,
		campaignID, LevelUpWaiting)
}

// DoneOnLatestNight reads the done rows of the newest night only: what a
// hero took is a note for the night just run, not a history. The night is
// found on idx_dm_lun_campaign.
func (r *levelUpRepository) DoneOnLatestNight(ctx context.Context, campaignID string) ([]LevelUpRecord, error) {
	return r.records(ctx, "finished level-ups",
		recordSelect+` WHERE u.campaign_id = ? AND u.status = ?
		   AND u.night_id = (SELECT id FROM dm_screen_level_up_nights WHERE campaign_id = ? ORDER BY created_at DESC, id DESC LIMIT 1)
		 ORDER BY u.updated_at, u.id`,
		campaignID, LevelUpDone, campaignID)
}

func (r *levelUpRepository) records(ctx context.Context, what, query string, args ...any) ([]LevelUpRecord, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", what, err)
	}
	defer func() { _ = rows.Close() }()
	var out []LevelUpRecord
	for rows.Next() {
		rec, err := scanRecord(rows)
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", what, err)
		}
		out = append(out, *rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading %s: %w", what, err)
	}
	return out, nil
}

// Reopen is a compare-and-set from waiting to open. The picks column is left
// alone so the player's story starts from what they chose, and later_at is
// cleared so the card offers the story again.
func (r *levelUpRepository) Reopen(ctx context.Context, campaignID, id, note string) (bool, error) {
	var stored any
	if note != "" {
		stored = note
	}
	res, err := r.db.ExecContext(ctx,
		`UPDATE dm_screen_level_ups SET status = ?, review_note = ?, later_at = NULL
		  WHERE id = ? AND campaign_id = ? AND status = ?`,
		LevelUpOpen, stored, id, campaignID, LevelUpWaiting)
	if err != nil {
		return false, fmt.Errorf("reopening a level-up: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("reopening a level-up: %w", err)
	}
	return n > 0, nil
}
