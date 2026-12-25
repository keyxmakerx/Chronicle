// Hand-written SQL for factions, their moves, turns and news.
//
// SECURITY: every statement filters on campaign_id, so an id from another
// campaign never reads or changes anything here.
package worldturn

import (
	"context"
	"database/sql"
	"errors"

	"github.com/go-sql-driver/mysql"
)

// errDuplicate is a unique-key clash: a faction already added, or a turn
// already waiting.
var errDuplicate = errors.New("duplicate")

// errGone is a turn that is no longer in the state the write needs.
var errGone = errors.New("turn changed")

// Repository is the persistence boundary.
type Repository interface {
	Factions(ctx context.Context, campaignID string) ([]Faction, error)
	AddFaction(ctx context.Context, campaignID string, f Faction) error
	UpdateFaction(ctx context.Context, campaignID string, f Faction) error
	RemoveFaction(ctx context.Context, campaignID, entityID string) error

	// Moves lists the moves still ahead, in order.
	Moves(ctx context.Context, campaignID string) ([]Move, error)
	AddMove(ctx context.Context, campaignID string, m Move) (int64, error)
	UpdateMove(ctx context.Context, campaignID string, m Move) error
	// SwapMoves exchanges two moves' places.
	SwapMoves(ctx context.Context, campaignID string, a, b int64) error
	RemoveMove(ctx context.Context, campaignID string, id int64) error

	// OpenTurn stores a waiting turn; errDuplicate when one already waits.
	OpenTurn(ctx context.Context, campaignID string, t Turn) error
	// Waiting returns the open turn with its steps, or nil.
	Waiting(ctx context.Context, campaignID string) (*Turn, error)
	// Latest returns the newest turn with its steps, whatever its standing, or nil.
	Latest(ctx context.Context, campaignID string) (*Turn, error)
	// SaveStep writes a step of the open turn; errGone when it is not open.
	SaveStep(ctx context.Context, campaignID string, s Step) error
	// Keep closes the open turn in one transaction: kept steps' moves are done
	// and their news is posted. errGone when the turn is no longer open.
	Keep(ctx context.Context, campaignID string, t Turn, userID string) error
	Drop(ctx context.Context, campaignID string, turnID int64, userID string) error
	SetEntry(ctx context.Context, campaignID string, stepID, entryID int64) error
	// Reopen undoes Keep in one transaction: the news goes, the moves are ahead
	// again and the turn waits. errGone when the turn is not kept,
	// errDuplicate when another turn waits.
	Reopen(ctx context.Context, campaignID string, turnID int64) error

	News(ctx context.Context, campaignID string, limit int) ([]News, error)
	CountNews(ctx context.Context, campaignID string) (int, error)
	AddNews(ctx context.Context, campaignID string, n News) error
	UpdateNews(ctx context.Context, campaignID string, id int64, body string) error
	RemoveNews(ctx context.Context, campaignID string, id int64) error
}

type sqlRepository struct{ db *sql.DB }

// NewRepository creates a MariaDB-backed repository.
func NewRepository(db *sql.DB) Repository { return &sqlRepository{db: db} }

func duplicate(err error) error {
	var me *mysql.MySQLError
	if errors.As(err, &me) && me.Number == 1062 {
		return errDuplicate
	}
	return err
}

func (r *sqlRepository) exec(ctx context.Context, q string, args ...any) error {
	_, err := r.db.ExecContext(ctx, q, args...)
	return duplicate(err)
}

func nullID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

func (r *sqlRepository) Factions(ctx context.Context, campaignID string) ([]Faction, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT entity_id, wants, tracker_ref, pace FROM world_turn_factions
		WHERE campaign_id = ? ORDER BY created_at, entity_id`, campaignID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Faction
	for rows.Next() {
		var f Faction
		if err := rows.Scan(&f.EntityID, &f.Wants, &f.TrackerRef, &f.Pace); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (r *sqlRepository) AddFaction(ctx context.Context, campaignID string, f Faction) error {
	return r.exec(ctx, `INSERT INTO world_turn_factions (entity_id, campaign_id, wants, tracker_ref, pace) VALUES (?, ?, ?, ?, ?)`,
		f.EntityID, campaignID, f.Wants, f.TrackerRef, f.Pace)
}

func (r *sqlRepository) UpdateFaction(ctx context.Context, campaignID string, f Faction) error {
	return r.exec(ctx, `UPDATE world_turn_factions SET wants = ?, tracker_ref = ?, pace = ? WHERE campaign_id = ? AND entity_id = ?`,
		f.Wants, f.TrackerRef, f.Pace, campaignID, f.EntityID)
}

func (r *sqlRepository) RemoveFaction(ctx context.Context, campaignID, entityID string) error {
	return r.exec(ctx, `DELETE FROM world_turn_factions WHERE campaign_id = ? AND entity_id = ?`, campaignID, entityID)
}

func (r *sqlRepository) Moves(ctx context.Context, campaignID string) ([]Move, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, entity_id, body, news FROM world_turn_moves
		WHERE campaign_id = ? AND done_turn IS NULL ORDER BY entity_id, sort_order, id`, campaignID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Move
	for rows.Next() {
		var m Move
		if err := rows.Scan(&m.ID, &m.EntityID, &m.Body, &m.News); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *sqlRepository) AddMove(ctx context.Context, campaignID string, m Move) (int64, error) {
	res, err := r.db.ExecContext(ctx, `INSERT INTO world_turn_moves (campaign_id, entity_id, sort_order, body, news)
		SELECT ?, ?, COALESCE(MAX(sort_order), 0) + 1, ?, ? FROM world_turn_moves WHERE campaign_id = ? AND entity_id = ?`,
		campaignID, m.EntityID, m.Body, m.News, campaignID, m.EntityID)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (r *sqlRepository) UpdateMove(ctx context.Context, campaignID string, m Move) error {
	return r.exec(ctx, `UPDATE world_turn_moves SET body = ?, news = ? WHERE campaign_id = ? AND id = ?`, m.Body, m.News, campaignID, m.ID)
}

func (r *sqlRepository) SwapMoves(ctx context.Context, campaignID string, a, b int64) error {
	return r.tx(ctx, func(tx *sql.Tx) error {
		var sa, sb int
		const q = `SELECT sort_order FROM world_turn_moves WHERE campaign_id = ? AND id = ? FOR UPDATE`
		if err := tx.QueryRowContext(ctx, q, campaignID, a).Scan(&sa); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, q, campaignID, b).Scan(&sb); err != nil {
			return err
		}
		const set = `UPDATE world_turn_moves SET sort_order = ? WHERE campaign_id = ? AND id = ?`
		if _, err := tx.ExecContext(ctx, set, sb, campaignID, a); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, set, sa, campaignID, b)
		return err
	})
}

func (r *sqlRepository) RemoveMove(ctx context.Context, campaignID string, id int64) error {
	return r.exec(ctx, `DELETE FROM world_turn_moves WHERE campaign_id = ? AND id = ?`, campaignID, id)
}

func (r *sqlRepository) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return duplicate(err)
	}
	return tx.Commit()
}

func (r *sqlRepository) OpenTurn(ctx context.Context, campaignID string, t Turn) error {
	return r.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO world_turns (campaign_id, cause, status, open_slot, game_label, news_label) VALUES (?, ?, 'open', 1, ?, ?)`,
			campaignID, t.Cause, t.GameLabel, t.NewsLabel)
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		for _, s := range t.Steps {
			if _, err := tx.ExecContext(ctx, `INSERT INTO world_turn_steps (turn_id, campaign_id, entity_id, move_id, moves, rolled, keep_it, body, news)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, id, campaignID, s.EntityID, nullID(s.MoveID), s.Moves, s.Rolled, s.Keep, s.Body, s.News); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *sqlRepository) Waiting(ctx context.Context, campaignID string) (*Turn, error) {
	return r.turn(ctx, campaignID, `AND open_slot = 1`)
}

func (r *sqlRepository) Latest(ctx context.Context, campaignID string) (*Turn, error) {
	return r.turn(ctx, campaignID, ``)
}

func (r *sqlRepository) turn(ctx context.Context, campaignID, extra string) (*Turn, error) {
	var t Turn
	err := r.db.QueryRowContext(ctx, `SELECT id, cause, status, game_label, news_label FROM world_turns WHERE campaign_id = ? `+extra+` ORDER BY id DESC LIMIT 1`, campaignID).
		Scan(&t.ID, &t.Cause, &t.Status, &t.GameLabel, &t.NewsLabel)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := r.db.QueryContext(ctx, `SELECT id, entity_id, COALESCE(move_id, 0), moves, rolled, keep_it, body, news, COALESCE(entry_id, 0)
		FROM world_turn_steps WHERE campaign_id = ? AND turn_id = ? ORDER BY id`, campaignID, t.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var s Step
		if err := rows.Scan(&s.ID, &s.EntityID, &s.MoveID, &s.Moves, &s.Rolled, &s.Keep, &s.Body, &s.News, &s.EntryID); err != nil {
			return nil, err
		}
		t.Steps = append(t.Steps, s)
	}
	return &t, rows.Err()
}

func (r *sqlRepository) SaveStep(ctx context.Context, campaignID string, s Step) error {
	return r.tx(ctx, func(tx *sql.Tx) error {
		var id int64
		err := tx.QueryRowContext(ctx, `SELECT s.id FROM world_turn_steps s JOIN world_turns t ON t.id = s.turn_id
			WHERE s.campaign_id = ? AND s.id = ? AND t.open_slot = 1 FOR UPDATE`, campaignID, s.ID).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return errGone
		}
		if err != nil {
			return err
		}
		return saveStep(ctx, tx, campaignID, s)
	})
}

func saveStep(ctx context.Context, tx *sql.Tx, campaignID string, s Step) error {
	_, err := tx.ExecContext(ctx, `UPDATE world_turn_steps SET moves = ?, keep_it = ?, body = ?, news = ? WHERE campaign_id = ? AND id = ?`,
		s.Moves, s.Keep, s.Body, s.News, campaignID, s.ID)
	return err
}

// move flips a turn's status, only from the status it must have now.
func (r *sqlRepository) move(ctx context.Context, tx *sql.Tx, campaignID string, turnID int64, from, to, userID string) error {
	slot, closed := any(nil), any(userID)
	if to == statusOpen {
		slot, closed = 1, nil
	}
	res, err := tx.ExecContext(ctx, `UPDATE world_turns SET status = ?, open_slot = ?, closed_by = ?, closed_at = IF(? = 'open', NULL, CURRENT_TIMESTAMP)
		WHERE campaign_id = ? AND id = ? AND status = ?`, to, slot, closed, to, campaignID, turnID, from)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		if err != nil {
			return err
		}
		return errGone
	}
	return nil
}

func (r *sqlRepository) Keep(ctx context.Context, campaignID string, t Turn, userID string) error {
	return r.tx(ctx, func(tx *sql.Tx) error {
		if err := r.move(ctx, tx, campaignID, t.ID, statusOpen, statusKept, userID); err != nil {
			return err
		}
		for _, s := range t.Steps {
			if err := saveStep(ctx, tx, campaignID, s); err != nil {
				return err
			}
			if !s.Moves || !s.Keep {
				continue
			}
			if s.MoveID != 0 {
				if _, err := tx.ExecContext(ctx, `UPDATE world_turn_moves SET done_turn = ? WHERE campaign_id = ? AND id = ?`, t.ID, campaignID, s.MoveID); err != nil {
					return err
				}
			}
			if s.News != "" {
				if _, err := tx.ExecContext(ctx, `INSERT INTO world_turn_news (campaign_id, turn_id, body, game_label) VALUES (?, ?, ?, ?)`,
					campaignID, t.ID, s.News, t.NewsLabel); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func (r *sqlRepository) Drop(ctx context.Context, campaignID string, turnID int64, userID string) error {
	return r.tx(ctx, func(tx *sql.Tx) error {
		return r.move(ctx, tx, campaignID, turnID, statusOpen, statusDropped, userID)
	})
}

func (r *sqlRepository) SetEntry(ctx context.Context, campaignID string, stepID, entryID int64) error {
	return r.exec(ctx, `UPDATE world_turn_steps SET entry_id = ? WHERE campaign_id = ? AND id = ?`, nullID(entryID), campaignID, stepID)
}

func (r *sqlRepository) Reopen(ctx context.Context, campaignID string, turnID int64) error {
	return r.tx(ctx, func(tx *sql.Tx) error {
		if err := r.move(ctx, tx, campaignID, turnID, statusKept, statusOpen, ""); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM world_turn_news WHERE campaign_id = ? AND turn_id = ?`, campaignID, turnID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE world_turn_moves SET done_turn = NULL WHERE campaign_id = ? AND done_turn = ?`, campaignID, turnID)
		return err
	})
}

func (r *sqlRepository) News(ctx context.Context, campaignID string, limit int) ([]News, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, body, game_label FROM world_turn_news WHERE campaign_id = ? ORDER BY id DESC LIMIT ?`, campaignID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []News
	for rows.Next() {
		var n News
		if err := rows.Scan(&n.ID, &n.Body, &n.GameLabel); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (r *sqlRepository) CountNews(ctx context.Context, campaignID string) (n int, err error) {
	err = r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM world_turn_news WHERE campaign_id = ?`, campaignID).Scan(&n)
	return n, err
}

func (r *sqlRepository) AddNews(ctx context.Context, campaignID string, n News) error {
	return r.exec(ctx, `INSERT INTO world_turn_news (campaign_id, body, game_label) VALUES (?, ?, ?)`, campaignID, n.Body, n.GameLabel)
}

func (r *sqlRepository) UpdateNews(ctx context.Context, campaignID string, id int64, body string) error {
	return r.exec(ctx, `UPDATE world_turn_news SET body = ? WHERE campaign_id = ? AND id = ?`, body, campaignID, id)
}

func (r *sqlRepository) RemoveNews(ctx context.Context, campaignID string, id int64) error {
	return r.exec(ctx, `DELETE FROM world_turn_news WHERE campaign_id = ? AND id = ?`, campaignID, id)
}
