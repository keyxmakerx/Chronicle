package app

import (
	"context"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/calendar"
	"github.com/keyxmakerx/chronicle/internal/plugins/worldturn"
)

// Today must answer each reader as the calendar itself would.
func TestWorldTurnDay_FollowsWhoMayReadTheCalendar_DB(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}
	db := openTimelineTestDB(t)
	t.Cleanup(func() { db.Close() })
	ctx := context.Background()
	svc := calendar.NewCalendarService(calendar.NewCalendarRepository(db),
		calendar.NewEventRepository(db), calendar.NewEventKindRepository(db), calendar.NewWeatherRepository(db))
	day := &worldTurnDay{svc: svc}

	for _, tc := range []struct {
		name, visibility string
		rules            func(player string) string
		player, visitor  bool
	}{
		{name: "shown to everyone", visibility: "everyone", player: true, visitor: true},
		{name: "the Director's only", visibility: "dm_only"},
		{name: "kept from one player", visibility: "everyone", rules: func(p string) string { return `{"denied_users":["` + p + `"]}` }},
		{name: "shown to one player", visibility: "everyone", rules: func(p string) string { return `{"allowed_users":["` + p + `"]}` }, player: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			campaignID, player := newCalRoundTripCampaign(t, db, "turn-day")
			cal, err := svc.CreateCalendar(ctx, campaignID, calendar.CreateCalendarInput{Name: "Tides", CurrentYear: 812, Visibility: tc.visibility})
			if err != nil {
				t.Fatal(err)
			}
			if tc.rules != nil {
				mustGalleryExec(t, db, `UPDATE calendars SET visibility_rules = ? WHERE id = ?`, tc.rules(player), cal.ID)
			}
			for _, who := range []struct {
				name string
				v    worldturn.Viewer
				sees bool
			}{
				{"Director", worldturn.Viewer{Role: permissions.RoleOwner, Director: true}, true},
				{"player", worldturn.Viewer{Role: permissions.RolePlayer, UserID: player}, tc.player},
				{"visitor", worldturn.Viewer{Role: permissions.RolePlayer}, tc.visitor},
			} {
				got, err := day.Today(ctx, campaignID, who.v)
				if err != nil {
					t.Fatalf("%s: %v", who.name, err)
				}
				if (got != "") != who.sees {
					t.Errorf("%s reads %q, want a date: %v", who.name, got, who.sees)
				}
			}
		})
	}
}
