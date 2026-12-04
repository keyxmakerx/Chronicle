package decks

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// effectsKept is how long a play's row is kept after it was made: far past the
// twelve hours the sheet reads, so a late undo from a copied link still finds
// it, and short enough that a long campaign does not pile up rows.
const effectsKept = 7 * 24 * time.Hour

// sqlEffectPlays is the MariaDB-backed EffectPlays.
//
// SECURITY: every statement filters on campaign_id, so a play id from another
// campaign never reads or changes anything here.
type sqlEffectPlays struct{ db *sql.DB }

// NewEffectPlays creates the store of plays of card effects.
func NewEffectPlays(db *sql.DB) EffectPlays { return &sqlEffectPlays{db: db} }

const effectPlayColumns = `id, campaign_id, deck_id, card_id, card_name, copy_id, hero_id, applied, left_zone, left_holder_entity_id, played_by, created_at, undone_at, undone_by`

func scanEffectPlay(sc scanner) (EffectPlay, error) {
	var p EffectPlay
	var applied string
	var holder, undoneBy sql.NullString
	var undone sql.NullTime
	if err := sc.Scan(&p.ID, &p.CampaignID, &p.DeckID, &p.CardID, &p.CardName, &p.CopyID, &p.HeroID, &applied,
		&p.LeftZone, &holder, &p.PlayedBy, &p.CreatedAt, &undone, &undoneBy); err != nil {
		return EffectPlay{}, err
	}
	// A row that no longer parses undoes nothing rather than failing the read.
	_ = json.Unmarshal([]byte(applied), &p.Applied)
	p.LeftHolderEntityID, p.UndoneBy = fromNull(holder), fromNull(undoneBy)
	p.UndoneAt = timePtr(undone)
	return p, nil
}

func (s *sqlEffectPlays) Record(ctx context.Context, p EffectPlay) error {
	applied, err := json.Marshal(p.Applied)
	if err != nil {
		return fmt.Errorf("encode applied: %w", err)
	}
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO deck_effect_plays (id, campaign_id, deck_id, card_id, card_name, copy_id, hero_id, applied, left_zone, left_holder_entity_id, played_by)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.CampaignID, p.DeckID, p.CardID, p.CardName, p.CopyID, p.HeroID, string(applied), p.LeftZone,
		nullString(p.LeftHolderEntityID), p.PlayedBy); err != nil {
		return fmt.Errorf("record effect play: %w", err)
	}
	// Pruned for the same hero only, which the index covers; a failure to prune
	// is not a failure to record.
	_, _ = s.db.ExecContext(ctx,
		`DELETE FROM deck_effect_plays WHERE campaign_id = ? AND hero_id = ? AND created_at < NOW() - INTERVAL ? SECOND`,
		p.CampaignID, p.HeroID, int64(effectsKept.Seconds()))
	return nil
}

func (s *sqlEffectPlays) Get(ctx context.Context, campaignID, id string) (EffectPlay, bool, error) {
	p, err := scanEffectPlay(s.db.QueryRowContext(ctx,
		`SELECT `+effectPlayColumns+` FROM deck_effect_plays WHERE id = ? AND campaign_id = ?`, id, campaignID))
	if errors.Is(err, sql.ErrNoRows) {
		return EffectPlay{}, false, nil
	}
	if err != nil {
		return EffectPlay{}, false, fmt.Errorf("get effect play: %w", err)
	}
	return p, true, nil
}

func (s *sqlEffectPlays) Claim(ctx context.Context, campaignID, id, userID string) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE deck_effect_plays SET undone_at = NOW(), undone_by = ? WHERE id = ? AND campaign_id = ? AND undone_at IS NULL`,
		userID, id, campaignID)
	if err != nil {
		return false, fmt.Errorf("claim effect undo: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("claim effect undo: %w", err)
	}
	return n == 1, nil
}

func (s *sqlEffectPlays) Release(ctx context.Context, campaignID, id string) error {
	if _, err := s.db.ExecContext(ctx,
		`UPDATE deck_effect_plays SET undone_at = NULL, undone_by = NULL WHERE id = ? AND campaign_id = ?`, id, campaignID); err != nil {
		return fmt.Errorf("release effect undo: %w", err)
	}
	return nil
}

func (s *sqlEffectPlays) List(ctx context.Context, campaignID, heroID string, within time.Duration) ([]EffectPlay, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+effectPlayColumns+` FROM deck_effect_plays
		 WHERE campaign_id = ? AND hero_id = ? AND undone_at IS NULL AND created_at >= NOW() - INTERVAL ? SECOND
		 ORDER BY created_at DESC, id LIMIT ?`, campaignID, heroID, int64(within.Seconds()), effectListLimit+1)
	if err != nil {
		return nil, fmt.Errorf("list effect plays: %w", err)
	}
	defer rows.Close()
	var out []EffectPlay
	for rows.Next() {
		p, err := scanEffectPlay(rows)
		if err != nil {
			return nil, fmt.Errorf("scan effect play: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *sqlEffectPlays) ForCopy(ctx context.Context, campaignID, copyID string, within time.Duration) (EffectPlay, bool, error) {
	p, err := scanEffectPlay(s.db.QueryRowContext(ctx,
		`SELECT `+effectPlayColumns+` FROM deck_effect_plays
		 WHERE campaign_id = ? AND copy_id = ? AND created_at >= NOW() - INTERVAL ? SECOND
		 ORDER BY created_at DESC, id LIMIT 1`, campaignID, copyID, int64(within.Seconds())))
	if errors.Is(err, sql.ErrNoRows) {
		return EffectPlay{}, false, nil
	}
	if err != nil {
		return EffectPlay{}, false, fmt.Errorf("find effect play: %w", err)
	}
	return p, true, nil
}
