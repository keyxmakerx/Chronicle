package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/keyxmakerx/chronicle/internal/database"
	"github.com/keyxmakerx/chronicle/internal/plugins/admin"
	"github.com/keyxmakerx/chronicle/internal/plugins/foundry_vtt"
	"github.com/keyxmakerx/chronicle/internal/plugins/media"
)

// These tests live here because only this package knows every plugin's tables,
// and the clean-up is only as safe as the place it forgets to look.

// fileUsesDB is a scratch database with the full schema, and a connection on
// which a row can be written by its interesting columns alone.
func fileUsesDB(t *testing.T) (*sql.DB, *sql.Conn) {
	t.Helper()
	if testing.Short() {
		t.Skip("needs a database; skipped under -short")
	}
	db, dsn := newScratchSchema(t)
	if err := database.RunMigrations(db, dsn, coreMigrationsDir(t)); err != nil {
		t.Fatalf("core migrations: %v", err)
	}
	if err := foundry_vtt.ReconcileConsolidationState(context.Background(), db); err != nil {
		t.Fatalf("foundry_vtt reconcile: %v", err)
	}
	for _, r := range database.RunPluginMigrations(db, registeredPlugins()) {
		if !r.Healthy {
			t.Fatalf("plugin %s: %v", r.Slug, r.Error)
		}
	}
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	for _, q := range []string{"SET SESSION sql_mode = ''", "SET SESSION foreign_key_checks = 0", "SET SESSION check_constraint_checks = 0"} {
		if _, err := conn.ExecContext(context.Background(), q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	return db, conn
}

func insertRow(t *testing.T, conn *sql.Conn, table string, vals map[string]any) {
	t.Helper()
	var cols, marks []string
	var args []any
	for c, v := range vals {
		cols, marks, args = append(cols, "`"+c+"`"), append(marks, "?"), append(args, v)
	}
	q := fmt.Sprintf("INSERT INTO `%s` (%s) VALUES (%s)", table, strings.Join(cols, ","), strings.Join(marks, ","))
	if _, err := conn.ExecContext(context.Background(), q, args...); err != nil {
		t.Fatalf("insert into %s: %v", table, err)
	}
}

func gz(t *testing.T, s string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write([]byte(s)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// recordsOnly are the tables whose mention of a file is not a use. Adding one
// lets the clean-up take files named there, so each needs a reason here.
var recordsOnly = map[string]string{
	"media_files":          "the file's own row",
	"trash_batches":        "the clean-up itself",
	"ai_brought_pictures":  "tracks what an AI brought until it is used",
	"audit_log":            "says what happened",
	"security_events":      "logs every upload",
	"api_security_events":  "logs refused calls",
	"api_request_log":      "logs the address of every call",
	"ai_connection_calls":  "logs an AI's calls",
	"ai_connection_alerts": "warnings about an AI's calls",
}

// Every column of the real schema that can hold a file id is searched, so a
// table added later is covered without anyone naming it here.
func TestFileUses_EveryColumn(t *testing.T) {
	db, conn := fileUsesDB(t)
	ctx := context.Background()
	rows, err := db.QueryContext(ctx, `
		SELECT c.TABLE_NAME, c.COLUMN_NAME, c.DATA_TYPE
		FROM information_schema.COLUMNS c JOIN information_schema.TABLES t USING (TABLE_SCHEMA, TABLE_NAME)
		WHERE c.TABLE_SCHEMA = DATABASE() AND t.TABLE_TYPE = 'BASE TABLE' AND c.IS_GENERATED = 'NEVER'
		  AND (c.DATA_TYPE LIKE '%blob' OR c.DATA_TYPE LIKE '%text' OR (c.DATA_TYPE LIKE '%char' AND c.CHARACTER_MAXIMUM_LENGTH >= 36))`)
	if err != nil {
		t.Fatal(err)
	}
	tables := map[string]map[string]any{}
	where := map[string]string{}
	var ids []string
	for rows.Next() {
		var table, col, typ string
		if err := rows.Scan(&table, &col, &typ); err != nil {
			t.Fatal(err)
		}
		if tables[table] == nil {
			tables[table] = map[string]any{}
		}
		id := uuid.NewString()
		tables[table][col] = id
		if strings.HasSuffix(typ, "blob") {
			tables[table][col] = gz(t, "copy of "+id)
		}
		where[id] = table + "." + col
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(ids) < 500 {
		t.Fatalf("found only %d columns; the schema was not read", len(ids))
	}
	for table, vals := range tables {
		insertRow(t, conn, table, vals)
	}

	used, err := media.NewFileUses(db).InUse(ctx, ids)
	if err != nil {
		t.Fatal(err)
	}
	var missed, wrong []string
	for _, id := range ids {
		table, _, _ := strings.Cut(where[id], ".")
		_, record := recordsOnly[table]
		if !record && !used[id] {
			missed = append(missed, where[id])
		}
		if record && used[id] {
			wrong = append(wrong, where[id])
		}
	}
	sort.Strings(missed)
	sort.Strings(wrong)
	if len(missed) > 0 {
		t.Errorf("a file named here would be offered for deletion: %s", strings.Join(missed, ", "))
	}
	if len(wrong) > 0 {
		t.Errorf("a mere record counts as a use: %s", strings.Join(wrong, ", "))
	}
	for table := range recordsOnly {
		if tables[table] == nil {
			t.Errorf("%s is not a table any more", table)
		}
	}
}

// Each place Chronicle uses a file, in the form it is stored there.
func TestDataHygiene_KeepsFilesInUse(t *testing.T) {
	db, conn := fileUsesDB(t)
	ctx := context.Background()
	old := time.Now().UTC().Add(-48 * time.Hour)

	html := func(id string) any { return `<p>x</p><img src="/media/` + id + `?w=800" alt="">` }
	path := func(id string) any { return "2026/09/" + id + ".png" }
	bare := func(id string) any { return id }
	jsonOf := func(key string) func(string) any {
		return func(id string) any { return `{"` + key + `":"` + id + `"}` }
	}
	places := []struct {
		name, table, column string
		value               func(id string) any
	}{
		{"page picture", "entities", "image_path", bare},
		{"page picture kept as a path", "entities", "image_path", path},
		{"page cover", "entities", "cover_image_path", bare},
		{"page text", "entities", "entry_html", html},
		{"page text as the editor keeps it", "entities", "entry", jsonOf("src")},
		{"players' notes on a page", "entities", "player_notes_html", html},
		{"token picture", "entities", "fields_data", jsonOf("token_image")},
		{"moving token", "entities", "fields_data", jsonOf("token_loop")},
		{"framed picture", "entities", "fields_data", jsonOf("framed_image")},
		{"a token's look for a state", "entities", "fields_data", func(id string) any { return `{"token_looks":[{"token_image":"` + id + `"}]}` }},
		{"a page's look in another era", "entity_era_versions", "image_path", bare},
		{"an older version of a page", "entity_versions", "entry_html", html},
		{"file kept with a page", "page_files", "media_id", bare},
		{"post", "entity_posts", "entry_html", html},
		{"tag picture", "tags", "image_path", bare},
		{"note picture", "note_pictures", "media_id", bare},
		{"note text", "notes", "entry_html", html},
		{"an older version of a note", "note_versions", "entry_html", html},
		{"map", "maps", "image_id", bare},
		{"token on a map", "map_tokens", "image_path", bare},
		{"drawing on a map", "map_drawings", "image_id", bare},
		{"card in a deck", "deck_cards", "picture", bare},
		{"campaign backdrop", "campaigns", "backdrop_path", path},
		{"member picture", "users", "avatar_path", path},
		{"shared creature", "bestiary_publications", "artwork_media_id", bare},
		{"calendar event", "calendar_events", "description_html", html},
		{"packed player changes", "player_change_packs", "body", func(id string) any { return gz(t, `[{"src":"/media/`+id+`"}]`) }},
	}
	addFile := func(name string, at time.Time) string {
		id := uuid.NewString()
		insertRow(t, conn, "media_files", map[string]any{
			"id": id, "filename": "2026/09/" + id + ".png", "original_name": name, "mime_type": "image/png",
			"file_size": 10, "usage_type": "attachment", "thumbnail_paths": "{}", "created_at": at,
		})
		return id
	}
	want := map[string]string{}
	keys := 0
	for _, p := range places {
		id := addFile(p.name, old)
		want[p.name] = id
		row := map[string]any{p.column: p.value(id)}
		// A key of its own, where the table's key is a text id.
		var typ sql.NullString
		if err := conn.QueryRowContext(ctx, `SELECT MAX(DATA_TYPE) FROM information_schema.COLUMNS
			WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? AND COLUMN_NAME = 'id'`, p.table).Scan(&typ); err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(typ.String, "char") {
			row["id"] = uuid.NewString()
		}
		if p.table == "entities" || p.table == "campaigns" || p.table == "tags" {
			keys++
			row["slug"] = fmt.Sprintf("p-%d", keys)
		}
		insertRow(t, conn, p.table, row)
	}

	// A save point is one compressed copy cut across rows, here through the
	// middle of the id.
	saved := addFile("save point", old)
	want["save point"] = saved
	// Stored without compression the id stays readable, so the cut can be
	// placed inside it.
	var buf bytes.Buffer
	zw, err := gzip.NewWriterLevel(&buf, gzip.NoCompression)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := zw.Write([]byte(strings.Repeat("filler ", 200) + saved + " end")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	cut := bytes.Index(buf.Bytes(), []byte(saved)) + 10
	insertRow(t, conn, "campaign_save_point_parts", map[string]any{"save_point_id": "a", "part": 0, "data": buf.Bytes()[:cut]})
	insertRow(t, conn, "campaign_save_point_parts", map[string]any{"save_point_id": "a", "part": 1, "data": buf.Bytes()[cut:]})

	unused := addFile("unused", old)
	insertRow(t, conn, "security_events", map[string]any{"event_type": "media.uploaded", "details": `{"file_id":"` + unused + `"}`})
	fresh := addFile("just uploaded", time.Now().UTC())

	scanner := admin.NewHygieneService(db, media.NewMediaRepository(db), nil, t.TempDir(), nil)
	items, err := scanner.ScanOrphanedMedia(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]admin.OrphanedMediaItem{}
	for _, it := range items {
		got[it.ID] = it
	}
	for name, id := range want {
		t.Run(name, func(t *testing.T) {
			if it, ok := got[id]; !ok || !it.Referenced {
				t.Errorf("listed=%v in use=%v, want it kept as in use", ok, it.Referenced)
			}
		})
	}
	if it, ok := got[unused]; !ok || it.Referenced {
		t.Errorf("unused file: listed=%v in use=%v, want it offered", ok, it.Referenced)
	}
	if _, ok := got[fresh]; ok {
		t.Error("a file uploaded a moment ago is offered before anyone could save its page")
	}

	// One copy that can't be read leaves the answer unknown.
	if _, err := conn.ExecContext(ctx, `DELETE FROM campaign_save_point_parts WHERE part = 1`); err != nil {
		t.Fatal(err)
	}
	if items, err := scanner.ScanOrphanedMedia(ctx); err == nil {
		t.Errorf("a save point that can't be read still gave a list of %d files", len(items))
	}
}
