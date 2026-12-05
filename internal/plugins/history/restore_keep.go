package history

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
)

// audienceNow is, for one table going back replaces, the current values of
// its audience columns (and players' notes), by primary key.
type audienceNow struct {
	Columns []string
	PK      []string
	Rows    map[string][]cell
}

// readAudience reads, before anything is deleted, who may see each row going
// back will replace, keyed by the table's primary key, so tables with no id
// column are covered too.
func readAudience(ctx context.Context, tx *sql.Tx, info schemaInfo, plan savePlan, campaignID string) (map[string]*audienceNow, error) {
	out := map[string]*audienceNow{}
	for _, t := range plan.Tables {
		pk := info.PK[t.Name]
		if t.Kept || len(pk) == 0 {
			continue
		}
		var cols []string
		for _, c := range info.Columns[t.Name] {
			if keptColumns[c.Name] && !c.Generated {
				cols = append(cols, c.Name)
			}
		}
		if len(cols) == 0 {
			continue
		}
		rows, err := readRows(ctx, tx,
			fmt.Sprintf("SELECT %s, %s FROM `%s` t WHERE %s", quoteCols(pk, "t."), quoteCols(cols, "t."), t.Name, t.Where),
			repeatArg(campaignID, t.Args), len(pk)+len(cols))
		if err != nil {
			return nil, fmt.Errorf("reading who may see %s: %w", t.Name, err)
		}
		a := &audienceNow{Columns: cols, PK: pk, Rows: make(map[string][]cell, len(rows))}
		for _, r := range rows {
			a.Rows[pkKey(r[:len(pk)])] = r[len(pk):]
		}
		out[t.Name] = a
	}
	return out, nil
}

func pkKey(cells []cell) string {
	parts := make([]string, len(cells))
	for i, c := range cells {
		parts[i] = string(c.V)
	}
	return strings.Join(parts, "\x00")
}

// maxReview bounds the list of rows to check after going back.
const maxReview = 200

// mergeAudience changes the save point's rows of one table, before they are
// written back, so that each row that exists now is shown to no one who
// could not see it both at the save point and now: the stricter of the two
// audiences wins, column by column, and the visibility columns as one group.
// Owners, share link tokens and players' notes stay as they are now. Rows
// whose audience differed are returned for the Director to check.
func mergeAudience(st *snapTable, a *audienceNow, review []ReviewItem) []ReviewItem {
	if a == nil {
		return review
	}
	col := map[string]int{}
	for i, c := range st.Columns {
		col[c] = i
	}
	pkIdx := make([]int, len(a.PK))
	for i, c := range a.PK {
		j, ok := col[c]
		if !ok {
			return review
		}
		pkIdx[i] = j
	}
	nameIdx := -1
	for _, c := range []string{"name", "title", "label"} {
		if j, ok := col[c]; ok {
			nameIdx = j
			break
		}
	}
	for _, row := range st.Rows {
		key, ok := rowKey(row, pkIdx)
		if !ok {
			continue
		}
		now, ok := a.Rows[pkKey(key)]
		if !ok || !mergeRow(row, col, a.Columns, now) || len(review) >= maxReview {
			continue
		}
		item := ReviewItem{Table: st.Name, ID: pkKey(key)}
		if nameIdx >= 0 && nameIdx < len(row) && !row[nameIdx].Null {
			item.Name = truncateRunes(string(row[nameIdx].V), 120)
		}
		review = append(review, item)
	}
	return review
}

func rowKey(row []cell, idx []int) ([]cell, bool) {
	key := make([]cell, len(idx))
	for i, j := range idx {
		if j >= len(row) {
			return nil, false
		}
		key[i] = row[j]
	}
	return key, true
}

// mergeRow applies the stricter-audience rule to one row and reports whether
// its audience differed.
func mergeRow(row []cell, col map[string]int, cols []string, now []cell) bool {
	differed := false
	saved := func(name string) (cell, int, bool) {
		j, ok := col[name]
		if !ok || j >= len(row) {
			return cell{}, -1, false
		}
		return row[j], j, true
	}
	nowOf := map[string]cell{}
	for i, c := range cols {
		nowOf[c] = now[i]
	}
	// The visibility group comes whole from the stricter moment.
	group := []string{"visibility", "visibility_override", "visibility_rules"}
	groupDiffers, sRank, nRank := false, -1, -1
	for _, g := range group {
		s, _, ok := saved(g)
		n, has := nowOf[g]
		if !ok || !has {
			continue
		}
		if !sameCell(s, n) {
			groupDiffers = true
		}
		if g != "visibility_rules" {
			sRank = max(sRank, visibilityRank(s))
			nRank = max(nRank, visibilityRank(n))
		}
	}
	hideUnsure := false
	if groupDiffers {
		differed = true
		useSaved := sRank > nRank
		hideUnsure = sRank == nRank
		if !useSaved {
			for _, g := range group {
				if _, j, ok := saved(g); ok {
					if n, has := nowOf[g]; has {
						row[j] = n
					}
				}
			}
		}
	}
	for _, c := range cols {
		s, j, ok := saved(c)
		if !ok {
			continue
		}
		n := nowOf[c]
		switch {
		case hideFlags[c]:
			if hideUnsure {
				row[j] = cell{V: []byte("1")}
				differed = true
			} else if !sameCell(s, n) {
				differed = true
				if truthy(n) {
					row[j] = n
				}
			}
		case showFlags[c]:
			if !sameCell(s, n) {
				differed = true
				if !truthy(n) {
					row[j] = n
				}
			}
		case c == "visibility" || c == "visibility_override" || c == "visibility_rules":
			// Settled with the group above.
		default:
			row[j] = n
		}
	}
	return differed
}

// hideFlags are columns where 1 hides the row from players; showFlags where 1
// shows it.
var hideFlags = map[string]bool{
	"dm_only": true, "gm_only": true, "hidden": true, "hidden_from_players": true,
	"hidden_until_begins": true, "is_hidden": true, "is_private": true, "new_pages_hidden": true,
}
var showFlags = map[string]bool{
	"is_visible": true, "link_on": true, "players_see": true, "shown": true, "shared": true,
}

// visibilityRank orders visibility values from open (0) to closed (3). A
// value not listed counts as closed, so a new kind of audience is never
// treated as more open than it is.
func visibilityRank(c cell) int {
	if c.Null {
		return 0
	}
	switch strings.ToLower(string(c.V)) {
	case "", "default", "everyone", "public", "published", "players", "all":
		return 0
	case "unlisted", "character", "custom", "some", "members":
		return 2
	}
	return 3
}

func truthy(c cell) bool {
	return !c.Null && len(c.V) > 0 && string(c.V) != "0"
}

func sameCell(a, b cell) bool {
	return a.Null == b.Null && string(a.V) == string(b.V)
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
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

// clearTable deletes the campaign's rows of one table. It first reads their
// primary keys (a plain read takes no locks), then deletes by key, so only
// the campaign's own rows are locked, never other campaigns' rows a scan of
// an unindexed column would pass over.
func clearTable(ctx context.Context, tx *sql.Tx, t tablePlan, pk []string, campaignID string) error {
	if len(pk) == 0 {
		_, err := tx.ExecContext(ctx, fmt.Sprintf("DELETE t FROM `%s` t WHERE %s", t.Name, t.Where), repeatArg(campaignID, t.Args)...)
		return err
	}
	rows, err := readRows(ctx, tx, fmt.Sprintf("SELECT %s FROM `%s` t WHERE %s", quoteCols(pk, "t."), t.Name, t.Where),
		repeatArg(campaignID, t.Args), len(pk))
	if err != nil {
		return err
	}
	const chunk = 500
	one := "(" + strings.TrimSuffix(strings.Repeat("?,", len(pk)), ",") + ")"
	for i := 0; i < len(rows); i += chunk {
		part := rows[i:min(i+chunk, len(rows))]
		args := make([]any, 0, len(part)*len(pk))
		for _, r := range part {
			for _, c := range r {
				args = append(args, cellArg(c))
			}
		}
		in := strings.TrimSuffix(strings.Repeat(one+",", len(part)), ",")
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("DELETE FROM `%s` WHERE (%s) IN (%s)", t.Name, quoteCols(pk, ""), in), args...); err != nil {
			return err
		}
	}
	return nil
}
