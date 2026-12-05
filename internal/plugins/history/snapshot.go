package history

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/gob"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// snapshotFormat is bumped when the copy's layout changes; an older copy is
// still read by the rules for its own format.
const snapshotFormat = 1

// snapshot is a campaign's rows at one moment.
type snapshot struct {
	Format     int
	CampaignID string
	TakenAt    time.Time
	// Campaign is the campaign's own row, only the columns going back puts back.
	Campaign map[string]cell
	Tables   []snapTable
}

type snapTable struct {
	Name    string
	Columns []string
	Rows    [][]cell
}

// cell is one value as the database sent it. Null is kept apart from an empty
// value; bytes are passed back unchanged, so binary columns survive.
type cell struct {
	Null bool
	V    []byte
}

// counts sums what a copy holds, for the save point's line on the page.
func (s *snapshot) counts() (rows int, pages int, maps int) {
	for _, t := range s.Tables {
		rows += len(t.Rows)
		switch t.Name {
		case "entities":
			pages = len(t.Rows)
		case "maps":
			maps = len(t.Rows)
		}
	}
	return rows, pages, maps
}

func encodeSnapshot(s *snapshot) ([]byte, error) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if err := gob.NewEncoder(zw).Encode(s); err != nil {
		return nil, fmt.Errorf("encoding save point: %w", err)
	}
	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("compressing save point: %w", err)
	}
	return buf.Bytes(), nil
}

func decodeSnapshot(data []byte) (*snapshot, error) {
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("opening save point: %w", err)
	}
	defer func() { _ = zr.Close() }()
	var s snapshot
	if err := gob.NewDecoder(zr).Decode(&s); err != nil {
		return nil, fmt.Errorf("reading save point: %w", err)
	}
	if s.Format != snapshotFormat {
		return nil, fmt.Errorf("save point format %d is not one this Chronicle reads", s.Format)
	}
	return &s, nil
}

// readSchema reads the live tables, columns and foreign keys.
func readSchema(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}) (schemaInfo, error) {
	s := schemaInfo{Columns: map[string][]column{}, PK: map[string][]string{}}
	rows, err := q.QueryContext(ctx, `
		SELECT c.TABLE_NAME, c.COLUMN_NAME, c.IS_NULLABLE, c.EXTRA
		FROM information_schema.COLUMNS c
		JOIN information_schema.TABLES t ON t.TABLE_SCHEMA = c.TABLE_SCHEMA AND t.TABLE_NAME = c.TABLE_NAME
		WHERE c.TABLE_SCHEMA = DATABASE() AND t.TABLE_TYPE = 'BASE TABLE'
		ORDER BY c.TABLE_NAME, c.ORDINAL_POSITION`)
	if err != nil {
		return s, fmt.Errorf("reading columns: %w", err)
	}
	for rows.Next() {
		var table, name, nullable, extra string
		if err := rows.Scan(&table, &name, &nullable, &extra); err != nil {
			rows.Close()
			return s, err
		}
		gen := strings.Contains(strings.ToUpper(extra), "GENERATED")
		s.Columns[table] = append(s.Columns[table], column{Name: name, Nullable: nullable == "YES", Generated: gen})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return s, err
	}
	pks, err := q.QueryContext(ctx, `
		SELECT TABLE_NAME, COLUMN_NAME FROM information_schema.KEY_COLUMN_USAGE
		WHERE TABLE_SCHEMA = DATABASE() AND CONSTRAINT_NAME = 'PRIMARY'
		ORDER BY TABLE_NAME, ORDINAL_POSITION`)
	if err != nil {
		return s, fmt.Errorf("reading primary keys: %w", err)
	}
	for pks.Next() {
		var table, name string
		if err := pks.Scan(&table, &name); err != nil {
			pks.Close()
			return s, err
		}
		s.PK[table] = append(s.PK[table], name)
	}
	pks.Close()
	if err := pks.Err(); err != nil {
		return s, err
	}
	keys, err := q.QueryContext(ctx, `
		SELECT k.TABLE_NAME, k.COLUMN_NAME, k.REFERENCED_TABLE_NAME, k.REFERENCED_COLUMN_NAME, r.DELETE_RULE
		FROM information_schema.KEY_COLUMN_USAGE k
		JOIN information_schema.REFERENTIAL_CONSTRAINTS r
		  ON r.CONSTRAINT_SCHEMA = k.TABLE_SCHEMA AND r.CONSTRAINT_NAME = k.CONSTRAINT_NAME AND r.TABLE_NAME = k.TABLE_NAME
		WHERE k.TABLE_SCHEMA = DATABASE() AND k.REFERENCED_TABLE_NAME IS NOT NULL
		ORDER BY k.TABLE_NAME, k.COLUMN_NAME`)
	if err != nil {
		return s, fmt.Errorf("reading foreign keys: %w", err)
	}
	defer keys.Close()
	for keys.Next() {
		var k foreignKey
		if err := keys.Scan(&k.Table, &k.Column, &k.RefTable, &k.RefColumn, &k.OnDelete); err != nil {
			return s, err
		}
		s.Keys = append(s.Keys, k)
	}
	return s, keys.Err()
}

// capture copies every row the campaign owns, as of one moment: it reads in
// one consistent-snapshot transaction, so play can go on while it runs and
// the copy never holds half of a change.
func capture(ctx context.Context, db *sql.DB, campaignID string, now time.Time) (*snapshot, error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()
	if _, err := conn.ExecContext(ctx, "SET TRANSACTION ISOLATION LEVEL REPEATABLE READ"); err != nil {
		return nil, err
	}
	if _, err := conn.ExecContext(ctx, "START TRANSACTION WITH CONSISTENT SNAPSHOT, READ ONLY"); err != nil {
		return nil, fmt.Errorf("starting the copy: %w", err)
	}
	defer conn.ExecContext(context.WithoutCancel(ctx), "ROLLBACK") //nolint:errcheck // read-only

	info, err := readSchema(ctx, conn)
	if err != nil {
		return nil, err
	}
	plan := buildPlan(info)
	snap := &snapshot{Format: snapshotFormat, CampaignID: campaignID, TakenAt: now, Campaign: map[string]cell{}}

	camp, err := readRows(ctx, conn, "SELECT "+quoteCols(campaignRowColumns, "")+" FROM campaigns WHERE id = ?", []any{campaignID}, len(campaignRowColumns))
	if err != nil {
		return nil, fmt.Errorf("reading the campaign: %w", err)
	}
	if len(camp) != 1 {
		return nil, fmt.Errorf("campaign %s not found", campaignID)
	}
	for i, name := range campaignRowColumns {
		snap.Campaign[name] = camp[0][i]
	}

	for _, t := range plan.Tables {
		// People's own notes are never put back, so they are not copied:
		// a save point holds nothing a player wrote for themselves.
		if t.Kept {
			continue
		}
		rows, err := readRows(ctx, conn,
			fmt.Sprintf("SELECT %s FROM `%s` t WHERE %s", quoteCols(t.Columns, "t."), t.Name, t.Where),
			repeatArg(campaignID, t.Args), len(t.Columns))
		if err != nil {
			return nil, fmt.Errorf("copying %s: %w", t.Name, err)
		}
		snap.Tables = append(snap.Tables, snapTable{Name: t.Name, Columns: t.Columns, Rows: rows})
	}
	return snap, nil
}

// restore puts the campaign's rows back as the copy holds them, in one
// transaction: either everything goes back or nothing changes. Kept tables
// (people's own notes) are left as they are. A column added since the copy
// was made takes its default; a column or table since removed is skipped.
func restore(ctx context.Context, db *sql.DB, campaignID string, snap *snapshot) ([]ReviewItem, error) {
	if snap.CampaignID != campaignID {
		return nil, fmt.Errorf("this save point belongs to another campaign")
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()

	info, err := readSchema(ctx, conn)
	if err != nil {
		return nil, err
	}
	plan := buildPlan(info)

	// Rows are deleted and put back by hand, children before parents, so the
	// database's own cascades are switched off for this connection only: they
	// would also empty tables going back leaves alone (page history, notes).
	if _, err := conn.ExecContext(ctx, "SET SESSION foreign_key_checks = 0"); err != nil {
		return nil, err
	}
	defer func() {
		// A pooled connection must never go back with key checks off; if
		// switching them on fails, the connection is thrown away instead.
		if _, err := conn.ExecContext(context.WithoutCancel(ctx), "SET SESSION foreign_key_checks = 1"); err != nil {
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		}
	}()

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback() //nolint:errcheck // a no-op after Commit

	audience, err := readAudience(ctx, tx, info, plan, campaignID)
	if err != nil {
		return nil, err
	}
	refs, err := readReferenced(ctx, tx, info, plan, campaignID)
	if err != nil {
		return nil, err
	}

	for i := len(plan.Tables) - 1; i >= 0; i-- {
		t := plan.Tables[i]
		if t.Kept {
			continue
		}
		if err := clearTable(ctx, tx, t, info.PK[t.Name], campaignID); err != nil {
			return nil, fmt.Errorf("clearing %s: %w", t.Name, err)
		}
	}

	live := map[string]tablePlan{}
	for _, t := range plan.Tables {
		live[t.Name] = t
	}
	var review []ReviewItem
	for k := range snap.Tables {
		st := &snap.Tables[k]
		t, ok := live[st.Name]
		if !ok || t.Kept || len(st.Rows) == 0 {
			continue
		}
		review = mergeAudience(st, audience[st.Name], review)
		if err := insertRows(ctx, tx, *st, t.Columns); err != nil {
			return nil, fmt.Errorf("putting back %s: %w", st.Name, err)
		}
	}

	if err := settleReferences(ctx, tx, campaignID, refs); err != nil {
		return nil, err
	}

	// Going back is a change to every page, so pages are stamped as changed
	// now. Their saved times are older than what the Foundry module last
	// recorded, and it drops a copy older than that as a stale echo, so
	// without this linked actors and journals would keep the later values.
	if _, err := tx.ExecContext(ctx, "UPDATE entities SET updated_at = NOW() WHERE campaign_id = ?", campaignID); err != nil {
		return nil, fmt.Errorf("marking pages as changed: %w", err)
	}

	var nowSettings sql.NullString
	if err := tx.QueryRowContext(ctx, "SELECT settings FROM campaigns WHERE id = ? FOR UPDATE", campaignID).Scan(&nowSettings); err != nil {
		return nil, fmt.Errorf("reading the campaign's settings: %w", err)
	}
	sets := make([]string, 0, len(campaignRowColumns))
	args := make([]any, 0, len(campaignRowColumns)+1)
	for _, name := range campaignRowColumns {
		v, ok := snap.Campaign[name]
		if !ok {
			continue
		}
		if name == "settings" {
			merged, err := mergeSettings(v, nowSettings)
			if err != nil {
				return nil, err
			}
			v = merged
		}
		sets = append(sets, "`"+name+"` = ?")
		args = append(args, cellArg(v))
	}
	if len(sets) > 0 {
		args = append(args, campaignID)
		if _, err := tx.ExecContext(ctx, "UPDATE campaigns SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...); err != nil {
			return nil, fmt.Errorf("putting back the campaign's details: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return review, nil
}

// insertRows writes a table's saved rows back, many to a statement, using
// only the columns the table still has.
func insertRows(ctx context.Context, tx *sql.Tx, st snapTable, liveCols []string) error {
	have := map[string]bool{}
	for _, c := range liveCols {
		have[c] = true
	}
	var idx []int
	var cols []string
	for i, c := range st.Columns {
		if have[c] {
			idx = append(idx, i)
			cols = append(cols, c)
		}
	}
	if len(cols) == 0 {
		return nil
	}
	head := fmt.Sprintf("INSERT INTO `%s` (%s) VALUES ", st.Name, quoteCols(cols, ""))
	one := "(" + strings.TrimSuffix(strings.Repeat("?,", len(cols)), ",") + ")"
	// Under the server's placeholder limit and its packet limit.
	const maxArgs, maxBytes = 30000, 4 << 20
	var vals []string
	var args []any
	size := 0
	flush := func() error {
		if len(vals) == 0 {
			return nil
		}
		_, err := tx.ExecContext(ctx, head+strings.Join(vals, ","), args...)
		vals, args, size = vals[:0], args[:0], 0
		return err
	}
	for _, row := range st.Rows {
		for _, i := range idx {
			if i < len(row) {
				args = append(args, cellArg(row[i]))
				size += len(row[i].V)
			} else {
				args = append(args, nil)
			}
		}
		vals = append(vals, one)
		if len(args)+len(cols) > maxArgs || size > maxBytes {
			if err := flush(); err != nil {
				return err
			}
		}
	}
	return flush()
}

func cellArg(c cell) any {
	if c.Null {
		return nil
	}
	if c.V == nil {
		return []byte{}
	}
	return c.V
}

// querier is a connection or transaction.
type querier interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func readRows(ctx context.Context, conn querier, query string, args []any, width int) ([][]cell, error) {
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out [][]cell
	vals := make([]any, width)
	ptrs := make([]any, width)
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := make([]cell, width)
		for i, v := range vals {
			row[i] = toCell(v)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// toCell turns a value as the driver hands it over back into the text or
// bytes the database would take again. Times arrive parsed (the connection
// asks for that) and are written back in the server's own format, in UTC as
// they were read.
func toCell(v any) cell {
	switch x := v.(type) {
	case nil:
		return cell{Null: true}
	case []byte:
		return cell{V: append([]byte{}, x...)}
	case string:
		return cell{V: []byte(x)}
	case int64:
		return cell{V: strconv.AppendInt(nil, x, 10)}
	case float64:
		return cell{V: strconv.AppendFloat(nil, x, 'g', -1, 64)}
	case bool:
		if x {
			return cell{V: []byte("1")}
		}
		return cell{V: []byte("0")}
	case time.Time:
		if x.IsZero() {
			return cell{V: []byte("0000-00-00 00:00:00")}
		}
		return cell{V: []byte(x.UTC().Format("2006-01-02 15:04:05.999999"))}
	default:
		return cell{V: []byte(fmt.Sprint(x))}
	}
}

func quoteCols(cols []string, prefix string) string {
	q := make([]string, len(cols))
	for i, c := range cols {
		q[i] = prefix + "`" + c + "`"
	}
	return strings.Join(q, ", ")
}

func repeatArg(v string, n int) []any {
	out := make([]any, n)
	for i := range out {
		out[i] = v
	}
	return out
}
