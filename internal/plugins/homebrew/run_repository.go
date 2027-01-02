package homebrew

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// finishedWhen is when a run that is no longer held was over.
const finishedWhen = `COALESCE(done_at, created_at)`

type sqlRunStore struct{ db *sql.DB }

// NewRunStore returns the MariaDB store of rule runs.
func NewRunStore(db *sql.DB) RunStore { return &sqlRunStore{db: db} }

const runCols = `id, campaign_id, recipe_id, recipe_name, what, rule_json, COALESCE(scope, ''), COALESCE(payload, ''),
	status, COALESCE(outcome, ''), COALESCE(created_by, ''), created_at, COALESCE(done_by, ''), done_at,
	COALESCE(ask_at, -1), COALESCE(answer, ''), COALESCE(wait_for, ''),
	COALESCE(undo_json, ''), undone_at, COALESCE(undone_by, ''), at_fight_end`

func scanRun(sc interface{ Scan(...any) error }) (Run, error) {
	var r Run
	var rule, payload, lines, answer, undo string
	var doneAt, undoneAt sql.NullTime
	var askAt int
	if err := sc.Scan(&r.ID, &r.CampaignID, &r.RecipeID, &r.RecipeName, &r.What, &rule, &r.Scope, &payload,
		&r.Status, &lines, &r.CreatedBy, &r.CreatedAt, &r.DoneBy, &doneAt, &askAt, &answer, &r.WaitFor, &undo, &undoneAt, &r.UndoneBy, &r.AtFightEnd); err != nil {
		return r, err
	}
	if undo != "" {
		if err := json.Unmarshal([]byte(undo), &r.Undo); err != nil {
			return r, fmt.Errorf("decode run %s undo: %w", r.ID, err)
		}
	}
	if undoneAt.Valid {
		t := undoneAt.Time
		r.UndoneAt = &t
	}
	r.Asked = askAt + 1
	if answer != "" {
		r.Answer = &Answer{}
		if err := json.Unmarshal([]byte(answer), r.Answer); err != nil {
			return r, fmt.Errorf("decode run %s answer: %w", r.ID, err)
		}
	}
	if err := json.Unmarshal([]byte(rule), &r.Rule); err != nil {
		return r, fmt.Errorf("decode run %s: %w", r.ID, err)
	}
	if payload != "" {
		r.Payload = json.RawMessage(payload)
	}
	if lines != "" {
		if err := json.Unmarshal([]byte(lines), &r.Lines); err != nil {
			return r, fmt.Errorf("decode run %s lines: %w", r.ID, err)
		}
	}
	if doneAt.Valid {
		t := doneAt.Time
		r.DoneAt = &t
	}
	return r, nil
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// askAt is a run's Asked as the ask_at column holds it: from 0, NULL for none.
func askAt(r Run) any {
	if r.Asked <= 0 {
		return nil
	}
	return r.Asked - 1
}

func answerJSON(a *Answer) (any, error) {
	if a == nil {
		return nil, nil
	}
	b, err := json.Marshal(a)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

// undoJSON is a run's undo as the undo_json column holds it: NULL for none.
func undoJSON(steps []UndoStep) (any, error) {
	if len(steps) == 0 {
		return nil, nil
	}
	b, err := json.Marshal(steps)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

func linesJSON(lines []string) (any, error) {
	if lines == nil {
		return nil, nil
	}
	b, err := json.Marshal(lines)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

func (s *sqlRunStore) CreateRun(ctx context.Context, r Run) error {
	rule, err := json.Marshal(r.Rule)
	if err != nil {
		return fmt.Errorf("encode run rule: %w", err)
	}
	lines, err := linesJSON(r.Lines)
	if err != nil {
		return fmt.Errorf("encode run lines: %w", err)
	}
	answer, err := answerJSON(r.Answer)
	if err != nil {
		return fmt.Errorf("encode run answer: %w", err)
	}
	undo, err := undoJSON(r.Undo)
	if err != nil {
		return fmt.Errorf("encode run undo: %w", err)
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO homebrew_runs
		(id, campaign_id, recipe_id, recipe_name, what, rule_json, scope, payload, status, outcome, created_by, created_at, done_by, done_at, ask_at, answer, wait_for, undo_json, at_fight_end)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.ID, r.CampaignID, r.RecipeID, r.RecipeName, r.What, string(rule), nullable(r.Scope), nullable(string(r.Payload)),
		r.Status, lines, nullable(r.CreatedBy), r.CreatedAt, nullable(r.DoneBy), r.DoneAt, askAt(r), answer, nullable(r.WaitFor), undo, r.AtFightEnd)
	if err != nil {
		return fmt.Errorf("create run: %w", err)
	}
	return nil
}

func (s *sqlRunStore) GetRun(ctx context.Context, campaignID, id string) (Run, bool, error) {
	r, err := scanRun(s.db.QueryRowContext(ctx,
		`SELECT `+runCols+` FROM homebrew_runs WHERE campaign_id = ? AND id = ?`, campaignID, id))
	if err == sql.ErrNoRows {
		return Run{}, false, nil
	}
	if err != nil {
		return Run{}, false, fmt.Errorf("get run: %w", err)
	}
	return r, true, nil
}

func (s *sqlRunStore) FinishRun(ctx context.Context, r Run, from string) (bool, error) {
	lines, err := linesJSON(r.Lines)
	if err != nil {
		return false, fmt.Errorf("encode run lines: %w", err)
	}
	// The rule is written back too: a Director's "Yes, and…" answer changes
	// the steps after the ask, and the run keeps what it actually ran.
	rule, err := json.Marshal(r.Rule)
	if err != nil {
		return false, fmt.Errorf("encode run rule: %w", err)
	}
	answer, err := answerJSON(r.Answer)
	if err != nil {
		return false, fmt.Errorf("encode run answer: %w", err)
	}
	undo, err := undoJSON(r.Undo)
	if err != nil {
		return false, fmt.Errorf("encode run undo: %w", err)
	}
	// The payload too: a test adds its outcome to what the run carries.
	res, err := s.db.ExecContext(ctx, `UPDATE homebrew_runs SET status = ?, outcome = ?, done_by = ?, done_at = ?,
		rule_json = ?, ask_at = ?, answer = ?, wait_for = ?, undo_json = ?, payload = ?
		WHERE campaign_id = ? AND id = ? AND status = ?`,
		r.Status, lines, nullable(r.DoneBy), r.DoneAt, string(rule), askAt(r), answer, nullable(r.WaitFor), undo, nullable(string(r.Payload)), r.CampaignID, r.ID, from)
	if err != nil {
		return false, fmt.Errorf("finish run: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("finish run: %w", err)
	}
	return n == 1, nil
}

func (s *sqlRunStore) ListRuns(ctx context.Context, campaignID string, held bool, limit int) ([]Run, error) {
	// A finished run is as new as when it finished, so an old held rule just
	// run heads the list instead of being lost below newer ones.
	op, when := "<>", finishedWhen
	if held {
		op, when = "=", "created_at"
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+runCols+` FROM homebrew_runs
		WHERE campaign_id = ? AND status `+op+` ? ORDER BY `+when+` DESC, id DESC LIMIT ?`, campaignID, RunHeld, limit)
	if err != nil {
		return nil, fmt.Errorf("list runs: %w", err)
	}
	defer rows.Close()
	out := []Run{}
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, fmt.Errorf("list runs: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *sqlRunStore) ListRunningAsks(ctx context.Context, campaignID string, limit int) ([]Run, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+runCols+` FROM homebrew_runs
		WHERE campaign_id = ? AND status = ? AND ask_at IS NOT NULL ORDER BY created_at DESC, id DESC LIMIT ?`, campaignID, RunRunning, limit)
	if err != nil {
		return nil, fmt.Errorf("list running asks: %w", err)
	}
	defer rows.Close()
	out := []Run{}
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, fmt.Errorf("list running asks: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *sqlRunStore) ListAsks(ctx context.Context, campaignID, userID string, limit int) ([]Run, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+runCols+` FROM homebrew_runs
		WHERE campaign_id = ? AND (created_by = ? OR wait_for = ?) AND ask_at IS NOT NULL
		ORDER BY created_at DESC, id DESC LIMIT ?`,
		campaignID, userID, userID, limit)
	if err != nil {
		return nil, fmt.Errorf("list asks: %w", err)
	}
	defer rows.Close()
	out := []Run{}
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, fmt.Errorf("list asks: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// EndRunning reads done_at, which a claim sets to when it was made.
func (s *sqlRunStore) EndRunning(ctx context.Context, claimedBefore, now time.Time, line string) (int64, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE homebrew_runs
		SET status = ?, done_at = ?, outcome = JSON_ARRAY_APPEND(COALESCE(outcome, '[]'), '$', ?)
		WHERE status = ? AND done_at < ?`, RunFailed, now, line, RunRunning, claimedBefore)
	if err != nil {
		return 0, fmt.Errorf("end running runs: %w", err)
	}
	return res.RowsAffected()
}

// ClaimOccasions is one statement, so two reports arriving together can't both
// find an occasion unused.
func (s *sqlRunStore) ClaimOccasions(ctx context.Context, campaignID, recipeID, rule string, keys []string, now time.Time) (int, error) {
	if len(keys) == 0 {
		return 0, nil
	}
	args := make([]any, 0, len(keys)*5)
	for _, k := range keys {
		args = append(args, campaignID, recipeID, rule, k, now)
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO homebrew_occasions (campaign_id, recipe_id, rule_key, occasion, used_at)
		VALUES (?, ?, ?, ?, ?)`+strings.Repeat(`, (?, ?, ?, ?, ?)`, len(keys)-1)+`
		ON DUPLICATE KEY UPDATE used_at = used_at`, args...)
	if err != nil {
		return 0, fmt.Errorf("claim occasions: %w", err)
	}
	// A row that was already there and stays as it was counts for nothing.
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("claim occasions: %w", err)
	}
	return int(n), nil
}

func (s *sqlRunStore) ForgetOccasions(ctx context.Context, campaignID, recipeID string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM homebrew_occasions WHERE campaign_id = ? AND recipe_id = ?`, campaignID, recipeID); err != nil {
		return fmt.Errorf("forget occasions: %w", err)
	}
	return nil
}

// PruneRuns keeps the newest keep finished runs. MariaDB can't LIMIT a
// subquery under IN, so the cut-off row is found first.
func (s *sqlRunStore) PruneRuns(ctx context.Context, campaignID string, keep int) error {
	var cut sql.NullTime
	err := s.db.QueryRowContext(ctx, `SELECT `+finishedWhen+` FROM homebrew_runs
		WHERE campaign_id = ? AND status <> ? ORDER BY 1 DESC LIMIT 1 OFFSET ?`, campaignID, RunHeld, keep).Scan(&cut)
	if err == sql.ErrNoRows || (err == nil && !cut.Valid) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("prune runs: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM homebrew_runs
		WHERE campaign_id = ? AND status <> ? AND `+finishedWhen+` <= ?`, campaignID, RunHeld, cut.Time); err != nil {
		return fmt.Errorf("prune runs: %w", err)
	}
	return nil
}

// ClaimUndo takes a done or failed run's undo once. The condition is the whole
// lock: a second press, or a run with nothing to undo, changes no row. A failed
// run has undo data only when a step before the failing one changed something.
func (s *sqlRunStore) ClaimUndo(ctx context.Context, campaignID, id, userID string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE homebrew_runs SET undone_at = NOW(), undone_by = ?
		WHERE campaign_id = ? AND id = ? AND status IN (?, ?) AND undone_at IS NULL AND undo_json IS NOT NULL`,
		nullable(userID), campaignID, id, RunDone, RunFailed)
	if err != nil {
		return false, fmt.Errorf("claim run undo: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("claim run undo: %w", err)
	}
	return n == 1, nil
}

func (s *sqlRunStore) ReleaseUndo(ctx context.Context, campaignID, id string, left []UndoStep) error {
	undo, err := undoJSON(left)
	if err != nil {
		return fmt.Errorf("encode run undo: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE homebrew_runs SET undone_at = NULL, undone_by = NULL, undo_json = ?
		WHERE campaign_id = ? AND id = ?`, undo, campaignID, id); err != nil {
		return fmt.Errorf("release run undo: %w", err)
	}
	return nil
}

func (s *sqlRunStore) FinishUndo(ctx context.Context, campaignID, id string, lines []string) error {
	out, err := linesJSON(lines)
	if err != nil {
		return fmt.Errorf("encode run lines: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE homebrew_runs SET outcome = ?, undo_json = NULL
		WHERE campaign_id = ? AND id = ?`, out, campaignID, id); err != nil {
		return fmt.Errorf("finish run undo: %w", err)
	}
	return nil
}

func (s *sqlRunStore) ListUndoable(ctx context.Context, campaignID, scope string, since time.Time, limit int, withFailed bool) ([]Run, error) {
	failed := RunDone
	if withFailed {
		failed = RunFailed
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+runCols+` FROM homebrew_runs
		WHERE campaign_id = ? AND scope = ? AND status IN (?, ?) AND undone_at IS NULL AND undo_json IS NOT NULL AND created_at >= ?
		ORDER BY created_at DESC, id DESC LIMIT ?`, campaignID, scope, RunDone, failed, since, limit)
	if err != nil {
		return nil, fmt.Errorf("list undoable runs: %w", err)
	}
	defer rows.Close()
	out := []Run{}
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, fmt.Errorf("list undoable runs: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
