package relations

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/database"
)

// RelationRepository defines the data access contract for entity relations.
// One repository per aggregate root; all SQL lives here.
type RelationRepository interface {
	// Create inserts a new relation row. The relation's ID is set on the
	// struct after insert.
	Create(ctx context.Context, rel *Relation) error

	// FindByID retrieves a single relation by its primary key.
	FindByID(ctx context.Context, id int) (*Relation, error)

	// ListByEntity returns all relations where the given entity is the source,
	// joined with target entity details (name, icon, color, slug, type). The
	// campaignID predicate is defense-in-depth against cross-campaign reads (the
	// handler is the primary IDOR gate).
	ListByEntity(ctx context.Context, campaignID, entityID string) ([]Relation, error)

	// Delete removes a relation by ID.
	Delete(ctx context.Context, id int) error

	// FindReverse finds the reverse relation for a given relation.
	// Used when deleting a relation to also remove its reverse.
	FindReverse(ctx context.Context, sourceEntityID, targetEntityID, relationType string) (*Relation, error)

	// UpdateMetadata updates only the metadata JSON column for a relation.
	UpdateMetadata(ctx context.Context, id int, metadata json.RawMessage) error
	UpdateMetadataIf(ctx context.Context, id int, expected, metadata json.RawMessage) (bool, error)

	// ListByCampaign returns all relations for a campaign with both source and
	// target entity details. Used for the relations graph visualization.
	ListByCampaign(ctx context.Context, campaignID string) ([]GraphRelation, error)
}

// relationRepository implements RelationRepository using MariaDB with
// hand-written SQL. No ORM.
type relationRepository struct {
	db *sql.DB
}

// NewRelationRepository creates a new RelationRepository backed by the
// given database connection.
func NewRelationRepository(db *sql.DB) RelationRepository {
	return &relationRepository{db: db}
}

// Create inserts a new relation into the entity_relations table and sets the
// auto-generated ID on the provided struct.
func (r *relationRepository) Create(ctx context.Context, rel *Relation) error {
	query := `INSERT INTO entity_relations
	           (campaign_id, source_entity_id, target_entity_id, relation_type, reverse_relation_type, created_by, metadata, dm_only)
	           VALUES (?, ?, ?, ?, ?, ?, ?, ?)`

	result, err := database.Q(ctx, r.db).ExecContext(ctx, query,
		rel.CampaignID, rel.SourceEntityID, rel.TargetEntityID,
		rel.RelationType, rel.ReverseRelationType, rel.CreatedBy, nullableJSON(rel.Metadata), rel.DmOnly,
	)
	if err != nil {
		// Check for duplicate relation (same source, target, type).
		if isDuplicateEntry(err) {
			return apperror.NewConflict("this relation already exists between these entities")
		}
		return fmt.Errorf("inserting relation: %w", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return fmt.Errorf("getting last insert id: %w", err)
	}
	rel.ID = int(id)

	return nil
}

// FindByID retrieves a single relation by its primary key.
func (r *relationRepository) FindByID(ctx context.Context, id int) (*Relation, error) {
	query := `SELECT id, campaign_id, source_entity_id, target_entity_id,
	                  relation_type, reverse_relation_type, metadata, dm_only, created_at, created_by
	           FROM entity_relations WHERE id = ?`

	var rel Relation
	var metaBytes []byte
	err := database.Q(ctx, r.db).QueryRowContext(ctx, query, id).Scan(
		&rel.ID, &rel.CampaignID, &rel.SourceEntityID, &rel.TargetEntityID,
		&rel.RelationType, &rel.ReverseRelationType, &metaBytes, &rel.DmOnly, &rel.CreatedAt, &rel.CreatedBy,
	)
	rel.Metadata = metaBytes
	if err == sql.ErrNoRows {
		return nil, apperror.NewNotFound("relation not found")
	}
	if err != nil {
		return nil, fmt.Errorf("querying relation by id: %w", err)
	}
	return &rel, nil
}

// ListByEntity returns all relations originating from the given entity, joined
// with target entity details for display. Ordered by relation type, then by
// target entity name for consistent grouping in the UI.
func (r *relationRepository) ListByEntity(ctx context.Context, campaignID, entityID string) ([]Relation, error) {
	query := `SELECT er.id, er.campaign_id, er.source_entity_id, er.target_entity_id,
	                  er.relation_type, er.reverse_relation_type, er.metadata, er.dm_only,
	                  er.created_at, er.created_by,
	                  e.name, COALESCE(et.icon, 'fa-file'), COALESCE(et.color, '#6b7280'),
	                  e.slug, COALESCE(et.name, ''), e.shop_good
	           FROM entity_relations er
	           INNER JOIN entities e ON e.id = er.target_entity_id AND e.deleted_at IS NULL AND e.campaign_id = er.campaign_id
	           LEFT JOIN entity_types et ON et.id = e.entity_type_id
	           WHERE er.source_entity_id = ? AND er.campaign_id = ?
	           ORDER BY er.relation_type ASC, e.name ASC`

	rows, err := database.Q(ctx, r.db).QueryContext(ctx, query, entityID, campaignID)
	if err != nil {
		return nil, fmt.Errorf("listing relations by entity: %w", err)
	}
	defer rows.Close()

	var relations []Relation
	for rows.Next() {
		var rel Relation
		var metaBytes []byte
		if err := rows.Scan(
			&rel.ID, &rel.CampaignID, &rel.SourceEntityID, &rel.TargetEntityID,
			&rel.RelationType, &rel.ReverseRelationType, &metaBytes, &rel.DmOnly,
			&rel.CreatedAt, &rel.CreatedBy,
			&rel.TargetEntityName, &rel.TargetEntityIcon, &rel.TargetEntityColor,
			&rel.TargetEntitySlug, &rel.TargetEntityType, &rel.TargetEntityShopGood,
		); err != nil {
			return nil, fmt.Errorf("scanning relation row: %w", err)
		}
		rel.Metadata = metaBytes
		relations = append(relations, rel)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating relation rows: %w", err)
	}

	return relations, nil
}

// Delete removes a relation by ID. Returns not-found if the row doesn't exist.
func (r *relationRepository) Delete(ctx context.Context, id int) error {
	query := `DELETE FROM entity_relations WHERE id = ?`

	result, err := database.Q(ctx, r.db).ExecContext(ctx, query, id)
	if err != nil {
		return fmt.Errorf("deleting relation: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("checking rows affected: %w", err)
	}
	if rowsAffected == 0 {
		return apperror.NewNotFound("relation not found")
	}

	return nil
}

// FindReverse finds the reverse direction of a relation. Given a relation
// A→B with type "parent of", this finds B→A with type "child of" (the
// reverse_relation_type from the forward relation becomes the relation_type
// of the reverse).
func (r *relationRepository) FindReverse(ctx context.Context, sourceEntityID, targetEntityID, relationType string) (*Relation, error) {
	query := `SELECT id, campaign_id, source_entity_id, target_entity_id,
	                  relation_type, reverse_relation_type, created_at, created_by
	           FROM entity_relations
	           WHERE source_entity_id = ? AND target_entity_id = ? AND relation_type = ?`

	var rel Relation
	err := database.Q(ctx, r.db).QueryRowContext(ctx, query, sourceEntityID, targetEntityID, relationType).Scan(
		&rel.ID, &rel.CampaignID, &rel.SourceEntityID, &rel.TargetEntityID,
		&rel.RelationType, &rel.ReverseRelationType, &rel.CreatedAt, &rel.CreatedBy,
	)
	if err == sql.ErrNoRows {
		return nil, nil // No reverse found is not an error.
	}
	if err != nil {
		return nil, fmt.Errorf("finding reverse relation: %w", err)
	}
	return &rel, nil
}

// UpdateMetadata updates only the metadata JSON column for a relation.
func (r *relationRepository) UpdateMetadata(ctx context.Context, id int, metadata json.RawMessage) error {
	query := `UPDATE entity_relations SET metadata = ? WHERE id = ?`

	result, err := r.db.ExecContext(ctx, query, nullableJSON(metadata), id)
	if err != nil {
		return fmt.Errorf("updating relation metadata: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("checking rows affected: %w", err)
	}
	if rowsAffected > 0 {
		return nil
	}
	// MariaDB reports 0 for an UPDATE that matched but changed nothing (the
	// DSN has no clientFoundRows), so zero alone does not mean the relation is gone.
	var exists bool
	if err := r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM entity_relations WHERE id = ?)`, id).Scan(&exists); err != nil {
		return fmt.Errorf("checking relation exists: %w", err)
	}
	if !exists {
		return apperror.NewNotFound("relation not found")
	}

	return nil
}

// UpdateMetadataIf replaces a relation's metadata only while the stored
// value still equals expected, so a read-check-write caller (shop stock)
// can't overwrite a change made since its read. JSON is utf8mb4_bin in
// MariaDB, so the comparison is byte-exact. Reports whether it wrote.
func (r *relationRepository) UpdateMetadataIf(ctx context.Context, id int, expected, metadata json.RawMessage) (bool, error) {
	// <=> so a listing with no metadata yet (NULL) can be guarded too.
	query := `UPDATE entity_relations SET metadata = ? WHERE id = ? AND metadata <=> ?`
	result, err := r.db.ExecContext(ctx, query, nullableJSON(metadata), id, nullableJSON(expected))
	if err != nil {
		return false, fmt.Errorf("updating relation metadata: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("checking rows affected: %w", err)
	}
	return n == 1, nil
}

// ListTextMetadata implements TextMetadataStore.
func (r *relationRepository) ListTextMetadata(ctx context.Context) (map[int]json.RawMessage, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, metadata FROM entity_relations WHERE metadata LIKE '"%'`)
	if err != nil {
		return nil, fmt.Errorf("listing text metadata: %w", err)
	}
	defer rows.Close()
	out := map[int]json.RawMessage{}
	for rows.Next() {
		var id int
		var raw []byte
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, fmt.Errorf("scanning text metadata: %w", err)
		}
		out[id] = raw
	}
	return out, rows.Err()
}

// nullableJSON returns nil for empty/null JSON, or the raw bytes otherwise.
func nullableJSON(data json.RawMessage) any {
	if len(data) == 0 || string(data) == "null" {
		return nil
	}
	return []byte(data)
}

// isDuplicateEntry checks if a MySQL/MariaDB error is a duplicate key violation.
// Error code 1062 is ER_DUP_ENTRY for unique constraint violations.
func isDuplicateEntry(err error) bool {
	return err != nil && strings.Contains(err.Error(), "Duplicate entry")
}

// ListByCampaign returns all relations for a campaign with both source and
// target entity details. Only returns "forward" relations (avoids returning
// both A→B and B→A for the same relation pair) by using source_entity_id < target_entity_id.
func (r *relationRepository) ListByCampaign(ctx context.Context, campaignID string) ([]GraphRelation, error) {
	query := `SELECT er.source_entity_id, er.target_entity_id, er.relation_type, er.dm_only,
	                  es.name, COALESCE(ets.icon, 'fa-file'), COALESCE(ets.color, '#6b7280'),
	                  es.slug, COALESCE(ets.name, ''),
	                  et.name, COALESCE(ett.icon, 'fa-file'), COALESCE(ett.color, '#6b7280'),
	                  et.slug, COALESCE(ett.name, '')
	           FROM entity_relations er
	           INNER JOIN entities es ON es.id = er.source_entity_id AND es.deleted_at IS NULL AND es.campaign_id = er.campaign_id
	           INNER JOIN entities et ON et.id = er.target_entity_id AND et.deleted_at IS NULL AND et.campaign_id = er.campaign_id
	           LEFT JOIN entity_types ets ON ets.id = es.entity_type_id
	           LEFT JOIN entity_types ett ON ett.id = et.entity_type_id
	           WHERE er.campaign_id = ?
	             AND er.source_entity_id < er.target_entity_id
	             AND es.shop_good = 0 AND et.shop_good = 0
	           ORDER BY er.relation_type ASC`

	rows, err := r.db.QueryContext(ctx, query, campaignID)
	if err != nil {
		return nil, fmt.Errorf("listing relations by campaign: %w", err)
	}
	defer rows.Close()

	var result []GraphRelation
	for rows.Next() {
		var gr GraphRelation
		if err := rows.Scan(
			&gr.SourceEntityID, &gr.TargetEntityID, &gr.RelationType, &gr.DmOnly,
			&gr.SourceEntityName, &gr.SourceEntityIcon, &gr.SourceEntityColor,
			&gr.SourceEntitySlug, &gr.SourceEntityType,
			&gr.TargetEntityName, &gr.TargetEntityIcon, &gr.TargetEntityColor,
			&gr.TargetEntitySlug, &gr.TargetEntityType,
		); err != nil {
			return nil, fmt.Errorf("scanning graph relation: %w", err)
		}
		result = append(result, gr)
	}
	return result, rows.Err()
}
