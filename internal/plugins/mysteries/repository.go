// Hand-written SQL for mysteries, their answers, the ways in and what players
// have been told.
//
// SECURITY: every statement filters on campaign_id, so an id from another
// campaign never reads or changes anything here. Told is the only read made for
// players; it names no title, answer or hint column.
package mysteries

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/go-sql-driver/mysql"
)

// errDuplicate is a page that is already a way in to that answer.
var errDuplicate = errors.New("duplicate")

// errGone is a row that is not there, or no longer in the state the write needs.
var errGone = errors.New("row changed")

// Repository is the persistence boundary.
type Repository interface {
	// Board is every mystery with its answers and their ways in, in order.
	Board(ctx context.Context, campaignID string) ([]Mystery, error)
	// Told is every line shown to players, newest first.
	Told(ctx context.Context, campaignID string) ([]Told, error)

	AddMystery(ctx context.Context, campaignID, title, heading string) (int64, error)
	UpdateMystery(ctx context.Context, campaignID string, m Mystery) error
	SwapMysteries(ctx context.Context, campaignID string, a, b int64) error
	RemoveMystery(ctx context.Context, campaignID string, id int64) error

	AddAnswer(ctx context.Context, campaignID string, mysteryID int64, body string) (int64, error)
	UpdateAnswer(ctx context.Context, campaignID string, id int64, body string) error
	SwapAnswers(ctx context.Context, campaignID string, a, b int64) error
	RemoveAnswer(ctx context.Context, campaignID string, id int64) error

	AddWay(ctx context.Context, campaignID string, w Way) (int64, error)
	UpdateWay(ctx context.Context, campaignID string, w Way) error
	RemoveWay(ctx context.Context, campaignID string, id int64) error

	// Find marks an answer found. A told line, when given, is shown to players
	// under heading in the same transaction. errGone when it is already found.
	Find(ctx context.Context, campaignID string, a Answer, heading string) error
	// Unfind takes the mark and the players' line away together.
	Unfind(ctx context.Context, campaignID string, answerID int64, heading *string) error
	// Tell shows a found answer to players. errGone when it is not found.
	Tell(ctx context.Context, campaignID string, a Answer, heading string) error
	// Reword changes a line players already read, and never brings back one
	// hidden from them meanwhile.
	Reword(ctx context.Context, campaignID string, answerID int64, body string) error
	Untell(ctx context.Context, campaignID string, answerID int64) error
}

type sqlRepository struct{ db *sql.DB }

// NewRepository creates a MariaDB-backed repository.
func NewRepository(db *sql.DB) Repository { return &sqlRepository{db: db} }

func (r *sqlRepository) exec(ctx context.Context, q string, args ...any) error {
	_, err := r.db.ExecContext(ctx, q, args...)
	return err
}

func (r *sqlRepository) insert(ctx context.Context, q string, args ...any) (int64, error) {
	res, err := r.db.ExecContext(ctx, q, args...)
	var me *mysql.MySQLError
	if errors.As(err, &me) && me.Number == 1062 {
		return 0, errDuplicate
	}
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (r *sqlRepository) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// each runs a query and hands every row to scan.
func (r *sqlRepository) each(ctx context.Context, scan func(*sql.Rows) error, q string, args ...any) error {
	rows, err := r.db.QueryContext(ctx, q, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (r *sqlRepository) Board(ctx context.Context, campaignID string) ([]Mystery, error) {
	ways := map[int64][]Way{}
	err := r.each(ctx, func(rows *sql.Rows) error {
		var w Way
		if err := rows.Scan(&w.ID, &w.AnswerID, &w.EntityID, &w.Hint, &w.RumourID); err != nil {
			return err
		}
		ways[w.AnswerID] = append(ways[w.AnswerID], w)
		return nil
	}, `SELECT id, answer_id, entity_id, hint, rumour_id FROM mystery_ways WHERE campaign_id = ? ORDER BY id`, campaignID)
	if err != nil {
		return nil, err
	}
	answers := map[int64][]Answer{}
	err = r.each(ctx, func(rows *sql.Rows) error {
		var a Answer
		var at sql.NullTime
		if err := rows.Scan(&a.ID, &a.MysteryID, &a.Body, &at, &a.FoundPage, &a.Told); err != nil {
			return err
		}
		if at.Valid {
			a.FoundAt = &at.Time
		}
		a.Ways = ways[a.ID]
		answers[a.MysteryID] = append(answers[a.MysteryID], a)
		return nil
	}, `SELECT a.id, a.mystery_id, a.body, a.found_at, COALESCE(a.found_entity, ''), COALESCE(t.body, '')
		FROM mystery_answers a LEFT JOIN mystery_told t ON t.answer_id = a.id
		WHERE a.campaign_id = ? ORDER BY a.sort_order, a.id`, campaignID)
	if err != nil {
		return nil, err
	}
	var out []Mystery
	err = r.each(ctx, func(rows *sql.Rows) error {
		var m Mystery
		if err := rows.Scan(&m.ID, &m.Title, &m.Heading); err != nil {
			return err
		}
		m.Answers = answers[m.ID]
		out = append(out, m)
		return nil
	}, `SELECT id, title, heading FROM mysteries WHERE campaign_id = ? ORDER BY sort_order, id`, campaignID)
	return out, err
}

func (r *sqlRepository) Told(ctx context.Context, campaignID string) ([]Told, error) {
	var out []Told
	err := r.each(ctx, func(rows *sql.Rows) error {
		var t Told
		if err := rows.Scan(&t.MysteryID, &t.Heading, &t.Body, &t.PageID, &t.At); err != nil {
			return err
		}
		out = append(out, t)
		return nil
	}, `SELECT m.id, m.heading, t.body, COALESCE(a.found_entity, ''), a.found_at
		FROM mystery_told t
		JOIN mystery_answers a ON a.id = t.answer_id AND a.found_at IS NOT NULL
		JOIN mysteries m ON m.id = a.mystery_id
		WHERE t.campaign_id = ? ORDER BY a.found_at DESC, a.id DESC`, campaignID)
	return out, err
}

func (r *sqlRepository) AddMystery(ctx context.Context, campaignID, title, heading string) (int64, error) {
	return r.insert(ctx, `INSERT INTO mysteries (campaign_id, title, heading, sort_order)
		SELECT ?, ?, ?, COALESCE(MAX(sort_order), 0) + 1 FROM mysteries WHERE campaign_id = ?`, campaignID, title, heading, campaignID)
}

func (r *sqlRepository) UpdateMystery(ctx context.Context, campaignID string, m Mystery) error {
	return r.exec(ctx, `UPDATE mysteries SET title = ?, heading = ? WHERE campaign_id = ? AND id = ?`, m.Title, m.Heading, campaignID, m.ID)
}

func (r *sqlRepository) SwapMysteries(ctx context.Context, campaignID string, a, b int64) error {
	return r.swap(ctx, `SELECT sort_order FROM mysteries WHERE campaign_id = ? AND id = ? FOR UPDATE`,
		`UPDATE mysteries SET sort_order = ? WHERE campaign_id = ? AND id = ?`, campaignID, a, b)
}

func (r *sqlRepository) swap(ctx context.Context, get, set, campaignID string, a, b int64) error {
	return r.tx(ctx, func(tx *sql.Tx) error {
		var sa, sb int
		if err := tx.QueryRowContext(ctx, get, campaignID, a).Scan(&sa); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, get, campaignID, b).Scan(&sb); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, set, sb, campaignID, a); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, set, sa, campaignID, b)
		return err
	})
}

func (r *sqlRepository) RemoveMystery(ctx context.Context, campaignID string, id int64) error {
	return r.exec(ctx, `DELETE FROM mysteries WHERE campaign_id = ? AND id = ?`, campaignID, id)
}

func (r *sqlRepository) AddAnswer(ctx context.Context, campaignID string, mysteryID int64, body string) (int64, error) {
	return r.insert(ctx, `INSERT INTO mystery_answers (campaign_id, mystery_id, body, sort_order)
		SELECT ?, ?, ?, COALESCE(MAX(sort_order), 0) + 1 FROM mystery_answers WHERE campaign_id = ? AND mystery_id = ?`,
		campaignID, mysteryID, body, campaignID, mysteryID)
}

func (r *sqlRepository) UpdateAnswer(ctx context.Context, campaignID string, id int64, body string) error {
	return r.exec(ctx, `UPDATE mystery_answers SET body = ? WHERE campaign_id = ? AND id = ?`, body, campaignID, id)
}

func (r *sqlRepository) SwapAnswers(ctx context.Context, campaignID string, a, b int64) error {
	return r.swap(ctx, `SELECT sort_order FROM mystery_answers WHERE campaign_id = ? AND id = ? FOR UPDATE`,
		`UPDATE mystery_answers SET sort_order = ? WHERE campaign_id = ? AND id = ?`, campaignID, a, b)
}

func (r *sqlRepository) RemoveAnswer(ctx context.Context, campaignID string, id int64) error {
	return r.exec(ctx, `DELETE FROM mystery_answers WHERE campaign_id = ? AND id = ?`, campaignID, id)
}

func (r *sqlRepository) AddWay(ctx context.Context, campaignID string, w Way) (int64, error) {
	return r.insert(ctx, `INSERT INTO mystery_ways (campaign_id, answer_id, entity_id, hint, rumour_id) VALUES (?, ?, ?, ?, ?)`,
		campaignID, w.AnswerID, w.EntityID, w.Hint, w.RumourID)
}

func (r *sqlRepository) UpdateWay(ctx context.Context, campaignID string, w Way) error {
	return r.exec(ctx, `UPDATE mystery_ways SET hint = ?, rumour_id = ? WHERE campaign_id = ? AND id = ?`, w.Hint, w.RumourID, campaignID, w.ID)
}

func (r *sqlRepository) RemoveWay(ctx context.Context, campaignID string, id int64) error {
	return r.exec(ctx, `DELETE FROM mystery_ways WHERE campaign_id = ? AND id = ?`, campaignID, id)
}

func (r *sqlRepository) Find(ctx context.Context, campaignID string, a Answer, heading string) error {
	at := time.Now().UTC()
	if a.FoundAt != nil {
		at = a.FoundAt.UTC()
	}
	return r.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE mystery_answers SET found_at = ?, found_entity = NULLIF(?, '')
			WHERE campaign_id = ? AND id = ? AND found_at IS NULL`, at.Truncate(time.Second), a.FoundPage, campaignID, a.ID)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return errGone
		}
		if a.Told == "" {
			return nil
		}
		return tell(ctx, tx, campaignID, a, heading)
	})
}

func tell(ctx context.Context, tx *sql.Tx, campaignID string, a Answer, heading string) error {
	if _, err := tx.ExecContext(ctx, `UPDATE mysteries SET heading = ? WHERE campaign_id = ? AND id = ?`, heading, campaignID, a.MysteryID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO mystery_told (answer_id, campaign_id, body) VALUES (?, ?, ?)
		ON DUPLICATE KEY UPDATE body = VALUES(body)`, a.ID, campaignID, a.Told)
	return err
}

func (r *sqlRepository) Unfind(ctx context.Context, campaignID string, answerID int64, heading *string) error {
	return r.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM mystery_told WHERE campaign_id = ? AND answer_id = ?`, campaignID, answerID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE mystery_answers SET found_at = NULL, found_entity = NULL WHERE campaign_id = ? AND id = ?`, campaignID, answerID); err != nil {
			return err
		}
		if heading == nil {
			return nil
		}
		_, err := tx.ExecContext(ctx, `UPDATE mysteries m JOIN mystery_answers a ON a.mystery_id = m.id SET m.heading = ?
			WHERE m.campaign_id = ? AND a.campaign_id = m.campaign_id AND a.id = ?`, *heading, campaignID, answerID)
		return err
	})
}

func (r *sqlRepository) Tell(ctx context.Context, campaignID string, a Answer, heading string) error {
	return r.tx(ctx, func(tx *sql.Tx) error {
		var id int64
		err := tx.QueryRowContext(ctx, `SELECT id FROM mystery_answers WHERE campaign_id = ? AND id = ? AND found_at IS NOT NULL FOR UPDATE`,
			campaignID, a.ID).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return errGone
		}
		if err != nil {
			return err
		}
		return tell(ctx, tx, campaignID, a, heading)
	})
}

func (r *sqlRepository) Reword(ctx context.Context, campaignID string, answerID int64, body string) error {
	return r.exec(ctx, `UPDATE mystery_told SET body = ? WHERE campaign_id = ? AND answer_id = ?`, body, campaignID, answerID)
}

func (r *sqlRepository) Untell(ctx context.Context, campaignID string, answerID int64) error {
	return r.exec(ctx, `DELETE FROM mystery_told WHERE campaign_id = ? AND answer_id = ?`, campaignID, answerID)
}
