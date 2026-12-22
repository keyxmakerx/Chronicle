package media

import (
	"compress/gzip"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

// A clean-up may only take a file nothing uses, and files are used in dozens
// of tables: page pictures and text, maps, tokens, decks, scenes, notes,
// older versions and save points. Naming them by hand misses the next one, so
// FileUses reads the live schema and looks for the file's id in every column
// that could hold it. Only the tables that merely record that a file exists
// or passed by are left out.

// notAUse are those tables. None of them shows a file or can bring one back.
// A table missing from this list only makes a clean-up keep more.
var notAUse = map[string]bool{
	"media_files": true, "trash_batches": true, "ai_brought_pictures": true,
	"audit_log": true, "security_events": true, "api_security_events": true,
	"api_request_log": true, "ai_connection_calls": true, "ai_connection_alerts": true,
}

// fileIDLen is the length of a media id, a UUID in text form. Shorter columns
// cannot hold one.
const fileIDLen = 36

// FileUses finds which files are still used anywhere on the site.
type FileUses struct{ db *sql.DB }

// NewFileUses creates a FileUses over the site's database.
func NewFileUses(db *sql.DB) *FileUses { return &FileUses{db: db} }

// useColumns are one table's columns that could hold a file id. Text and
// compressed columns are read apart; key orders the compressed parts.
type useColumns struct {
	table  string
	text   []string
	packed []string
	key    []string
}

// InUse returns the ids from ids that are used somewhere. Any error means the
// answer is unknown, and the caller must then treat every file as used.
// skipTables adds tables whose mention of a file is not a use to this caller.
func (u *FileUses) InUse(ctx context.Context, ids []string, skipTables ...string) (map[string]bool, error) {
	used := map[string]bool{}
	left := map[string]bool{}
	for _, id := range ids {
		if low := strings.ToLower(id); isFileID([]byte(low)) {
			left[low] = true
		} else {
			// Not an id this search can recognise, so not one it can clear.
			used[id] = true
		}
	}
	if len(left) == 0 {
		return used, nil
	}
	tables, err := u.columns(ctx)
	if err != nil {
		return nil, err
	}
	found := map[string]bool{}
	see := func(b []byte) {
		for _, id := range fileIDsIn(b) {
			if left[id] {
				delete(left, id)
				found[id] = true
			}
		}
	}
	// Compressed copies are the slowest to read, so they go last.
	for _, packed := range []bool{false, true} {
		for _, t := range tables {
			if len(left) == 0 {
				break
			}
			if notAUse[t.table] || slices.Contains(skipTables, t.table) {
				continue
			}
			if packed {
				err = u.readPacked(ctx, t, see)
			} else {
				err = u.readText(ctx, t, see)
			}
			if err != nil {
				return nil, fmt.Errorf("looking for files used in %s: %w", t.table, err)
			}
		}
	}
	for _, id := range ids {
		if found[strings.ToLower(id)] {
			used[id] = true
		}
	}
	return used, nil
}

// columns lists every column of the live schema that could hold a file id.
func (u *FileUses) columns(ctx context.Context) ([]useColumns, error) {
	rows, err := u.db.QueryContext(ctx, `
		SELECT c.TABLE_NAME, c.COLUMN_NAME, c.DATA_TYPE, c.COLUMN_KEY = 'PRI'
		FROM information_schema.COLUMNS c
		JOIN information_schema.TABLES t ON t.TABLE_SCHEMA = c.TABLE_SCHEMA AND t.TABLE_NAME = c.TABLE_NAME
		WHERE c.TABLE_SCHEMA = DATABASE() AND t.TABLE_TYPE = 'BASE TABLE'
		  AND (c.COLUMN_KEY = 'PRI'
		       OR c.DATA_TYPE LIKE '%blob' OR c.DATA_TYPE = 'json'
		       OR c.CHARACTER_MAXIMUM_LENGTH >= ?)
		ORDER BY c.TABLE_NAME, c.ORDINAL_POSITION`, fileIDLen)
	if err != nil {
		return nil, fmt.Errorf("reading the schema: %w", err)
	}
	defer rows.Close()
	var out []useColumns
	for rows.Next() {
		var table, col, typ string
		var pk bool
		if err := rows.Scan(&table, &col, &typ, &pk); err != nil {
			return nil, fmt.Errorf("reading the schema: %w", err)
		}
		if len(out) == 0 || out[len(out)-1].table != table {
			out = append(out, useColumns{table: table})
		}
		t := &out[len(out)-1]
		if pk {
			t.key = append(t.key, col)
		}
		typ = strings.ToLower(typ)
		switch {
		case strings.HasSuffix(typ, "blob"):
			t.packed = append(t.packed, col)
		case strings.HasSuffix(typ, "text"), strings.HasSuffix(typ, "char"), typ == "json", typ == "enum", typ == "set":
			t.text = append(t.text, col)
		}
	}
	return out, rows.Err()
}

func quoteName(s string) string { return "`" + strings.ReplaceAll(s, "`", "``") + "`" }

func quoteNames(names []string) string {
	q := make([]string, len(names))
	for i, n := range names {
		q[i] = quoteName(n)
	}
	return strings.Join(q, ", ")
}

func (u *FileUses) readText(ctx context.Context, t useColumns, see func([]byte)) error {
	if len(t.text) == 0 {
		return nil
	}
	rows, err := u.db.QueryContext(ctx, "SELECT "+quoteNames(t.text)+" FROM "+quoteName(t.table))
	if err != nil {
		return err
	}
	defer rows.Close()
	vals := make([]sql.RawBytes, len(t.text))
	dest := make([]any, len(vals))
	for i := range vals {
		dest[i] = &vals[i]
	}
	for rows.Next() {
		if err := rows.Scan(dest...); err != nil {
			return err
		}
		for _, v := range vals {
			see(v)
		}
	}
	return rows.Err()
}

// readPacked searches gzip copies (save points, packed player changes). One
// copy can span several rows, so a column is read as one stream in key order.
func (u *FileUses) readPacked(ctx context.Context, t useColumns, see func([]byte)) error {
	for _, col := range t.packed {
		if err := u.readPackedColumn(ctx, t, col, see); err != nil {
			return fmt.Errorf("%s: %w", col, err)
		}
	}
	return nil
}

func (u *FileUses) readPackedColumn(ctx context.Context, t useColumns, col string, see func([]byte)) error {
	query := "SELECT " + quoteName(col) + " FROM " + quoteName(t.table) + " WHERE LENGTH(" + quoteName(col) + ") > 0"
	if len(t.key) > 0 {
		query += " ORDER BY " + quoteNames(t.key)
	}
	rows, err := u.db.QueryContext(ctx, query)
	if err != nil {
		return err
	}
	defer rows.Close()

	zr, err := gzip.NewReader(&rowStream{rows: rows})
	if errors.Is(err, io.EOF) {
		return nil
	}
	if err != nil {
		return err
	}
	// The tail of each read is kept, so an id cut in two is still seen.
	buf := make([]byte, 1<<20)
	kept := 0
	for {
		n, err := io.ReadFull(zr, buf[kept:])
		end := kept + n
		see(buf[:end])
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			// ReadFull hides a copy that stops short, so ask the reader again.
			if _, again := zr.Read(buf[:1]); !errors.Is(again, io.EOF) {
				return fmt.Errorf("a stored copy stops short: %w", io.ErrUnexpectedEOF)
			}
			return nil
		}
		if err != nil {
			return err
		}
		kept = copy(buf, buf[end-(fileIDLen-1):end])
	}
}

// rowStream reads a one-column result as one run of bytes.
type rowStream struct {
	rows *sql.Rows
	cur  []byte
}

func (s *rowStream) Read(p []byte) (int, error) {
	for len(s.cur) == 0 {
		if !s.rows.Next() {
			if err := s.rows.Err(); err != nil {
				return 0, err
			}
			return 0, io.EOF
		}
		var b []byte
		if err := s.rows.Scan(&b); err != nil {
			return 0, err
		}
		s.cur = b
	}
	n := copy(p, s.cur)
	s.cur = s.cur[n:]
	return n, nil
}

// fileIDsIn returns, in lower case, every id written anywhere in b.
func fileIDsIn(b []byte) []string {
	var ids []string
	for i := 8; i+28 <= len(b); i++ {
		if b[i] != '-' {
			continue
		}
		if part := b[i-8 : i+28]; isFileID(part) {
			ids = append(ids, strings.ToLower(string(part)))
			i += 27
		}
	}
	return ids
}

// isFileID reports whether b is a UUID in text form.
func isFileID(b []byte) bool {
	if len(b) != fileIDLen {
		return false
	}
	for i, c := range b {
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
				return false
			}
		}
	}
	return true
}
