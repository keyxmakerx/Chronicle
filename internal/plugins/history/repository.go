package history

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Save point kinds. Yours are kept until someone deletes them; game-night and
// before-going-back ones are pruned to the newest few.
const (
	KindYours           = "yours"
	KindGameNight       = "game_night"
	KindBeforeGoingBack = "before_going_back"
)

// Rewind states.
const (
	RewindRunning = "running"
	RewindDone    = "done"
	RewindFailed  = "failed"
)

// partSize keeps each stored part well under the server's packet limit.
const partSize = 4 << 20

// SavePoint is one whole copy of a campaign, without its data.
type SavePoint struct {
	ID         string
	CampaignID string
	Name       string
	Kind       string
	CreatedBy  string
	// CreatedByName is the maker's display name, "" when no one (automatic).
	CreatedByName string
	SizeBytes     int64
	RowCount      int
	Pages         int
	Maps          int
	// Occasion names the game night a game-night copy was made for.
	Occasion  string
	CreatedAt time.Time
}

// Rewind is one time the campaign went back.
type Rewind struct {
	ID            string
	CampaignID    string
	SavePointID   string
	SavePointName string
	BeforeID      string
	StartedBy     string
	StartedByName string
	Status        string
	Problem       string
	StartedAt     time.Time
	FinishedAt    *time.Time
	// Review lists rows whose audience differed between the save point and
	// the moment of going back; they were put back under the stricter one.
	Review []ReviewItem
}

// ReviewItem is one row the Director should look at after going back.
type ReviewItem struct {
	Table string `json:"table"`
	ID    string `json:"id"`
	Name  string `json:"name,omitempty"`
}

// Grant is a member besides the Director team who may open the history.
type Grant struct {
	UserID   string
	UserName string
	Until    *time.Time
}

// summary is what a save point's line says it holds.
type summary struct {
	Pages int `json:"pages"`
	Maps  int `json:"maps"`
}

// Repository owns the save point tables.
type Repository interface {
	AddSavePoint(ctx context.Context, sp *SavePoint, data []byte) error
	SavePoints(ctx context.Context, campaignID string) ([]SavePoint, error)
	SavePoint(ctx context.Context, campaignID, id string) (*SavePoint, error)
	SavePointData(ctx context.Context, id string) ([]byte, error)
	RenameSavePoint(ctx context.Context, campaignID, id, name string) error
	DeleteSavePoint(ctx context.Context, campaignID, id string) error
	// Prune deletes all but the newest keep save points of one kind.
	Prune(ctx context.Context, campaignID, kind string, keep int) error
	// HasOccasion reports whether a game night already had its copy, even one
	// pruned since; MarkOccasion records that it has.
	HasOccasion(ctx context.Context, campaignID, occasion string) (bool, error)
	MarkOccasion(ctx context.Context, campaignID, occasion string) error

	StartRewind(ctx context.Context, r *Rewind) error
	FinishRewind(ctx context.Context, id, status, problem string, review []ReviewItem, at time.Time) error
	Rewinds(ctx context.Context, campaignID string, limit int) ([]Rewind, error)
	// FailInterrupted marks rewinds left running by a stopped server as failed.
	FailInterrupted(ctx context.Context, at time.Time) error

	Grants(ctx context.Context, campaignID string) ([]Grant, error)
	SetGrant(ctx context.Context, campaignID, userID, grantedBy string, until *time.Time) error
	RemoveGrant(ctx context.Context, campaignID, userID string) error
	HasGrant(ctx context.Context, campaignID, userID string, now time.Time) (bool, error)
}

type repo struct{ db *sql.DB }

// NewRepository creates the MariaDB-backed save point repository.
func NewRepository(db *sql.DB) Repository { return &repo{db: db} }

func (r *repo) AddSavePoint(ctx context.Context, sp *SavePoint, data []byte) error {
	sum, err := json.Marshal(summary{Pages: sp.Pages, Maps: sp.Maps})
	if err != nil {
		return err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // a no-op after Commit
	var occasion any
	if sp.Occasion != "" {
		occasion = sp.Occasion
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO campaign_save_points
		(id, campaign_id, name, kind, created_by, size_bytes, row_count, summary, occasion, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sp.ID, sp.CampaignID, sp.Name, sp.Kind, sp.CreatedBy, len(data), sp.RowCount, string(sum), occasion, sp.CreatedAt); err != nil {
		return fmt.Errorf("saving the save point: %w", err)
	}
	for part, at := 0, 0; at < len(data); part, at = part+1, at+partSize {
		end := min(at+partSize, len(data))
		if _, err := tx.ExecContext(ctx, `INSERT INTO campaign_save_point_parts (save_point_id, part, data) VALUES (?, ?, ?)`,
			sp.ID, part, data[at:end]); err != nil {
			return fmt.Errorf("saving the save point's copy: %w", err)
		}
	}
	sp.SizeBytes = int64(len(data))
	return tx.Commit()
}

const savePointCols = `sp.id, sp.campaign_id, sp.name, sp.kind, sp.created_by, COALESCE(u.display_name, ''),
	sp.size_bytes, sp.row_count, COALESCE(sp.summary, ''), COALESCE(sp.occasion, ''), sp.created_at`

func scanSavePoint(sc interface{ Scan(...any) error }) (*SavePoint, error) {
	var sp SavePoint
	var sum string
	if err := sc.Scan(&sp.ID, &sp.CampaignID, &sp.Name, &sp.Kind, &sp.CreatedBy, &sp.CreatedByName,
		&sp.SizeBytes, &sp.RowCount, &sum, &sp.Occasion, &sp.CreatedAt); err != nil {
		return nil, err
	}
	if sum != "" {
		var s summary
		if json.Unmarshal([]byte(sum), &s) == nil {
			sp.Pages, sp.Maps = s.Pages, s.Maps
		}
	}
	return &sp, nil
}

func (r *repo) SavePoints(ctx context.Context, campaignID string) ([]SavePoint, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+savePointCols+`
		FROM campaign_save_points sp LEFT JOIN users u ON u.id = sp.created_by
		WHERE sp.campaign_id = ? ORDER BY sp.created_at DESC`, campaignID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SavePoint
	for rows.Next() {
		sp, err := scanSavePoint(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *sp)
	}
	return out, rows.Err()
}

func (r *repo) SavePoint(ctx context.Context, campaignID, id string) (*SavePoint, error) {
	sp, err := scanSavePoint(r.db.QueryRowContext(ctx, `SELECT `+savePointCols+`
		FROM campaign_save_points sp LEFT JOIN users u ON u.id = sp.created_by
		WHERE sp.campaign_id = ? AND sp.id = ?`, campaignID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return sp, err
}

func (r *repo) SavePointData(ctx context.Context, id string) ([]byte, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT data FROM campaign_save_point_parts WHERE save_point_id = ? ORDER BY part`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []byte
	for rows.Next() {
		var b []byte
		if err := rows.Scan(&b); err != nil {
			return nil, err
		}
		out = append(out, b...)
	}
	return out, rows.Err()
}

func (r *repo) RenameSavePoint(ctx context.Context, campaignID, id, name string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE campaign_save_points SET name = ? WHERE campaign_id = ? AND id = ?`, name, campaignID, id)
	return err
}

func (r *repo) DeleteSavePoint(ctx context.Context, campaignID, id string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM campaign_save_points WHERE campaign_id = ? AND id = ?`, campaignID, id)
	return err
}

func (r *repo) Prune(ctx context.Context, campaignID, kind string, keep int) error {
	rows, err := r.db.QueryContext(ctx, `SELECT id FROM campaign_save_points
		WHERE campaign_id = ? AND kind = ? ORDER BY created_at DESC LIMIT 1000 OFFSET ?`, campaignID, kind, keep)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		if err := r.DeleteSavePoint(ctx, campaignID, id); err != nil {
			return err
		}
	}
	return nil
}

func (r *repo) HasOccasion(ctx context.Context, campaignID, occasion string) (bool, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM campaign_save_point_occasions WHERE campaign_id = ? AND occasion = ?`, campaignID, occasion).Scan(&n)
	return n > 0, err
}

func (r *repo) MarkOccasion(ctx context.Context, campaignID, occasion string) error {
	_, err := r.db.ExecContext(ctx, `INSERT IGNORE INTO campaign_save_point_occasions (campaign_id, occasion) VALUES (?, ?)`, campaignID, occasion)
	return err
}

func (r *repo) StartRewind(ctx context.Context, rw *Rewind) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO campaign_rewinds (id, campaign_id, save_point_id, before_id, started_by, status, started_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, rw.ID, rw.CampaignID, rw.SavePointID, rw.BeforeID, rw.StartedBy, RewindRunning, rw.StartedAt)
	return err
}

func (r *repo) FinishRewind(ctx context.Context, id, status, problem string, review []ReviewItem, at time.Time) error {
	if len(problem) > 500 {
		problem = problem[:500]
	}
	var rv any
	if len(review) > 0 {
		b, err := json.Marshal(review)
		if err != nil {
			return err
		}
		rv = string(b)
	}
	_, err := r.db.ExecContext(ctx, `UPDATE campaign_rewinds SET status = ?, problem = ?, review = ?, finished_at = ? WHERE id = ?`, status, problem, rv, at, id)
	return err
}

func (r *repo) Rewinds(ctx context.Context, campaignID string, limit int) ([]Rewind, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT rw.id, rw.campaign_id, rw.save_point_id, COALESCE(sp.name, ''), rw.before_id,
		rw.started_by, COALESCE(u.display_name, ''), rw.status, rw.problem, rw.started_at, rw.finished_at, rw.review
		FROM campaign_rewinds rw
		LEFT JOIN campaign_save_points sp ON sp.id = rw.save_point_id
		LEFT JOIN users u ON u.id = rw.started_by
		WHERE rw.campaign_id = ? ORDER BY rw.started_at DESC LIMIT ?`, campaignID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Rewind
	for rows.Next() {
		var rw Rewind
		var fin sql.NullTime
		var review sql.NullString
		if err := rows.Scan(&rw.ID, &rw.CampaignID, &rw.SavePointID, &rw.SavePointName, &rw.BeforeID,
			&rw.StartedBy, &rw.StartedByName, &rw.Status, &rw.Problem, &rw.StartedAt, &fin, &review); err != nil {
			return nil, err
		}
		if review.Valid && review.String != "" {
			if err := json.Unmarshal([]byte(review.String), &rw.Review); err != nil {
				return nil, fmt.Errorf("reading what to check after going back: %w", err)
			}
		}
		if fin.Valid {
			t := fin.Time
			rw.FinishedAt = &t
		}
		out = append(out, rw)
	}
	return out, rows.Err()
}

func (r *repo) FailInterrupted(ctx context.Context, at time.Time) error {
	_, err := r.db.ExecContext(ctx, `UPDATE campaign_rewinds SET status = ?, problem = ?, finished_at = ? WHERE status = ?`,
		RewindFailed, "Chronicle stopped while going back. Nothing was changed.", at, RewindRunning)
	return err
}

func (r *repo) Grants(ctx context.Context, campaignID string) ([]Grant, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT g.user_id, COALESCE(u.display_name, ''), g.until
		FROM campaign_history_access g LEFT JOIN users u ON u.id = g.user_id
		WHERE g.campaign_id = ? ORDER BY u.display_name`, campaignID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Grant
	for rows.Next() {
		var g Grant
		var until sql.NullTime
		if err := rows.Scan(&g.UserID, &g.UserName, &until); err != nil {
			return nil, err
		}
		if until.Valid {
			t := until.Time
			g.Until = &t
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (r *repo) SetGrant(ctx context.Context, campaignID, userID, grantedBy string, until *time.Time) error {
	var u any
	if until != nil {
		u = *until
	}
	_, err := r.db.ExecContext(ctx, `INSERT INTO campaign_history_access (campaign_id, user_id, until, granted_by)
		VALUES (?, ?, ?, ?) ON DUPLICATE KEY UPDATE until = VALUES(until), granted_by = VALUES(granted_by)`,
		campaignID, userID, u, grantedBy)
	return err
}

func (r *repo) RemoveGrant(ctx context.Context, campaignID, userID string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM campaign_history_access WHERE campaign_id = ? AND user_id = ?`, campaignID, userID)
	return err
}

func (r *repo) HasGrant(ctx context.Context, campaignID, userID string, now time.Time) (bool, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM campaign_history_access
		WHERE campaign_id = ? AND user_id = ? AND (until IS NULL OR until > ?)`, campaignID, userID, now).Scan(&n)
	return n > 0, err
}
