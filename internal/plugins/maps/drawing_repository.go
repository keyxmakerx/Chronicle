package maps

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// DrawingRepository defines persistence for map drawings, tokens, layers, and fog.
type DrawingRepository interface {
	// Drawing CRUD.
	CreateDrawing(ctx context.Context, d *Drawing) error
	GetDrawing(ctx context.Context, id string) (*Drawing, error)
	UpdateDrawing(ctx context.Context, d *Drawing) error
	DeleteDrawing(ctx context.Context, id string) error
	// ListDrawings filters by role AND userID (S1): a non-owner only sees
	// drawings whose visibility_rules admit userID, matching ListMarkers'
	// signature and semantics exactly.
	ListDrawings(ctx context.Context, mapID string, role int, userID string) ([]Drawing, error)
	// ListShadows returns every shadow drawing on a map regardless of its own
	// visibility: a shadow hides what is under it from everyone who cannot see
	// the shadow's author's view, so the rule must not depend on whether this
	// particular viewer was allowed to receive the shadow itself.
	ListShadows(ctx context.Context, mapID string) ([]Drawing, error)

	// Token CRUD.
	CreateToken(ctx context.Context, t *Token) error
	GetToken(ctx context.Context, id string) (*Token, error)
	UpdateToken(ctx context.Context, t *Token, cols []TokenColumn) error
	UpdateTokenPosition(ctx context.Context, id string, x, y float64) error
	DeleteToken(ctx context.Context, id string) error
	ListTokens(ctx context.Context, mapID string, role int) ([]Token, error)

	// Layer CRUD.
	CreateLayer(ctx context.Context, l *Layer) error
	GetLayer(ctx context.Context, id string) (*Layer, error)
	UpdateLayer(ctx context.Context, l *Layer) error
	DeleteLayer(ctx context.Context, id string) error
	ListLayers(ctx context.Context, mapID string) ([]Layer, error)

	// Fog CRUD.
	CreateFog(ctx context.Context, f *FogRegion) error
	GetFog(ctx context.Context, id string) (*FogRegion, error)
	DeleteFog(ctx context.Context, id string) error
	ListFog(ctx context.Context, mapID string) ([]FogRegion, error)
	ResetFog(ctx context.Context, mapID string) error
}

// drawingRepo implements DrawingRepository with MariaDB.
type drawingRepo struct {
	db *sql.DB
}

// NewDrawingRepository creates a new drawing repository.
func NewDrawingRepository(db *sql.DB) DrawingRepository {
	return &drawingRepo{db: db}
}

// --- Drawing ---

// CreateDrawing inserts a new drawing.
func (r *drawingRepo) CreateDrawing(ctx context.Context, d *Drawing) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO map_drawings (id, map_id, layer_id, drawing_type, points,
			stroke_color, stroke_width, fill_color, fill_alpha, text_content,
			font_size, rotation, visibility, visibility_rules, created_by, foundry_id,
			image_id, crop, sort_order)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		d.ID, d.MapID, d.LayerID, d.DrawingType, d.Points,
		d.StrokeColor, d.StrokeWidth, d.FillColor, d.FillAlpha, d.TextContent,
		d.FontSize, d.Rotation, d.Visibility, d.VisibilityRules, d.CreatedBy, d.FoundryID,
		d.ImageID, nullableJSON(d.Crop), d.SortOrder,
	)
	if err != nil {
		return apperror.NewInternal(err)
	}
	return nil
}

// nullableJSON stores an empty RawMessage as SQL NULL; a JSON column rejects
// the empty string.
func nullableJSON(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	return []byte(raw)
}

// GetDrawing retrieves a drawing by ID.
//
// Must select visibility_rules: UpdateDrawing and DeleteDrawing load the row
// through this method before publishing their WebSocket event
// (drawing_service.go), so omitting the column here would publish
// VisibilityRules=nil regardless of what is actually stored.
func (r *drawingRepo) GetDrawing(ctx context.Context, id string) (*Drawing, error) {
	var d Drawing
	var crop []byte
	err := r.db.QueryRowContext(ctx, `
		SELECT id, map_id, layer_id, drawing_type, points, stroke_color,
			stroke_width, fill_color, fill_alpha, text_content, font_size,
			rotation, visibility, visibility_rules, created_by, foundry_id,
			image_id, crop, sort_order, created_at, updated_at
		FROM map_drawings WHERE id = ?`, id,
	).Scan(
		&d.ID, &d.MapID, &d.LayerID, &d.DrawingType, &d.Points,
		&d.StrokeColor, &d.StrokeWidth, &d.FillColor, &d.FillAlpha,
		&d.TextContent, &d.FontSize, &d.Rotation, &d.Visibility, &d.VisibilityRules,
		&d.CreatedBy, &d.FoundryID, &d.ImageID, &crop, &d.SortOrder, &d.CreatedAt, &d.UpdatedAt,
	)
	d.Crop = cropFromColumn(crop)
	if err == sql.ErrNoRows {
		return nil, apperror.NewNotFound("drawing not found: " + id)
	}
	if err != nil {
		return nil, apperror.NewInternal(err)
	}
	return &d, nil
}

// UpdateDrawing updates a drawing.
func (r *drawingRepo) UpdateDrawing(ctx context.Context, d *Drawing) error {
	result, err := r.db.ExecContext(ctx, `
		UPDATE map_drawings SET drawing_type = ?, points = ?, stroke_color = ?, stroke_width = ?,
			fill_color = ?, fill_alpha = ?, text_content = ?, font_size = ?,
			rotation = ?, visibility = ?, image_id = ?, crop = ?, sort_order = ?
		WHERE id = ?`,
		d.DrawingType, d.Points, d.StrokeColor, d.StrokeWidth, d.FillColor, d.FillAlpha,
		d.TextContent, d.FontSize, d.Rotation, d.Visibility,
		d.ImageID, nullableJSON(d.Crop), d.SortOrder, d.ID,
	)
	if err != nil {
		return apperror.NewInternal(err)
	}
	if n, _ := result.RowsAffected(); n == 0 {
		return apperror.NewNotFound("drawing not found: " + d.ID)
	}
	return nil
}

// DeleteDrawing removes a drawing.
func (r *drawingRepo) DeleteDrawing(ctx context.Context, id string) error {
	result, err := r.db.ExecContext(ctx, `DELETE FROM map_drawings WHERE id = ?`, id)
	if err != nil {
		return apperror.NewInternal(err)
	}
	if n, _ := result.RowsAffected(); n == 0 {
		return apperror.NewNotFound("drawing not found: " + id)
	}
	return nil
}

// drawingCols is the shared column list for GetDrawing/ListDrawings scans.
const drawingCols = `id, map_id, layer_id, drawing_type, points, stroke_color,
	stroke_width, fill_color, fill_alpha, text_content, font_size,
	rotation, visibility, visibility_rules, created_by, foundry_id,
	image_id, crop, sort_order, created_at, updated_at`

// scanDrawing scans one row using drawingCols' exact column order. Shared
// by ListDrawings' two branches so the column list and the Scan targets
// can't drift apart from each other.
func scanDrawing(rows *sql.Rows) (Drawing, error) {
	var d Drawing
	var crop []byte
	err := rows.Scan(
		&d.ID, &d.MapID, &d.LayerID, &d.DrawingType, &d.Points,
		&d.StrokeColor, &d.StrokeWidth, &d.FillColor, &d.FillAlpha,
		&d.TextContent, &d.FontSize, &d.Rotation, &d.Visibility, &d.VisibilityRules,
		&d.CreatedBy, &d.FoundryID, &d.ImageID, &crop, &d.SortOrder, &d.CreatedAt, &d.UpdatedAt,
	)
	d.Crop = cropFromColumn(crop)
	return d, err
}

// ListShadows returns the shadow drawings of a map; see the interface.
func (r *drawingRepo) ListShadows(ctx context.Context, mapID string) ([]Drawing, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+drawingCols+`
		 FROM map_drawings WHERE map_id = ? AND drawing_type = 'shadow'
		 ORDER BY created_at ASC`, mapID)
	if err != nil {
		return nil, apperror.NewInternal(err)
	}
	defer rows.Close()

	var drawings []Drawing
	for rows.Next() {
		d, err := scanDrawing(rows)
		if err != nil {
			return nil, apperror.NewInternal(err)
		}
		drawings = append(drawings, d)
	}
	return drawings, rows.Err()
}

// ListDrawings returns all drawings for a map, filtered by role AND user.
// Owners see everything; non-owners see 'everyone'/'specific' drawings whose
// visibility_rules admit userID. This predicate must stay identical to
// ListMarkers' (repository.go), so a marker and a drawing carrying the same
// rule are visible to exactly the same people.
func (r *drawingRepo) ListDrawings(ctx context.Context, mapID string, role int, userID string) ([]Drawing, error) {
	if permissions.CanSeeDmOnly(role) {
		rows, err := r.db.QueryContext(ctx,
			`SELECT `+drawingCols+`
			 FROM map_drawings WHERE map_id = ?
			 ORDER BY created_at ASC`, mapID)
		if err != nil {
			return nil, apperror.NewInternal(err)
		}
		defer rows.Close()

		var drawings []Drawing
		for rows.Next() {
			d, err := scanDrawing(rows)
			if err != nil {
				return nil, apperror.NewInternal(err)
			}
			drawings = append(drawings, d)
		}
		return drawings, rows.Err()
	}

	rows, err := r.db.QueryContext(ctx,
		`SELECT `+drawingCols+`
		 FROM map_drawings
		 WHERE map_id = ?
		   AND visibility != 'dm_only'
		   AND (
		     visibility_rules IS NULL
		     OR (
		       NOT JSON_CONTAINS(visibility_rules, JSON_QUOTE(?), '$.denied_users')
		       AND (? != '' OR JSON_LENGTH(COALESCE(JSON_EXTRACT(visibility_rules, '$.denied_users'), '[]')) = 0)
		       AND (
		         JSON_LENGTH(COALESCE(JSON_EXTRACT(visibility_rules, '$.allowed_users'), '[]')) = 0
		         OR JSON_CONTAINS(visibility_rules, JSON_QUOTE(?), '$.allowed_users')
		       )
		     )
		   )
		 ORDER BY created_at ASC`, mapID, userID, userID, userID)
	if err != nil {
		return nil, apperror.NewInternal(err)
	}
	defer rows.Close()

	var drawings []Drawing
	for rows.Next() {
		d, err := scanDrawing(rows)
		if err != nil {
			return nil, apperror.NewInternal(err)
		}
		drawings = append(drawings, d)
	}
	return drawings, rows.Err()
}

// --- Token ---

// CreateToken inserts a new token.
func (r *drawingRepo) CreateToken(ctx context.Context, t *Token) error {
	statusJSON, _ := json.Marshal(t.StatusEffects)
	flagsJSON, _ := json.Marshal(t.Flags)
	if len(statusJSON) == 0 {
		statusJSON = []byte("null")
	}
	if len(flagsJSON) == 0 {
		flagsJSON = []byte("null")
	}

	_, err := r.db.ExecContext(ctx, `
		INSERT INTO map_tokens (id, map_id, layer_id, entity_id, name, image_path,
			x, y, width, height, rotation, scale, is_hidden, is_locked,
			bar1_value, bar1_max, bar2_value, bar2_max,
			aura_radius, aura_color, light_radius, light_dim_radius, light_color,
			vision_enabled, vision_range, elevation, sort_order,
			status_effects, flags, foundry_id, created_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.ID, t.MapID, t.LayerID, t.EntityID, t.Name, t.ImagePath,
		t.X, t.Y, t.Width, t.Height, t.Rotation, t.Scale, t.IsHidden, t.IsLocked,
		t.Bar1Value, t.Bar1Max, t.Bar2Value, t.Bar2Max,
		t.AuraRadius, t.AuraColor, t.LightRadius, t.LightDimRadius, t.LightColor,
		t.VisionEnabled, t.VisionRange, t.Elevation, t.SortOrder,
		statusJSON, flagsJSON, t.FoundryID, t.CreatedBy,
	)
	if err != nil {
		return apperror.NewInternal(err)
	}
	return nil
}

// GetToken retrieves a token by ID.
func (r *drawingRepo) GetToken(ctx context.Context, id string) (*Token, error) {
	var t Token
	var statusJSON, flagsJSON []byte
	err := r.db.QueryRowContext(ctx, `
		SELECT id, map_id, layer_id, entity_id, name, image_path,
			x, y, width, height, rotation, scale, is_hidden, is_locked,
			bar1_value, bar1_max, bar2_value, bar2_max,
			aura_radius, aura_color, light_radius, light_dim_radius, light_color,
			vision_enabled, vision_range, elevation, sort_order,
			status_effects, flags, foundry_id, created_by, created_at, updated_at
		FROM map_tokens WHERE id = ?`, id,
	).Scan(
		&t.ID, &t.MapID, &t.LayerID, &t.EntityID, &t.Name, &t.ImagePath,
		&t.X, &t.Y, &t.Width, &t.Height, &t.Rotation, &t.Scale, &t.IsHidden, &t.IsLocked,
		&t.Bar1Value, &t.Bar1Max, &t.Bar2Value, &t.Bar2Max,
		&t.AuraRadius, &t.AuraColor, &t.LightRadius, &t.LightDimRadius, &t.LightColor,
		&t.VisionEnabled, &t.VisionRange, &t.Elevation, &t.SortOrder,
		&statusJSON, &flagsJSON, &t.FoundryID, &t.CreatedBy, &t.CreatedAt, &t.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, apperror.NewNotFound("token not found: " + id)
	}
	if err != nil {
		return nil, apperror.NewInternal(err)
	}
	t.StatusEffects = statusJSON
	t.Flags = flagsJSON
	return &t, nil
}

// TokenColumn names a map_tokens column a partial update may write. It is a
// closed set so a column name never comes from request data.
type TokenColumn string

// tokenColumnValues maps each writable column to the value taken from a Token.
// A table keeps the SET list and its arguments from drifting apart.
var tokenColumnValues = map[TokenColumn]func(t *Token) any{
	"name":             func(t *Token) any { return t.Name },
	"image_path":       func(t *Token) any { return t.ImagePath },
	"x":                func(t *Token) any { return t.X },
	"y":                func(t *Token) any { return t.Y },
	"width":            func(t *Token) any { return t.Width },
	"height":           func(t *Token) any { return t.Height },
	"rotation":         func(t *Token) any { return t.Rotation },
	"scale":            func(t *Token) any { return t.Scale },
	"is_hidden":        func(t *Token) any { return t.IsHidden },
	"is_locked":        func(t *Token) any { return t.IsLocked },
	"bar1_value":       func(t *Token) any { return t.Bar1Value },
	"bar1_max":         func(t *Token) any { return t.Bar1Max },
	"bar2_value":       func(t *Token) any { return t.Bar2Value },
	"bar2_max":         func(t *Token) any { return t.Bar2Max },
	"aura_radius":      func(t *Token) any { return t.AuraRadius },
	"aura_color":       func(t *Token) any { return t.AuraColor },
	"light_radius":     func(t *Token) any { return t.LightRadius },
	"light_dim_radius": func(t *Token) any { return t.LightDimRadius },
	"light_color":      func(t *Token) any { return t.LightColor },
	"vision_enabled":   func(t *Token) any { return t.VisionEnabled },
	"vision_range":     func(t *Token) any { return t.VisionRange },
	"elevation":        func(t *Token) any { return t.Elevation },
	"status_effects":   func(t *Token) any { return t.StatusEffects },
	"flags":            func(t *Token) any { return t.Flags },
}

// UpdateToken writes only the named columns. The service reads the token,
// merges the request, then writes; writing every column would put the values
// read at the start back over anything another request saved in between (a
// drag's x,y against a bar edit). Naming the touched columns makes two
// requests that touch different ones independent.
func (r *drawingRepo) UpdateToken(ctx context.Context, t *Token, cols []TokenColumn) error {
	if len(cols) == 0 {
		// Nothing to write, but a missing row must still read as not found.
		_, err := r.GetToken(ctx, t.ID)
		return err
	}
	sets := make([]string, 0, len(cols))
	args := make([]any, 0, len(cols)+1)
	for _, c := range cols {
		val, ok := tokenColumnValues[c]
		if !ok {
			return apperror.NewInternal(fmt.Errorf("unknown token column %q", c))
		}
		sets = append(sets, string(c)+" = ?")
		v := val(t)
		if c == "status_effects" || c == "flags" {
			raw, _ := json.Marshal(v)
			v = raw
		}
		args = append(args, v)
	}
	args = append(args, t.ID)

	result, err := r.db.ExecContext(ctx,
		`UPDATE map_tokens SET `+strings.Join(sets, ", ")+` WHERE id = ?`, args...)
	if err != nil {
		return apperror.NewInternal(err)
	}
	if n, _ := result.RowsAffected(); n == 0 {
		// MariaDB reports 0 for a no-op write too, so confirm the row exists.
		if _, err := r.GetToken(ctx, t.ID); err != nil {
			return err
		}
	}
	return nil
}

// UpdateTokenPosition updates only a token's x,y coordinates.
func (r *drawingRepo) UpdateTokenPosition(ctx context.Context, id string, x, y float64) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE map_tokens SET x = ?, y = ? WHERE id = ?`, x, y, id)
	if err != nil {
		return apperror.NewInternal(err)
	}
	if n, _ := result.RowsAffected(); n == 0 {
		return apperror.NewNotFound("token not found: " + id)
	}
	return nil
}

// DeleteToken removes a token.
func (r *drawingRepo) DeleteToken(ctx context.Context, id string) error {
	result, err := r.db.ExecContext(ctx, `DELETE FROM map_tokens WHERE id = ?`, id)
	if err != nil {
		return apperror.NewInternal(err)
	}
	if n, _ := result.RowsAffected(); n == 0 {
		return apperror.NewNotFound("token not found: " + id)
	}
	return nil
}

// ListTokens returns all tokens for a map, filtered by role.
func (r *drawingRepo) ListTokens(ctx context.Context, mapID string, role int) ([]Token, error) {
	query := `
		SELECT id, map_id, layer_id, entity_id, name, image_path,
			x, y, width, height, rotation, scale, is_hidden, is_locked,
			bar1_value, bar1_max, bar2_value, bar2_max,
			aura_radius, aura_color, light_radius, light_dim_radius, light_color,
			vision_enabled, vision_range, elevation, sort_order,
			status_effects, flags, foundry_id, created_by, created_at, updated_at
		FROM map_tokens WHERE map_id = ?`
	if !permissions.CanSeeDmOnly(role) { // Non-owners don't see hidden tokens.
		query += ` AND is_hidden = FALSE`
	}
	query += ` ORDER BY sort_order ASC, created_at ASC`

	rows, err := r.db.QueryContext(ctx, query, mapID)
	if err != nil {
		return nil, apperror.NewInternal(err)
	}
	defer rows.Close()

	var tokens []Token
	for rows.Next() {
		var t Token
		var statusJSON, flagsJSON []byte
		err := rows.Scan(
			&t.ID, &t.MapID, &t.LayerID, &t.EntityID, &t.Name, &t.ImagePath,
			&t.X, &t.Y, &t.Width, &t.Height, &t.Rotation, &t.Scale, &t.IsHidden, &t.IsLocked,
			&t.Bar1Value, &t.Bar1Max, &t.Bar2Value, &t.Bar2Max,
			&t.AuraRadius, &t.AuraColor, &t.LightRadius, &t.LightDimRadius, &t.LightColor,
			&t.VisionEnabled, &t.VisionRange, &t.Elevation, &t.SortOrder,
			&statusJSON, &flagsJSON, &t.FoundryID, &t.CreatedBy, &t.CreatedAt, &t.UpdatedAt,
		)
		if err != nil {
			return nil, apperror.NewInternal(err)
		}
		t.StatusEffects = statusJSON
		t.Flags = flagsJSON
		tokens = append(tokens, t)
	}
	return tokens, nil
}

// --- Layer ---

// CreateLayer inserts a new layer.
func (r *drawingRepo) CreateLayer(ctx context.Context, l *Layer) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO map_layers (id, map_id, name, layer_type, sort_order,
			is_visible, opacity, is_locked)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		l.ID, l.MapID, l.Name, l.LayerType, l.SortOrder,
		l.IsVisible, l.Opacity, l.IsLocked,
	)
	if err != nil {
		return apperror.NewInternal(err)
	}
	return nil
}

// GetLayer retrieves a layer by ID.
func (r *drawingRepo) GetLayer(ctx context.Context, id string) (*Layer, error) {
	var l Layer
	err := r.db.QueryRowContext(ctx, `
		SELECT id, map_id, name, layer_type, sort_order, is_visible, opacity,
			is_locked, created_at, updated_at
		FROM map_layers WHERE id = ?`, id,
	).Scan(&l.ID, &l.MapID, &l.Name, &l.LayerType, &l.SortOrder,
		&l.IsVisible, &l.Opacity, &l.IsLocked, &l.CreatedAt, &l.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, apperror.NewNotFound("layer not found: " + id)
	}
	if err != nil {
		return nil, apperror.NewInternal(err)
	}
	return &l, nil
}

// UpdateLayer updates a layer.
func (r *drawingRepo) UpdateLayer(ctx context.Context, l *Layer) error {
	result, err := r.db.ExecContext(ctx, `
		UPDATE map_layers SET name = ?, sort_order = ?, is_visible = ?,
			opacity = ?, is_locked = ?
		WHERE id = ?`,
		l.Name, l.SortOrder, l.IsVisible, l.Opacity, l.IsLocked, l.ID,
	)
	if err != nil {
		return apperror.NewInternal(err)
	}
	if n, _ := result.RowsAffected(); n == 0 {
		return apperror.NewNotFound("layer not found: " + l.ID)
	}
	return nil
}

// DeleteLayer removes a layer (drawings/tokens on this layer get NULL layer_id).
func (r *drawingRepo) DeleteLayer(ctx context.Context, id string) error {
	result, err := r.db.ExecContext(ctx, `DELETE FROM map_layers WHERE id = ?`, id)
	if err != nil {
		return apperror.NewInternal(err)
	}
	if n, _ := result.RowsAffected(); n == 0 {
		return apperror.NewNotFound("layer not found: " + id)
	}
	return nil
}

// ListLayers returns all layers for a map ordered by sort_order.
func (r *drawingRepo) ListLayers(ctx context.Context, mapID string) ([]Layer, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, map_id, name, layer_type, sort_order, is_visible, opacity,
			is_locked, created_at, updated_at
		FROM map_layers WHERE map_id = ?
		ORDER BY sort_order ASC`, mapID)
	if err != nil {
		return nil, apperror.NewInternal(err)
	}
	defer rows.Close()

	var layers []Layer
	for rows.Next() {
		var l Layer
		err := rows.Scan(&l.ID, &l.MapID, &l.Name, &l.LayerType, &l.SortOrder,
			&l.IsVisible, &l.Opacity, &l.IsLocked, &l.CreatedAt, &l.UpdatedAt)
		if err != nil {
			return nil, apperror.NewInternal(err)
		}
		layers = append(layers, l)
	}
	return layers, nil
}

// --- Fog ---

// CreateFog inserts a new fog of war region.
func (r *drawingRepo) CreateFog(ctx context.Context, f *FogRegion) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO map_fog (id, map_id, points, is_explored)
		VALUES (?, ?, ?, ?)`,
		f.ID, f.MapID, f.Points, f.IsExplored,
	)
	if err != nil {
		return apperror.NewInternal(err)
	}
	return nil
}

// GetFog retrieves a fog region by ID.
func (r *drawingRepo) GetFog(ctx context.Context, id string) (*FogRegion, error) {
	var f FogRegion
	err := r.db.QueryRowContext(ctx, `
		SELECT id, map_id, points, is_explored, created_at, updated_at
		FROM map_fog WHERE id = ?`, id,
	).Scan(&f.ID, &f.MapID, &f.Points, &f.IsExplored, &f.CreatedAt, &f.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, apperror.NewNotFound("fog region not found: " + id)
	}
	if err != nil {
		return nil, apperror.NewInternal(err)
	}
	return &f, nil
}

// DeleteFog removes a fog region.
func (r *drawingRepo) DeleteFog(ctx context.Context, id string) error {
	result, err := r.db.ExecContext(ctx, `DELETE FROM map_fog WHERE id = ?`, id)
	if err != nil {
		return apperror.NewInternal(err)
	}
	if n, _ := result.RowsAffected(); n == 0 {
		return apperror.NewNotFound("fog region not found: " + id)
	}
	return nil
}

// ListFog returns all fog regions for a map.
func (r *drawingRepo) ListFog(ctx context.Context, mapID string) ([]FogRegion, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, map_id, points, is_explored, created_at, updated_at
		FROM map_fog WHERE map_id = ?
		ORDER BY created_at ASC`, mapID)
	if err != nil {
		return nil, apperror.NewInternal(err)
	}
	defer rows.Close()

	var regions []FogRegion
	for rows.Next() {
		var f FogRegion
		err := rows.Scan(&f.ID, &f.MapID, &f.Points, &f.IsExplored, &f.CreatedAt, &f.UpdatedAt)
		if err != nil {
			return nil, apperror.NewInternal(err)
		}
		regions = append(regions, f)
	}
	return regions, nil
}

// ResetFog removes all fog regions for a map.
func (r *drawingRepo) ResetFog(ctx context.Context, mapID string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM map_fog WHERE map_id = ?`, mapID)
	if err != nil {
		return apperror.NewInternal(err)
	}
	return nil
}

// cropFromColumn turns the nullable crop column into the drawing's field. It is
// scanned as bytes because database/sql cannot store NULL into json.RawMessage;
// NULL reads back as an empty crop.
func cropFromColumn(b []byte) json.RawMessage {
	if len(b) == 0 {
		return nil
	}
	return json.RawMessage(b)
}
