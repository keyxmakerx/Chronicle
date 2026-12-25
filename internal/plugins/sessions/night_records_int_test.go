package sessions

import (
	"context"
	"testing"
	"time"
)

// A story counts nights from these reads: played ones with who declined, the
// ones still planned, and the last day each page was seen.
func TestDB_NightRecords(t *testing.T) {
	db := newScratchDB(t)
	ctx := context.Background()
	camp, owner := seedCampaign(t, db)
	elsewhere, _ := seedCampaign(t, db)
	tam, jo := seedUser(t, db, "Tam"), seedUser(t, db, "Jo")
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	night := func(campaign, date, status string, weekly bool) string {
		t.Helper()
		id := seedSession(t, db, campaign, owner, date)
		exec(`UPDATE sessions SET scheduled_date = ?, status = ?, is_recurring = ?, recurrence_type = IF(?, 'weekly', NULL) WHERE id = ?`,
			date, status, weekly, weekly, id)
		return id
	}
	one := night(camp, "2026-01-02", StatusCompleted, false)
	exec(`INSERT INTO session_attendees (session_id, user_id, status) VALUES (?,?,?), (?,?,?)`, one, tam, RSVPDeclined, one, jo, RSVPAccepted)
	// A series row marked played is its own night; its answers are per night.
	series := night(camp, "2026-01-09", StatusCompleted, true)
	exec(`INSERT INTO session_attendees (session_id, user_id, status) VALUES (?,?,?)`, series, tam, RSVPDeclined)
	exec(`INSERT INTO session_occurrence_rsvps (session_id, user_id, occurrence_date, status) VALUES (?,?,?,?), (?,?,?,?)`,
		series, jo, "2026-01-09", RSVPDeclined, series, tam, "2026-01-16", RSVPDeclined)
	gone := night(camp, "2026-01-10", StatusCompleted, false)
	exec(`UPDATE sessions SET deleted_at = NOW() WHERE id = ?`, gone)
	night(camp, "2026-01-11", StatusCancelled, false)
	night(elsewhere, "2026-01-12", StatusCompleted, false)
	next := night(camp, "2026-01-16", StatusPlanned, true)
	exec(`UPDATE sessions SET recurrence_end_date = '2026-01-30' WHERE id = ?`, next)
	moved := night(camp, "2026-01-20", StatusPlanned, false)
	exec(`INSERT INTO session_occurrence_skips (session_id, occurrence_date) VALUES (?, '2026-01-23')`, next)

	r := NewNightRecords(db)
	played, err := r.PlayedNights(ctx, camp)
	if err != nil {
		t.Fatal(err)
	}
	if len(played) != 2 || played[0].Date != "2026-01-02" || played[1].Date != "2026-01-09" ||
		!played[0].Declined[tam] || played[0].Declined[jo] || played[1].Declined[tam] || !played[1].Declined[jo] {
		t.Errorf("played = %+v", played)
	}
	planned, err := r.PlannedNights(ctx, camp, time.Date(2026, 1, 17, 1, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if len(planned) != 3 || planned[0].Date != "2026-01-16" || planned[1].SessionID != moved || planned[1].Recurring ||
		planned[2].Date != "2026-01-30" || !planned[2].Recurring {
		t.Errorf("planned = %+v", planned)
	}

	exec(`INSERT INTO entity_types (campaign_id, slug, name, name_plural) VALUES (?, 'npc', 'NPC', 'NPCs')`, camp)
	page := func(name string) string {
		t.Helper()
		id := newDBID(t)
		exec(`INSERT INTO entities (id, campaign_id, entity_type_id, name, slug, is_private, visibility, created_by, created_at, updated_at)
			VALUES (?, ?, (SELECT id FROM entity_types WHERE campaign_id = ?), ?, ?, false, 'default', ?, NOW(), NOW())`, id, camp, camp, name, id, owner)
		return id
	}
	seen := func(session, date, entity, state string) {
		t.Helper()
		exec(`INSERT INTO session_night_sightings (session_id, occurrence_date, entity_id, state, source) VALUES (?,?,?,?,'manual')`, session, date, entity, state)
	}
	twice, denied, linked, ahead, never := page("Twice"), page("Denied"), page("Linked"), page("Ahead"), page("Never")
	seen(one, "2026-01-02", twice, "seen")
	seen(series, "2026-01-09", twice, "seen")
	seen(gone, "2026-01-10", twice, "seen")
	seen(one, "2026-01-02", denied, "not_seen")
	exec(`INSERT INTO session_entities (session_id, entity_id, role) VALUES (?,?,'key'), (?,?,'encountered'), (?,?,'key')`,
		one, denied, one, linked, moved, ahead)
	got, err := r.LastSeenAmong(ctx, camp, []string{twice, denied, linked, ahead, never})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[twice] != "2026-01-09" || got[linked] != "2026-01-02" {
		t.Errorf("last seen = %v", got)
	}
}
