// Hand-written SQL for the fight_records table.
//
// SECURITY: every query is keyed by the campaign id the route resolved, so a
// record is only ever written or read for its own campaign. What a reader may
// see of a record is decided by the lookup, never here.
package encounters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
)

// FightRow is a stored record: its columns and the JSON document.
type FightRow struct {
	ID          string
	Origin      string
	OriginKey   string
	EncounterID string
	Name        string
	Status      string
	Rounds      int
	StartedAt   time.Time
	EndedAt     *time.Time
	UpdatedAt   time.Time
	Data        []byte
}

// FightFilter narrows a read of the log. Name is part of a fight's name; Day
// is a UTC day, matched on the start time, and From and To, when both are set,
// a span it must start in. Empty fields match everything.
type FightFilter struct {
	Name     string
	Day      time.Time
	From, To time.Time
}

// FightRecordRepository is the persistence boundary for fight records.
type FightRecordRepository interface {
	// Upsert stores a fight by (campaign, origin, origin key). A replay
	// updates the row; a stored ended record is never set back to running,
	// and the report is then ignored. A new row prunes the campaign to its
	// newest keep records in the same transaction. It returns the row's id
	// and its status after the call.
	Upsert(ctx context.Context, campaignID string, row FightRow, keep int) (id, status string, err error)
	// StatusOf is a stored fight's status, "" when there is none.
	StatusOf(ctx context.Context, campaignID, origin, key string) (string, error)
	// Alongside is the ended fights another origin reported that overlap the
	// time from..to, leaving out one that names a different encounter.
	Alongside(ctx context.Context, campaignID, origin, encounterID string, from, to time.Time, limit int) ([]FightKey, error)
	// Find returns up to limit records, newest start first.
	Find(ctx context.Context, campaignID string, f FightFilter, limit int) ([]FightRow, error)
	// SetOutcome stores a record's outcome; found is false when the campaign
	// has no such record.
	SetOutcome(ctx context.Context, campaignID, id, outcome string) (found bool, err error)
}

// FightKey is a stored fight's name: which program reported it, and its key.
type FightKey struct{ Origin, Key string }

type sqlFightRecordRepository struct{ db *sql.DB }

// NewFightRecordRepository creates a MariaDB-backed fight record repository.
func NewFightRecordRepository(db *sql.DB) FightRecordRepository {
	return &sqlFightRecordRepository{db: db}
}

func (s *sqlFightRecordRepository) Alongside(ctx context.Context, campaignID, origin, encounterID string, from, to time.Time, limit int) ([]FightKey, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT origin, origin_key FROM fight_records
		WHERE campaign_id = ? AND origin <> ? AND status = ? AND started_at < ? AND ended_at > ?
		AND (? = '' OR encounter_id IS NULL OR encounter_id = ?)
		ORDER BY started_at DESC LIMIT ?`, campaignID, origin, FightEnded, to.UTC(), from.UTC(), encounterID, encounterID, limit)
	if err != nil {
		return nil, fmt.Errorf("find fights alongside: %w", err)
	}
	defer rows.Close()
	var out []FightKey
	for rows.Next() {
		var k FightKey
		if err := rows.Scan(&k.Origin, &k.Key); err != nil {
			return nil, fmt.Errorf("scan a fight alongside: %w", err)
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

func (s *sqlFightRecordRepository) Upsert(ctx context.Context, campaignID string, row FightRow, keep int) (string, string, error) {
	// Two reports of one new fight at once both find no row; the unique key
	// stops the second insert, and a second pass then finds the first's row.
	// A deadlock between two such reports is the same kind of collision: one
	// is rolled back by the server and a second pass is safe.
	for attempt := 0; attempt < 2; attempt++ {
		id, status, again, err := s.upsertOnce(ctx, campaignID, row, keep)
		if err != nil {
			if isDeadlock(err) && attempt == 0 {
				continue
			}
			return "", "", err
		}
		if !again {
			return id, status, nil
		}
	}
	return "", "", fmt.Errorf("upsert fight record: lost the race twice")
}

func (s *sqlFightRecordRepository) StatusOf(ctx context.Context, campaignID, origin, key string) (string, error) {
	var status string
	err := s.db.QueryRowContext(ctx, `SELECT status FROM fight_records WHERE campaign_id = ? AND origin = ? AND origin_key = ?`,
		campaignID, origin, key).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("fight record status: %w", err)
	}
	return status, nil
}

// isDeadlock reports whether err is MySQL's deadlock error (1213), which can
// surface from any statement of the transaction.
func isDeadlock(err error) bool {
	var me *mysql.MySQLError
	return errors.As(err, &me) && me.Number == 1213
}

func (s *sqlFightRecordRepository) upsertOnce(ctx context.Context, campaignID string, row FightRow, keep int) (id, status string, again bool, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", "", false, fmt.Errorf("upsert fight record: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var oldStatus, oldData string
	err = tx.QueryRowContext(ctx,
		`SELECT id, status, data FROM fight_records WHERE campaign_id = ? AND origin = ? AND origin_key = ? FOR UPDATE`,
		campaignID, row.Origin, row.OriginKey).Scan(&id, &oldStatus, &oldData)
	switch {
	case err == nil:
		if oldStatus == FightEnded && row.Status == FightRunning {
			return id, FightEnded, false, nil
		}
		// A late report that doesn't say how the fight ended keeps the end the
		// Director gave it.
		if row.Data, err = keepOutcome(row.Data, []byte(oldData)); err != nil {
			return "", "", false, err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE fight_records SET encounter_id = ?, name = ?, status = ?, rounds = ?, started_at = ?, ended_at = ?, data = ?
			 WHERE id = ? AND campaign_id = ?`,
			nullable(row.EncounterID), row.Name, row.Status, row.Rounds, row.StartedAt, row.EndedAt, string(row.Data),
			id, campaignID); err != nil {
			return "", "", false, fmt.Errorf("update fight record: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return "", "", false, fmt.Errorf("update fight record: %w", err)
		}
		return id, row.Status, false, nil
	case !errors.Is(err, sql.ErrNoRows):
		return "", "", false, fmt.Errorf("find fight record: %w", err)
	}

	id = uuid.NewString()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO fight_records (id, campaign_id, origin, origin_key, encounter_id, name, status, rounds, started_at, ended_at, data)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, campaignID, row.Origin, row.OriginKey, nullable(row.EncounterID), row.Name, row.Status, row.Rounds,
		row.StartedAt, row.EndedAt, string(row.Data)); err != nil {
		var me *mysql.MySQLError
		if errors.As(err, &me) && me.Number == 1062 {
			return "", "", true, nil
		}
		return "", "", false, fmt.Errorf("insert fight record: %w", err)
	}
	// Keep the newest records; the derived table is what lets MariaDB take
	// a LIMIT inside the subquery.
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM fight_records WHERE campaign_id = ? AND id NOT IN (
		   SELECT id FROM (SELECT id FROM fight_records WHERE campaign_id = ? ORDER BY started_at DESC, id DESC LIMIT ?) kept)`,
		campaignID, campaignID, keep); err != nil {
		return "", "", false, fmt.Errorf("prune fight records: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return "", "", false, fmt.Errorf("insert fight record: %w", err)
	}
	return id, row.Status, false, nil
}

// keepOutcome is next with was's outcome when next has none.
func keepOutcome(next, was []byte) ([]byte, error) {
	var old struct {
		Outcome string `json:"outcome"`
	}
	// An old document that cannot be read has no outcome to keep.
	if json.Unmarshal(was, &old) != nil || old.Outcome == "" {
		return next, nil
	}
	var d fightDoc
	if err := json.Unmarshal(next, &d); err != nil {
		return nil, fmt.Errorf("reading fight record: %w", err)
	}
	if d.Outcome != "" {
		return next, nil
	}
	d.Outcome = old.Outcome
	out, err := json.Marshal(d)
	if err != nil {
		return nil, fmt.Errorf("writing fight record: %w", err)
	}
	return out, nil
}

func (s *sqlFightRecordRepository) SetOutcome(ctx context.Context, campaignID, id, outcome string) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("set fight outcome: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var data string
	err = tx.QueryRowContext(ctx, `SELECT data FROM fight_records WHERE id = ? AND campaign_id = ? FOR UPDATE`, id, campaignID).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("find fight record: %w", err)
	}
	var d fightDoc
	if err := json.Unmarshal([]byte(data), &d); err != nil {
		return false, fmt.Errorf("reading fight record: %w", err)
	}
	d.Outcome = outcome
	out, err := json.Marshal(d)
	if err != nil {
		return false, fmt.Errorf("writing fight record: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE fight_records SET data = ? WHERE id = ? AND campaign_id = ?`, string(out), id, campaignID); err != nil {
		return false, fmt.Errorf("set fight outcome: %w", err)
	}
	return true, tx.Commit()
}

// likeEscaper keeps a name search from reading % and _ as wildcards; ! is the
// escape character because a backslash is itself escaped inside a SQL string.
var likeEscaper = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")

func (s *sqlFightRecordRepository) Find(ctx context.Context, campaignID string, f FightFilter, limit int) ([]FightRow, error) {
	q := `SELECT id, origin, origin_key, COALESCE(encounter_id, ''), name, status, rounds, started_at, ended_at, updated_at, data
		FROM fight_records WHERE campaign_id = ?`
	args := []any{campaignID}
	if f.Name != "" {
		q += ` AND name LIKE ? ESCAPE '!'`
		args = append(args, "%"+likeEscaper.Replace(f.Name)+"%")
	}
	if !f.Day.IsZero() {
		day := time.Date(f.Day.Year(), f.Day.Month(), f.Day.Day(), 0, 0, 0, 0, time.UTC)
		q += ` AND started_at >= ? AND started_at < ?`
		args = append(args, day, day.AddDate(0, 0, 1))
	}
	if !f.From.IsZero() && !f.To.IsZero() {
		q += ` AND started_at >= ? AND started_at < ?`
		args = append(args, f.From.UTC(), f.To.UTC())
	}
	q += ` ORDER BY started_at DESC, id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list fight records: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []FightRow
	for rows.Next() {
		var r FightRow
		var ended sql.NullTime
		var data string
		if err := rows.Scan(&r.ID, &r.Origin, &r.OriginKey, &r.EncounterID, &r.Name, &r.Status, &r.Rounds,
			&r.StartedAt, &ended, &r.UpdatedAt, &data); err != nil {
			return nil, fmt.Errorf("scan fight record: %w", err)
		}
		r.StartedAt, r.UpdatedAt = r.StartedAt.UTC(), r.UpdatedAt.UTC()
		if ended.Valid {
			t := ended.Time.UTC()
			r.EndedAt = &t
		}
		r.Data = []byte(data)
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list fight records: %w", err)
	}
	return out, nil
}
