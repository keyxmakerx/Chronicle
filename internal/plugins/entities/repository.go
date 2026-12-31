package entities

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/database"
	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// --- EntityType Repository ---

// EntityTypeRepository defines the data access contract for entity type operations.
type EntityTypeRepository interface {
	Create(ctx context.Context, et *EntityType) error
	FindByID(ctx context.Context, id int) (*EntityType, error)
	FindBySlug(ctx context.Context, campaignID, slug string) (*EntityType, error)
	ListByCampaign(ctx context.Context, campaignID string) ([]EntityType, error)
	ListAll(ctx context.Context) ([]EntityType, error)
	ListChildTypes(ctx context.Context, parentID int) ([]EntityType, error)
	ListByPresetCategory(ctx context.Context, campaignID, category string) ([]EntityType, error)
	Update(ctx context.Context, et *EntityType) error
	Delete(ctx context.Context, id int) error
	// MoveEntitiesAndDeleteType reassigns every entity of fromTypeID to toTypeID
	// within one campaign, with the type's sidebar folders and saved filters,
	// then deletes the now-empty fromType — in a single transaction. The
	// DELETE is guarded by NOT EXISTS over entities so a non-empty source is
	// never dropped (defense in depth; the UPDATE just emptied it). Returns the number of entities moved. The service picks the
	// exact (from, to) pair, so this carries no preset-string matching.
	MoveEntitiesAndDeleteType(ctx context.Context, campaignID string, fromTypeID, toTypeID int) (int64, error)
	UpdateLayout(ctx context.Context, id int, layoutJSON string) error
	// UpdateFieldsSchema updates only the fields JSON column (field-metadata
	// reconciler), never layout_json.
	UpdateFieldsSchema(ctx context.Context, id int, fieldsJSON string) error
	UpdateColor(ctx context.Context, id int, color string) error
	// AdoptPresetCategory gives toID the system preset category and, when
	// retireID is non-nil, takes the category off that type and disables it,
	// in one transaction so a crash never leaves two types both claiming the
	// system's sheet. Nothing is deleted.
	AdoptPresetCategory(ctx context.Context, toID int, category string, retireID *int) error
	// MovePagesAndAdoptPresetCategory moves every page of fromID (Trash
	// included) onto toID, then does what AdoptPresetCategory does with fromID
	// retired, all in one transaction. Returns the number of pages moved.
	MovePagesAndAdoptPresetCategory(ctx context.Context, campaignID string, fromID, toID int, category string) (int64, error)
	UpdateDashboard(ctx context.Context, id int, description *string, pinnedIDs []string) error
	UpdateDashboardLayout(ctx context.Context, id int, layoutJSON *string) error
	SlugExists(ctx context.Context, campaignID, slug string) (bool, error)
	MaxSortOrder(ctx context.Context, campaignID string) (int, error)
	// ResequenceChildTypes renumbers entity_types.sort_order = position (0..N-1)
	// for the given ordered type IDs in one transaction, scoped to the campaign.
	// This is the DB-sibling-row dense re-sequence (an entity_types analog of
	// ResequenceSiblings) that makes sub-category type order editable and
	// tie-safe — the ordering surfaced in the parent's +New variant picker and
	// aggregated listing, which both read ORDER BY sort_order, name.
	ResequenceChildTypes(ctx context.Context, campaignID string, orderedIDs []int) error
	// UpdatePlacement writes a type's position, default flag and on/off state,
	// which no edit form changes; a campaign import restores them.
	UpdatePlacement(ctx context.Context, id, sortOrder int, isDefault, enabled bool) error
	SeedDefaults(ctx context.Context, campaignID string) error
	SeedFromTypes(ctx context.Context, campaignID string, types []EntityType) error
}

// entityTypeRepository implements EntityTypeRepository with MariaDB queries.
type entityTypeRepository struct {
	db *sql.DB
}

// NewEntityTypeRepository creates a new entity type repository.
func NewEntityTypeRepository(db *sql.DB) EntityTypeRepository {
	return &entityTypeRepository{db: db}
}

// entityTypeColumns is the canonical SELECT column list for entity_types,
// in the exact order scanEntityType reads them. Centralizing the list and
// the scan in one place avoids column/scan-argument drift, which panics at
// runtime (the scan binds by position and still compiles). Every entity-type
// read MUST go through this pair; bare column names so it composes into any
// FROM entity_types query without an alias.
const entityTypeColumns = `id, campaign_id, slug, name, name_plural, icon, color,
	preset_category, parent_type_id, claimable, new_pages_hidden, description, pinned_entity_ids, dashboard_layout,
	fields, layout_json, sort_order, is_default, enabled`

// rowScanner is satisfied by both *sql.Row and *sql.Rows, so scanEntityType
// can back single-row reads (QueryRow) and row-iteration reads (Query) alike.
type rowScanner interface {
	Scan(dest ...any) error
}

// scanEntityType scans one entity_types row — column order = entityTypeColumns —
// into an EntityType, decoding the JSON fields/layout/pinned-IDs blobs. The raw
// Scan error is returned untouched so single-row callers can map sql.ErrNoRows
// onto a not-found apperror.
func scanEntityType(s rowScanner) (*EntityType, error) {
	et := &EntityType{}
	var fieldsRaw, layoutRaw, pinnedRaw []byte
	if err := s.Scan(
		&et.ID, &et.CampaignID, &et.Slug, &et.Name, &et.NamePlural,
		&et.Icon, &et.Color, &et.PresetCategory, &et.ParentTypeID, &et.Claimable, &et.NewPagesHiddenSetting,
		&et.Description, &pinnedRaw, &et.DashboardLayout,
		&fieldsRaw, &layoutRaw, &et.SortOrder,
		&et.IsDefault, &et.Enabled,
	); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(fieldsRaw, &et.Fields); err != nil {
		return nil, fmt.Errorf("unmarshaling entity type fields: %w", err)
	}
	et.Layout = ParseLayoutJSON(layoutRaw)
	if len(pinnedRaw) > 0 {
		if err := json.Unmarshal(pinnedRaw, &et.PinnedEntityIDs); err != nil {
			return nil, fmt.Errorf("unmarshaling pinned entity IDs: %w", err)
		}
	}
	return et, nil
}

// Create inserts a new entity type row.
func (r *entityTypeRepository) Create(ctx context.Context, et *EntityType) error {
	fieldsJSON, err := json.Marshal(et.Fields)
	if err != nil {
		return fmt.Errorf("marshaling fields: %w", err)
	}
	layoutJSON, err := json.Marshal(et.Layout)
	if err != nil {
		return fmt.Errorf("marshaling layout: %w", err)
	}

	query := `INSERT INTO entity_types (campaign_id, slug, name, name_plural, icon, color, preset_category, parent_type_id, claimable, new_pages_hidden, fields, layout_json, sort_order, is_default, enabled)
	          VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

	result, err := r.db.ExecContext(ctx, query,
		et.CampaignID, et.Slug, et.Name, et.NamePlural,
		et.Icon, et.Color, et.PresetCategory, et.ParentTypeID, et.Claimable, et.NewPagesHiddenSetting, fieldsJSON, layoutJSON, et.SortOrder,
		et.IsDefault, et.Enabled,
	)
	if err != nil {
		return fmt.Errorf("inserting entity type: %w", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return fmt.Errorf("getting entity type id: %w", err)
	}
	et.ID = int(id)
	return nil
}

// FindByID retrieves an entity type by its auto-increment ID.
//
// ParentTypeName (the Category › Sub-category lineage line in the entity
// editor) is resolved in a second, cheap PK lookup only when the type
// actually has a parent. That keeps this read on the single shared
// scanEntityType path with every other entity-type read instead of a bespoke
// JOIN+scan that would reintroduce column/scan drift. Top-level types get a
// nil name, and a parent deleted between the two reads degrades to nil.
func (r *entityTypeRepository) FindByID(ctx context.Context, id int) (*EntityType, error) {
	query := `SELECT ` + entityTypeColumns + ` FROM entity_types WHERE id = ?`

	et, err := scanEntityType(r.db.QueryRowContext(ctx, query, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperror.NewNotFound("entity type not found")
	}
	if err != nil {
		return nil, fmt.Errorf("querying entity type by id: %w", err)
	}

	if et.ParentTypeID != nil {
		var parentName string
		switch err := r.db.QueryRowContext(ctx,
			`SELECT name FROM entity_types WHERE id = ?`, *et.ParentTypeID,
		).Scan(&parentName); {
		case err == nil:
			et.ParentTypeName = &parentName
		case errors.Is(err, sql.ErrNoRows):
			// Parent vanished (race / dangling FK after SET NULL window) — leave nil.
		default:
			return nil, fmt.Errorf("querying parent entity type name: %w", err)
		}
	}
	return et, nil
}

// FindBySlug retrieves an entity type by campaign ID and slug.
func (r *entityTypeRepository) FindBySlug(ctx context.Context, campaignID, slug string) (*EntityType, error) {
	query := `SELECT ` + entityTypeColumns + ` FROM entity_types WHERE campaign_id = ? AND slug = ?`

	et, err := scanEntityType(r.db.QueryRowContext(ctx, query, campaignID, slug))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperror.NewNotFound("entity type not found")
	}
	if err != nil {
		return nil, fmt.Errorf("querying entity type by slug: %w", err)
	}
	return et, nil
}

// ListByCampaign returns all entity types for a campaign, ordered by sort_order.
func (r *entityTypeRepository) ListByCampaign(ctx context.Context, campaignID string) ([]EntityType, error) {
	query := `SELECT ` + entityTypeColumns + ` FROM entity_types WHERE campaign_id = ? ORDER BY sort_order, name`

	rows, err := r.db.QueryContext(ctx, query, campaignID)
	if err != nil {
		return nil, fmt.Errorf("listing entity types: %w", err)
	}
	defer rows.Close()

	var types []EntityType
	for rows.Next() {
		et, err := scanEntityType(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning entity type row: %w", err)
		}
		types = append(types, *et)
	}
	return types, rows.Err()
}

// ListChildTypes returns all entity types that reference the given parent via
// parent_type_id. Sub-category entity_types are template variants of their
// parent; this lookup drives both the parent's aggregated entity listing and
// the +New picker that offers them as layout variants.
func (r *entityTypeRepository) ListChildTypes(ctx context.Context, parentID int) ([]EntityType, error) {
	query := `SELECT ` + entityTypeColumns + ` FROM entity_types WHERE parent_type_id = ? ORDER BY sort_order, name`

	rows, err := r.db.QueryContext(ctx, query, parentID)
	if err != nil {
		return nil, fmt.Errorf("listing child entity types: %w", err)
	}
	defer rows.Close()

	var types []EntityType
	for rows.Next() {
		et, err := scanEntityType(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning child entity type row: %w", err)
		}
		types = append(types, *et)
	}
	return types, rows.Err()
}

// ListByPresetCategory returns entity types in a campaign that were created
// from a system preset with the given category (e.g., "item", "character").
func (r *entityTypeRepository) ListByPresetCategory(ctx context.Context, campaignID, category string) ([]EntityType, error) {
	query := `SELECT ` + entityTypeColumns + ` FROM entity_types WHERE campaign_id = ? AND preset_category = ? ORDER BY sort_order, name`

	rows, err := r.db.QueryContext(ctx, query, campaignID, category)
	if err != nil {
		return nil, fmt.Errorf("listing entity types by preset category: %w", err)
	}
	defer rows.Close()

	var types []EntityType
	for rows.Next() {
		et, err := scanEntityType(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning entity type row: %w", err)
		}
		types = append(types, *et)
	}
	return types, rows.Err()
}

// changedOrExists turns an UPDATE that touched no row into "entity type not
// found" only when the type is really missing. entity_types has no
// updated_at, and without clientFoundRows MariaDB counts changed rows, so
// saving a type exactly as stored reports zero rows.
func (r *entityTypeRepository) changedOrExists(ctx context.Context, result sql.Result, id int) error {
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("checking rows affected: %w", err)
	}
	if rows > 0 {
		return nil
	}
	var exists bool
	if err := r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM entity_types WHERE id = ?)`, id).Scan(&exists); err != nil {
		return fmt.Errorf("checking entity type exists: %w", err)
	}
	if !exists {
		return apperror.NewNotFound("entity type not found")
	}
	return nil
}

// UpdateLayout updates only the layout_json for an entity type. Used by the
// layout builder widget to persist layout changes.
func (r *entityTypeRepository) UpdateLayout(ctx context.Context, id int, layoutJSON string) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE entity_types SET layout_json = ? WHERE id = ?`,
		layoutJSON, id,
	)
	if err != nil {
		return fmt.Errorf("updating entity type layout: %w", err)
	}
	return r.changedOrExists(ctx, result, id)
}

// UpdateFieldsSchema updates ONLY the fields JSON column for an entity type.
// Used by the field-metadata reconciler (gm_only sync) so it never rewrites
// layout_json — keeping it from ever racing the layout backfill reconcilers,
// which touch a different column.
func (r *entityTypeRepository) UpdateFieldsSchema(ctx context.Context, id int, fieldsJSON string) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE entity_types SET fields = ? WHERE id = ?`,
		fieldsJSON, id,
	)
	if err != nil {
		return fmt.Errorf("updating entity type fields: %w", err)
	}
	return r.changedOrExists(ctx, result, id)
}

// ListAll returns every entity_types row across every campaign.
// Used by startup heal goroutines that need to walk the full table —
// per-campaign helpers don't fit when there's no caller campaign.
// Heavy on a large server; only call from background tasks.
func (r *entityTypeRepository) ListAll(ctx context.Context) ([]EntityType, error) {
	query := `SELECT ` + entityTypeColumns + ` FROM entity_types ORDER BY campaign_id, sort_order, name`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("listing all entity types: %w", err)
	}
	defer rows.Close()

	var types []EntityType
	for rows.Next() {
		et, err := scanEntityType(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning entity type row: %w", err)
		}
		types = append(types, *et)
	}
	return types, rows.Err()
}

// HealDoubledPluralS rewrites name_plural for any entity_types row
// whose plural was produced by the legacy auto-pluralize default on a
// name already ending in 's' — e.g., name="Maps" + naive +s →
// name_plural="Mapss". The healed value is just `name`.
//
// Surgical: only matches rows where name_plural is literally name + 's'
// AND the lowered name ends in 's'. Won't touch legitimate plurals
// like "Bus" → "Buses" (different shape) or operator-edited values
// like "Maps" → "Atlases" (also different shape).
//
// Runs once at startup as a best-effort cleanup; the upsert into
// entity_types is idempotent.
func (r *entityTypeRepository) HealDoubledPluralS(ctx context.Context) (int, error) {
	res, err := r.db.ExecContext(ctx,
		`UPDATE entity_types
		 SET name_plural = name
		 WHERE name_plural = CONCAT(name, 's')
		   AND RIGHT(LOWER(name), 1) = 's'`,
	)
	if err != nil {
		return 0, fmt.Errorf("heal doubled plural-s: %w", err)
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// UpdateColor updates only the color for an entity type. Used by the
// entity type settings widget to change the display color.
func (r *entityTypeRepository) UpdateColor(ctx context.Context, id int, color string) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE entity_types SET color = ? WHERE id = ?`,
		color, id,
	)
	if err != nil {
		return fmt.Errorf("updating entity type color: %w", err)
	}
	return r.changedOrExists(ctx, result, id)
}

// AdoptPresetCategory moves a system preset category onto toID and optionally
// retires the type that held it. The WHERE guards make a replay a no-op rather
// than overwriting a category someone set in between.
func (r *entityTypeRepository) AdoptPresetCategory(ctx context.Context, toID int, category string, retireID *int) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning adopt-preset tx: %w", err)
	}
	defer tx.Rollback()

	if err := adoptPresetCategoryTx(ctx, tx, toID, category, retireID); err != nil {
		return err
	}
	return tx.Commit()
}

// MovePagesAndAdoptPresetCategory moves fromID's pages onto toID and hands
// toID the preset category, so the pages never sit on a type without the
// system's sheet. Slugs stay unique per campaign and claims follow the page id.
// fromID keeps its own layout, dashboard, prompts and any plugin rows (quest
// boards), so re-enabling it brings them back.
func (r *entityTypeRepository) MovePagesAndAdoptPresetCategory(ctx context.Context, campaignID string, fromID, toID int, category string) (int64, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("beginning move-pages tx: %w", err)
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(ctx,
		`UPDATE entities SET entity_type_id = ? WHERE entity_type_id = ? AND campaign_id = ?`,
		toID, fromID, campaignID)
	if err != nil {
		return 0, fmt.Errorf("moving pages from entity type %d: %w", fromID, err)
	}
	moved, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("checking moved pages: %w", err)
	}
	// Sidebar folders and saved filters follow the pages: a page left under a
	// folder of the disabled type would drop out of the Characters tree.
	for _, table := range []string{"sidebar_nodes", "saved_filters"} {
		if _, err := tx.ExecContext(ctx,
			`UPDATE `+table+` SET entity_type_id = ? WHERE entity_type_id = ? AND campaign_id = ?`,
			toID, fromID, campaignID); err != nil {
			return 0, fmt.Errorf("moving %s from entity type %d: %w", table, fromID, err)
		}
	}
	if err := adoptPresetCategoryTx(ctx, tx, toID, category, &fromID); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("committing move-pages tx: %w", err)
	}
	return moved, nil
}

// adoptPresetCategoryTx also marks the retired type not claimable, so a slug
// like "drawsteel-character" no longer makes it count as the players' category.
func adoptPresetCategoryTx(ctx context.Context, tx *sql.Tx, toID int, category string, retireID *int) error {
	if retireID != nil {
		if _, err := tx.ExecContext(ctx,
			`UPDATE entity_types SET preset_category = NULL, enabled = 0, claimable = 0 WHERE id = ? AND preset_category = ?`,
			*retireID, category,
		); err != nil {
			return fmt.Errorf("retiring entity type %d: %w", *retireID, err)
		}
	}
	res, err := tx.ExecContext(ctx,
		`UPDATE entity_types SET preset_category = ? WHERE id = ? AND (preset_category IS NULL OR preset_category = '')`,
		category, toID,
	)
	if err != nil {
		return fmt.Errorf("setting preset category on entity type %d: %w", toID, err)
	}
	// If toID gained a category in between, keep the retired type as it was
	// rather than leave the sheet with no home.
	if n, err := res.RowsAffected(); err != nil {
		return fmt.Errorf("checking preset category update on entity type %d: %w", toID, err)
	} else if n == 0 && retireID != nil {
		return fmt.Errorf("entity type %d already has a preset category", toID)
	}
	return nil
}

// UpdateDashboard updates the category dashboard fields (description and pinned
// entity IDs) for an entity type.
func (r *entityTypeRepository) UpdateDashboard(ctx context.Context, id int, description *string, pinnedIDs []string) error {
	pinnedJSON, err := json.Marshal(pinnedIDs)
	if err != nil {
		return fmt.Errorf("marshaling pinned IDs: %w", err)
	}

	result, err := r.db.ExecContext(ctx,
		`UPDATE entity_types SET description = ?, pinned_entity_ids = ? WHERE id = ?`,
		description, pinnedJSON, id,
	)
	if err != nil {
		return fmt.Errorf("updating entity type dashboard: %w", err)
	}
	return r.changedOrExists(ctx, result, id)
}

// UpdateDashboardLayout updates the dashboard_layout JSON for an entity type.
// Pass nil to reset to the default layout.
func (r *entityTypeRepository) UpdateDashboardLayout(ctx context.Context, id int, layoutJSON *string) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE entity_types SET dashboard_layout = ? WHERE id = ?`,
		layoutJSON, id,
	)
	if err != nil {
		return fmt.Errorf("updating entity type dashboard layout: %w", err)
	}
	return r.changedOrExists(ctx, result, id)
}

// Update modifies an existing entity type's name, slug, icon, color, and fields.
func (r *entityTypeRepository) Update(ctx context.Context, et *EntityType) error {
	fieldsJSON, err := json.Marshal(et.Fields)
	if err != nil {
		return fmt.Errorf("marshaling fields: %w", err)
	}

	query := `UPDATE entity_types SET name = ?, name_plural = ?, slug = ?, icon = ?, color = ?, fields = ?,
	          parent_type_id = ?, claimable = ?, new_pages_hidden = ? WHERE id = ?`

	result, err := r.db.ExecContext(ctx, query,
		et.Name, et.NamePlural, et.Slug, et.Icon, et.Color, fieldsJSON, et.ParentTypeID, et.Claimable, et.NewPagesHiddenSetting, et.ID,
	)
	if err != nil {
		return fmt.Errorf("updating entity type: %w", err)
	}

	return r.changedOrExists(ctx, result, et.ID)
}

// Delete removes an entity type by ID.
func (r *entityTypeRepository) Delete(ctx context.Context, id int) error {
	result, err := r.db.ExecContext(ctx, `DELETE FROM entity_types WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("deleting entity type: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("checking rows affected: %w", err)
	}
	if rows == 0 {
		return apperror.NewNotFound("entity type not found")
	}
	return nil
}

// MoveEntitiesAndDeleteType reassigns every entity of fromTypeID to toTypeID in
// one campaign, then deletes the emptied fromType, atomically. Claims follow the
// entities (they reference entities(id), not the type). uq_entities_campaign_slug
// cannot trip — only entity_type_id changes. The DELETE's subquery selects FROM
// entities (not entity_types), so there is no MariaDB ER_UPDATE_TABLE_USED (1093)
// self-reference issue that the old whole-table migration had to work around.
func (r *entityTypeRepository) MoveEntitiesAndDeleteType(ctx context.Context, campaignID string, fromTypeID, toTypeID int) (int64, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// updated_at moves so sync's change feed carries the pages' new category.
	res, err := tx.ExecContext(ctx,
		`UPDATE entities SET entity_type_id = ?, updated_at = NOW() WHERE entity_type_id = ? AND campaign_id = ?`,
		toTypeID, fromTypeID, campaignID)
	if err != nil {
		return 0, fmt.Errorf("reassigning entities: %w", err)
	}
	moved, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("checking rows affected: %w", err)
	}
	// Folders and saved filters follow the pages: left behind, the delete
	// would cascade the folders away, dropping the pages out of them, and
	// leave the filters pointing at a category that no longer exists.
	for _, table := range []string{"sidebar_nodes", "saved_filters"} {
		if _, err := tx.ExecContext(ctx,
			`UPDATE `+table+` SET entity_type_id = ? WHERE entity_type_id = ? AND campaign_id = ?`,
			toTypeID, fromTypeID, campaignID); err != nil {
			return 0, fmt.Errorf("moving %s from entity type %d: %w", table, fromTypeID, err)
		}
	}

	// Delete the now-empty source type. NOT EXISTS is belt-and-suspenders: the
	// UPDATE above emptied it, but the guard means a still-populated type (e.g. a
	// concurrent insert) is never dropped.
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM entity_types
		   WHERE id = ? AND campaign_id = ?
		     AND NOT EXISTS (SELECT 1 FROM entities e WHERE e.entity_type_id = entity_types.id)`,
		fromTypeID, campaignID); err != nil {
		return 0, fmt.Errorf("deleting emptied type: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit move-and-delete: %w", err)
	}
	return moved, nil
}

// SlugExists returns true if an entity type with the given slug exists in the campaign.
func (r *entityTypeRepository) SlugExists(ctx context.Context, campaignID, slug string) (bool, error) {
	var exists bool
	err := database.Q(ctx, r.db).QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM entity_types WHERE campaign_id = ? AND slug = ?)`,
		campaignID, slug,
	).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("checking entity type slug existence: %w", err)
	}
	return exists, nil
}

// UpdatePlacement writes sort_order, is_default and enabled for one type.
func (r *entityTypeRepository) UpdatePlacement(ctx context.Context, id, sortOrder int, isDefault, enabled bool) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE entity_types SET sort_order = ?, is_default = ?, enabled = ? WHERE id = ?`,
		sortOrder, isDefault, enabled, id,
	)
	if err != nil {
		return fmt.Errorf("updating entity type placement: %w", err)
	}
	return r.changedOrExists(ctx, result, id)
}

// MaxSortOrder returns the highest sort_order value for entity types in a campaign.
// Returns 0 if the campaign has no entity types.
func (r *entityTypeRepository) MaxSortOrder(ctx context.Context, campaignID string) (int, error) {
	var maxOrder sql.NullInt64
	err := r.db.QueryRowContext(ctx,
		`SELECT MAX(sort_order) FROM entity_types WHERE campaign_id = ?`,
		campaignID,
	).Scan(&maxOrder)
	if err != nil {
		return 0, fmt.Errorf("querying max sort order: %w", err)
	}
	if !maxOrder.Valid {
		return 0, nil
	}
	return int(maxOrder.Int64), nil
}

// ResequenceChildTypes writes sort_order = position for each entity_type id
// (0..N-1) in a single transaction, scoped to the campaign — the dense
// re-sequence for sub-category types, mirroring ResequenceSiblings for entity
// rows. Either the whole ordered set is renumbered or none is, so a partial
// failure can't leave sub-types with colliding sort_orders that the
// (sort_order, name) tiebreak would silently revert.
func (r *entityTypeRepository) ResequenceChildTypes(ctx context.Context, campaignID string, orderedIDs []int) error {
	if len(orderedIDs) == 0 {
		return nil
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin child-type resequence tx: %w", err)
	}
	// Rollback is a no-op once Commit succeeds; safe to always defer.
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.PrepareContext(ctx, `UPDATE entity_types SET sort_order = ? WHERE id = ? AND campaign_id = ?`)
	if err != nil {
		return fmt.Errorf("preparing child-type resequence update: %w", err)
	}
	defer func() { _ = stmt.Close() }()

	for position, id := range orderedIDs {
		if _, err := stmt.ExecContext(ctx, position, id, campaignID); err != nil {
			return fmt.Errorf("resequencing entity type %d: %w", id, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing child-type resequence: %w", err)
	}
	return nil
}

// defaultEntityTypes defines the entity types seeded when a campaign is created.
var defaultEntityTypes = withAdventures([]EntityType{
	{Slug: "character", Name: "Character", NamePlural: "Characters", Icon: "fa-user", Color: "#3b82f6", SortOrder: 1, IsDefault: true, Enabled: true,
		Fields: []FieldDefinition{
			{Key: "title", Label: "Title", Type: "text", Section: "Basics"},
			{Key: "age", Label: "Age", Type: "text", Section: "Basics"},
			{Key: "gender", Label: "Gender", Type: "text", Section: "Basics"},
			{Key: "race", Label: "Race", Type: "text", Section: "Basics"},
			{Key: "class", Label: "Class", Type: "text", Section: "Basics"},
			stanceFieldDef,
			stanceTruthFieldDef,
		}},
	{Slug: "location", Name: "Location", NamePlural: "Locations", Icon: "fa-map-pin", Color: "#ef4444", SortOrder: 2, IsDefault: true, Enabled: true,
		Fields: []FieldDefinition{
			{Key: "type", Label: "Type", Type: "text", Section: "Basics"},
			{Key: "population", Label: "Population", Type: "text", Section: "Basics"},
			{Key: "region", Label: "Region", Type: "text", Section: "Basics"},
			climateFieldDef,
		}},
	{Slug: "organization", Name: "Organization", NamePlural: "Organizations", Icon: "fa-building", Color: "#f59e0b", SortOrder: 3, IsDefault: true, Enabled: true,
		Fields: []FieldDefinition{
			{Key: "type", Label: "Type", Type: "text", Section: "Basics"},
			{Key: "leader", Label: "Leader", Type: "text", Section: "Basics"},
			{Key: "headquarters", Label: "Headquarters", Type: "text", Section: "Basics"},
		}},
	{Slug: "item", Name: "Item", NamePlural: "Items", Icon: "fa-box", Color: "#8b5cf6", SortOrder: 4, IsDefault: true, Enabled: true,
		Fields: []FieldDefinition{
			{Key: "type", Label: "Type", Type: "text", Section: "Basics"},
			{Key: "rarity", Label: "Rarity", Type: "text", Section: "Basics"},
			{Key: "weight", Label: "Weight", Type: "text", Section: "Basics"},
		}},
	{Slug: "note", Name: "Note", NamePlural: "Notes", Icon: "fa-sticky-note", Color: "#10b981", SortOrder: 5, IsDefault: true, Enabled: true,
		Fields: []FieldDefinition{}},
	{Slug: "event", Name: "Event", NamePlural: "Events", Icon: "fa-calendar", Color: "#ec4899", SortOrder: 6, IsDefault: true, Enabled: true,
		Fields: []FieldDefinition{
			{Key: "date", Label: "Date", Type: "text", Section: "Basics"},
			{Key: "location", Label: "Location", Type: "text", Section: "Basics"},
		}},
	{Slug: "shop", Name: "Shop", NamePlural: "Shops", Icon: "fa-store", Color: "#f97316", SortOrder: 7, IsDefault: true, Enabled: true,
		Fields: []FieldDefinition{
			{Key: "shop_type", Label: "Shop Type", Type: "select", Section: "Basics",
				Options: []string{"General Store", "Blacksmith", "Apothecary", "Magic Shop", "Tavern", "Armorer", "Jeweler", "Tailor", "Stable", "Other"}},
			{Key: "shop_keeper", Label: "Shopkeeper", Type: "text", Section: "Basics"},
			{Key: "currency", Label: "Currency", Type: "text", Section: "Basics"},
			{Key: "price_modifier", Label: "Price Modifier (%)", Type: "number", Section: "Basics"},
		}},
})

// SeedFromTypes inserts a specific set of entity types for a campaign.
// Used by genre presets to seed genre-specific types instead of defaults.
func (r *entityTypeRepository) SeedFromTypes(ctx context.Context, campaignID string, types []EntityType) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning seed tx: %w", err)
	}
	defer tx.Rollback()

	query := `INSERT INTO entity_types (campaign_id, slug, name, name_plural, icon, color, preset_category, fields, layout_json, sort_order, is_default, enabled)
	          VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

	for _, et := range types {
		fieldsJSON, err := json.Marshal(et.Fields)
		if err != nil {
			return fmt.Errorf("marshaling fields for %s: %w", et.Slug, err)
		}
		layout := et.Layout
		if len(layout.Rows) == 0 {
			layout = NewCategoryLayout()
		}
		layoutJSON, err := json.Marshal(withCreaturePanels(et, layout))
		if err != nil {
			return fmt.Errorf("marshaling layout for %s: %w", et.Slug, err)
		}

		_, err = tx.ExecContext(ctx, query,
			campaignID, et.Slug, et.Name, et.NamePlural,
			et.Icon, et.Color, et.PresetCategory, fieldsJSON, layoutJSON, et.SortOrder,
			et.IsDefault, et.Enabled,
		)
		if err != nil {
			return fmt.Errorf("seeding entity type %s: %w", et.Slug, err)
		}
	}

	return tx.Commit()
}

// SeedDefaults inserts the default entity types for a newly created campaign.
// Uses a transaction to ensure all-or-nothing insertion.
func (r *entityTypeRepository) SeedDefaults(ctx context.Context, campaignID string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning seed tx: %w", err)
	}
	defer tx.Rollback()

	query := `INSERT INTO entity_types (campaign_id, slug, name, name_plural, icon, color, preset_category, fields, layout_json, sort_order, is_default, enabled)
	          VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

	for _, et := range defaultEntityTypes {
		fieldsJSON, err := json.Marshal(et.Fields)
		if err != nil {
			return fmt.Errorf("marshaling default fields for %s: %w", et.Slug, err)
		}
		layoutJSON, err := json.Marshal(withCreaturePanels(et, et.Layout))
		if err != nil {
			return fmt.Errorf("marshaling default layout for %s: %w", et.Slug, err)
		}

		_, err = tx.ExecContext(ctx, query,
			campaignID, et.Slug, et.Name, et.NamePlural,
			et.Icon, et.Color, et.PresetCategory, fieldsJSON, layoutJSON, et.SortOrder,
			et.IsDefault, et.Enabled,
		)
		if err != nil {
			return fmt.Errorf("seeding entity type %s: %w", et.Slug, err)
		}
	}

	return tx.Commit()
}

// --- Entity Repository ---

// EntityRepository defines the data access contract for entity operations.
type EntityRepository interface {
	Create(ctx context.Context, entity *Entity) error
	FindByID(ctx context.Context, id string) (*Entity, error)
	FindBySlug(ctx context.Context, campaignID, slug string) (*Entity, error)
	Update(ctx context.Context, entity *Entity) error
	UpdateEntry(ctx context.Context, id, entryJSON, entryHTML, searchText string) error
	UpdatePlayerNotes(ctx context.Context, id, notesJSON, notesHTML string) error
	UpdateFields(ctx context.Context, id string, fieldsData map[string]any, searchText string) error
	MergeFieldsData(ctx context.Context, id string, merge FieldsMergeFunc) (before, after map[string]any, err error)
	UpdateFieldOverrides(ctx context.Context, id string, overrides *FieldOverrides) error
	UpdateImage(ctx context.Context, id, imagePath string) error
	UpdateCoverImage(ctx context.Context, id, coverImagePath string) error
	Delete(ctx context.Context, id string) error
	SlugExists(ctx context.Context, campaignID, slug string) (bool, error)

	// ListSuffixedSlugs returns the live entities whose slug is base followed
	// by "-" and more, oldest first: the pages that got a uniqueness suffix
	// because another row already held base.
	ListSuffixedSlugs(ctx context.Context, campaignID, base string) ([]Entity, error)

	// ListByCampaign returns entities filtered by campaign, optional types, and visibility.
	// typeIDs is matched via IN clause; nil or empty means no type filter. This supports
	// the sub-category-as-template model where a parent entity_type's listing aggregates
	// entities across itself and all its child entity_types.
	ListByCampaign(ctx context.Context, campaignID string, typeIDs []int, role int, userID string, opts ListOptions) ([]Entity, int, error)

	// Search performs a FULLTEXT search on entity names with visibility filtering.
	// typeIDs semantics match ListByCampaign.
	Search(ctx context.Context, campaignID, query string, typeIDs []int, role int, userID string, opts ListOptions) ([]Entity, int, error)

	// CountByType returns entity counts per type for the sidebar badges.
	CountByType(ctx context.Context, campaignID string, role int, userID string) (map[int]int, error)

	// ListByOwner returns entities in a campaign owned by a specific user.
	// Used by the Characters page's Yours band. Visibility filtering
	// is intentionally NOT applied: a player owning the entity implies they
	// can see it, even if a GM marked it private to hide it from other
	// players. Cross-campaign isolation is enforced by the campaign_id
	// filter.
	ListByOwner(ctx context.Context, campaignID, ownerUserID string) ([]Entity, error)

	// ListClaimed returns every claimed entity (owner_user_id IS NOT NULL) in a
	// campaign, ordered most-recently-updated first, with the standard
	// visibility filter applied for the viewer. Backs the campaign-wide "party"
	// band of the Characters page — where ListByOwner is scoped to one user,
	// this is scoped to the whole campaign. The handler unions this with the
	// viewer's own ListByOwner result so a player always sees their own
	// character even if it was marked private.
	ListClaimed(ctx context.Context, campaignID string, role int, userID string) ([]Entity, error)

	// UpdateOwner sets or clears entities.owner_user_id. Pass a nil
	// pointer to clear (unassign). Service-level callers are responsible
	// for verifying the new owner is a campaign member.
	UpdateOwner(ctx context.Context, entityID string, ownerUserID *string) error

	// ClaimOwner makes userID the owner only if the entity is unowned or
	// already theirs, in one statement, so two players claiming the same
	// character at once cannot both win. Reports whether userID owns it after.
	ClaimOwner(ctx context.Context, entityID, userID string) (bool, error)

	// SetPlayable marks or unmarks an entity as one a player may play.
	SetPlayable(ctx context.Context, entityID string, playable bool) error

	// ListOnRoster returns the entities of the given types that are on the
	// Players list: marked playable or owned. Visibility-filtered for
	// the viewer, by name, capped at 500.
	ListOnRoster(ctx context.Context, campaignID string, typeIDs []int, role int, userID string) ([]Entity, error)

	// SearchRoster returns the non-template entities of the given types for the
	// Players finder, free-to-pick ones first and then by name. See
	// RosterSearch for the filters.
	SearchRoster(ctx context.Context, campaignID string, typeIDs []int, f RosterSearch, role int, userID string) ([]Entity, error)

	// UpdateMapID sets or clears entities.map_id. Pass nil to unassign.
	// Service-level callers are responsible for verifying the map belongs
	// to the same campaign as the entity.
	UpdateMapID(ctx context.Context, entityID string, mapID *string) error

	// ListRecent returns the N most recently updated entities for a campaign,
	// ordered by updated_at DESC. Used for the campaign dashboard "recent pages" section.
	ListRecent(ctx context.Context, campaignID string, role int, userID string, limit int) ([]Entity, error)

	// FindChildren returns direct children of an entity, respecting visibility.
	FindChildren(ctx context.Context, parentID string, role int, userID string) ([]Entity, error)

	// FindAncestors returns the ancestor chain from an entity up to the root,
	// ordered from immediate parent to furthest ancestor. Uses a recursive CTE.
	FindAncestors(ctx context.Context, entityID string, role int, userID string) ([]Entity, error)

	// UpdateParent sets or clears an entity's parent_id. Scoped to campaign for safety.
	UpdateParent(ctx context.Context, entityID, campaignID string, parentID *string) error
	UpdateParentNode(ctx context.Context, entityID, campaignID string, parentNodeID *string) error // Set sidebar folder node parent.

	// ListSiblingIDsOrdered returns the IDs of all entities sharing a scope
	// (campaign + entity type + parent), ordered by (sort_order, name) — exactly
	// the order the sidebar tree renders. Used to re-sequence sort_order densely
	// on reorder so the name tiebreak can't snap a dragged entity back (the
	// silent-revert bug). parentID/parentNodeID are mutually exclusive; both nil
	// means the root scope.
	ListSiblingIDsOrdered(ctx context.Context, campaignID string, entityTypeID int, parentID, parentNodeID *string) ([]string, error)

	// ResequenceSiblings renumbers sort_order = position (0..N-1) for the given
	// ordered IDs in a single transaction, scoped to the campaign. Dense, unique
	// orders make the (sort_order, name) tiebreak deterministic.
	ResequenceSiblings(ctx context.Context, campaignID string, orderedIDs []string) error

	// FindBacklinks returns entities whose entry_html contains a @mention link
	// pointing to the given entity, scoped to campaignID. Respects visibility
	// filtering.
	FindBacklinks(ctx context.Context, campaignID, entityID string, role int, userID string) ([]Entity, error)

	// FindPagesLinkingNote returns entities of campaignID whose entry_html
	// holds a [[link]] to the note noteID (an anchor's data-note-id), that
	// the viewer may see. At most 50, by name.
	FindPagesLinkingNote(ctx context.Context, campaignID, noteID string, role int, userID string) ([]Entity, error)

	// FindPagesLinkingHref returns entities of campaignID whose entry_html
	// holds a link whose href is exactly one of hrefs, that the viewer may
	// see, by name, at most limit.
	FindPagesLinkingHref(ctx context.Context, campaignID string, hrefs []string, role int, userID string, limit int) ([]Entity, error)

	// UpdatePopupConfig persists the entity's hover preview configuration.
	UpdatePopupConfig(ctx context.Context, entityID string, config *PopupConfig) error

	// CopyEntityTags copies all entity_tags associations from one entity to another.
	CopyEntityTags(ctx context.Context, sourceEntityID, targetEntityID string) error

	// ListNames returns lightweight name entries for all visible entities in a
	// campaign, including aliases. Used for auto-linking in the editor. Sorted
	// by name length DESC so longer names match first (prevents partial matches).
	ListNames(ctx context.Context, campaignID string, role int, userID string) ([]EntityNameEntry, error)

	// FilterViewableEntityIDs returns the subset of entityIDs (scoped to
	// campaignID) that a viewer with the given role + userID may view, applying
	// the canonical visibility policy. Batched — one query, no N+1.
	FilterViewableEntityIDs(ctx context.Context, campaignID string, entityIDs []string, role int, userID string) (map[string]bool, error)

	// ListAliases returns all aliases for a given entity.
	ListAliases(ctx context.Context, entityID string) ([]EntityAlias, error)

	// SetAliases replaces all aliases for an entity with the given list.
	// Deletes existing aliases and inserts new ones in a single transaction.
	SetAliases(ctx context.Context, entityID string, aliases []string) error

	// FindMentionSources returns the pages of a campaign the viewer may see
	// whose text carries an @mention, with that text.
	FindMentionSources(ctx context.Context, campaignID string, role int, userID string) ([]MentionSource, error)

	// FindMentionPages returns, of the given ids, the pages of this campaign
	// the viewer may see, as a graph draws them. An id of another campaign, of
	// a page in the trash or of a page hidden from the viewer is left out.
	FindMentionPages(ctx context.Context, campaignID string, ids []string, role int, userID string) (map[string]MentionPage, error)

	// UpdatePrivate sets an entity's is_private flag. Used by the NPC reveal toggle.
	UpdatePrivate(ctx context.Context, entityID string, isPrivate bool) error

	// SetShopGood sets or clears the shop good mark on a live page of the campaign.
	SetShopGood(ctx context.Context, campaignID, entityID string, shopGood bool) error
	// FindShopGoodByName finds a live shop good by name, ignoring case; (nil, nil) when none.
	FindShopGoodByName(ctx context.Context, campaignID, name string) (*Entity, error)

	// UpdateEntityType changes an entity's entity_type_id. Used by bulk type reassignment.
	UpdateEntityType(ctx context.Context, entityID string, typeID int) error
}

// entityRepository implements EntityRepository with MariaDB queries.
type entityRepository struct {
	db *sql.DB
}

// notFoundUnlessExists turns a zero-row UPDATE into a not-found only when the
// entity is really missing. Without clientFoundRows MariaDB counts changed
// rows, not matched ones, and updated_at has one-second precision, so writing
// the same values twice within a second changes nothing and reports zero.
func (r *entityRepository) notFoundUnlessExists(ctx context.Context, id string) error {
	var exists bool
	if err := r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM entities WHERE id = ?)`, id).Scan(&exists); err != nil {
		return fmt.Errorf("checking entity exists: %w", err)
	}
	if !exists {
		return apperror.NewNotFound("entity not found")
	}
	return nil
}

// NewEntityRepository creates a new entity repository.
func NewEntityRepository(db *sql.DB) EntityRepository {
	return &entityRepository{db: db}
}

// Create inserts a new entity row.
func (r *entityRepository) Create(ctx context.Context, entity *Entity) error {
	fieldsJSON, err := json.Marshal(entity.FieldsData)
	if err != nil {
		return fmt.Errorf("marshaling fields data: %w", err)
	}

	// Build search_text for full-text search (entry content + field values).
	var entryHTML string
	if entity.EntryHTML != nil {
		entryHTML = *entity.EntryHTML
	}
	searchText := buildSearchText(entryHTML, entity.searchFields)

	query := `INSERT INTO entities (id, campaign_id, entity_type_id, name, slug, entry, entry_html, search_text,
	          player_notes, player_notes_html,
	          image_path, parent_id, parent_node_id, sort_order, type_label, is_private, is_template, shop_good, fields_data,
	          created_by, owner_user_id, playable, map_id, created_at, updated_at)
	          VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

	_, err = database.Q(ctx, r.db).ExecContext(ctx, query,
		entity.ID, entity.CampaignID, entity.EntityTypeID,
		entity.Name, entity.Slug, entity.Entry, entity.EntryHTML, searchText,
		entity.PlayerNotes, entity.PlayerNotesHTML,
		entity.ImagePath, entity.ParentID, entity.ParentNodeID, entity.SortOrder, entity.TypeLabel,
		entity.IsPrivate, entity.IsTemplate, entity.ShopGood, fieldsJSON,
		entity.CreatedBy, entity.OwnerUserID, entity.Playable, entity.MapID, entity.CreatedAt, entity.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("inserting entity: %w", err)
	}
	return nil
}

// shopGoodClause is the SQL fragment that keeps shop goods in or out of a
// listing on alias e. Hide is the default so a new query cannot leak one.
func shopGoodClause(m ShopGoodsMode) string {
	switch m {
	case ShopGoodsOnly:
		return " AND e.shop_good = 1"
	case ShopGoodsInclude:
		return ""
	}
	return " AND e.shop_good = 0"
}

// entitySelectColumns is the standard column list for entity queries with joined type info.
const entitySelectColumns = `e.id, e.campaign_id, e.entity_type_id, e.name, e.slug,
	                 e.entry, e.entry_html, e.player_notes, e.player_notes_html,
	                 e.image_path, e.cover_image_path, e.parent_id, e.parent_node_id, e.sort_order, e.type_label,
	                 e.is_private, e.visibility, e.is_template, e.shop_good, e.fields_data, e.field_overrides, e.popup_config,
	                 e.created_by, e.owner_user_id, e.playable, e.map_id, e.created_at, e.updated_at,
	                 et.name, et.name_plural, et.icon, et.color, et.slug,
	                 (et.preset_category <=> '` + PresetCategoryAdventures + `')`

// FindByID retrieves an entity with joined type info.
func (r *entityRepository) FindByID(ctx context.Context, id string) (*Entity, error) {
	query := `SELECT ` + entitySelectColumns + `
	          FROM entities e
	          INNER JOIN entity_types et ON et.id = e.entity_type_id
	          WHERE e.id = ?` + liveOnly

	return r.scanEntity(database.Q(ctx, r.db).QueryRowContext(ctx, query, id))
}

// FindBySlug retrieves an entity by campaign ID and slug with joined type info.
func (r *entityRepository) FindBySlug(ctx context.Context, campaignID, slug string) (*Entity, error) {
	query := `SELECT ` + entitySelectColumns + `
	          FROM entities e
	          INNER JOIN entity_types et ON et.id = e.entity_type_id
	          WHERE e.campaign_id = ? AND e.slug = ?` + liveOnly

	return r.scanEntity(r.db.QueryRowContext(ctx, query, campaignID, slug))
}

// scanEntity scans a single entity row with joined type fields.
// The column order must match entitySelectColumns.
func (r *entityRepository) scanEntity(row *sql.Row) (*Entity, error) {
	e := &Entity{}
	var fieldsRaw, overridesRaw, popupRaw []byte
	err := row.Scan(
		&e.ID, &e.CampaignID, &e.EntityTypeID, &e.Name, &e.Slug,
		&e.Entry, &e.EntryHTML, &e.PlayerNotes, &e.PlayerNotesHTML,
		&e.ImagePath, &e.CoverImagePath, &e.ParentID, &e.ParentNodeID, &e.SortOrder, &e.TypeLabel,
		&e.IsPrivate, &e.Visibility, &e.IsTemplate, &e.ShopGood, &fieldsRaw, &overridesRaw, &popupRaw,
		&e.CreatedBy, &e.OwnerUserID, &e.Playable, &e.MapID, &e.CreatedAt, &e.UpdatedAt,
		&e.TypeName, &e.TypeNamePlural, &e.TypeIcon, &e.TypeColor, &e.TypeSlug,
		&e.TypeDMOnly,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperror.NewNotFound("entity not found")
	}
	if err != nil {
		return nil, fmt.Errorf("scanning entity: %w", err)
	}

	e.FieldsData = make(map[string]any)
	if len(fieldsRaw) > 0 {
		if err := json.Unmarshal(fieldsRaw, &e.FieldsData); err != nil {
			return nil, fmt.Errorf("unmarshaling fields data: %w", err)
		}
	}
	if len(overridesRaw) > 0 {
		e.FieldOverrides = &FieldOverrides{}
		if err := json.Unmarshal(overridesRaw, e.FieldOverrides); err != nil {
			return nil, fmt.Errorf("unmarshaling field overrides: %w", err)
		}
	}
	if len(popupRaw) > 0 {
		e.PopupConfig = &PopupConfig{}
		if err := json.Unmarshal(popupRaw, e.PopupConfig); err != nil {
			return nil, fmt.Errorf("unmarshaling popup config: %w", err)
		}
	}
	return e, nil
}

// Update modifies an existing entity including parent_id. With changedFrom
// set it writes only the columns that differ from it.
func (r *entityRepository) Update(ctx context.Context, entity *Entity) error {
	fieldsJSON, err := json.Marshal(entity.FieldsData)
	if err != nil {
		return fmt.Errorf("marshaling fields data: %w", err)
	}

	// search_text is rebuilt with the text, as Create and UpdateEntry do, so
	// search never quotes words a save took away or hid. The caller sets
	// searchFields to the page's searchable field values.
	entryHTML := ""
	if entity.EntryHTML != nil {
		entryHTML = *entity.EntryHTML
	}
	searchText := buildSearchText(entryHTML, entity.searchFields)

	// Only what changed from the row the caller read is written, so a rename
	// can't put back a privacy, text or sheet value someone saved meanwhile.
	was := entity.changedFrom
	var oldFieldsJSON []byte
	if was != nil {
		if oldFieldsJSON, err = json.Marshal(was.FieldsData); err != nil {
			return fmt.Errorf("marshaling stored fields data: %w", err)
		}
	}
	textChanged := was == nil || !sameStr(was.Entry, entity.Entry) || !sameStr(was.EntryHTML, entity.EntryHTML)
	fieldsChanged := was == nil || !bytes.Equal(oldFieldsJSON, fieldsJSON)

	// entry_rev is assigned before entry_html, and revealed_at before
	// is_private, so each compares against the stored value: MariaDB applies
	// SET assignments left to right.
	var set []string
	var args []any
	add := func(changed bool, cols string, vals ...any) {
		if changed {
			set = append(set, cols)
			args = append(args, vals...)
		}
	}
	add(textChanged, `entry_rev = entry_rev + IF(entry_html <=> ?, 0, 1), entry = ?, entry_html = ?`,
		entity.EntryHTML, entity.Entry, entity.EntryHTML)
	add(textChanged || fieldsChanged, `search_text = ?`, searchText)
	add(was == nil || was.Name != entity.Name || was.Slug != entity.Slug, `name = ?, slug = ?`, entity.Name, entity.Slug)
	add(was == nil || !sameStr(was.PlayerNotes, entity.PlayerNotes) || !sameStr(was.PlayerNotesHTML, entity.PlayerNotesHTML),
		`player_notes = ?, player_notes_html = ?`, entity.PlayerNotes, entity.PlayerNotesHTML)
	add(was == nil || !sameStr(was.TypeLabel, entity.TypeLabel), `type_label = ?`, entity.TypeLabel)
	add(was == nil || !sameStr(was.ParentID, entity.ParentID), `parent_id = ?`, entity.ParentID)
	add(was == nil || was.SortOrder != entity.SortOrder, `sort_order = ?`, entity.SortOrder)
	add(was == nil || was.IsPrivate != entity.IsPrivate, `revealed_at = `+revealIf+`, is_private = ?`,
		entity.IsPrivate, revealTime(entity.UpdatedAt), entity.IsPrivate)
	add(fieldsChanged, `fields_data = ?`, fieldsJSON)
	add(true, `updated_at = ?`, entity.UpdatedAt)

	result, err := r.db.ExecContext(ctx, `UPDATE entities SET `+strings.Join(set, ", ")+` WHERE id = ?`, append(args, entity.ID)...)
	if err != nil {
		return fmt.Errorf("updating entity: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("checking rows affected: %w", err)
	}
	if rows == 0 {
		return r.notFoundUnlessExists(ctx, entity.ID)
	}
	return nil
}

// sameStr reports whether two optional strings are both absent or both equal.
func sameStr(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// UpdateEntry updates only the entry content (JSON + rendered HTML) for an entity.
// Used by the editor widget's autosave without touching other fields.
func (r *entityRepository) UpdateEntry(ctx context.Context, id, entryJSON, entryHTML, searchText string) error {
	query := `UPDATE entities SET entry = ?, entry_html = ?, search_text = ?, entry_rev = entry_rev + 1, updated_at = NOW() WHERE id = ?`

	result, err := r.db.ExecContext(ctx, query, entryJSON, entryHTML, searchText, id)
	if err != nil {
		return fmt.Errorf("updating entity entry: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("checking rows affected: %w", err)
	}
	if rows == 0 {
		return r.notFoundUnlessExists(ctx, id)
	}
	return nil
}

// UpdatePlayerNotes updates only the player_notes content for an entity.
// Used by the Foundry VTT sync module to set player-facing content.
func (r *entityRepository) UpdatePlayerNotes(ctx context.Context, id, notesJSON, notesHTML string) error {
	query := `UPDATE entities SET player_notes = ?, player_notes_html = ?, updated_at = NOW() WHERE id = ?`

	result, err := r.db.ExecContext(ctx, query, notesJSON, notesHTML, id)
	if err != nil {
		return fmt.Errorf("updating entity player notes: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("checking rows affected: %w", err)
	}
	if rows == 0 {
		return r.notFoundUnlessExists(ctx, id)
	}
	return nil
}

// UpdateFields updates only the fields_data JSON column for an entity.
// Used by the attributes widget to save individual field changes without
// touching other entity properties.
func (r *entityRepository) UpdateFields(ctx context.Context, id string, fieldsData map[string]any, searchText string) error {
	fieldsJSON, err := json.Marshal(fieldsData)
	if err != nil {
		return fmt.Errorf("marshaling fields_data: %w", err)
	}

	query := `UPDATE entities SET fields_data = ?, search_text = ?, updated_at = NOW() WHERE id = ?`
	result, err := r.db.ExecContext(ctx, query, string(fieldsJSON), searchText, id)
	if err != nil {
		return fmt.Errorf("updating entity fields: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("checking rows affected: %w", err)
	}
	if rows == 0 {
		return r.notFoundUnlessExists(ctx, id)
	}
	return nil
}

// FieldsMergeFunc computes the next fields_data (and the search_text that goes
// with it) from the value stored at the moment the row is locked. It runs
// inside the repository's transaction, so it must not write to the same row.
type FieldsMergeFunc func(current map[string]any) (next map[string]any, searchText string, err error)

// MergeFieldsData is the atomic read-merge-write for fields_data. The row is
// locked with SELECT ... FOR UPDATE, merge sees the value as stored right now,
// and the result is written before the lock is released, so two writers
// patching different keys can no longer overwrite each other with stale
// copies. A row lock plus a Go merge was chosen over JSON_SET/JSON_REMOVE
// because the merge also has to recompute search_text and validate link
// values from the whole merged map, and nested values need no path escaping.
// It returns the fields before and after so callers can broadcast the change.
func (r *entityRepository) MergeFieldsData(ctx context.Context, id string, merge FieldsMergeFunc) (before, after map[string]any, err error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var raw []byte
	err = tx.QueryRowContext(ctx,
		`SELECT fields_data FROM entities WHERE id = ? AND deleted_at IS NULL FOR UPDATE`, id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, apperror.NewNotFound("entity not found")
	}
	if err != nil {
		return nil, nil, fmt.Errorf("locking entity fields: %w", err)
	}
	current := map[string]any{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &current); err != nil {
			return nil, nil, fmt.Errorf("unmarshaling fields_data: %w", err)
		}
		if current == nil {
			current = map[string]any{}
		}
	}

	next, searchText, err := merge(current)
	if err != nil {
		return nil, nil, err
	}
	if next == nil {
		next = map[string]any{}
	}
	fieldsJSON, err := json.Marshal(next)
	if err != nil {
		return nil, nil, fmt.Errorf("marshaling fields_data: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE entities SET fields_data = ?, search_text = ?, updated_at = NOW() WHERE id = ?`,
		string(fieldsJSON), searchText, id); err != nil {
		return nil, nil, fmt.Errorf("updating entity fields: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, fmt.Errorf("commit fields merge: %w", err)
	}
	return current, next, nil
}

// UpdateFieldOverrides updates the per-entity field overrides JSON column.
// Used by the attributes widget to save entity-specific field customizations.
func (r *entityRepository) UpdateFieldOverrides(ctx context.Context, id string, overrides *FieldOverrides) error {
	var overridesJSON any
	if overrides != nil {
		raw, err := json.Marshal(overrides)
		if err != nil {
			return fmt.Errorf("marshaling field_overrides: %w", err)
		}
		overridesJSON = string(raw)
	}

	query := `UPDATE entities SET field_overrides = ?, updated_at = NOW() WHERE id = ?`
	result, err := r.db.ExecContext(ctx, query, overridesJSON, id)
	if err != nil {
		return fmt.Errorf("updating entity field overrides: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("checking rows affected: %w", err)
	}
	if rows == 0 {
		return r.notFoundUnlessExists(ctx, id)
	}
	return nil
}

// UpdateImage updates only the image_path for an entity. Used by the image
// upload API to set or clear an entity's header image.
func (r *entityRepository) UpdateImage(ctx context.Context, id, imagePath string) error {
	var imgVal any
	if imagePath != "" {
		imgVal = imagePath
	}

	query := `UPDATE entities SET image_path = ?, updated_at = NOW() WHERE id = ?`
	result, err := r.db.ExecContext(ctx, query, imgVal, id)
	if err != nil {
		return fmt.Errorf("updating entity image: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("checking rows affected: %w", err)
	}
	if rows == 0 {
		return r.notFoundUnlessExists(ctx, id)
	}
	return nil
}

// UpdateCoverImage updates only the cover_image_path for an entity.
// Used by the cover image upload API.
func (r *entityRepository) UpdateCoverImage(ctx context.Context, id, coverImagePath string) error {
	var val any
	if coverImagePath != "" {
		val = coverImagePath
	}

	query := `UPDATE entities SET cover_image_path = ?, updated_at = NOW() WHERE id = ?`
	result, err := r.db.ExecContext(ctx, query, val, id)
	if err != nil {
		return fmt.Errorf("updating entity cover image: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("checking rows affected: %w", err)
	}
	if rows == 0 {
		return r.notFoundUnlessExists(ctx, id)
	}
	return nil
}

// Delete removes an entity.
func (r *entityRepository) Delete(ctx context.Context, id string) error {
	result, err := r.db.ExecContext(ctx, `DELETE FROM entities WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("deleting entity: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("checking rows affected: %w", err)
	}
	if rows == 0 {
		return apperror.NewNotFound("entity not found")
	}
	return nil
}

// maxSuffixedSlugs bounds ListSuffixedSlugs. Only uniqueness suffixes match,
// and generateSlug makes about a hundred numbered ones per base before it
// turns to a hex tail.
const maxSuffixedSlugs = 120

// ListSuffixedSlugs returns the live entities whose slug is base plus a
// uniqueness suffix ("-2", "-<8 hex>"), oldest first, so "saltreach-docks"
// never crowds out "saltreach-2". Slugs hold only [a-z0-9-], so base carries
// no LIKE or regexp syntax; a base with anything else matches nothing.
func (r *entityRepository) ListSuffixedSlugs(ctx context.Context, campaignID, base string) ([]Entity, error) {
	if base == "" || strings.Trim(base, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" {
		return nil, nil
	}
	query := `SELECT ` + entitySelectColumns + `
	          FROM entities e
	          INNER JOIN entity_types et ON et.id = e.entity_type_id
	          WHERE e.campaign_id = ? AND e.slug LIKE ? AND e.slug REGEXP ?` + liveOnly + `
	          ORDER BY e.created_at, e.id
	          LIMIT ?`
	rows, err := database.Q(ctx, r.db).QueryContext(ctx, query, campaignID, base+"-%", "^"+base+"-([0-9]+|[0-9a-f]{8})$", maxSuffixedSlugs)
	if err != nil {
		return nil, fmt.Errorf("listing suffixed slugs: %w", err)
	}
	defer rows.Close()

	var out []Entity
	for rows.Next() {
		e, err := r.scanEntityRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *e)
	}
	return out, rows.Err()
}

// SlugExists returns true if an entity with the given slug exists in the campaign.
func (r *entityRepository) SlugExists(ctx context.Context, campaignID, slug string) (bool, error) {
	var exists bool
	err := database.Q(ctx, r.db).QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM entities WHERE campaign_id = ? AND slug = ?)`,
		campaignID, slug,
	).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("checking slug existence: %w", err)
	}
	return exists, nil
}

// tagFilterClause returns a WHERE clause fragment and args that filter
// entities to only those having ALL the specified tags (AND logic).
// Uses a subquery with HAVING COUNT to ensure all tags match. Below Owner a
// DM-only tag matches nothing, as a tag that does not exist does, so guessing
// its name never tells which pages carry it.
func tagFilterClause(tagSlugs []string, role int) (string, []any) {
	if len(tagSlugs) == 0 {
		return "", nil
	}
	placeholders := make([]string, len(tagSlugs))
	args := make([]any, len(tagSlugs))
	for i, slug := range tagSlugs {
		placeholders[i] = "?"
		args[i] = slug
	}
	public := ""
	if role < permissions.RoleOwner {
		public = " AND t2.dm_only = 0"
	}
	clause := fmt.Sprintf(` AND e.id IN (
		SELECT et2.entity_id FROM entity_tags et2
		INNER JOIN tags t2 ON t2.id = et2.tag_id
		WHERE t2.slug IN (%s)%s
		GROUP BY et2.entity_id
		HAVING COUNT(DISTINCT t2.slug) = ?
	)`, strings.Join(placeholders, ","), public)
	args = append(args, len(tagSlugs))
	return clause, args
}

// visibilityFilter returns the WHERE clause fragment and args enforcing
// entity visibility for the viewer's role/user ID. Owners see everything
// (empty string).
//
// For non-owners:
//   - "default" mode: the is_private flag. Only the owner and Co-DMs see a
//     private page; a Scribe sees what players see.
//   - "custom" mode: entity_permissions grants to the user, their role
//     tier, or 'public'.
//   - tag grants (additive, OR'd in): an otherwise-hidden entity becomes
//     visible if a tag it bears carries a matching tag_permissions grant.
//
// Below Owner, a page of a DM-only category (Adventures) is never visible,
// whatever any grant says: dmOnlyTypeClause sits in front of the modes above
// and no grant can widen past it.
//
// Role-tier matching uses subject_id <= role, so a grant to RolePlayer (1)
// excludes anonymous (role 0); 'public' matches every viewer including
// anonymous.
//
// SECURITY-SENSITIVE: the calendar plugin mirrors this policy without
// importing this repo: redactHiddenEntityLinks (calendar/service.go) blanks
// the entity link fields for a viewer this filter would exclude, failing
// closed if its entity gate is unwired. The two read separate sources (this
// SQL vs. an injected EntityVisibilityGate) and no test compares them, so
// change both together.
func visibilityFilter(role int, userID string) (string, []any) {
	if role >= permissions.RoleOwner {
		return liveOnly, nil
	}

	filter := liveOnly + dmOnlyTypeClause + ` AND (
		(e.visibility = 'default' AND e.is_private = false)
		OR (e.visibility = 'custom' AND EXISTS (
			SELECT 1 FROM entity_permissions ep
			WHERE ep.entity_id = e.id
			AND (
				(ep.subject_type = 'role' AND CAST(ep.subject_id AS UNSIGNED) <= ?)
				OR (ep.subject_type = 'user' AND ep.subject_id = ?)
				OR (ep.subject_type = 'public')
				OR (ep.subject_type = 'group' AND EXISTS (
					SELECT 1 FROM campaign_group_members cgm
					WHERE cgm.group_id = CAST(ep.subject_id AS UNSIGNED)
					AND cgm.user_id = ?
				))
			)
		))
		OR EXISTS (
			SELECT 1 FROM entity_tags etg
			JOIN tag_permissions tp ON tp.tag_id = etg.tag_id
			WHERE etg.entity_id = e.id
			AND (
				(tp.subject_type = 'role' AND CAST(tp.subject_id AS UNSIGNED) <= ?)
				OR (tp.subject_type = 'user' AND tp.subject_id = ?)
				OR (tp.subject_type = 'public')
				OR (tp.subject_type = 'group' AND EXISTS (
					SELECT 1 FROM campaign_group_members cgmt
					WHERE cgmt.group_id = CAST(tp.subject_id AS UNSIGNED)
					AND cgmt.user_id = ?
				))
			)
		)
	)`
	return filter, []any{role, userID, userID, role, userID, userID}
}

// liveOnly keeps trashed pages out of a read. visibilityFilter carries it for
// every role, owners included, because nobody sees a trashed page anywhere
// but the Trash; reads that skip visibilityFilter add it themselves.
const liveOnly = ` AND e.deleted_at IS NULL`

// FilterViewableEntityIDs returns the subset of entityIDs (scoped to campaignID)
// that a viewer with the given role + userID may view, applying the canonical
// per-viewer visibility policy (visibilityFilter — the same predicate List /
// Search / the mention-graph use). Batched: one query, no per-row N+1.
//
// Entity widgets (relation lists, relations graph) must hide private-entity
// targets/nodes from viewers who cannot see them, but may not touch the
// entities repo directly (plugin isolation, rule 8); this is the batched
// building block the entity service exposes for that. Cross-campaign IDs are
// excluded for free by the `campaign_id = ?` scope.
func (r *entityRepository) FilterViewableEntityIDs(ctx context.Context, campaignID string, entityIDs []string, role int, userID string) (map[string]bool, error) {
	viewable := make(map[string]bool, len(entityIDs))
	if len(entityIDs) == 0 {
		return viewable, nil
	}

	// Build the IN (?, ?, ...) placeholder list; campaign scope goes first.
	// args grows by append rather than a precomputed capacity: no size sum
	// on a caller-supplied length.
	placeholders := make([]string, len(entityIDs))
	args := []any{campaignID}
	for i, id := range entityIDs {
		placeholders[i] = "?"
		args = append(args, id)
	}

	query := `SELECT e.id FROM entities e WHERE e.campaign_id = ? AND e.id IN (` +
		strings.Join(placeholders, ", ") + `)`

	// Apply the canonical per-viewer visibility policy. Owners bypass (empty
	// fragment), so they see every in-campaign id passed in.
	visFilter, visArgs := visibilityFilter(role, userID)
	query += visFilter
	args = append(args, visArgs...)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("filtering viewable entity ids: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scanning viewable entity id: %w", err)
		}
		viewable[id] = true
	}
	return viewable, rows.Err()
}

// entityTypeInClause builds " AND e.entity_type_id [= ? | IN (?, ...)]" plus
// the corresponding args, or returns empty strings when the filter is disabled
// (nil/empty input). Single-ID callers get "=" so existing query plans stay
// stable; multi-ID callers get IN (...) for the sub-category aggregation path.
func entityTypeInClause(typeIDs []int) (string, []any) {
	if len(typeIDs) == 0 {
		return "", nil
	}
	if len(typeIDs) == 1 {
		return " AND e.entity_type_id = ?", []any{typeIDs[0]}
	}
	placeholders := strings.Repeat("?,", len(typeIDs))
	placeholders = placeholders[:len(placeholders)-1] // strip trailing comma
	args := make([]any, len(typeIDs))
	for i, id := range typeIDs {
		args[i] = id
	}
	return " AND e.entity_type_id IN (" + placeholders + ")", args
}

// notInTypes is " AND e.entity_type_id NOT IN (?, ...)" with its args, or empty
// for no types.
func notInTypes(typeIDs []int) (string, []any) {
	if len(typeIDs) == 0 {
		return "", nil
	}
	args := make([]any, len(typeIDs))
	for i, id := range typeIDs {
		args[i] = id
	}
	return " AND e.entity_type_id NOT IN (" + strings.TrimSuffix(strings.Repeat("?,", len(typeIDs)), ",") + ")", args
}

// ListByCampaign returns entities with pagination and optional type filtering.
// Visibility filtering considers both legacy is_private and custom permissions.
// typeIDs is an OR'd set (IN clause); nil or empty disables the type filter.
func (r *entityRepository) ListByCampaign(ctx context.Context, campaignID string, typeIDs []int, role int, userID string, opts ListOptions) ([]Entity, int, error) {
	where := "WHERE e.campaign_id = ?"
	args := []any{campaignID}

	if clause, typeArgs := entityTypeInClause(typeIDs); clause != "" {
		where += clause
		args = append(args, typeArgs...)
	}

	// Tag filtering: entity must have ALL specified tags (AND logic).
	if len(opts.TagSlugs) > 0 {
		tagFilter, tagArgs := tagFilterClause(opts.TagSlugs, role)
		where += tagFilter
		args = append(args, tagArgs...)
	}

	if opts.PrivateOnly {
		where += " AND e.is_private = true AND e.visibility = 'default'"
	}
	where += shopGoodClause(opts.ShopGoods)

	visFilter, visArgs := visibilityFilter(role, userID)
	where += visFilter
	args = append(args, visArgs...)

	// Count total for pagination.
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM entities e %s", where)
	var total int
	if err := r.db.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("counting entities: %w", err)
	}

	// Fetch page.
	query := fmt.Sprintf(`SELECT `+entitySelectColumns+`
	          FROM entities e
	          INNER JOIN entity_types et ON et.id = e.entity_type_id
	          %s
	          %s
	          LIMIT ? OFFSET ?`, where, opts.OrderByClause())

	pageArgs := append(args, opts.PerPage, opts.Offset())
	rows, err := r.db.QueryContext(ctx, query, pageArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("listing entities: %w", err)
	}
	defer rows.Close()

	var entities []Entity
	for rows.Next() {
		e, err := r.scanEntityRow(rows)
		if err != nil {
			return nil, 0, err
		}
		entities = append(entities, *e)
	}
	return entities, total, rows.Err()
}

// ListByOwner returns all entities in a campaign owned by the given user.
// Ordered by updated_at DESC so the player's most recently touched character
// surfaces first on their landing page. Joins entity_types so the type's
// name/icon/color are populated for the card grid.
//
// Visibility filtering is intentionally absent — see the interface
// docstring — except for DM-only categories: a page there is never a
// player's own, even one claimed before it moved into the category.
// Backed by the (campaign_id, owner_user_id) composite index.
func (r *entityRepository) ListByOwner(ctx context.Context, campaignID, ownerUserID string) ([]Entity, error) {
	query := `SELECT ` + entitySelectColumns + `
	          FROM entities e
	          INNER JOIN entity_types et ON et.id = e.entity_type_id
	          WHERE e.campaign_id = ? AND e.owner_user_id = ?` + liveOnly + `
	          AND (et.preset_category IS NULL OR et.preset_category <> '` + PresetCategoryAdventures + `')
	          ORDER BY e.updated_at DESC`
	rows, err := r.db.QueryContext(ctx, query, campaignID, ownerUserID)
	if err != nil {
		return nil, fmt.Errorf("listing owned entities: %w", err)
	}
	defer rows.Close()

	var entities []Entity
	for rows.Next() {
		e, err := r.scanEntityRow(rows)
		if err != nil {
			return nil, err
		}
		entities = append(entities, *e)
	}
	return entities, rows.Err()
}

// ListClaimed returns every claimed entity in a campaign (owner_user_id set),
// newest-first, with the standard visibility filter applied. See the interface
// docstring for why it is unioned with the viewer's own ListByOwner upstream.
func (r *entityRepository) ListClaimed(ctx context.Context, campaignID string, role int, userID string) ([]Entity, error) {
	where := "WHERE e.campaign_id = ? AND e.owner_user_id IS NOT NULL"
	args := []any{campaignID}

	visFilter, visArgs := visibilityFilter(role, userID)
	where += visFilter
	args = append(args, visArgs...)

	query := `SELECT ` + entitySelectColumns + `
	          FROM entities e
	          INNER JOIN entity_types et ON et.id = e.entity_type_id
	          ` + where + `
	          ORDER BY e.updated_at DESC`
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("listing claimed entities: %w", err)
	}
	defer rows.Close()

	var entities []Entity
	for rows.Next() {
		e, err := r.scanEntityRow(rows)
		if err != nil {
			return nil, err
		}
		entities = append(entities, *e)
	}
	return entities, rows.Err()
}

// UpdateOwner sets entities.owner_user_id. Pass nil to clear (unassign).
// updated_at is bumped so the entity appears at the top of the new owner's
// Yours band right after the claim. A non-nil owner also marks the entity
// playable in the same statement so it stays on the roster if the claim is
// later cleared; clearing leaves the mark as it was.
func (r *entityRepository) UpdateOwner(ctx context.Context, entityID string, ownerUserID *string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE entities SET owner_user_id = ?, playable = playable OR ? IS NOT NULL, updated_at = NOW() WHERE id = ?`,
		ownerUserID, ownerUserID, entityID)
	if err != nil {
		return fmt.Errorf("updating entity owner: %w", err)
	}
	return nil
}

// ClaimOwner is UpdateOwner guarded by the current owner. The driver reports
// changed rows, not matched ones, so a claim that changes nothing (already the
// caller's) reads back the owner rather than counting as a loss.
func (r *entityRepository) ClaimOwner(ctx context.Context, entityID, userID string) (bool, error) {
	res, err := r.db.ExecContext(ctx,
		`UPDATE entities SET owner_user_id = ?, playable = 1, updated_at = NOW()
		 WHERE id = ? AND (owner_user_id IS NULL OR owner_user_id = ?)`,
		userID, entityID, userID)
	if err != nil {
		return false, fmt.Errorf("claiming entity: %w", err)
	}
	if n, err := res.RowsAffected(); err == nil && n > 0 {
		return true, nil
	}
	var owner sql.NullString
	err = r.db.QueryRowContext(ctx, `SELECT owner_user_id FROM entities WHERE id = ?`, entityID).Scan(&owner)
	if err != nil {
		return false, fmt.Errorf("reading entity owner after claim: %w", err)
	}
	return owner.Valid && owner.String == userID, nil
}

// SetPlayable sets entities.playable.
func (r *entityRepository) SetPlayable(ctx context.Context, entityID string, playable bool) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE entities SET playable = ?, updated_at = NOW() WHERE id = ?`, playable, entityID)
	if err != nil {
		return fmt.Errorf("updating entity playable: %w", err)
	}
	return nil
}

// RosterSearch narrows a Players-finder search. An empty Query matches every
// name; the caller decides whether that is wanted.
type RosterSearch struct {
	Query string
	// OnlyFree keeps characters that are free to pick (playable, unowned).
	OnlyFree bool
	// SkipListed drops characters already playable or owned, for adding to
	// Free to pick.
	SkipListed bool
	// SkipOwnedBy drops characters this user already plays, for giving one.
	SkipOwnedBy string
	Limit       int
}

// typeIDPlaceholders returns "?,?,?" and the matching args for an IN list.
func typeIDPlaceholders(typeIDs []int) (string, []any) {
	ph := make([]string, len(typeIDs))
	args := make([]any, len(typeIDs))
	for i, id := range typeIDs {
		ph[i] = "?"
		args[i] = id
	}
	return strings.Join(ph, ","), args
}

// ListOnRoster returns the entities of typeIDs that are marked playable or
// have an owner. Templates are excluded; they are blueprints, not characters.
func (r *entityRepository) ListOnRoster(ctx context.Context, campaignID string, typeIDs []int, role int, userID string) ([]Entity, error) {
	if len(typeIDs) == 0 {
		return nil, nil
	}
	ph, typeArgs := typeIDPlaceholders(typeIDs)
	visFilter, visArgs := visibilityFilter(role, userID)
	args := append([]any{campaignID}, typeArgs...)
	args = append(args, visArgs...)

	query := `SELECT ` + entitySelectColumns + `
	          FROM entities e
	          INNER JOIN entity_types et ON et.id = e.entity_type_id
	          WHERE e.campaign_id = ? AND e.entity_type_id IN (` + ph + `)
	            AND e.is_template = 0 AND (e.playable = 1 OR e.owner_user_id IS NOT NULL)` + visFilter + `
	          ORDER BY e.name ASC LIMIT 500`
	return r.queryEntities(ctx, "listing roster entities", query, args)
}

// SearchRoster implements the Players finder's query. The filters are in SQL,
// not applied to a capped page afterwards, so a skipped character never uses
// up a slot of Limit. LIKE wildcards in the query match literally.
func (r *entityRepository) SearchRoster(ctx context.Context, campaignID string, typeIDs []int, f RosterSearch, role int, userID string) ([]Entity, error) {
	if len(typeIDs) == 0 {
		return nil, nil
	}
	limit := f.Limit
	if limit <= 0 {
		limit = 8
	}
	ph, typeArgs := typeIDPlaceholders(typeIDs)
	visFilter, visArgs := visibilityFilter(role, userID)
	args := append([]any{campaignID}, typeArgs...)

	where := ""
	if f.Query != "" {
		where += ` AND e.name LIKE ?`
		args = append(args, "%"+escapeLike(f.Query)+"%")
	}
	if f.OnlyFree {
		where += ` AND e.playable = 1 AND e.owner_user_id IS NULL`
	}
	if f.SkipListed {
		where += ` AND e.playable = 0 AND e.owner_user_id IS NULL`
	}
	if f.SkipOwnedBy != "" {
		where += ` AND (e.owner_user_id IS NULL OR e.owner_user_id <> ?)`
		args = append(args, f.SkipOwnedBy)
	}
	args = append(args, visArgs...)
	args = append(args, limit)

	query := `SELECT ` + entitySelectColumns + `
	          FROM entities e
	          INNER JOIN entity_types et ON et.id = e.entity_type_id
	          WHERE e.campaign_id = ? AND e.entity_type_id IN (` + ph + `)
	            AND e.is_template = 0` + where + visFilter + `
	          ORDER BY (e.playable = 1 AND e.owner_user_id IS NULL) DESC, e.name ASC LIMIT ?`
	return r.queryEntities(ctx, "searching roster", query, args)
}

// escapeLike makes %, _ and the backslash match literally in a LIKE pattern
// (backslash is MariaDB's default LIKE escape).
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// queryEntities runs a query built on entitySelectColumns and scans the rows.
func (r *entityRepository) queryEntities(ctx context.Context, what, query string, args []any) ([]Entity, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	defer rows.Close()

	var entities []Entity
	for rows.Next() {
		e, err := r.scanEntityRow(rows)
		if err != nil {
			return nil, err
		}
		entities = append(entities, *e)
	}
	return entities, rows.Err()
}

// UpdateMapID sets entities.map_id. Pass nil to clear the assignment.
// The FK enforces that mapID exists in the maps table; the service
// layer additionally enforces that the map belongs to the same
// campaign as the entity (cross-campaign IDOR defense).
func (r *entityRepository) UpdateMapID(ctx context.Context, entityID string, mapID *string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE entities SET map_id = ?, updated_at = NOW() WHERE id = ?`,
		mapID, entityID)
	if err != nil {
		return fmt.Errorf("updating entity map: %w", err)
	}
	return nil
}

// searchRank is the leading ORDER BY term of Search, with its arguments. It
// puts the page a searcher most likely means first: the page named exactly
// that, then names starting with the query, names with a word starting with
// it, any other name match, an alias match, and last the pages that only
// mention it in their text or label. Sorting by name alone put a page that
// mentions "Thorne" in passing above the page called Thorne, and the first
// row is the one Enter opens and the one a mention picks.
//
// fulltext says the name was matched with MATCH (queries of four or more
// characters): a several-word query matches a name word by word there, which
// no LIKE below catches, so that match gets a rank of its own.
func searchRank(query string, fulltext bool) (string, []any) {
	escaped := strings.NewReplacer("%", "\\%", "_", "\\_").Replace(query)
	expr := `CASE
	            WHEN e.name = ? THEN 0
	            WHEN e.name LIKE ? THEN 1
	            WHEN e.name LIKE ? THEN 2
	            WHEN e.name LIKE ? THEN 3`
	args := []any{query, escaped + "%", "% " + escaped + "%", "%" + escaped + "%"}
	if fulltext {
		expr += `
	            WHEN MATCH(e.name) AGAINST(? IN BOOLEAN MODE) THEN 4`
		args = append(args, stripFTOperators(query)+"*")
	}
	expr += `
	            WHEN EXISTS (SELECT 1 FROM entity_aliases ra WHERE ra.entity_id = e.id AND ra.alias LIKE ?) THEN 5
	            ELSE 6
	          END ASC`
	args = append(args, "%"+escaped+"%")
	return expr, args
}

// Search performs a text search on entities with visibility filtering.
// Matches against name (FULLTEXT), aliases (LIKE), entry/field content
// (FULLTEXT on search_text), and type label (LIKE).
// typeIDs semantics match ListByCampaign — IN clause, nil/empty disables.
func (r *entityRepository) Search(ctx context.Context, campaignID, query string, typeIDs []int, role int, userID string, opts ListOptions) ([]Entity, int, error) {
	where := "WHERE e.campaign_id = ?"
	args := []any{campaignID}

	// FULLTEXT for longer queries, LIKE for short ones.
	var nameCondition, contentCondition string
	var nameArg, contentArg string
	// A query of nothing but operators leaves MATCH no word, and it rejects a
	// bare "*", so that one is matched as a run, like a short query.
	cleaned := stripFTOperators(query)
	fulltext := fulltextLongEnough(query) && cleaned != ""
	if fulltext {
		nameCondition = "MATCH(e.name) AGAINST(? IN BOOLEAN MODE)"
		nameArg = cleaned + "*"
		contentCondition = "MATCH(e.search_text) AGAINST(? IN BOOLEAN MODE)"
		contentArg = cleaned + "*"
	} else {
		escaped := strings.NewReplacer("%", "\\%", "_", "\\_").Replace(query)
		nameCondition = "e.name LIKE ?"
		nameArg = "%" + escaped + "%"
		contentCondition = "e.search_text LIKE ?"
		contentArg = "%" + escaped + "%"
	}
	contentArgs := []any{contentArg}

	if closed, closedArgs := notInTypes(opts.TextClosedTypes); closed != "" {
		contentCondition = "(" + contentCondition + closed + ")"
		contentArgs = append(contentArgs, closedArgs...)
	}

	// Match name, alias, entry/field content, or type label.
	aliasEscaped := strings.NewReplacer("%", "\\%", "_", "\\_").Replace(query)
	labelEscaped := "%" + strings.NewReplacer("%", "\\%", "_", "\\_").Replace(query) + "%"
	namedCondition := fmt.Sprintf(`(%s OR e.id IN (
		SELECT ea.entity_id FROM entity_aliases ea WHERE ea.alias LIKE ?
	) OR COALESCE(e.type_label, '') LIKE ?)`, nameCondition)
	namedArgs := []any{nameArg, "%" + aliasEscaped + "%", labelEscaped}
	switch opts.SearchScope {
	case SearchScopeNamed:
		where += " AND " + namedCondition
		args = append(args, namedArgs...)
	case SearchScopeMention:
		// The text match stands alone as a top-level AND term so MariaDB can
		// drive the query from the FULLTEXT index, and the name side removes
		// rows as separate AND terms rather than one NOT over an OR: that
		// lets the alias check run as a materialised NOT IN instead of a
		// subquery per row (measured 0.79 s against 0.12 s on 12,000 pages
		// for a two-letter query). COALESCE keeps a page with no descriptor
		// from turning the NOT LIKE into NULL and dropping out.
		where += ` AND ` + contentCondition + ` AND NOT ` + nameCondition +
			` AND COALESCE(e.type_label, '') NOT LIKE ?
		AND e.id NOT IN (SELECT ea.entity_id FROM entity_aliases ea WHERE ea.alias LIKE ?)`
		args = append(append(args, contentArgs...), nameArg, labelEscaped, "%"+aliasEscaped+"%")
	default:
		where += fmt.Sprintf(` AND (%s OR e.id IN (
		SELECT ea.entity_id FROM entity_aliases ea WHERE ea.alias LIKE ?
	) OR %s OR e.type_label LIKE ?)`, nameCondition, contentCondition)
		args = append(append(append(args, nameArg, "%"+aliasEscaped+"%"), contentArgs...), labelEscaped)
	}

	if clause, typeArgs := entityTypeInClause(typeIDs); clause != "" {
		where += clause
		args = append(args, typeArgs...)
	}

	// Tag filtering: entity must have ALL specified tags (AND logic).
	if len(opts.TagSlugs) > 0 {
		tagFilter, tagArgs := tagFilterClause(opts.TagSlugs, role)
		where += tagFilter
		args = append(args, tagArgs...)
	}

	where += shopGoodClause(opts.ShopGoods)

	visFilter, visArgs := visibilityFilter(role, userID)
	where += visFilter
	args = append(args, visArgs...)

	// Count total.
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM entities e %s", where)
	var total int
	if err := r.db.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("counting search results: %w", err)
	}

	// Fetch page, best match first. `e.id` breaks ties so the sort is a
	// total order — entity names are not unique, and OFFSET paging over a
	// partial order silently duplicates and skips rows (see
	// ListOptions.OrderByClause).
	rank, rankArgs := searchRank(query, fulltext)
	selectQuery := fmt.Sprintf(`SELECT `+entitySelectColumns+`
	          FROM entities e
	          INNER JOIN entity_types et ON et.id = e.entity_type_id
	          %s
	          ORDER BY %s, e.name ASC, e.id ASC
	          LIMIT ? OFFSET ?`, where, rank)

	pageArgs := append(append(append([]any{}, args...), rankArgs...), opts.PerPage, opts.Offset())
	rows, err := r.db.QueryContext(ctx, selectQuery, pageArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("searching entities: %w", err)
	}
	defer rows.Close()

	var entities []Entity
	for rows.Next() {
		e, err := r.scanEntityRow(rows)
		if err != nil {
			return nil, 0, err
		}
		entities = append(entities, *e)
	}
	return entities, total, rows.Err()
}

// CountByType returns a map of entity_type_id → count for sidebar badges.
// Respects visibility filtering for non-owner roles.
func (r *entityRepository) CountByType(ctx context.Context, campaignID string, role int, userID string) (map[int]int, error) {
	// Use alias 'e' to match visibilityFilter expectations.
	query := `SELECT e.entity_type_id, COUNT(*) FROM entities e WHERE e.campaign_id = ?` + shopGoodClause(ShopGoodsHide)
	args := []any{campaignID}

	visFilter, visArgs := visibilityFilter(role, userID)
	query += visFilter
	args = append(args, visArgs...)
	query += " GROUP BY e.entity_type_id"

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("counting entities by type: %w", err)
	}
	defer rows.Close()

	counts := make(map[int]int)
	for rows.Next() {
		var typeID, count int
		if err := rows.Scan(&typeID, &count); err != nil {
			return nil, fmt.Errorf("scanning count row: %w", err)
		}
		counts[typeID] = count
	}
	return counts, rows.Err()
}

// ListRecent returns the most recently updated entities for a campaign,
// ordered by updated_at DESC. Respects visibility filtering based on role.
func (r *entityRepository) ListRecent(ctx context.Context, campaignID string, role int, userID string, limit int) ([]Entity, error) {
	where := "WHERE e.campaign_id = ?" + shopGoodClause(ShopGoodsHide)
	args := []any{campaignID}

	visFilter, visArgs := visibilityFilter(role, userID)
	where += visFilter
	args = append(args, visArgs...)

	query := fmt.Sprintf(`SELECT `+entitySelectColumns+`
	          FROM entities e
	          INNER JOIN entity_types et ON et.id = e.entity_type_id
	          %s
	          ORDER BY e.updated_at DESC
	          LIMIT ?`, where)

	args = append(args, limit)
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("listing recent entities: %w", err)
	}
	defer rows.Close()

	var entities []Entity
	for rows.Next() {
		e, err := r.scanEntityRow(rows)
		if err != nil {
			return nil, err
		}
		entities = append(entities, *e)
	}
	return entities, rows.Err()
}

// FindChildren returns direct children of an entity, respecting visibility.
// Results are ordered alphabetically by name.
func (r *entityRepository) FindChildren(ctx context.Context, parentID string, role int, userID string) ([]Entity, error) {
	where := "WHERE e.parent_id = ?"
	args := []any{parentID}

	visFilter, visArgs := visibilityFilter(role, userID)
	where += visFilter
	args = append(args, visArgs...)

	query := fmt.Sprintf(`SELECT `+entitySelectColumns+`
	          FROM entities e
	          INNER JOIN entity_types et ON et.id = e.entity_type_id
	          %s
	          ORDER BY e.sort_order ASC, e.name ASC`, where)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("finding children: %w", err)
	}
	defer rows.Close()

	var entities []Entity
	for rows.Next() {
		e, err := r.scanEntityRow(rows)
		if err != nil {
			return nil, err
		}
		entities = append(entities, *e)
	}
	return entities, rows.Err()
}

// FindAncestors returns the ancestor chain from an entity up to the root,
// ordered from immediate parent to furthest ancestor. Uses a recursive CTE
// with a depth limit of 20 to prevent infinite loops from data corruption.
func (r *entityRepository) FindAncestors(ctx context.Context, entityID string, role int, userID string) ([]Entity, error) {
	// SECURITY: a hidden ancestor must be absent from this chain, never named
	// (ADR-055 rule 3) — the breadcrumb renders every row it gets back.
	//
	// The OUTER select aliases the CTE as `e`, not `a`, so visibilityFilter's
	// `e.`-qualified predicate applies verbatim — reusing the one canonical
	// predicate instead of a second hand-rolled copy of the policy.
	//
	// The filter must stay on the OUTER select, never inside the recursion:
	// pruning mid-recursion would drop every ancestor ABOVE a hidden one too,
	// hiding pages the viewer is entitled to see.
	// visibilityFilter emits a leading " AND ...", so it needs something to
	// hang off; for an Owner it is only the trashed-page exclusion.
	visFilter, visArgs := visibilityFilter(role, userID)
	where := "WHERE 1=1" + visFilter

	query := fmt.Sprintf(`WITH RECURSIVE ancestors AS (
	    SELECT e.id, e.campaign_id, e.entity_type_id, e.name, e.slug,
	           e.entry, e.entry_html, e.player_notes, e.player_notes_html,
	           e.image_path, e.cover_image_path, e.parent_id, e.parent_node_id, e.sort_order, e.type_label,
	           e.is_private, e.visibility, e.is_template, e.shop_good, e.fields_data, e.field_overrides, e.popup_config,
	           e.created_by, e.owner_user_id, e.playable, e.map_id, e.created_at, e.updated_at, e.deleted_at,
	           1 AS depth
	    FROM entities e
	    WHERE e.id = (SELECT parent_id FROM entities WHERE id = ?)
	    UNION ALL
	    SELECT e.id, e.campaign_id, e.entity_type_id, e.name, e.slug,
	           e.entry, e.entry_html, e.player_notes, e.player_notes_html,
	           e.image_path, e.cover_image_path, e.parent_id, e.parent_node_id, e.sort_order, e.type_label,
	           e.is_private, e.visibility, e.is_template, e.shop_good, e.fields_data, e.field_overrides, e.popup_config,
	           e.created_by, e.owner_user_id, e.playable, e.map_id, e.created_at, e.updated_at, e.deleted_at,
	           a.depth + 1
	    FROM entities e
	    INNER JOIN ancestors a ON e.id = a.parent_id
	    WHERE a.depth < 20
	)
	SELECT e.id, e.campaign_id, e.entity_type_id, e.name, e.slug,
	       e.entry, e.entry_html, e.player_notes, e.player_notes_html,
	       e.image_path, e.cover_image_path, e.parent_id, e.parent_node_id, e.sort_order, e.type_label,
	       e.is_private, e.visibility, e.is_template, e.shop_good, e.fields_data, e.field_overrides, e.popup_config,
	       e.created_by, e.owner_user_id, e.playable, e.map_id, e.created_at, e.updated_at,
	       et.name, et.name_plural, et.icon, et.color, et.slug,
	       (et.preset_category <=> '`+PresetCategoryAdventures+`')
	FROM ancestors e
	INNER JOIN entity_types et ON et.id = e.entity_type_id
	%s
	ORDER BY e.depth ASC`, where)

	// entityID binds the CTE's single placeholder, which appears FIRST in the
	// query text; visArgs bind the WHERE that follows it. MySQL binds
	// positionally, so this order is load-bearing.
	args := append([]any{entityID}, visArgs...)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("finding ancestors: %w", err)
	}
	defer rows.Close()

	var entities []Entity
	for rows.Next() {
		e, err := r.scanEntityRow(rows)
		if err != nil {
			return nil, err
		}
		entities = append(entities, *e)
	}
	return entities, rows.Err()
}

// UpdateParent sets or clears an entity's parent_id. Scoped to campaign for safety.
// Note: does not check RowsAffected because MySQL returns 0 when the value is
// unchanged, which is expected during reorder-within-same-parent operations.
func (r *entityRepository) UpdateParent(ctx context.Context, entityID, campaignID string, parentID *string) error {
	query := `UPDATE entities SET parent_id = ?, updated_at = NOW() WHERE id = ? AND campaign_id = ?`
	_, err := r.db.ExecContext(ctx, query, parentID, entityID, campaignID)
	if err != nil {
		return fmt.Errorf("updating entity parent: %w", err)
	}
	return nil
}

// UpdateParentNode sets or clears an entity's sidebar folder node parent.
// An entity can be parented under a folder node (parent_node_id) or another
// entity (parent_id), but not both. The caller clears the other reference.
func (r *entityRepository) UpdateParentNode(ctx context.Context, entityID, campaignID string, parentNodeID *string) error {
	query := `UPDATE entities SET parent_node_id = ?, updated_at = NOW() WHERE id = ? AND campaign_id = ?`
	_, err := r.db.ExecContext(ctx, query, parentNodeID, entityID, campaignID)
	if err != nil {
		return fmt.Errorf("updating entity parent node: %w", err)
	}
	return nil
}

// ListSiblingIDsOrdered returns the IDs of every entity sharing the given scope
// (campaign + entity type + parent), ordered by (sort_order, name) — the same
// order the sidebar tree renders. The caller uses this to renumber the set on
// reorder; see ResequenceSiblings.
func (r *entityRepository) ListSiblingIDsOrdered(ctx context.Context, campaignID string, entityTypeID int, parentID, parentNodeID *string) ([]string, error) {
	// parent_id and parent_node_id are mutually exclusive; the root scope is both
	// NULL. Pin the inactive column to NULL so a stale value can't widen the set.
	where := "campaign_id = ? AND entity_type_id = ? AND deleted_at IS NULL"
	args := []any{campaignID, entityTypeID}
	switch {
	case parentNodeID != nil:
		where += " AND parent_node_id = ? AND parent_id IS NULL"
		args = append(args, *parentNodeID)
	case parentID != nil:
		where += " AND parent_id = ? AND parent_node_id IS NULL"
		args = append(args, *parentID)
	default:
		where += " AND parent_id IS NULL AND parent_node_id IS NULL"
	}

	query := "SELECT id FROM entities WHERE " + where + " ORDER BY sort_order ASC, name ASC"
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("listing sibling ids: %w", err)
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scanning sibling id: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// ResequenceSiblings writes sort_order = position for each id (0..N-1) in a
// single transaction. Either every sibling is renumbered or none is, so a
// partial failure can't leave the set with colliding orders.
func (r *entityRepository) ResequenceSiblings(ctx context.Context, campaignID string, orderedIDs []string) error {
	if len(orderedIDs) == 0 {
		return nil
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin resequence tx: %w", err)
	}
	// Rollback is a no-op once Commit succeeds; safe to always defer.
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.PrepareContext(ctx, `UPDATE entities SET sort_order = ?, updated_at = NOW() WHERE id = ? AND campaign_id = ?`)
	if err != nil {
		return fmt.Errorf("preparing resequence update: %w", err)
	}
	defer func() { _ = stmt.Close() }()

	for position, id := range orderedIDs {
		if _, err := stmt.ExecContext(ctx, position, id, campaignID); err != nil {
			return fmt.Errorf("resequencing entity %s: %w", id, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing resequence: %w", err)
	}
	return nil
}

// SetShopGood sets or clears the shop good mark on a page in its campaign.
func (r *entityRepository) SetShopGood(ctx context.Context, campaignID, entityID string, shopGood bool) error {
	res, err := database.Q(ctx, r.db).ExecContext(ctx,
		`UPDATE entities SET shop_good = ? WHERE id = ? AND campaign_id = ? AND deleted_at IS NULL`,
		shopGood, entityID, campaignID)
	if err != nil {
		return fmt.Errorf("setting shop good mark: %w", err)
	}
	// MariaDB reports 0 rows when the value is unchanged, so a page that is
	// already as asked is told apart from one that is not in this campaign.
	if n, _ := res.RowsAffected(); n == 0 {
		var live bool
		if err := database.Q(ctx, r.db).QueryRowContext(ctx,
			`SELECT EXISTS(SELECT 1 FROM entities WHERE id = ? AND campaign_id = ? AND deleted_at IS NULL)`,
			entityID, campaignID).Scan(&live); err != nil {
			return fmt.Errorf("checking page for shop good mark: %w", err)
		}
		if !live {
			return apperror.NewNotFound("entity not found")
		}
	}
	return nil
}

// FindShopGoodByName finds a live shop good page by name, ignoring case, in
// one campaign. The same good in two shops is one page, so this is how a
// second shop finds the first one's.
func (r *entityRepository) FindShopGoodByName(ctx context.Context, campaignID, name string) (*Entity, error) {
	query := `SELECT ` + entitySelectColumns + `
	          FROM entities e
	          INNER JOIN entity_types et ON et.id = e.entity_type_id
	          WHERE e.campaign_id = ? AND e.shop_good = 1 AND LOWER(e.name) = LOWER(?)` + liveOnly + `
	          ORDER BY e.created_at ASC, e.id ASC LIMIT 1`
	e, err := r.scanEntity(database.Q(ctx, r.db).QueryRowContext(ctx, query, campaignID, name))
	if err != nil {
		var ae *apperror.AppError
		if errors.As(err, &ae) && ae.Code == 404 {
			return nil, nil
		}
		return nil, err
	}
	return e, nil
}

// revealIf is the value revealed_at takes in an UPDATE that sets is_private,
// placed before that assignment: the new time when a page players could not
// see under the default rules stops being private, else what it was. Its two
// arguments are the new is_private and the time.
const revealIf = `IF(is_private AND NOT ? AND visibility = 'default', ?, revealed_at)`

// revealTime is the time a reveal records: the write's own time, in UTC.
func revealTime(at time.Time) time.Time {
	if at.IsZero() {
		at = time.Now()
	}
	return at.UTC()
}

// UpdatePrivate sets an entity's is_private flag. Used by the NPC reveal toggle.
func (r *entityRepository) UpdatePrivate(ctx context.Context, entityID string, isPrivate bool) error {
	query := `UPDATE entities SET revealed_at = ` + revealIf + `, is_private = ?, updated_at = NOW() WHERE id = ?`
	result, err := database.Q(ctx, r.db).ExecContext(ctx, query, isPrivate, revealTime(time.Time{}), isPrivate, entityID)
	if err != nil {
		return fmt.Errorf("updating entity privacy: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("checking rows affected: %w", err)
	}
	if rows == 0 {
		return apperror.NewNotFound("entity not found")
	}
	return nil
}

// UpdateEntityType changes an entity's entity_type_id. Used by bulk type reassignment
// from the sync API. Updates the updated_at timestamp for change tracking.
func (r *entityRepository) UpdateEntityType(ctx context.Context, entityID string, typeID int) error {
	query := `UPDATE entities SET entity_type_id = ?, updated_at = NOW() WHERE id = ?`
	result, err := r.db.ExecContext(ctx, query, typeID, entityID)
	if err != nil {
		return fmt.Errorf("updating entity type: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("checking rows affected: %w", err)
	}
	if rows == 0 {
		return apperror.NewNotFound("entity not found")
	}
	return nil
}

// backlinksWhere builds the WHERE clause + args for FindBacklinks.
//
// Split out as a pure helper so the campaign scope can be pinned without a
// database — see backlinks_scope_test.go. The `e.campaign_id = ?` term is
// SECURITY-SENSITIVE: mention IDs are campaign-agnostic UUIDs, so without it
// a lookup for an entity id matches every campaign's entry_html, and an
// Owner-role viewer (empty visibilityFilter fragment) would collect other
// campaigns' private entities too. Same scoping FilterViewableEntityIDs /
// FindMentionSources / FindMentionPages apply.
func backlinksWhere(campaignID, entityID string, role int, userID string) (string, []any) {
	where := `WHERE e.campaign_id = ? AND e.entry_html LIKE ? AND e.id != ?`
	escaped := strings.NewReplacer("%", `\%`, "_", `\_`).Replace(entityID)
	pattern := `%data-mention-id="` + escaped + `"%`
	args := []any{campaignID, pattern, entityID}

	visFilter, visArgs := visibilityFilter(role, userID)
	where += visFilter
	args = append(args, visArgs...)
	return where, args
}

// FindBacklinks returns entities in the given campaign that mention the given
// entity via @mention links in their entry_html. Searches for the
// data-mention-id="<entityID>" attribute pattern. Respects visibility filtering.
func (r *entityRepository) FindBacklinks(ctx context.Context, campaignID, entityID string, role int, userID string) ([]Entity, error) {
	where, args := backlinksWhere(campaignID, entityID, role, userID)

	query := fmt.Sprintf(`SELECT `+entitySelectColumns+`
	          FROM entities e
	          INNER JOIN entity_types et ON et.id = e.entity_type_id
	          %s
	          ORDER BY e.name
	          LIMIT 50`, where)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("finding backlinks: %w", err)
	}
	defer rows.Close()

	var entities []Entity
	for rows.Next() {
		e, err := r.scanEntityRow(rows)
		if err != nil {
			return nil, err
		}
		entities = append(entities, *e)
	}
	return entities, rows.Err()
}

// pagesLinkingNoteWhere builds the WHERE clause + args for
// FindPagesLinkingNote. Like backlinksWhere, the campaign term is what keeps
// a note id (a campaign-agnostic UUID) from matching other campaigns' pages.
func pagesLinkingNoteWhere(campaignID, noteID string, role int, userID string) (string, []any) {
	where := `WHERE e.campaign_id = ? AND e.entry_html LIKE ?`
	escaped := strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(noteID)
	args := []any{campaignID, `%data-note-id="` + escaped + `"%`}

	visFilter, visArgs := visibilityFilter(role, userID)
	where += visFilter
	args = append(args, visArgs...)
	return where, args
}

// FindPagesLinkingNote returns the pages of a campaign that link a note, as
// far as the viewer may see them.
func (r *entityRepository) FindPagesLinkingNote(ctx context.Context, campaignID, noteID string, role int, userID string) ([]Entity, error) {
	where, args := pagesLinkingNoteWhere(campaignID, noteID, role, userID)
	query := fmt.Sprintf(`SELECT `+entitySelectColumns+`
	          FROM entities e
	          INNER JOIN entity_types et ON et.id = e.entity_type_id
	          %s
	          ORDER BY e.name, e.id
	          LIMIT 50`, where)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("finding pages linking a note: %w", err)
	}
	defer rows.Close()

	var out []Entity
	for rows.Next() {
		e, err := r.scanEntityRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *e)
	}
	return out, rows.Err()
}

// pagesLinkingHrefWhere builds the WHERE clause + args for
// FindPagesLinkingHref. The campaign term and the viewer's visibility filter
// are what keep a rule link, which is the same text in every campaign, from
// listing another campaign's pages or a page the viewer may not open.
func pagesLinkingHrefWhere(campaignID string, hrefs []string, role int, userID string) (string, []any) {
	esc := strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`)
	likes := make([]string, 0, len(hrefs))
	args := []any{campaignID}
	for _, h := range hrefs {
		likes = append(likes, `e.entry_html LIKE ?`)
		args = append(args, `%href="`+esc.Replace(h)+`"%`)
	}
	where := `WHERE e.campaign_id = ? AND (` + strings.Join(likes, ` OR `) + `)`
	visFilter, visArgs := visibilityFilter(role, userID)
	where += visFilter
	args = append(args, visArgs...)
	return where, args
}

// FindPagesLinkingHref returns the pages of a campaign that link any of the
// given targets, as far as the viewer may see them. With no target it finds
// nothing, never every page.
func (r *entityRepository) FindPagesLinkingHref(ctx context.Context, campaignID string, hrefs []string, role int, userID string, limit int) ([]Entity, error) {
	if len(hrefs) == 0 || limit <= 0 {
		return nil, nil
	}
	where, args := pagesLinkingHrefWhere(campaignID, hrefs, role, userID)
	query := fmt.Sprintf(`SELECT `+entitySelectColumns+`
	          FROM entities e
	          INNER JOIN entity_types et ON et.id = e.entity_type_id
	          %s
	          ORDER BY e.name, e.id
	          LIMIT %d`, where, limit)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("finding pages linking a target: %w", err)
	}
	defer rows.Close()

	var out []Entity
	for rows.Next() {
		e, err := r.scanEntityRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *e)
	}
	return out, rows.Err()
}

// UpdatePopupConfig persists the entity's hover preview configuration as JSON.
func (r *entityRepository) UpdatePopupConfig(ctx context.Context, entityID string, config *PopupConfig) error {
	var configJSON []byte
	var err error
	if config != nil {
		configJSON, err = json.Marshal(config)
		if err != nil {
			return fmt.Errorf("marshaling popup config: %w", err)
		}
	}

	query := `UPDATE entities SET popup_config = ?, updated_at = NOW() WHERE id = ?`
	result, err := r.db.ExecContext(ctx, query, configJSON, entityID)
	if err != nil {
		return fmt.Errorf("updating popup config: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("checking rows affected: %w", err)
	}
	if rows == 0 {
		return apperror.NewNotFound("entity not found")
	}
	return nil
}

// CopyEntityTags duplicates all entity_tags rows from one entity to another
// using a single INSERT...SELECT statement.
func (r *entityRepository) CopyEntityTags(ctx context.Context, sourceEntityID, targetEntityID string) error {
	query := `INSERT IGNORE INTO entity_tags (entity_id, tag_id, created_at)
	           SELECT ?, tag_id, NOW() FROM entity_tags WHERE entity_id = ?`
	_, err := r.db.ExecContext(ctx, query, targetEntityID, sourceEntityID)
	if err != nil {
		return fmt.Errorf("copying entity tags: %w", err)
	}
	return nil
}

// scanEntityRow scans a single entity from a rows iterator.
// The column order must match entitySelectColumns.
func (r *entityRepository) scanEntityRow(rows *sql.Rows) (*Entity, error) {
	e := &Entity{}
	var fieldsRaw, overridesRaw, popupRaw []byte
	err := rows.Scan(
		&e.ID, &e.CampaignID, &e.EntityTypeID, &e.Name, &e.Slug,
		&e.Entry, &e.EntryHTML, &e.PlayerNotes, &e.PlayerNotesHTML,
		&e.ImagePath, &e.CoverImagePath, &e.ParentID, &e.ParentNodeID, &e.SortOrder, &e.TypeLabel,
		&e.IsPrivate, &e.Visibility, &e.IsTemplate, &e.ShopGood, &fieldsRaw, &overridesRaw, &popupRaw,
		&e.CreatedBy, &e.OwnerUserID, &e.Playable, &e.MapID, &e.CreatedAt, &e.UpdatedAt,
		&e.TypeName, &e.TypeNamePlural, &e.TypeIcon, &e.TypeColor, &e.TypeSlug,
		&e.TypeDMOnly,
	)
	if err != nil {
		return nil, fmt.Errorf("scanning entity row: %w", err)
	}

	e.FieldsData = make(map[string]any)
	if len(fieldsRaw) > 0 {
		if err := json.Unmarshal(fieldsRaw, &e.FieldsData); err != nil {
			return nil, fmt.Errorf("unmarshaling fields data: %w", err)
		}
	}
	if len(overridesRaw) > 0 {
		e.FieldOverrides = &FieldOverrides{}
		if err := json.Unmarshal(overridesRaw, e.FieldOverrides); err != nil {
			return nil, fmt.Errorf("unmarshaling field overrides: %w", err)
		}
	}
	if len(popupRaw) > 0 {
		e.PopupConfig = &PopupConfig{}
		if err := json.Unmarshal(popupRaw, e.PopupConfig); err != nil {
			return nil, fmt.Errorf("unmarshaling popup config: %w", err)
		}
	}
	return e, nil
}

// --- Entity Permission Repository ---

// EntityPermissionRepository defines the data access contract for per-entity permission grants.
type EntityPermissionRepository interface {
	// ListByEntity returns all permission grants for an entity.
	ListByEntity(ctx context.Context, entityID string) ([]EntityPermission, error)

	// SetPermissions replaces all permissions for an entity in a single transaction.
	SetPermissions(ctx context.Context, entityID string, grants []PermissionGrant) error

	// DeleteByEntity removes all permission grants for an entity.
	DeleteByEntity(ctx context.Context, entityID string) error

	// GetEffectivePermission resolves the effective access level for a user on an entity
	// by checking role-based and user-specific grants.
	GetEffectivePermission(ctx context.Context, entityID string, role int, userID string) (*EffectivePermission, error)

	// UpdateVisibility sets the visibility mode for an entity.
	UpdateVisibility(ctx context.Context, entityID string, visibility VisibilityMode) error

	// DropUserGrants removes the named users' view grants on an entity.
	DropUserGrants(ctx context.Context, entityID string, userIDs []string) error

	// HideShared hides a page shared with chosen people from all of them. Its
	// grants stay stored, unread, for ShowShared to put back.
	HideShared(ctx context.Context, entityID string) error

	// ShowShared shows a page HideShared hid to the same chosen people again.
	// False means the page holds no such grants and nothing was changed.
	ShowShared(ctx context.Context, entityID string) (bool, error)
}

// entityPermissionRepository implements EntityPermissionRepository with MariaDB queries.
type entityPermissionRepository struct {
	db *sql.DB
}

// NewEntityPermissionRepository creates a new entity permission repository.
func NewEntityPermissionRepository(db *sql.DB) EntityPermissionRepository {
	return &entityPermissionRepository{db: db}
}

// ListByEntity returns all permission grants for a specific entity.
func (r *entityPermissionRepository) ListByEntity(ctx context.Context, entityID string) ([]EntityPermission, error) {
	query := `SELECT id, entity_id, subject_type, subject_id, permission, created_at
	          FROM entity_permissions WHERE entity_id = ? ORDER BY subject_type, subject_id`

	rows, err := r.db.QueryContext(ctx, query, entityID)
	if err != nil {
		return nil, fmt.Errorf("listing entity permissions: %w", err)
	}
	defer rows.Close()

	var perms []EntityPermission
	for rows.Next() {
		var p EntityPermission
		if err := rows.Scan(&p.ID, &p.EntityID, &p.SubjectType, &p.SubjectID, &p.Permission, &p.CreatedAt); err != nil {
			return nil, fmt.Errorf("scanning entity permission: %w", err)
		}
		perms = append(perms, p)
	}
	return perms, rows.Err()
}

// SetPermissions replaces all permission grants for an entity atomically.
func (r *entityPermissionRepository) SetPermissions(ctx context.Context, entityID string, grants []PermissionGrant) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Clear existing grants.
	if _, err := tx.ExecContext(ctx, `DELETE FROM entity_permissions WHERE entity_id = ?`, entityID); err != nil {
		return fmt.Errorf("clearing entity permissions: %w", err)
	}

	// Insert new grants.
	if len(grants) > 0 {
		stmt, err := tx.PrepareContext(ctx,
			`INSERT INTO entity_permissions (entity_id, subject_type, subject_id, permission) VALUES (?, ?, ?, ?)`)
		if err != nil {
			return fmt.Errorf("preparing permission insert: %w", err)
		}
		defer func() { _ = stmt.Close() }()

		for _, g := range grants {
			if _, err := stmt.ExecContext(ctx, entityID, g.SubjectType, g.SubjectID, g.Permission); err != nil {
				return fmt.Errorf("inserting permission grant: %w", err)
			}
		}
	}

	// Granting a page no player could see to someone outside the DM team
	// shows it to them: record the reveal. Only a page hidden from every
	// player counts (default rules, private), so no one who already had it
	// is told it is new; adding people to a page already shared to some is
	// left unrecorded rather than reported to those who had it.
	if reachesPlayers(grants) {
		if _, err := tx.ExecContext(ctx, `UPDATE entities SET revealed_at = ?
			WHERE id = ? AND visibility = 'default' AND is_private = 1`, revealTime(time.Time{}), entityID); err != nil {
			return fmt.Errorf("recording the reveal: %w", err)
		}
	}

	return tx.Commit()
}

// reachesPlayers reports whether any grant lets in someone outside the DM
// team: a person, a group, the public, or a role below Owner.
func reachesPlayers(grants []PermissionGrant) bool {
	for _, g := range grants {
		if g.SubjectType != SubjectRole {
			return true
		}
		if n, err := strconv.Atoi(g.SubjectID); err == nil && n < permissions.RoleOwner {
			return true
		}
	}
	return false
}

// DeleteByEntity removes all permission grants for an entity.
func (r *entityPermissionRepository) DeleteByEntity(ctx context.Context, entityID string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM entity_permissions WHERE entity_id = ?`, entityID)
	if err != nil {
		return fmt.Errorf("deleting entity permissions: %w", err)
	}
	return nil
}

// GetEffectivePermission resolves the effective access for a user on an entity
// by checking all applicable grants (role-based and user-specific).
func (r *entityPermissionRepository) GetEffectivePermission(ctx context.Context, entityID string, role int, userID string) (*EffectivePermission, error) {
	query := `SELECT permission FROM entity_permissions
	          WHERE entity_id = ?
	          AND (
	              (subject_type = 'role' AND CAST(subject_id AS UNSIGNED) <= ?)
	              OR (subject_type = 'user' AND subject_id = ?)
	              OR (subject_type = 'group' AND EXISTS (
	                  SELECT 1 FROM campaign_group_members cgm
	                  WHERE cgm.group_id = CAST(subject_id AS UNSIGNED)
	                  AND cgm.user_id = ?
	              ))
	          )`

	rows, err := r.db.QueryContext(ctx, query, entityID, role, userID, userID)
	if err != nil {
		return nil, fmt.Errorf("querying effective permission: %w", err)
	}
	defer rows.Close()

	ep := &EffectivePermission{}
	for rows.Next() {
		var perm string
		if err := rows.Scan(&perm); err != nil {
			return nil, fmt.Errorf("scanning permission: %w", err)
		}
		switch Permission(perm) {
		case PermView:
			ep.CanView = true
		case PermEdit:
			ep.CanView = true // Edit implies view.
			ep.CanEdit = true
		}
	}
	return ep, rows.Err()
}

// UpdateVisibility sets the visibility mode for an entity.
func (r *entityPermissionRepository) UpdateVisibility(ctx context.Context, entityID string, visibility VisibilityMode) error {
	// Leaving custom for the default rules on a page that is not private
	// opens it to every player: a reveal, unless a grant already let every
	// player in. Callers switch visibility before clearing the old grants,
	// so they are still there to ask. revealed_at is assigned before
	// visibility so it reads the stored mode.
	query := `UPDATE entities SET revealed_at = IF(visibility = 'custom' AND ? = 'default' AND is_private = 0
	              AND NOT EXISTS (SELECT 1 FROM entity_permissions ep WHERE ep.entity_id = entities.id
	                  AND (ep.subject_type = 'public' OR (ep.subject_type = 'role' AND CAST(ep.subject_id AS UNSIGNED) <= ?))), ?, revealed_at),
	          visibility = ?, updated_at = NOW() WHERE id = ?`
	result, err := r.db.ExecContext(ctx, query, visibility, permissions.RolePlayer, revealTime(time.Time{}), visibility, entityID)
	if err != nil {
		return fmt.Errorf("updating entity visibility: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("checking rows affected: %w", err)
	}
	if rows == 0 {
		// Without clientFoundRows MariaDB counts changed rows, not matched
		// ones: the same visibility within the same second as the entity's
		// last write changes nothing and reports zero. Only a missing row is
		// a not-found.
		var exists bool
		if err := r.db.QueryRowContext(ctx,
			`SELECT EXISTS(SELECT 1 FROM entities WHERE id = ?)`, entityID).Scan(&exists); err != nil {
			return fmt.Errorf("checking entity exists: %w", err)
		}
		if !exists {
			return apperror.NewNotFound("entity not found")
		}
	}
	return nil
}

// ftOperatorReplacer turns each character the FULLTEXT boolean parser reads as
// an operator into a space. The index breaks words on the same characters, so
// a space keeps "Half-Elf" findable by its two words, where dropping the
// hyphen would make one word no page holds. None may reach the parser: it
// would change what is searched for, and a stray one (an "@" outside a
// proximity phrase) is a syntax error.
var ftOperatorReplacer = strings.NewReplacer(
	"+", " ", "-", " ", ">", " ", "<", " ",
	"(", " ", ")", " ", "~", " ", "*", " ", "\"", " ", "@", " ",
)

// fulltextLongEnough says a query is long enough to match with FULLTEXT.
// It counts characters, not bytes: two Cyrillic letters are four bytes but
// one word too short for the FULLTEXT index (innodb_ft_min_token_size is 3),
// so matching them there finds nothing that LIKE would find.
func fulltextLongEnough(query string) bool {
	return utf8.RuneCountInString(query) >= 4
}

// stripFTOperators returns the query's words, single-spaced, with FULLTEXT
// boolean operators taken out. It is empty when the query held nothing else.
func stripFTOperators(query string) string {
	return strings.Join(strings.Fields(ftOperatorReplacer.Replace(query)), " ")
}

// ListNames returns lightweight name entries for auto-linking, including entity
// aliases as separate rows. Only returns names >= 3 chars. Sorted by name
// length DESC so longer names match first (prevents "King" matching before
// "King Arthur"). Alias entries have IsAlias=true.
func (r *entityRepository) ListNames(ctx context.Context, campaignID string, role int, userID string) ([]EntityNameEntry, error) {
	where := "WHERE e.campaign_id = ? AND CHAR_LENGTH(e.name) >= 3" + shopGoodClause(ShopGoodsHide)
	args := []any{campaignID}

	visFilter, visArgs := visibilityFilter(role, userID)
	where += visFilter
	args = append(args, visArgs...)

	// UNION entity names with aliases. Aliases get is_alias=1.
	aliasWhere := "WHERE e.campaign_id = ? AND CHAR_LENGTH(ea.alias) >= 3" + shopGoodClause(ShopGoodsHide)
	aliasArgs := []any{campaignID}
	aliasArgs = append(aliasArgs, visArgs...)

	query := fmt.Sprintf(`
		SELECT id, name, slug, type_name, type_icon, type_slug, is_alias FROM (
			SELECT e.id, e.name AS name, e.slug, et.name AS type_name, et.icon AS type_icon, et.slug AS type_slug, 0 AS is_alias
			FROM entities e
			INNER JOIN entity_types et ON et.id = e.entity_type_id
			%s
			UNION ALL
			SELECT e.id, ea.alias AS name, e.slug, et.name AS type_name, et.icon AS type_icon, et.slug AS type_slug, 1 AS is_alias
			FROM entity_aliases ea
			INNER JOIN entities e ON e.id = ea.entity_id
			INNER JOIN entity_types et ON et.id = e.entity_type_id
			%s %s
		) combined
		ORDER BY CHAR_LENGTH(name) DESC, name`, where, aliasWhere, visFilter)

	allArgs := append(args, aliasArgs...)
	rows, err := r.db.QueryContext(ctx, query, allArgs...)
	if err != nil {
		return nil, fmt.Errorf("listing entity names: %w", err)
	}
	defer rows.Close()

	var entries []EntityNameEntry
	for rows.Next() {
		var entry EntityNameEntry
		var isAlias int
		if err := rows.Scan(&entry.ID, &entry.Name, &entry.Slug, &entry.TypeName, &entry.TypeIcon, &entry.TypeSlug, &isAlias); err != nil {
			return nil, fmt.Errorf("scanning entity name: %w", err)
		}
		entry.IsAlias = isAlias == 1
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

// ListAliases returns all aliases for a given entity, ordered alphabetically.
func (r *entityRepository) ListAliases(ctx context.Context, entityID string) ([]EntityAlias, error) {
	query := `SELECT id, entity_id, alias, created_at FROM entity_aliases WHERE entity_id = ? ORDER BY alias`
	rows, err := r.db.QueryContext(ctx, query, entityID)
	if err != nil {
		return nil, fmt.Errorf("listing aliases: %w", err)
	}
	defer rows.Close()

	var aliases []EntityAlias
	for rows.Next() {
		var a EntityAlias
		if err := rows.Scan(&a.ID, &a.EntityID, &a.Alias, &a.CreatedAt); err != nil {
			return nil, fmt.Errorf("scanning alias: %w", err)
		}
		aliases = append(aliases, a)
	}
	return aliases, rows.Err()
}

// SetAliases replaces all aliases for an entity. Deletes existing and batch
// inserts new ones. Caller must validate alias count and length limits.
func (r *entityRepository) SetAliases(ctx context.Context, entityID string, aliases []string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin alias tx: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `DELETE FROM entity_aliases WHERE entity_id = ?`, entityID); err != nil {
		return fmt.Errorf("deleting old aliases: %w", err)
	}

	if len(aliases) > 0 {
		stmt, err := tx.PrepareContext(ctx, `INSERT INTO entity_aliases (entity_id, alias) VALUES (?, ?)`)
		if err != nil {
			return fmt.Errorf("preparing alias insert: %w", err)
		}
		defer func() { _ = stmt.Close() }()

		for _, alias := range aliases {
			if _, err := stmt.ExecContext(ctx, entityID, alias); err != nil {
				return fmt.Errorf("inserting alias %q: %w", alias, err)
			}
		}
	}

	return tx.Commit()
}

// FindMentionSources returns the pages of a campaign whose entry_html carries
// an @mention, with that text. Respects visibility filtering, so a viewer only
// gets pages they can open.
func (r *entityRepository) FindMentionSources(ctx context.Context, campaignID string, role int, userID string) ([]MentionSource, error) {
	where := `WHERE e.campaign_id = ? AND e.entry_html LIKE '%data-mention-id=%'`
	args := []any{campaignID}

	visFilter, visArgs := visibilityFilter(role, userID)
	where += visFilter
	args = append(args, visArgs...)

	query := fmt.Sprintf(`SELECT e.id, e.entry_html, e.entity_type_id, e.owner_user_id, e.playable FROM entities e %s`, where)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("finding mention sources: %w", err)
	}
	defer rows.Close()

	var sources []MentionSource
	for rows.Next() {
		var src MentionSource
		var entryHTML *string
		if err := rows.Scan(&src.ID, &entryHTML, &src.EntityTypeID, &src.OwnerUserID, &src.Playable); err != nil {
			return nil, fmt.Errorf("scanning mention source: %w", err)
		}
		if entryHTML == nil {
			continue
		}
		src.EntryHTML = *entryHTML
		sources = append(sources, src)
	}
	return sources, rows.Err()
}

// mentionPagesChunk bounds one lookup's IN list, so a campaign with a great
// many linked pages never builds a statement the server refuses.
const mentionPagesChunk = 1000

// FindMentionPages returns, of the given ids, the pages of this campaign the
// viewer may see, with their category's name, icon and colour.
//
// SECURITY-SENSITIVE: a mention id is whatever a page's text carries, so it
// can name a page of another campaign, a page in the trash or a page hidden
// from the viewer. The campaign term and visibilityFilter are what keep such
// a page's name from being returned.
func (r *entityRepository) FindMentionPages(ctx context.Context, campaignID string, ids []string, role int, userID string) (map[string]MentionPage, error) {
	pages := make(map[string]MentionPage, len(ids))
	for start := 0; start < len(ids); start += mentionPagesChunk {
		chunk := ids[start:min(start+mentionPagesChunk, len(ids))]

		placeholders := make([]string, len(chunk))
		args := []any{campaignID}
		for i, id := range chunk {
			placeholders[i] = "?"
			args = append(args, id)
		}
		query := `SELECT e.id, e.name, e.slug, COALESCE(et.name, ''), COALESCE(et.icon, 'fa-file'), COALESCE(et.color, '#6b7280')
		          FROM entities e
		          LEFT JOIN entity_types et ON et.id = e.entity_type_id
		          WHERE e.campaign_id = ? AND e.id IN (` + strings.Join(placeholders, ", ") + `)`
		visFilter, visArgs := visibilityFilter(role, userID)
		query += visFilter
		args = append(args, visArgs...)

		if err := r.scanMentionPages(ctx, query, args, pages); err != nil {
			return nil, err
		}
	}
	return pages, nil
}

// scanMentionPages runs one FindMentionPages lookup and adds its rows to pages.
func (r *entityRepository) scanMentionPages(ctx context.Context, query string, args []any, pages map[string]MentionPage) error {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("finding mention pages: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var p MentionPage
		if err := rows.Scan(&p.ID, &p.Name, &p.Slug, &p.TypeName, &p.TypeIcon, &p.TypeColor); err != nil {
			return fmt.Errorf("scanning mention page: %w", err)
		}
		pages[p.ID] = p
	}
	return rows.Err()
}

// ReassignOwner moves a guest's characters in one campaign to the account
// they merged into.
func (r *entityRepository) ReassignOwner(ctx context.Context, campaignID, fromUserID, toUserID string) (int64, error) {
	res, err := r.db.ExecContext(ctx,
		`UPDATE entities SET owner_user_id = ? WHERE campaign_id = ? AND owner_user_id = ?`,
		toUserID, campaignID, fromUserID)
	if err != nil {
		return 0, fmt.Errorf("reassigning entity owners: %w", err)
	}
	return res.RowsAffected()
}

// ClearOwnerForUser unlinks every page assigned to a deleted account, so
// their characters stay in the campaign with no player attached.
func (r *entityRepository) ClearOwnerForUser(ctx context.Context, userID string) (int64, error) {
	res, err := r.db.ExecContext(ctx, `UPDATE entities SET owner_user_id = NULL WHERE owner_user_id = ?`, userID)
	if err != nil {
		return 0, fmt.Errorf("clearing entity owners: %w", err)
	}
	return res.RowsAffected()
}

// ReleaseOwned clears the user's claim on every page they hold in one
// campaign and marks each playable, so it joins "Free to pick" for the owner
// to hand on. It returns the names of the live ones; a trashed character is
// released too, so restoring it later does not bring back a claim held by
// someone who has gone. The pages are read and written in one transaction so
// a claim made in between is not lost.
func (r *entityRepository) ReleaseOwned(ctx context.Context, campaignID, userID string) ([]string, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("starting release: %w", err)
	}
	defer tx.Rollback()

	rows, err := tx.QueryContext(ctx,
		`SELECT name, deleted_at IS NULL FROM entities
		 WHERE campaign_id = ? AND owner_user_id = ? ORDER BY name FOR UPDATE`, campaignID, userID)
	if err != nil {
		return nil, fmt.Errorf("listing claimed pages: %w", err)
	}
	var names []string
	for rows.Next() {
		var name string
		var live bool
		if err := rows.Scan(&name, &live); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scanning claimed page: %w", err)
		}
		if live {
			names = append(names, name)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	if _, err := tx.ExecContext(ctx,
		`UPDATE entities SET owner_user_id = NULL, playable = 1, updated_at = NOW()
		 WHERE campaign_id = ? AND owner_user_id = ?`, campaignID, userID); err != nil {
		return nil, fmt.Errorf("releasing claimed pages: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("committing release: %w", err)
	}
	return names, nil
}

// ClaimedNames names the live pages the user holds in each of the given
// campaigns, in name order, for the Leave box's "who goes back to the table".
func (r *entityRepository) ClaimedNames(ctx context.Context, userID string, campaignIDs []string) (map[string][]string, error) {
	out := map[string][]string{}
	if len(campaignIDs) == 0 {
		return out, nil
	}
	marks := strings.TrimSuffix(strings.Repeat("?,", len(campaignIDs)), ",")
	args := []any{userID}
	for _, id := range campaignIDs {
		args = append(args, id)
	}
	rows, err := r.db.QueryContext(ctx,
		`SELECT campaign_id, name FROM entities
		 WHERE owner_user_id = ? AND deleted_at IS NULL AND campaign_id IN (`+marks+`)
		 ORDER BY name`, args...)
	if err != nil {
		return nil, fmt.Errorf("listing claimed names: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var cid, name string
		if err := rows.Scan(&cid, &name); err != nil {
			return nil, fmt.Errorf("scanning claimed name: %w", err)
		}
		out[cid] = append(out[cid], name)
	}
	return out, rows.Err()
}

// ReleaseOne clears the user's claim on one page and marks it playable, as
// ReleaseOwned does for every page they hold, so it joins "Free to pick". The
// owner is part of the match: a page that changed hands in between is left
// alone. It reports whether a page was released.
func (r *entityRepository) ReleaseOne(ctx context.Context, campaignID, entityID, userID string) (bool, error) {
	res, err := r.db.ExecContext(ctx,
		`UPDATE entities SET owner_user_id = NULL, playable = 1, updated_at = NOW()
		 WHERE id = ? AND campaign_id = ? AND owner_user_id = ?`, entityID, campaignID, userID)
	if err != nil {
		return false, fmt.Errorf("releasing claimed page: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("releasing claimed page: %w", err)
	}
	return n > 0, nil
}

// HideShared moves the page to the default rules as private. The grant to the
// Owner role adds nobody, and marks the page as one that was shared even when
// its own grants were none or go away with the people they named: without it
// ShowShared would take the page for an ordinary private one and open it to
// every player.
func (r *entityPermissionRepository) HideShared(ctx context.Context, entityID string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO entity_permissions (entity_id, subject_type, subject_id, permission) VALUES (?, 'role', ?, 'view')
		 ON DUPLICATE KEY UPDATE permission = permission`,
		entityID, strconv.Itoa(permissions.RoleOwner)); err != nil {
		return fmt.Errorf("marking a hidden shared page: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE entities SET visibility = 'default', is_private = 1, updated_at = NOW() WHERE id = ?`, entityID); err != nil {
		return fmt.Errorf("hiding a shared page: %w", err)
	}
	return tx.Commit()
}

// ShowShared puts a page hidden by HideShared back to its own grants. The
// page is a reveal to the people they name, who could not see it until now.
func (r *entityPermissionRepository) ShowShared(ctx context.Context, entityID string) (bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("beginning transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx,
		`UPDATE entities SET
		     revealed_at = IF(EXISTS (SELECT 1 FROM entity_permissions ep WHERE ep.entity_id = entities.id
		         AND (ep.subject_type <> 'role' OR CAST(ep.subject_id AS UNSIGNED) < ?)), ?, revealed_at),
		     visibility = 'custom', is_private = 0, updated_at = NOW()
		 WHERE id = ? AND visibility = 'default' AND is_private = 1
		   AND EXISTS (SELECT 1 FROM entity_permissions held WHERE held.entity_id = entities.id)`,
		permissions.RoleOwner, revealTime(time.Time{}), entityID)
	if err != nil {
		return false, fmt.Errorf("showing a shared page again: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return false, err
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM entity_permissions WHERE entity_id = ? AND subject_type = 'role' AND subject_id = ? AND permission = 'view'`,
		entityID, strconv.Itoa(permissions.RoleOwner)); err != nil {
		return false, fmt.Errorf("clearing the hidden mark: %w", err)
	}
	return true, tx.Commit()
}

// DropUserGrants removes the named users' view grants on an entity. An edit
// grant was given on purpose elsewhere and stays.
func (r *entityPermissionRepository) DropUserGrants(ctx context.Context, entityID string, userIDs []string) error {
	args := []any{entityID}
	for _, id := range userIDs {
		args = append(args, id)
	}
	_, err := r.db.ExecContext(ctx, `DELETE FROM entity_permissions WHERE entity_id = ? AND subject_type = 'user' AND permission = 'view'
		AND subject_id IN (?`+strings.Repeat(",?", len(userIDs)-1)+`)`, args...)
	if err != nil {
		return fmt.Errorf("dropping user grants: %w", err)
	}
	return nil
}
