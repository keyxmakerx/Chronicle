package timeline

import (
	"context"
	"testing"
)

// Standalone events follow their month through a swap, on the bound calendar
// alone; an event in an unmoved or removed month keeps its position.
func TestRemapMonthPositions_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}
	db := openTestDB(t)
	ctx := context.Background()
	user, camp, calA, calB := testUUID(t), testUUID(t), testUUID(t), testUUID(t)
	mustExec(t, db, `INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, 'Remap', 'x')`, user, user+"@example.test")
	mustExec(t, db, `INSERT INTO campaigns (id, name, slug, created_by) VALUES (?, 'Remap', ?, ?)`, camp, "remap-"+camp[:8], user)
	lineOn := func(cal any) string {
		id := testUUID(t)
		mustExec(t, db, `INSERT INTO timelines (id, campaign_id, calendar_id, name, created_by) VALUES (?, ?, ?, 'Line', ?)`, id, camp, cal, user)
		return id
	}
	mustExec(t, db, `INSERT INTO calendars (id, campaign_id, name) VALUES (?, ?, 'A'), (?, ?, 'B')`, calA, camp, calB, camp)
	onA, onB, onNone := lineOn(calA), lineOn(calB), lineOn(nil)
	add := func(line string, month int, end any) string {
		id := testUUID(t)
		mustExec(t, db, `INSERT INTO timeline_events (id, timeline_id, name, year, month, day, end_month) VALUES (?, ?, 'E', 5, ?, 2, ?)`, id, line, month, end)
		return id
	}
	tests := []struct {
		name      string
		id        string
		want, end int
	}{
		{"swapped, with its end", add(onA, 1, 3), 3, 1},
		{"swapped back", add(onA, 3, nil), 1, 0},
		{"unmoved month", add(onA, 2, 1), 2, 3},
		{"another calendar", add(onB, 1, 3), 1, 3},
		{"no calendar", add(onNone, 1, nil), 1, 0},
	}
	svc := NewTimelineService(NewTimelineRepository(db), nil, nil, nil)
	if err := svc.RemapMonthPositions(ctx, camp, calA, map[int]int{1: 3, 3: 1}); err != nil {
		t.Fatal(err)
	}
	for _, tt := range tests {
		var month, end int
		if err := db.QueryRow(`SELECT month, COALESCE(end_month, 0) FROM timeline_events WHERE id = ?`, tt.id).Scan(&month, &end); err != nil {
			t.Fatal(err)
		}
		if month != tt.want || end != tt.end {
			t.Errorf("%s: month %d end %d, want %d and %d", tt.name, month, end, tt.want, tt.end)
		}
	}
	if err := svc.RemapMonthPositions(ctx, camp, "", map[int]int{1: 3}); err == nil {
		t.Error("an empty calendar id must be refused")
	}
}
