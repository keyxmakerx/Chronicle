package app

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/keyxmakerx/chronicle/internal/database/dbtest"
	"github.com/keyxmakerx/chronicle/internal/plugins/calendar"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/sessions"
)

// A series' recaps and their pictures come back on the same dates through a
// backup, a night the series has moved away from included.
func TestIntegration_NightRecapsExportImport(t *testing.T) {
	db := dbtest.Open(t, dbtest.Options{Prefix: "chronicle_nightrec_", Plugins: []dbtest.PluginMigrations{
		dbtest.PluginDir(t, calendar.PluginSlug), dbtest.PluginDir(t, sessions.SessionsAddonSlug),
	}})
	ctx := context.Background()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	user, from, to, pic := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	exec(`INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, 'Ana', 'x')`, user, user+"@example.test")
	for _, c := range []string{from, to} {
		exec(`INSERT INTO campaigns (id, name, slug, created_by) VALUES (?, 'Table', ?, ?)`, c, c, user)
	}
	exec(`INSERT INTO media_files (id, campaign_id, uploaded_by, filename, original_name, mime_type, file_size) VALUES (?,?,?,'a.jpg','a.jpg','image/jpeg',1)`, pic, from, user)

	svc := sessions.NewSessionService(sessions.NewSessionRepository(db), nil, nil)
	pictures := sessions.NewNightPictures(db)
	date, every := "2026-10-03", sessions.RecurrenceWeekly
	s, err := svc.CreateSession(ctx, from, sessions.CreateSessionInput{Name: "Friday", ScheduledDate: &date, IsRecurring: true, RecurrenceType: &every, CreatedBy: user})
	if err != nil {
		t.Fatal(err)
	}
	for d, text := range map[string]string{"": "<p>one</p>", "2026-10-10": "<p>two</p>"} {
		if err := svc.UpdateNightRecap(ctx, s.ID, d, &text, &text); err != nil {
			t.Fatal(err)
		}
	}
	// A recap on a day the series no longer meets.
	gone := "<p>gone</p>"
	if err := svc.RestoreNightRecap(ctx, s.ID, "2026-10-07", &gone, &gone); err != nil {
		t.Fatal(err)
	}
	if err := pictures.RestorePicture(ctx, s.ID, "2026-10-10", pic); err != nil {
		t.Fatal(err)
	}

	presence := sessions.NewNightPresence(db)
	if err := presence.Restore(ctx, s.ID, sessions.PresenceCorrection{Date: "2026-10-10", UserID: user, WasThere: true, SetBy: user}); err != nil {
		t.Fatal(err)
	}

	out, err := (&sessionExportAdapter{svc: svc, pictures: pictures, presence: presence}).ExportSessions(ctx, from, func(string) string { return "" })
	if err != nil || len(out) != 1 || len(out[0].NightRecaps) != 2 {
		t.Fatalf("export = %+v, %v", out, err)
	}
	ids, report := campaigns.NewIDMap(to), campaigns.NewImportReport()
	ids.MediaIDs["old"] = pic
	if err := (&sessionImportAdapter{svc: svc, pictures: pictures, presence: presence}).ImportSessions(ctx, to, user, out, ids, report); err != nil {
		t.Fatal(err)
	}
	if report.HasFailures() {
		t.Fatalf("report: %s", report.Summary())
	}
	list, err := svc.ListSessions(ctx, to)
	if err != nil || len(list) != 1 {
		t.Fatalf("imported = %+v, %v", list, err)
	}
	if fixed, err := presence.List(ctx, list[0].ID); err != nil || len(fixed) != 1 || fixed[0].Date != "2026-10-10" || !fixed[0].WasThere {
		t.Errorf("imported attendance = %+v, %v", fixed, err)
	}
	got, err := svc.GetSession(ctx, list[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.RecapHTML == nil || *got.RecapHTML != "<p>one</p>" || len(got.NightRecaps) != 2 {
		t.Fatalf("imported recaps = %v, %+v", got.RecapHTML, got.NightRecaps)
	}
	for i, want := range []struct{ date, html, picture string }{{"2026-10-07", "<p>gone</p>", ""}, {"2026-10-10", "<p>two</p>", pic}} {
		n := got.NightRecaps[i]
		if n.Date != want.date || n.RecapHTML == nil || *n.RecapHTML != want.html || n.PictureID != want.picture {
			t.Errorf("night %d = %+v", i, n)
		}
	}
}
