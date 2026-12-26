// reconcile_sky_events_integration_test.go checks against a real MariaDB
// which stored events the sky repair reads and writes. Skipped under `-short`.
package calendar

import (
	"context"
	"testing"
)

func TestDrawGeneratedSkies_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}
	db := openTestDB(t)
	t.Cleanup(func() { db.Close() })

	ctx := context.Background()
	calRepo, eventRepo := NewCalendarRepository(db), NewEventRepository(db)
	fix := newTestCampaign(t, db, "skies")
	cal := newTestCalendar(testUUID(t), fix.CampaignID, "Skies")
	if err := calRepo.Create(ctx, cal); err != nil {
		t.Fatalf("Create calendar: %v", err)
	}
	words := "Every moon is new at once: the darkest night of the season. Smugglers and thieves are busy."
	rich := "<p>" + words + "</p>"
	mark, own := `{"type":"generated","lane":"sky","sig":"abc"}`, `{"type":"comet"}`
	add := func(plain, html, payload *string) string {
		e := &Event{ID: testUUID(t), CalendarID: cal.ID, Name: "Moonless night", Year: 5, Month: 1, Day: 3, Visibility: "everyone", AllDay: true, Description: plain, DescriptionHTML: html, Payload: payload}
		if err := eventRepo.CreateEvent(ctx, e); err != nil {
			t.Fatalf("CreateEvent: %v", err)
		}
		return e.ID
	}
	want := map[string]string{
		add(nil, &rich, nil):    `{"type":"dark-night"}`,
		add(&words, nil, &mark): `{"type":"dark-night","generated":{"lane":"sky","sig":"abc"}}`,
		add(&words, nil, &own):  own,
		add(nil, nil, nil):      "",
	}
	store := NewGeneratedSkyStore(db, calRepo)
	// The shared test database may hold other tests' events; only these count.
	if _, err := DrawGeneratedSkies(ctx, store, fakeSkyOnce{}); err != nil {
		t.Fatal(err)
	}
	for id, w := range want {
		e, err := eventRepo.GetEvent(ctx, id)
		if err != nil || e == nil {
			t.Fatalf("GetEvent: %v", err)
		}
		got := ""
		if e.Payload != nil {
			got = *e.Payload
		}
		if got != w {
			t.Errorf("payload %q, want %q", got, w)
		}
	}
}
