package entities

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// SheetHistoryStore keeps a sheet's history rows and who besides the
// Director team may open them.
type SheetHistoryStore interface {
	// Last returns the newest row for the page, or nil when it has none.
	Last(ctx context.Context, entityID string) (*SheetHistoryEntry, error)
	// Add stores a new row and sets its ID.
	Add(ctx context.Context, e *SheetHistoryEntry) error
	// Fold rewrites a row's changes in place when it is still the version
	// read (updated_at unchanged); false means a newer write got there first.
	Fold(ctx context.Context, id int64, readAt time.Time, changes []SheetFieldChange, now time.Time) (bool, error)
	// Delete removes a row that a fold left with nothing in it.
	Delete(ctx context.Context, id int64) error
	// List returns the page's rows, newest first, at most limit.
	List(ctx context.Context, entityID string, limit int) ([]SheetHistoryEntry, error)
	// Before is List for the rows older than the row id.
	Before(ctx context.Context, entityID string, id int64, limit int) ([]SheetHistoryEntry, error)
	// ListCampaign returns the newest limit rows across a campaign's sheets.
	ListCampaign(ctx context.Context, campaignID string, limit int) ([]SheetHistoryEntry, error)
	// ListSynced returns the newest limit rows a Foundry sync wrote since a time.
	ListSynced(ctx context.Context, campaignID string, since time.Time, limit int) ([]SheetHistoryEntry, error)
	// Get returns one row of the page, or a nil entry when it is not there.
	Get(ctx context.Context, entityID string, id int64) (*SheetHistoryEntry, error)
	// Since returns the page's rows newer than id, oldest first, at most limit.
	Since(ctx context.Context, entityID string, id int64, limit int) ([]SheetHistoryEntry, error)
	// Prune drops rows older than cutoff past the newest keepMin, and any
	// past the newest ceiling.
	Prune(ctx context.Context, entityID string, cutoff time.Time, keepMin, ceiling int) error

	// Access lists the campaign's grants, run out or not.
	Access(ctx context.Context, campaignID string) ([]SheetHistoryAccess, error)
	// SetAccess grants an audience until a time (nil: until taken back).
	SetAccess(ctx context.Context, campaignID, audience string, until *time.Time, by string) error
	// RemoveAccess takes an audience's grant back.
	RemoveAccess(ctx context.Context, campaignID, audience string) error
}

type sheetHistoryRepository struct{ db *sql.DB }

// NewSheetHistoryRepository creates the MariaDB store for sheet history.
func NewSheetHistoryRepository(db *sql.DB) SheetHistoryStore {
	return &sheetHistoryRepository{db: db}
}

const sheetHistoryCols = `h.id, h.campaign_id, h.entity_id, h.user_id, h.source_kind, h.source_label,
	h.changes, h.created_at, h.updated_at, COALESCE(u.display_name, '')`

const sheetHistoryFrom = ` FROM sheet_field_changes h LEFT JOIN users u ON u.id = h.user_id AND h.user_id <> ''`

func scanSheetHistory(sc interface{ Scan(...any) error }) (*SheetHistoryEntry, error) {
	var e SheetHistoryEntry
	var raw string
	if err := sc.Scan(&e.ID, &e.CampaignID, &e.EntityID, &e.UserID, &e.SourceKind, &e.SourceLabel,
		&raw, &e.CreatedAt, &e.UpdatedAt, &e.UserName); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(raw), &e.Changes); err != nil {
		return nil, fmt.Errorf("reading sheet history row %d: %w", e.ID, err)
	}
	return &e, nil
}

func (r *sheetHistoryRepository) list(ctx context.Context, query string, args ...any) ([]SheetHistoryEntry, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("listing sheet history: %w", err)
	}
	defer rows.Close()
	var out []SheetHistoryEntry
	for rows.Next() {
		e, err := scanSheetHistory(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *e)
	}
	return out, rows.Err()
}

func (r *sheetHistoryRepository) Last(ctx context.Context, entityID string) (*SheetHistoryEntry, error) {
	rows, err := r.list(ctx, `SELECT `+sheetHistoryCols+sheetHistoryFrom+
		` WHERE h.entity_id = ? ORDER BY h.id DESC LIMIT 1`, entityID)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

func (r *sheetHistoryRepository) Add(ctx context.Context, e *SheetHistoryEntry) error {
	raw, err := json.Marshal(e.Changes)
	if err != nil {
		return fmt.Errorf("writing sheet history: %w", err)
	}
	res, err := r.db.ExecContext(ctx, `INSERT INTO sheet_field_changes
		(campaign_id, entity_id, user_id, source_kind, source_label, changes, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		e.CampaignID, e.EntityID, e.UserID, e.SourceKind, e.SourceLabel, string(raw), e.CreatedAt, e.UpdatedAt)
	if err != nil {
		return fmt.Errorf("adding sheet history: %w", err)
	}
	e.ID, _ = res.LastInsertId()
	return nil
}

func (r *sheetHistoryRepository) Fold(ctx context.Context, id int64, readAt time.Time, changes []SheetFieldChange, now time.Time) (bool, error) {
	raw, err := json.Marshal(changes)
	if err != nil {
		return false, fmt.Errorf("writing sheet history: %w", err)
	}
	res, err := r.db.ExecContext(ctx, `UPDATE sheet_field_changes SET changes = ?, updated_at = ?
		WHERE id = ? AND updated_at = ?`, string(raw), now, id, readAt)
	if err != nil {
		return false, fmt.Errorf("folding sheet history: %w", err)
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func (r *sheetHistoryRepository) Delete(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM sheet_field_changes WHERE id = ?`, id)
	return err
}

func (r *sheetHistoryRepository) List(ctx context.Context, entityID string, limit int) ([]SheetHistoryEntry, error) {
	return r.list(ctx, `SELECT `+sheetHistoryCols+sheetHistoryFrom+
		` WHERE h.entity_id = ? ORDER BY h.id DESC LIMIT ?`, entityID, limit)
}

func (r *sheetHistoryRepository) Before(ctx context.Context, entityID string, id int64, limit int) ([]SheetHistoryEntry, error) {
	return r.list(ctx, `SELECT `+sheetHistoryCols+sheetHistoryFrom+
		` WHERE h.entity_id = ? AND h.id < ? ORDER BY h.id DESC LIMIT ?`, entityID, id, limit)
}

func (r *sheetHistoryRepository) ListCampaign(ctx context.Context, campaignID string, limit int) ([]SheetHistoryEntry, error) {
	return r.list(ctx, `SELECT `+sheetHistoryCols+sheetHistoryFrom+
		` WHERE h.campaign_id = ? ORDER BY h.id DESC LIMIT ?`, campaignID, limit)
}

func (r *sheetHistoryRepository) Get(ctx context.Context, entityID string, id int64) (*SheetHistoryEntry, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+sheetHistoryCols+sheetHistoryFrom+
		` WHERE h.entity_id = ? AND h.id = ?`, entityID, id)
	e, err := scanSheetHistory(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return e, err
}

func (r *sheetHistoryRepository) Since(ctx context.Context, entityID string, id int64, limit int) ([]SheetHistoryEntry, error) {
	return r.list(ctx, `SELECT `+sheetHistoryCols+sheetHistoryFrom+
		` WHERE h.entity_id = ? AND h.id > ? ORDER BY h.id ASC LIMIT ?`, entityID, id, limit)
}

// Prune finds the id of the keepMin-th and ceiling-th newest rows first, so
// both deletes are plain range deletes on the (entity_id, id) index.
func (r *sheetHistoryRepository) Prune(ctx context.Context, entityID string, cutoff time.Time, keepMin, ceiling int) error {
	nth := func(n int) (int64, error) {
		var id int64
		err := r.db.QueryRowContext(ctx, `SELECT id FROM sheet_field_changes WHERE entity_id = ?
			ORDER BY id DESC LIMIT 1 OFFSET ?`, entityID, n-1).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, nil
		}
		return id, err
	}
	minID, err := nth(keepMin)
	if err != nil {
		return fmt.Errorf("pruning sheet history: %w", err)
	}
	if minID > 0 {
		if _, err := r.db.ExecContext(ctx, `DELETE FROM sheet_field_changes
			WHERE entity_id = ? AND id < ? AND created_at < ?`, entityID, minID, cutoff); err != nil {
			return fmt.Errorf("pruning sheet history: %w", err)
		}
	}
	ceilID, err := nth(ceiling)
	if err != nil {
		return fmt.Errorf("pruning sheet history: %w", err)
	}
	if ceilID > 0 {
		if _, err := r.db.ExecContext(ctx, `DELETE FROM sheet_field_changes
			WHERE entity_id = ? AND id < ?`, entityID, ceilID); err != nil {
			return fmt.Errorf("pruning sheet history: %w", err)
		}
	}
	return nil
}

func (r *sheetHistoryRepository) Access(ctx context.Context, campaignID string) ([]SheetHistoryAccess, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT audience, until FROM sheet_history_access WHERE campaign_id = ?`, campaignID)
	if err != nil {
		return nil, fmt.Errorf("reading sheet history access: %w", err)
	}
	defer rows.Close()
	var out []SheetHistoryAccess
	for rows.Next() {
		var a SheetHistoryAccess
		var until sql.NullTime
		if err := rows.Scan(&a.Audience, &until); err != nil {
			return nil, err
		}
		if until.Valid {
			t := until.Time
			a.Until = &t
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *sheetHistoryRepository) SetAccess(ctx context.Context, campaignID, audience string, until *time.Time, by string) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO sheet_history_access (campaign_id, audience, until, granted_by)
		VALUES (?, ?, ?, ?) ON DUPLICATE KEY UPDATE until = VALUES(until), granted_by = VALUES(granted_by),
		created_at = CURRENT_TIMESTAMP(3)`, campaignID, audience, until, by)
	if err != nil {
		return fmt.Errorf("granting sheet history access: %w", err)
	}
	return nil
}

func (r *sheetHistoryRepository) RemoveAccess(ctx context.Context, campaignID, audience string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM sheet_history_access WHERE campaign_id = ? AND audience = ?`, campaignID, audience)
	if err != nil {
		return fmt.Errorf("taking back sheet history access: %w", err)
	}
	return nil
}
