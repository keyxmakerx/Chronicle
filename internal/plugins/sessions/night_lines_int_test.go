package sessions

import (
	"context"
	"strings"
	"testing"
	"time"
)

// TestDB_NightLines proves the log's SQL against real rows: a line is stored
// and read back in order, a partial update changes only the column it names,
// a note is added once per night and taken off only by its member, a note
// already on any night is reported as such, a night's log moves with it, and
// a deleted session takes its log with it.
func TestDB_NightLines(t *testing.T) {
	db := newScratchDB(t)
	lines := NewNightLineRepository(db)
	entries := NewNightEntryRepository(db)
	ctx := context.Background()

	campID, userID := seedCampaign(t, db)
	_, otherUser := seedCampaign(t, db)
	sid := seedSession(t, db, campID, userID, "Weekly")
	other := seedSession(t, db, campID, userID, "Moved to")
	gone := seedSession(t, db, campID, userID, "Deleted")

	base := time.Date(2026, 10, 10, 21, 0, 0, 0, time.UTC)
	for i, l := range []NightLineRow{
		{ID: newDBID(t), CampaignID: campID, SessionID: sid, Date: "2026-10-10", UserID: userID, BodyHTML: "<b>one</b>", Audience: "party", CreatedAt: base},
		{ID: newDBID(t), CampaignID: campID, SessionID: sid, Date: "2026-10-10", UserID: userID, BodyHTML: "two", Audience: "me", CreatedAt: base.Add(time.Millisecond)},
		{ID: newDBID(t), CampaignID: campID, SessionID: sid, Date: "2026-10-17", UserID: userID, BodyHTML: "next week", Audience: "party", CreatedAt: base},
		{ID: newDBID(t), CampaignID: campID, SessionID: gone, Date: "2026-10-10", UserID: userID, BodyHTML: "doomed", Audience: "party", CreatedAt: base},
	} {
		if err := lines.InsertLine(ctx, l); err != nil {
			t.Fatalf("insert %d: %v", i, err)
		}
	}
	night, err := lines.ListLines(ctx, sid, "2026-10-10")
	if err != nil || len(night) != 2 || night[0].BodyHTML != "<b>one</b>" || night[1].Audience != "me" || night[0].Date != "2026-10-10" || !night[0].CreatedAt.Equal(base) {
		t.Fatalf("night = %+v, %v", night, err)
	}

	t.Run("an update names only what it changes", func(t *testing.T) {
		text, aud := "edited", "me"
		if err := lines.UpdateLine(ctx, night[0].ID, &text, nil); err != nil {
			t.Fatal(err)
		}
		got, _ := lines.GetLine(ctx, night[0].ID)
		if got == nil || got.BodyHTML != "edited" || got.Audience != "party" {
			t.Errorf("after text only: %+v", got)
		}
		if err := lines.UpdateLine(ctx, night[0].ID, nil, &aud); err != nil {
			t.Fatal(err)
		}
		got, _ = lines.GetLine(ctx, night[0].ID)
		if got.BodyHTML != "edited" || got.Audience != "me" {
			t.Errorf("after audience only: %+v", got)
		}
	})

	t.Run("a line goes, and a missing one reads as none", func(t *testing.T) {
		if err := lines.DeleteLine(ctx, night[1].ID); err != nil {
			t.Fatal(err)
		}
		if got, err := lines.GetLine(ctx, night[1].ID); got != nil || err != nil {
			t.Errorf("deleted line = %+v, %v", got, err)
		}
	})

	t.Run("notes join a night once and leave only by their member", func(t *testing.T) {
		if ok, err := lines.InsertNightNote(ctx, NightNoteRow{SessionID: sid, Date: "2026-10-10", UserID: userID, NoteID: "n-a"}); err != nil || !ok {
			t.Fatalf("first add = %v, %v", ok, err)
		}
		if ok, err := lines.InsertNightNote(ctx, NightNoteRow{SessionID: sid, Date: "2026-10-10", UserID: userID, NoteID: "n-a"}); err != nil || ok {
			t.Errorf("second add = %v, %v", ok, err)
		}
		if err := lines.DeleteNightNote(ctx, sid, "2026-10-10", "n-a", otherUser); err != nil {
			t.Fatal(err)
		}
		if rows, _ := lines.ListNightNotes(ctx, sid, "2026-10-10"); len(rows) != 1 || rows[0].NoteID != "n-a" || rows[0].Date != "2026-10-10" {
			t.Errorf("another member's removal changed %+v", rows)
		}
		if err := lines.DeleteNightNote(ctx, sid, "2026-10-10", "n-a", userID); err != nil {
			t.Fatal(err)
		}
		if rows, _ := lines.ListNightNotes(ctx, sid, "2026-10-10"); len(rows) != 0 {
			t.Errorf("rows after removal = %+v", rows)
		}
	})

	t.Run("a note is on a night as an added note or as an entry", func(t *testing.T) {
		if _, err := lines.InsertNightNote(ctx, NightNoteRow{SessionID: sid, Date: "2026-10-17", UserID: userID, NoteID: "n-added"}); err != nil {
			t.Fatal(err)
		}
		if err := entries.InsertNightEntry(ctx, NightEntryRow{SessionID: sid, Date: "2026-10-17", UserID: userID, NoteID: "n-entry"}); err != nil {
			t.Fatal(err)
		}
		got, err := lines.NotesOnNights(ctx, []string{"n-added", "n-entry", "n-free"})
		if err != nil || len(got) != 2 || !got["n-added"] || !got["n-entry"] {
			t.Errorf("on nights = %v, %v", got, err)
		}
		if got, err := lines.NotesOnNights(ctx, nil); err != nil || len(got) != 0 {
			t.Errorf("no ids = %v, %v", got, err)
		}
	})

	t.Run("a moved night takes its log, a repeat moves nothing more", func(t *testing.T) {
		if err := lines.MoveNightLog(ctx, sid, "2026-10-10", sid, "2026-10-12"); err != nil {
			t.Fatal(err)
		}
		if l, _ := lines.ListLines(ctx, sid, "2026-10-12"); len(l) != 1 || l[0].BodyHTML != "edited" {
			t.Errorf("lines on the 12th = %+v", l)
		}
		if l, _ := lines.ListLines(ctx, sid, "2026-10-10"); len(l) != 0 {
			t.Errorf("lines left on the 10th = %+v", l)
		}
		if err := lines.MoveNightLog(ctx, sid, "2026-10-10", sid, "2026-10-12"); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("a note the target night already has stays where it was", func(t *testing.T) {
		for _, d := range []string{"2026-11-01", "2026-11-08"} {
			if _, err := lines.InsertNightNote(ctx, NightNoteRow{SessionID: sid, Date: d, UserID: userID, NoteID: "n-both"}); err != nil {
				t.Fatal(err)
			}
		}
		if err := lines.MoveNightLog(ctx, sid, "2026-11-01", sid, "2026-11-08"); err != nil {
			t.Fatal(err)
		}
		if rows, _ := lines.ListNightNotes(ctx, sid, "2026-11-08"); len(rows) != 1 {
			t.Errorf("rows on the 8th = %+v", rows)
		}
	})

	t.Run("a series handed on takes the later nights", func(t *testing.T) {
		if err := lines.MoveNightLogFrom(ctx, sid, other, "2026-10-15"); err != nil {
			t.Fatal(err)
		}
		if l, _ := lines.ListLines(ctx, other, "2026-10-17"); len(l) != 1 || l[0].BodyHTML != "next week" {
			t.Errorf("handed-on lines = %+v", l)
		}
		if l, _ := lines.ListLines(ctx, sid, "2026-10-12"); len(l) != 1 {
			t.Errorf("an earlier night moved too: %+v", l)
		}
		if rows, _ := lines.ListNightNotes(ctx, other, "2026-10-17"); len(rows) != 1 || rows[0].NoteID != "n-added" {
			t.Errorf("handed-on notes = %+v", rows)
		}
	})

	t.Run("a deleted session takes its log", func(t *testing.T) {
		if _, err := db.Exec(`DELETE FROM sessions WHERE id = ?`, gone); err != nil {
			t.Fatal(err)
		}
		if l, _ := lines.ListLines(ctx, gone, "2026-10-10"); len(l) != 0 {
			t.Errorf("lines of a deleted session = %+v", l)
		}
	})
}

// TestDB_NightLinesMigrationIsRepeatable applies the night lines'
// migrations again on top of themselves: nothing errors and nothing is lost.
func TestDB_NightLinesMigrationIsRepeatable(t *testing.T) {
	db := newScratchDB(t)
	var up []byte
	for _, f := range []string{"016_night_lines", "021_night_line_hero"} {
		b, err := MigrationsFS.ReadFile("migrations/" + f + ".up.sql")
		if err != nil {
			t.Fatal(err)
		}
		up = append(up, b...)
	}
	campID, userID := seedCampaign(t, db)
	sid := seedSession(t, db, campID, userID, "Weekly")
	lines := NewNightLineRepository(db)
	if err := lines.InsertLine(context.Background(), NightLineRow{ID: newDBID(t), CampaignID: campID, SessionID: sid, Date: "2026-10-10", UserID: userID, BodyHTML: "kept", Audience: "party"}); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range splitSQL(string(up)) {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("second run: %v\n%s", err, stmt)
		}
	}
	if l, _ := lines.ListLines(context.Background(), sid, "2026-10-10"); len(l) != 1 {
		t.Errorf("lines after a second run = %+v", l)
	}
}

// splitSQL cuts a migration into its statements: comment lines dropped, split
// on semicolons. The migration holds no semicolon inside a string.
func splitSQL(src string) []string {
	var kept []string
	for _, l := range strings.Split(src, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(l), "--") {
			kept = append(kept, l)
		}
	}
	var out []string
	for _, s := range strings.Split(strings.Join(kept, "\n"), ";") {
		if strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}
