package maps

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// MapRepository defines persistence operations for maps and markers.
type MapRepository interface {
	// Map CRUD.
	CreateMap(ctx context.Context, m *Map) error
	GetMap(ctx context.Context, id string) (*Map, error)
	UpdateMap(ctx context.Context, m *Map) error
	DeleteMap(ctx context.Context, id string) error
	ListMaps(ctx context.Context, campaignID string) ([]Map, error)

	// The campaign Trash (map_trash_repository.go). Every read above leaves
	// a trashed map out; DeleteMap is the purge's final delete.
	TrashMap(ctx context.Context, campaignID, id string, at time.Time) error
	RestoreMap(ctx context.Context, campaignID, id string) error
	ListTrashedMaps(ctx context.Context, campaignID string) ([]TrashedMap, error)
	ListMapsTrashedBefore(ctx context.Context, cutoff time.Time) ([]TrashedMap, error)
	SearchMaps(ctx context.Context, campaignID, query string) ([]Map, error)

	// Campaign-wide map look. GetCampaignFrame returns "" when the campaign has
	// never chosen, so the caller applies the default in one place.
	GetCampaignFrame(ctx context.Context, campaignID string) (string, error)
	SetCampaignFrame(ctx context.Context, campaignID, frame string) error

	// Marker CRUD.
	CreateMarker(ctx context.Context, mk *Marker) error
	GetMarker(ctx context.Context, id string) (*Marker, error)
	UpdateMarker(ctx context.Context, mk *Marker) error
	DeleteMarker(ctx context.Context, id string) error
	ListMarkers(ctx context.Context, mapID string, role int, userID string) ([]Marker, error)
	// ListLinkSourceMaps returns the ids of the campaign's maps that carry at
	// least one pin opening another map, unfiltered: the caller reads each
	// map's pins through the viewer's own marker filtering.
	ListLinkSourceMaps(ctx context.Context, campaignID string) ([]string, error)
	// ListMapsPinningEntity returns the ids of the campaign's maps that carry
	// a pin on entityID, and ListMapsLinkingTo those that carry a pin opening
	// mapID, both unfiltered and in the campaign's map order: the caller reads
	// each map's pins through the viewer's own marker filtering.
	ListMapsPinningEntity(ctx context.Context, campaignID, entityID string) ([]string, error)
	ListMapsLinkingTo(ctx context.Context, campaignID, mapID string) ([]string, error)
}

// mapRepo is the MariaDB implementation of MapRepository.
type mapRepo struct {
	db *sql.DB
}

// NewMapRepository creates a new MariaDB-backed map repository.
func NewMapRepository(db *sql.DB) MapRepository {
	return &mapRepo{db: db}
}

// mapCols is the column list for map queries.
const mapCols = `id, campaign_id, name, description, image_id,
       image_width, image_height, background_color, display_settings, sort_order, created_at, updated_at`

// scanMap reads a row into a Map struct. background_color and
// display_settings are nullable (most maps follow the campaign's theme and
// defaults); sql.NullString unwraps them.
func scanMap(scanner interface{ Scan(...any) error }) (*Map, error) {
	m := &Map{}
	var bg, display sql.NullString
	err := scanner.Scan(&m.ID, &m.CampaignID, &m.Name, &m.Description, &m.ImageID,
		&m.ImageWidth, &m.ImageHeight, &bg, &display, &m.SortOrder, &m.CreatedAt, &m.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if bg.Valid {
		s := bg.String
		m.BackgroundColor = &s
	}
	if display.Valid {
		m.Display = ParseDisplaySettings(&display.String)
	}
	return m, err
}

// displayColumn is the value written to maps.display_settings: NULL when the
// map has no settings, else the normalised document.
func displayColumn(d *DisplaySettings) (any, error) {
	if d.IsEmpty() {
		return nil, nil
	}
	b, err := json.Marshal(d)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

// CreateMap inserts a new map.
func (r *mapRepo) CreateMap(ctx context.Context, m *Map) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO maps (id, campaign_id, name, description, image_id,
		        image_width, image_height, background_color, sort_order)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, m.CampaignID, m.Name, m.Description, m.ImageID,
		m.ImageWidth, m.ImageHeight, m.BackgroundColor, m.SortOrder,
	)
	return err
}

// GetMap returns a single map by ID.
func (r *mapRepo) GetMap(ctx context.Context, id string) (*Map, error) {
	return scanMap(r.db.QueryRowContext(ctx,
		`SELECT `+mapCols+` FROM maps WHERE id = ? AND deleted_at IS NULL`, id))
}

// UpdateMap modifies an existing map.
func (r *mapRepo) UpdateMap(ctx context.Context, m *Map) error {
	display, err := displayColumn(m.Display)
	if err != nil {
		return fmt.Errorf("encode display settings: %w", err)
	}
	_, err = r.db.ExecContext(ctx,
		`UPDATE maps SET name = ?, description = ?, image_id = ?,
		        image_width = ?, image_height = ?, background_color = ?,
		        display_settings = ?
		 WHERE id = ?`,
		m.Name, m.Description, m.ImageID,
		m.ImageWidth, m.ImageHeight, m.BackgroundColor, display, m.ID,
	)
	return err
}

// GetCampaignFrame returns the campaign's chosen frame, or "" when the
// campaign has no row (it has never chosen).
func (r *mapRepo) GetCampaignFrame(ctx context.Context, campaignID string) (string, error) {
	var frame string
	err := r.db.QueryRowContext(ctx,
		`SELECT frame_style FROM map_campaign_settings WHERE campaign_id = ?`, campaignID).Scan(&frame)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return frame, err
}

// SetCampaignFrame upserts the campaign's frame.
func (r *mapRepo) SetCampaignFrame(ctx context.Context, campaignID, frame string) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO map_campaign_settings (campaign_id, frame_style) VALUES (?, ?)
		 ON DUPLICATE KEY UPDATE frame_style = VALUES(frame_style)`, campaignID, frame)
	return err
}

// DeleteMap removes a map and all its markers (cascaded by FK) for good.
func (r *mapRepo) DeleteMap(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM maps WHERE id = ?`, id)
	return err
}

// ListMaps returns all maps for a campaign, ordered by sort_order.
func (r *mapRepo) ListMaps(ctx context.Context, campaignID string) ([]Map, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+mapCols+` FROM maps WHERE campaign_id = ? AND deleted_at IS NULL ORDER BY sort_order, name`,
		campaignID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []Map
	for rows.Next() {
		m, err := scanMap(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, *m)
	}
	return result, rows.Err()
}

// markerCols is the column list for marker queries (with entity join fields).
const markerCols = `m.id, m.map_id, m.name, m.description,
       m.x, m.y, m.icon, m.color, m.pin_category,
       m.entity_id, lm.id, m.visibility, m.visibility_rules,
       m.created_by, m.foundry_id, m.created_at, m.updated_at,
       COALESCE(ent.name, ''), COALESCE(et.icon, ''),
       CASE WHEN lm.deleted_at IS NULL THEN COALESCE(lm.name, '') ELSE '' END`

// markerJoins is the JOIN clause for entity and linked-map display data. The
// linked map and the linked page are joined only within the pin's own
// campaign, and the map id is read from that join, so a link that somehow
// named another campaign's map or page reads as no link at all rather than
// carrying its name out. A map in the Trash has unreachable pins, but a pin
// opening it keeps its link: editing that pin must not drop the link a
// Restore would bring back. Its name is left out meanwhile, which is what
// keeps the page from offering to open it.
const markerJoins = `JOIN maps src ON src.id = m.map_id AND src.deleted_at IS NULL
     LEFT JOIN entities ent ON ent.id = m.entity_id AND ent.campaign_id = src.campaign_id AND ent.deleted_at IS NULL
     LEFT JOIN entity_types et ON et.id = ent.entity_type_id
     LEFT JOIN maps lm ON lm.id = m.linked_map_id AND lm.campaign_id = src.campaign_id`

// scanMarker reads a row into a Marker struct.
func scanMarker(scanner interface{ Scan(...any) error }) (*Marker, error) {
	mk := &Marker{}
	err := scanner.Scan(&mk.ID, &mk.MapID, &mk.Name, &mk.Description,
		&mk.X, &mk.Y, &mk.Icon, &mk.Color, &mk.PinCategory,
		&mk.EntityID, &mk.LinkedMapID, &mk.Visibility, &mk.VisibilityRules,
		&mk.CreatedBy, &mk.FoundryID, &mk.CreatedAt, &mk.UpdatedAt,
		&mk.EntityName, &mk.EntityIcon, &mk.LinkedMapName)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return mk, err
}

// ErrPartyTaken is returned by CreateMarker and UpdateMarker when a party pin
// would be the map's second.
var ErrPartyTaken = errors.New("map already has a party pin")

// CreateMarker inserts a new marker. A party pin is written under a lock on
// its map row (see writeMarker), so two at once cannot both be the party.
func (r *mapRepo) CreateMarker(ctx context.Context, mk *Marker) error {
	return r.writeMarker(ctx, mk, func(ex sqlExec) error {
		_, err := ex.ExecContext(ctx,
			`INSERT INTO map_markers (id, map_id, name, description,
			        x, y, icon, color, pin_category, entity_id, linked_map_id, visibility, visibility_rules, created_by, foundry_id)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			mk.ID, mk.MapID, mk.Name, mk.Description,
			mk.X, mk.Y, mk.Icon, mk.Color, mk.PinCategory, mk.EntityID, mk.LinkedMapID, mk.Visibility,
			mk.VisibilityRules, mk.CreatedBy, mk.FoundryID,
		)
		return err
	})
}

// sqlExec is what a marker write needs from the database or a transaction.
type sqlExec interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// writeMarker runs write directly, or, for a party pin, inside a transaction
// that first locks the map row and checks no other pin on it is the party.
// The lock serialises party writes per map, so the one-party rule holds
// under concurrent saves without a unique index.
func (r *mapRepo) writeMarker(ctx context.Context, mk *Marker, write func(sqlExec) error) error {
	if mk.PinCategory == nil || *mk.PinCategory != "party" {
		return write(r.db)
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var locked string
	if err := tx.QueryRowContext(ctx, `SELECT id FROM maps WHERE id = ? FOR UPDATE`, mk.MapID).Scan(&locked); err != nil {
		return err
	}
	var others int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM map_markers WHERE map_id = ? AND pin_category = 'party' AND id <> ?`,
		mk.MapID, mk.ID).Scan(&others); err != nil {
		return err
	}
	if others > 0 {
		return ErrPartyTaken
	}
	if err := write(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// GetMarker returns a single marker by ID.
func (r *mapRepo) GetMarker(ctx context.Context, id string) (*Marker, error) {
	return scanMarker(r.db.QueryRowContext(ctx,
		`SELECT `+markerCols+`
		 FROM map_markers m `+markerJoins+`
		 WHERE m.id = ?`, id))
}

// UpdateMarker modifies an existing marker.
func (r *mapRepo) UpdateMarker(ctx context.Context, mk *Marker) error {
	return r.writeMarker(ctx, mk, func(ex sqlExec) error {
		return r.updateMarkerRow(ctx, ex, mk)
	})
}

func (r *mapRepo) updateMarkerRow(ctx context.Context, ex sqlExec, mk *Marker) error {
	_, err := ex.ExecContext(ctx,
		`UPDATE map_markers SET name = ?, description = ?,
		        x = ?, y = ?, icon = ?, color = ?, pin_category = ?,
		        entity_id = ?, linked_map_id = ?, visibility = ?, visibility_rules = ?,
		        foundry_id = ?
		 WHERE id = ?`,
		mk.Name, mk.Description,
		mk.X, mk.Y, mk.Icon, mk.Color, mk.PinCategory,
		mk.EntityID, mk.LinkedMapID, mk.Visibility, mk.VisibilityRules,
		mk.FoundryID, mk.ID,
	)
	return err
}

// DeleteMarker removes a marker.
func (r *mapRepo) DeleteMarker(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM map_markers WHERE id = ?`, id)
	return err
}

// ListMarkers returns all markers for a map, filtered by role and user.
// Owners see everything. Non-owners see 'everyone' markers (respecting
// visibility_rules allow/deny lists) and 'specific' markers they are
// explicitly allowed to see.
func (r *mapRepo) ListMarkers(ctx context.Context, mapID string, role int, userID string) ([]Marker, error) {
	// Owners see all markers regardless of visibility settings.
	if permissions.CanSeeDmOnly(role) {
		query := `
			SELECT ` + markerCols + `
			FROM map_markers m ` + markerJoins + `
			WHERE m.map_id = ?
			ORDER BY m.name`
		rows, err := r.db.QueryContext(ctx, query, mapID)
		if err != nil {
			return nil, err
		}
		defer rows.Close()

		var result []Marker
		for rows.Next() {
			mk, err := scanMarker(rows)
			if err != nil {
				return nil, err
			}
			result = append(result, *mk)
		}
		return result, rows.Err()
	}

	// Non-owners: 'everyone' + per-player rules, or 'specific' with allowed_users.
	query := `
		SELECT ` + markerCols + `
		FROM map_markers m ` + markerJoins + `
		WHERE m.map_id = ?
		  AND m.visibility != 'dm_only'
		  AND (
		    m.visibility_rules IS NULL
		    OR (
		      NOT JSON_CONTAINS(m.visibility_rules, JSON_QUOTE(?), '$.denied_users')
		      AND (? != '' OR JSON_LENGTH(COALESCE(JSON_EXTRACT(m.visibility_rules, '$.denied_users'), '[]')) = 0)
		      AND (
		        JSON_LENGTH(COALESCE(JSON_EXTRACT(m.visibility_rules, '$.allowed_users'), '[]')) = 0
		        OR JSON_CONTAINS(m.visibility_rules, JSON_QUOTE(?), '$.allowed_users')
		      )
		    )
		  )
		ORDER BY m.name`
	// The second userID param implements permissions.DeniesAnonymous (ADR-049)
	// in SQL: an anonymous (empty) userID can't be proven clear of a non-empty
	// denied_users list, so it's excluded whenever that list is non-empty.
	rows, err := r.db.QueryContext(ctx, query, mapID, userID, userID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []Marker
	for rows.Next() {
		mk, err := scanMarker(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, *mk)
	}
	return result, rows.Err()
}

// ListLinkSourceMaps implements MapRepository.
func (r *mapRepo) ListLinkSourceMaps(ctx context.Context, campaignID string) ([]string, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT DISTINCT m.map_id
		 FROM map_markers m
		 JOIN maps src ON src.id = m.map_id AND src.deleted_at IS NULL
		 WHERE src.campaign_id = ? AND m.linked_map_id IS NOT NULL`, campaignID)
	if err != nil {
		return nil, fmt.Errorf("list linking maps: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan linking map: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// ListMapsPinningEntity implements MapRepository.
func (r *mapRepo) ListMapsPinningEntity(ctx context.Context, campaignID, entityID string) ([]string, error) {
	return r.mapIDs(ctx, "pinning entity",
		`SELECT DISTINCT src.id, src.sort_order, src.name
		 FROM map_markers m
		 JOIN maps src ON src.id = m.map_id AND src.deleted_at IS NULL
		 WHERE src.campaign_id = ? AND m.entity_id = ?
		 ORDER BY src.sort_order, src.name, src.id`, campaignID, entityID)
}

// ListMapsLinkingTo implements MapRepository.
func (r *mapRepo) ListMapsLinkingTo(ctx context.Context, campaignID, mapID string) ([]string, error) {
	return r.mapIDs(ctx, "linking to map",
		`SELECT DISTINCT src.id, src.sort_order, src.name
		 FROM map_markers m
		 JOIN maps src ON src.id = m.map_id AND src.deleted_at IS NULL
		 WHERE src.campaign_id = ? AND m.linked_map_id = ?
		 ORDER BY src.sort_order, src.name, src.id`, campaignID, mapID)
}

// mapIDs runs a query whose first column is a map id (the rest only order it).
func (r *mapRepo) mapIDs(ctx context.Context, what, query string, args ...any) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list maps %s: %w", what, err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id, name string
		var order int
		if err := rows.Scan(&id, &order, &name); err != nil {
			return nil, fmt.Errorf("scan map %s: %w", what, err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// SearchMaps returns maps matching a name query for a campaign.
func (r *mapRepo) SearchMaps(ctx context.Context, campaignID, query string) ([]Map, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+mapCols+` FROM maps
		 WHERE campaign_id = ? AND name LIKE ? AND deleted_at IS NULL
		 ORDER BY name LIMIT 10`,
		campaignID, "%"+strings.NewReplacer("%", "\\%", "_", "\\_").Replace(query)+"%")
	if err != nil {
		return nil, fmt.Errorf("search maps: %w", err)
	}
	defer rows.Close()

	var result []Map
	for rows.Next() {
		m, err := scanMap(rows)
		if err != nil {
			return nil, fmt.Errorf("scan map: %w", err)
		}
		result = append(result, *m)
	}
	return result, rows.Err()
}
