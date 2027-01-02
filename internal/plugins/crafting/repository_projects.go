package crafting

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ProjectStore keeps projects, respites and rolls. Every statement filters
// on campaign_id, as the recipe repository's do.
type ProjectStore interface {
	CreateProject(ctx context.Context, p Project) error
	GetProject(ctx context.Context, campaignID, id string) (Project, bool, error)
	// ListProjects lists projects in one status, for one character or (with
	// characterID "") the whole campaign: in progress oldest first,
	// finished ones newest first. limit 0 means no limit.
	ListProjects(ctx context.Context, campaignID, characterID, status string, limit int) ([]Project, error)
	CountActive(ctx context.Context, campaignID, characterID string) (int, error)
	// UpdateProject writes the points, rolls ready, status, delivered flag
	// and finish time if the stored version is still expected; ok is false
	// on a lost race.
	UpdateProject(ctx context.Context, p Project, expected int) (ok bool, err error)
	// AddRoll records a roll as made, with how the steps went.
	AddRoll(ctx context.Context, campaignID, projectID, rolledBy, work, dice, terms string, total, from, to int) error
	// CleanRolls counts a hero's rolls of one recipe made with clean work,
	// which a recipe's mastery counts.
	CleanRolls(ctx context.Context, campaignID, characterID, recipeID string) (int, error)
	// LogRespite gives every project in progress one more roll and records
	// the respite, in one transaction, and says how many projects it
	// reached.
	LogRespite(ctx context.Context, campaignID, loggedBy, dayLabel string, leave ...string) (int, error)
	LastRespite(ctx context.Context, campaignID string) (*Respite, error)
	TurnStore
}

const projectColumns = `id, campaign_id, character_id, COALESCE(recipe_id, ''), recipe_name, goal, stat, COALESCE(result_item_id, ''),
	result_qty, points, rolls_ready, status, delivered, took, COALESCE(started_by, ''), started_at, finished_at, version,
	COALESCE(details, '')`

func scanProject(s rowScanner) (Project, error) {
	var (
		p        Project
		finished sql.NullTime
		details  string
	)
	err := s.Scan(&p.ID, &p.CampaignID, &p.CharacterID, &p.RecipeID, &p.RecipeName, &p.Goal, &p.Stat, &p.ResultItemID,
		&p.ResultQty, &p.Points, &p.RollsReady, &p.Status, &p.Delivered, &p.Took, &p.StartedBy, &p.StartedAt, &finished, &p.Version,
		&details)
	if details != "" {
		// Written only by this package; a value that will not decode reads
		// as nothing recorded.
		_ = json.Unmarshal([]byte(details), &p.Details)
	}
	if finished.Valid {
		t := finished.Time
		p.FinishedAt = &t
	}
	return p, err
}

func (r *sqlRepository) CreateProject(ctx context.Context, p Project) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO crafting_projects (id, campaign_id, character_id, recipe_id, recipe_name, goal, stat, result_item_id, result_qty,
		 points, rolls_ready, status, took, started_by, started_at, details)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 0, ?, ?, ?, ?, ?)`,
		p.ID, p.CampaignID, p.CharacterID, nullString(p.RecipeID), p.RecipeName, p.Goal, p.Stat, nullString(p.ResultItemID), p.ResultQty,
		ProjectActive, p.Took, nullString(p.StartedBy), p.StartedAt, mustJSON(p.Details))
	if err != nil {
		return fmt.Errorf("create crafting project: %w", err)
	}
	return nil
}

func (r *sqlRepository) GetProject(ctx context.Context, campaignID, id string) (Project, bool, error) {
	p, err := scanProject(r.db.QueryRowContext(ctx,
		`SELECT `+projectColumns+` FROM crafting_projects WHERE campaign_id = ? AND id = ?`, campaignID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Project{}, false, nil
	}
	if err != nil {
		return Project{}, false, fmt.Errorf("get crafting project: %w", err)
	}
	return p, true, nil
}

func (r *sqlRepository) ListProjects(ctx context.Context, campaignID, characterID, status string, limit int) ([]Project, error) {
	q := `SELECT ` + projectColumns + ` FROM crafting_projects WHERE campaign_id = ? AND status = ?`
	args := []any{campaignID, status}
	if characterID != "" {
		q += ` AND character_id = ?`
		args = append(args, characterID)
	}
	if status == ProjectActive {
		q += ` ORDER BY started_at, id`
	} else {
		q += ` ORDER BY finished_at DESC, id`
	}
	if limit > 0 {
		q += fmt.Sprintf(` LIMIT %d`, limit)
	}
	rows, err := r.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list crafting projects: %w", err)
	}
	defer rows.Close()
	out := []Project{}
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, fmt.Errorf("scan crafting project: %w", err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list crafting projects: %w", err)
	}
	return out, nil
}

func (r *sqlRepository) CountActive(ctx context.Context, campaignID, characterID string) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM crafting_projects WHERE campaign_id = ? AND character_id = ? AND status = ?`,
		campaignID, characterID, ProjectActive).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count crafting projects: %w", err)
	}
	return n, nil
}

func (r *sqlRepository) UpdateProject(ctx context.Context, p Project, expected int) (bool, error) {
	var finished any
	if p.FinishedAt != nil {
		finished = *p.FinishedAt
	}
	res, err := r.db.ExecContext(ctx,
		`UPDATE crafting_projects SET points = ?, rolls_ready = ?, status = ?, delivered = ?, finished_at = ?, details = ?, result_item_id = NULLIF(?, ''), version = version + 1
		 WHERE campaign_id = ? AND id = ? AND version = ?`,
		p.Points, p.RollsReady, p.Status, p.Delivered, finished, mustJSON(p.Details), p.ResultItemID, p.CampaignID, p.ID, expected)
	if err != nil {
		return false, fmt.Errorf("update crafting project: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("update crafting project: %w", err)
	}
	return n == 1, nil
}

func (r *sqlRepository) AddRoll(ctx context.Context, campaignID, projectID, rolledBy, work, dice, terms string, total, from, to int) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO crafting_rolls (project_id, campaign_id, rolled_by, work, dice, terms, total, points_from, points_to) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		projectID, campaignID, nullString(rolledBy), work, dice, terms, total, from, to)
	if err != nil {
		return fmt.Errorf("add crafting roll: %w", err)
	}
	return nil
}

func (r *sqlRepository) CleanRolls(ctx context.Context, campaignID, characterID, recipeID string) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM crafting_rolls r JOIN crafting_projects p ON p.id = r.project_id
		 WHERE r.campaign_id = ? AND p.campaign_id = ? AND p.character_id = ? AND p.recipe_id = ? AND r.work = ?`,
		campaignID, campaignID, characterID, recipeID, WorkClean).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count clean rolls: %w", err)
	}
	return n, nil
}

func (r *sqlRepository) LogRespite(ctx context.Context, campaignID, loggedBy, dayLabel string, leave ...string) (int, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("log respite: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	query := `UPDATE crafting_projects SET rolls_ready = LEAST(rolls_ready + 1, ?), version = version + 1 WHERE campaign_id = ? AND status = ?`
	args := []any{maxRollsReady, campaignID, ProjectActive}
	away, awayArgs := "", []any{}
	if len(leave) > 0 {
		away = "(?" + strings.Repeat(", ?", len(leave)-1) + ")"
		for _, id := range leave {
			awayArgs = append(awayArgs, id)
		}
		query += " AND character_id NOT IN " + away
		args = append(args, awayArgs...)
	}
	var before int64
	if away != "" {
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(id), 0) FROM crafting_respites WHERE campaign_id = ?`, campaignID).Scan(&before); err != nil {
			return 0, fmt.Errorf("log respite: %w", err)
		}
	}
	res, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, fmt.Errorf("log respite: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("log respite: %w", err)
	}
	logged, err := tx.ExecContext(ctx,
		`INSERT INTO crafting_respites (campaign_id, logged_by, day_label, projects) VALUES (?, ?, ?, ?)`,
		campaignID, nullString(loggedBy), clipText(dayLabel, 80), n)
	if err != nil {
		return 0, fmt.Errorf("log respite: %w", err)
	}
	// A new respite frees every turn, so an absent hero's spent turns are
	// carried over to it.
	if away != "" {
		id, err := logged.LastInsertId()
		if err != nil {
			return 0, fmt.Errorf("log respite: %w", err)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT IGNORE INTO crafting_turns (campaign_id, character_id, respite_id, kind, project_id)
			 SELECT campaign_id, character_id, ?, kind, project_id FROM crafting_turns
			 WHERE campaign_id = ? AND respite_id = ? AND character_id IN `+away,
			append([]any{id, campaignID, before}, awayArgs...)...); err != nil {
			return 0, fmt.Errorf("log respite: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("log respite: %w", err)
	}
	return int(n), nil
}

func (r *sqlRepository) LastRespite(ctx context.Context, campaignID string) (*Respite, error) {
	var (
		out Respite
		at  time.Time
	)
	err := r.db.QueryRowContext(ctx,
		`SELECT day_label, projects, created_at FROM crafting_respites WHERE campaign_id = ? ORDER BY id DESC LIMIT 1`, campaignID,
	).Scan(&out.DayLabel, &out.Projects, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("last respite: %w", err)
	}
	out.At = at
	return &out, nil
}

// clipText keeps s within max characters, so a long calendar label or a
// long list of what a project took fits its column.
func clipText(s string, max int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-1]) + "…"
}

func (r *sqlRepository) TakeTurn(ctx context.Context, campaignID, characterID, kind, projectID string, respiteID int64) (bool, error) {
	res, err := r.db.ExecContext(ctx,
		`INSERT IGNORE INTO crafting_turns (campaign_id, character_id, respite_id, kind, project_id) VALUES (?, ?, ?, ?, ?)`,
		campaignID, characterID, respiteID, kind, projectID)
	if err != nil {
		return false, fmt.Errorf("take turn: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("take turn: %w", err)
	}
	return n == 1, nil
}

func (r *sqlRepository) ReturnTurn(ctx context.Context, campaignID, characterID, kind, projectID string, respiteID int64) error {
	_, err := r.db.ExecContext(ctx,
		`DELETE FROM crafting_turns WHERE campaign_id = ? AND character_id = ? AND respite_id = ? AND kind = ? AND project_id = ?`,
		campaignID, characterID, respiteID, kind, projectID)
	if err != nil {
		return fmt.Errorf("return turn: %w", err)
	}
	return nil
}

func (r *sqlRepository) TurnsTaken(ctx context.Context, campaignID, characterID string, respiteID int64) (map[string]bool, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT kind, project_id FROM crafting_turns WHERE campaign_id = ? AND character_id = ? AND respite_id = ?`,
		campaignID, characterID, respiteID)
	if err != nil {
		return nil, fmt.Errorf("turns taken: %w", err)
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var kind, project string
		if err := rows.Scan(&kind, &project); err != nil {
			return nil, fmt.Errorf("turns taken: %w", err)
		}
		out[kind+":"+project] = true
	}
	return out, rows.Err()
}

func (r *sqlRepository) RespiteID(ctx context.Context, campaignID string) (int64, error) {
	var id int64
	err := r.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(id), 0) FROM crafting_respites WHERE campaign_id = ?`, campaignID).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("respite id: %w", err)
	}
	return id, nil
}

func (r *sqlRepository) TurnsPassed(ctx context.Context, campaignID string, respiteID int64) (map[string]bool, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT character_id FROM crafting_turns WHERE campaign_id = ? AND respite_id = ? AND kind = ?`,
		campaignID, respiteID, TurnPass)
	if err != nil {
		return nil, fmt.Errorf("turns passed: %w", err)
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("turns passed: %w", err)
		}
		out[id] = true
	}
	return out, rows.Err()
}

// RolledSince reads where each project stands now, since a rule may have
// moved it after the roll was written.
func (r *sqlRepository) RolledSince(ctx context.Context, campaignID string, since time.Time) ([]RolledTurn, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT p.character_id, p.recipe_name, c.total, p.points, p.goal, p.status, c.terms LIKE '%"A breakthrough: %', c.created_at
		 FROM crafting_rolls c JOIN crafting_projects p ON p.id = c.project_id
		 WHERE c.campaign_id = ? AND c.created_at >= ? ORDER BY c.id DESC LIMIT 200`,
		campaignID, since)
	if err != nil {
		return nil, fmt.Errorf("rolled since: %w", err)
	}
	defer rows.Close()
	var out []RolledTurn
	for rows.Next() {
		var t RolledTurn
		if err := rows.Scan(&t.CharacterID, &t.Project, &t.Total, &t.To, &t.Goal, &t.Status, &t.Breakthrough, &t.At); err != nil {
			return nil, fmt.Errorf("rolled since: %w", err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
