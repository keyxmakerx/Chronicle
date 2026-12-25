// Hand-written SQL for entity_system_state.
//
// SECURITY: every method takes campaignID and filters on it, so a lookup with
// an entity id from another campaign cannot match. MariaDB has no row-level
// security, so this scoping and the service's entity check are the guard.
package systemstate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Repository is the persistence boundary for system state.
type Repository interface {
	// Get returns the stored row, or nil when there is none.
	Get(ctx context.Context, campaignID, entityID, systemID, key string) (*State, error)
	// Upsert writes the row in one statement. A nil half keeps the stored half
	// (and is stored as {} when the row is new); a non-nil half replaces it.
	Upsert(ctx context.Context, w Write) error
	// ListByKey returns up to limit rows for the key in one campaign, ordered
	// by entity name. Trashed pages are excluded.
	ListByKey(ctx context.Context, campaignID, systemID, key string, limit int) ([]ListItem, error)
	// ListByKeyForPage is ListByKey for the pages with one name only, so a
	// page past the listing's limit can still be read by its name.
	ListByKeyForPage(ctx context.Context, campaignID, systemID, key, name string, limit int) ([]ListItem, error)
	// GetCampaign returns the campaign-wide row, or nil when there is none.
	GetCampaign(ctx context.Context, campaignID, systemID, key string) (*State, error)
	// UpsertCampaign writes the campaign-wide row with Upsert's partial
	// rule. w.EntityID is ignored.
	UpsertCampaign(ctx context.Context, w Write) error
	// Change reads the row, hands it to fn and stores what fn returns, with
	// the row locked throughout, so two changes at once run one after the
	// other. w names the document (an empty EntityID is the campaign's own);
	// its halves are ignored. An error from fn stores nothing and is returned
	// as it is.
	Change(ctx context.Context, w Write, fn ChangeFunc) error
}

// ChangeFunc turns a stored document into its next one. A nil half keeps the
// stored half.
type ChangeFunc func(cur State) (gm, public []byte, err error)

// Write is one upsert. GM and Public are nil to keep the stored half.
type Write struct {
	CampaignID string
	// EntityID is empty for a campaign-wide document.
	EntityID string
	SystemID string
	Key      string
	GM       []byte
	Public   []byte
	// UpdatedBy is empty when there is no acting user.
	UpdatedBy string
}

type sqlRepository struct {
	db *sql.DB
}

// NewRepository creates a MariaDB-backed repository.
func NewRepository(db *sql.DB) Repository {
	return &sqlRepository{db: db}
}

func (r *sqlRepository) Get(ctx context.Context, campaignID, entityID, systemID, key string) (*State, error) {
	var gm, pub []byte
	var updated time.Time
	err := r.db.QueryRowContext(ctx,
		`SELECT gm_data, public_data, updated_at
		   FROM entity_system_state
		  WHERE campaign_id = ? AND entity_id = ? AND system_id = ? AND state_key = ?`,
		campaignID, entityID, systemID, key).Scan(&gm, &pub, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get system state: %w", err)
	}
	return &State{GM: gm, Public: pub, UpdatedAt: &updated}, nil
}

func (r *sqlRepository) Upsert(ctx context.Context, w Write) error {
	// A single INSERT ... ON DUPLICATE KEY UPDATE keeps the partial-update
	// contract atomic: the IF(?, ...) flags pick, per half, between the new
	// value and the stored one, so two concurrent writers to different halves
	// cannot clobber each other through a read-modify-write.
	gm, pub := []byte(`{}`), []byte(`{}`)
	setGM, setPub := w.GM != nil, w.Public != nil
	if setGM {
		gm = w.GM
	}
	if setPub {
		pub = w.Public
	}
	var by any
	if w.UpdatedBy != "" {
		by = w.UpdatedBy
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO entity_system_state
		     (entity_id, campaign_id, system_id, state_key, gm_data, public_data, updated_by, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, NOW())
		 ON DUPLICATE KEY UPDATE
		     gm_data     = IF(?, VALUES(gm_data), gm_data),
		     public_data = IF(?, VALUES(public_data), public_data),
		     updated_by  = VALUES(updated_by),
		     updated_at  = NOW()`,
		w.EntityID, w.CampaignID, w.SystemID, w.Key, string(gm), string(pub), by,
		setGM, setPub)
	if err != nil {
		return fmt.Errorf("upsert system state: %w", err)
	}
	return nil
}

func (r *sqlRepository) ListByKey(ctx context.Context, campaignID, systemID, key string, limit int) ([]ListItem, error) {
	return r.listByKey(ctx, campaignID, systemID, key, "", limit)
}

func (r *sqlRepository) ListByKeyForPage(ctx context.Context, campaignID, systemID, key, name string, limit int) ([]ListItem, error) {
	return r.listByKey(ctx, campaignID, systemID, key, name, limit)
}

// listByKey is both listings; name "" lists every page. The name compares
// under the column's collation, as the page's name reads everywhere else.
func (r *sqlRepository) listByKey(ctx context.Context, campaignID, systemID, key, name string, limit int) ([]ListItem, error) {
	// Both tables are filtered on campaign_id so a row whose entity moved or
	// was mis-stored can never surface under another campaign. deleted_at is
	// the entities plugin's live-only rule; with it this matches what an
	// Owner-level viewer (the only audience of this listing) can see.
	q := `SELECT s.entity_id, e.name, s.gm_data, s.public_data, s.updated_at
		   FROM entity_system_state s
		   JOIN entities e ON e.id = s.entity_id
		  WHERE s.campaign_id = ? AND e.campaign_id = ?
		    AND s.system_id = ? AND s.state_key = ?
		    AND e.deleted_at IS NULL`
	args := []any{campaignID, campaignID, systemID, key}
	if name != "" {
		q += ` AND e.name = ?`
		args = append(args, name)
	}
	q += ` ORDER BY e.name, s.entity_id LIMIT ?`
	args = append(args, limit)
	rows, err := r.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list system state: %w", err)
	}
	defer rows.Close()
	var out []ListItem
	for rows.Next() {
		var it ListItem
		var gm, pub []byte
		if err := rows.Scan(&it.EntityID, &it.EntityName, &gm, &pub, &it.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan system state: %w", err)
		}
		it.GM, it.Public = gm, pub
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list system state: %w", err)
	}
	return out, nil
}

func (r *sqlRepository) GetCampaign(ctx context.Context, campaignID, systemID, key string) (*State, error) {
	var gm, pub []byte
	var updated time.Time
	err := r.db.QueryRowContext(ctx,
		`SELECT gm_data, public_data, updated_at
		   FROM campaign_system_state
		  WHERE campaign_id = ? AND system_id = ? AND state_key = ?`,
		campaignID, systemID, key).Scan(&gm, &pub, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get campaign system state: %w", err)
	}
	return &State{GM: gm, Public: pub, UpdatedAt: &updated}, nil
}

func (r *sqlRepository) UpsertCampaign(ctx context.Context, w Write) error {
	// The same one-statement keep-or-replace as Upsert, so the two halves of
	// a campaign document are as independent as a page's.
	gm, pub := []byte(`{}`), []byte(`{}`)
	setGM, setPub := w.GM != nil, w.Public != nil
	if setGM {
		gm = w.GM
	}
	if setPub {
		pub = w.Public
	}
	var by any
	if w.UpdatedBy != "" {
		by = w.UpdatedBy
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO campaign_system_state
		     (campaign_id, system_id, state_key, gm_data, public_data, updated_by, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, NOW())
		 ON DUPLICATE KEY UPDATE
		     gm_data     = IF(?, VALUES(gm_data), gm_data),
		     public_data = IF(?, VALUES(public_data), public_data),
		     updated_by  = VALUES(updated_by),
		     updated_at  = NOW()`,
		w.CampaignID, w.SystemID, w.Key, string(gm), string(pub), by,
		setGM, setPub)
	if err != nil {
		return fmt.Errorf("upsert campaign system state: %w", err)
	}
	return nil
}

func (r *sqlRepository) Change(ctx context.Context, w Write, fn ChangeFunc) error {
	table, where := "entity_system_state", "campaign_id = ? AND system_id = ? AND state_key = ? AND entity_id = ?"
	args := []any{w.CampaignID, w.SystemID, w.Key, w.EntityID}
	insert := `INSERT INTO entity_system_state (campaign_id, system_id, state_key, entity_id, gm_data, public_data, updated_at)
		 VALUES (?, ?, ?, ?, '{}', '{}', NOW()) ON DUPLICATE KEY UPDATE state_key = VALUES(state_key)`
	if w.EntityID == "" {
		table, where, args = "campaign_system_state", "campaign_id = ? AND system_id = ? AND state_key = ?", args[:3]
		insert = `INSERT INTO campaign_system_state (campaign_id, system_id, state_key, gm_data, public_data, updated_at)
		 VALUES (?, ?, ?, '{}', '{}', NOW()) ON DUPLICATE KEY UPDATE state_key = VALUES(state_key)`
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("change system state: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	// The row has to exist to be locked: two first changes at once would
	// otherwise both read nothing. ON DUPLICATE KEY takes the row's write lock
	// at once; INSERT IGNORE takes a shared one, and two of those deadlock.
	if _, err := tx.ExecContext(ctx, insert, args...); err != nil {
		return fmt.Errorf("change system state: %w", err)
	}
	var gm, pub []byte
	var updated time.Time
	if err := tx.QueryRowContext(ctx, "SELECT gm_data, public_data, updated_at FROM "+table+" WHERE "+where+" FOR UPDATE", args...).
		Scan(&gm, &pub, &updated); err != nil {
		return fmt.Errorf("change system state: %w", err)
	}
	nextGM, nextPub, err := fn(State{GM: gm, Public: pub, UpdatedAt: &updated})
	if err != nil {
		return err
	}
	if nextGM == nil {
		nextGM = gm
	}
	if nextPub == nil {
		nextPub = pub
	}
	var by any
	if w.UpdatedBy != "" {
		by = w.UpdatedBy
	}
	if _, err := tx.ExecContext(ctx, "UPDATE "+table+" SET gm_data = ?, public_data = ?, updated_by = ?, updated_at = NOW() WHERE "+where,
		append([]any{string(nextGM), string(nextPub), by}, args...)...); err != nil {
		return fmt.Errorf("change system state: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("change system state: %w", err)
	}
	return nil
}
