package history

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
)

// keptRows are the current values of keptColumns for one table, by row id,
// read before going back and written again after.
type keptRows struct {
	Table   string
	Columns []string
	Rows    [][]cell // id first, then Columns
}

// readKept reads keptColumns of every row that going back will replace.
func readKept(ctx context.Context, tx *sql.Tx, info schemaInfo, plan savePlan, campaignID string) ([]keptRows, error) {
	var out []keptRows
	for _, t := range plan.Tables {
		if t.Kept {
			continue
		}
		hasID := false
		var cols []string
		for _, c := range info.Columns[t.Name] {
			hasID = hasID || c.Name == "id"
			if keptColumns[c.Name] && !c.Generated {
				cols = append(cols, c.Name)
			}
		}
		if !hasID || len(cols) == 0 {
			continue
		}
		rows, err := readRows(ctx, tx,
			fmt.Sprintf("SELECT t.`id`, %s FROM `%s` t WHERE %s", quoteCols(cols, "t."), t.Name, t.Where),
			repeatArg(campaignID, t.Args), len(cols)+1)
		if err != nil {
			return nil, fmt.Errorf("reading who may see %s: %w", t.Name, err)
		}
		out = append(out, keptRows{Table: t.Name, Columns: cols, Rows: rows})
	}
	return out, nil
}

// putKeptBack writes the kept values again on the rows that are back; a row
// that did not exist in the save point is gone and is skipped.
func putKeptBack(ctx context.Context, tx *sql.Tx, keep []keptRows) error {
	for _, k := range keep {
		if len(k.Rows) == 0 {
			continue
		}
		sets := make([]string, len(k.Columns))
		for i, c := range k.Columns {
			sets[i] = "`" + c + "` = ?"
		}
		stmt, err := tx.PrepareContext(ctx, fmt.Sprintf("UPDATE `%s` SET %s WHERE `id` = ?", k.Table, strings.Join(sets, ", ")))
		if err != nil {
			return fmt.Errorf("keeping who may see %s: %w", k.Table, err)
		}
		for _, r := range k.Rows {
			args := make([]any, 0, len(r))
			for _, c := range r[1:] {
				args = append(args, cellArg(c))
			}
			args = append(args, cellArg(r[0]))
			if _, err := stmt.ExecContext(ctx, args...); err != nil {
				_ = stmt.Close()
				return fmt.Errorf("keeping who may see %s: %w", k.Table, err)
			}
		}
		_ = stmt.Close()
	}
	return nil
}

// referenced is the set of values of one column of a table going back
// replaces, which rows in tables it leaves alone point at.
type referenced struct {
	Table, Column string
	Where         string
	Args          int
	Before        map[string]bool
	Children      []foreignKey
}

// readReferenced finds the rows outside the save point (a member's character,
// a game night's linked event, a per-page permission) that point into tables
// going back replaces, and reads which of those rows exist now.
func readReferenced(ctx context.Context, tx *sql.Tx, info schemaInfo, plan savePlan, campaignID string) ([]*referenced, error) {
	putBack := map[string]tablePlan{}
	kept := map[string]bool{}
	for _, t := range plan.Tables {
		if t.Kept {
			kept[t.Name] = true
		} else {
			putBack[t.Name] = t
		}
	}
	byKey := map[string]*referenced{}
	var out []*referenced
	for _, k := range info.Keys {
		p, ok := putBack[k.RefTable]
		if !ok || putBack[k.Table].Name != "" || kept[k.Table] || keptAsIs[k.Table] {
			continue
		}
		if k.OnDelete != "CASCADE" && k.OnDelete != "SET NULL" {
			continue
		}
		key := k.RefTable + "." + k.RefColumn
		r := byKey[key]
		if r == nil {
			r = &referenced{Table: k.RefTable, Column: k.RefColumn, Where: p.Where, Args: p.Args}
			byKey[key] = r
			out = append(out, r)
		}
		r.Children = append(r.Children, k)
	}
	for _, r := range out {
		vals, err := columnValues(ctx, tx, r, campaignID)
		if err != nil {
			return nil, err
		}
		r.Before = vals
	}
	return out, nil
}

func columnValues(ctx context.Context, tx *sql.Tx, r *referenced, campaignID string) (map[string]bool, error) {
	rows, err := readRows(ctx, tx,
		fmt.Sprintf("SELECT DISTINCT t.`%s` FROM `%s` t WHERE %s", r.Column, r.Table, r.Where),
		repeatArg(campaignID, r.Args), 1)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", r.Table, err)
	}
	out := make(map[string]bool, len(rows))
	for _, row := range rows {
		if !row[0].Null {
			out[string(row[0].V)] = true
		}
	}
	return out, nil
}

// settleReferences does for rows outside the save point what the database
// would have done had the rows going back removed been deleted normally: by
// each key's own rule, it deletes them (CASCADE) or clears the link (SET
// NULL). One level deep: rows hanging off those rows are left.
func settleReferences(ctx context.Context, tx *sql.Tx, campaignID string, refs []*referenced) error {
	const chunk = 500
	for _, r := range refs {
		after, err := columnValues(ctx, tx, r, campaignID)
		if err != nil {
			return err
		}
		var gone []any
		for v := range r.Before {
			if !after[v] {
				gone = append(gone, v)
			}
		}
		for i := 0; i < len(gone); i += chunk {
			part := gone[i:min(i+chunk, len(gone))]
			in := strings.TrimSuffix(strings.Repeat("?,", len(part)), ",")
			for _, k := range r.Children {
				q := fmt.Sprintf("DELETE FROM `%s` WHERE `%s` IN (%s)", k.Table, k.Column, in)
				if k.OnDelete == "SET NULL" {
					q = fmt.Sprintf("UPDATE `%s` SET `%s` = NULL WHERE `%s` IN (%s)", k.Table, k.Column, k.Column, in)
				}
				if _, err := tx.ExecContext(ctx, q, part...); err != nil {
					return fmt.Errorf("tidying %s after going back: %w", k.Table, err)
				}
			}
		}
	}
	return nil
}

// mergeSettings is the save point's campaign settings with keptSettings
// taken from the settings as they are now.
func mergeSettings(saved cell, now sql.NullString) (cell, error) {
	old := map[string]json.RawMessage{}
	if !saved.Null && len(saved.V) > 0 {
		if err := json.Unmarshal(saved.V, &old); err != nil {
			return saved, fmt.Errorf("reading the saved settings: %w", err)
		}
	}
	cur := map[string]json.RawMessage{}
	if now.Valid && now.String != "" {
		if err := json.Unmarshal([]byte(now.String), &cur); err != nil {
			return saved, fmt.Errorf("reading the current settings: %w", err)
		}
	}
	for _, k := range keptSettings {
		if v, ok := cur[k]; ok {
			old[k] = v
		} else {
			delete(old, k)
		}
	}
	b, err := json.Marshal(old)
	if err != nil {
		return saved, err
	}
	return cell{V: b}, nil
}
