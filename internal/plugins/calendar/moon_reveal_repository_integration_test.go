// moon_reveal_repository_integration_test.go exercises MoonRevealRepository
// against a real MariaDB: days and event reveals read back as written, a
// write scoped to another calendar changes nothing, and reveals cascade with
// the moon and with the event. Skipped under `-short`.
package calendar

import (
	"context"
	"testing"
)

func TestMoonRevealRepository_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}
	db := openTestDB(t)
	t.Cleanup(func() { db.Close() })

	ctx := context.Background()
	calRepo, eventRepo, reveals := NewCalendarRepository(db), NewEventRepository(db), NewMoonRevealRepository(db)
	fix := newTestCampaign(t, db, "moonreveals")
	cal := newTestCalendar(testUUID(t), fix.CampaignID, "Reveals")
	if err := calRepo.Create(ctx, cal); err != nil {
		t.Fatalf("Create calendar: %v", err)
	}
	if err := calRepo.SetMoons(ctx, cal.ID, []MoonInput{{Name: "Umbra", CycleDays: 30}}); err != nil {
		t.Fatalf("SetMoons: %v", err)
	}
	moons, err := calRepo.GetMoons(ctx, cal.ID)
	if err != nil || len(moons) != 1 {
		t.Fatalf("GetMoons = %+v, %v", moons, err)
	}
	moonID := moons[0].ID
	evt := &Event{ID: testUUID(t), CalendarID: cal.ID, Name: "Vigil", Year: 5, Month: 1, Day: 4, Visibility: "everyone", AllDay: true}
	if err := eventRepo.CreateEvent(ctx, evt); err != nil {
		t.Fatalf("CreateEvent: %v", err)
	}

	daysID, ok, err := reveals.AddReveal(ctx, cal.ID, moonID, MoonReveal{Kind: RevealDays, Start: dd(5, 1, 8), End: dd(5, 1, 9)})
	if err != nil || !ok || daysID == 0 {
		t.Fatalf("AddReveal days = %d %v %v", daysID, ok, err)
	}
	eventRevealID, ok, err := reveals.AddReveal(ctx, cal.ID, moonID, MoonReveal{Kind: RevealEvent, EventID: &evt.ID})
	if err != nil || !ok {
		t.Fatalf("AddReveal event = %v %v", ok, err)
	}
	if _, ok, err := reveals.AddReveal(ctx, "another-calendar", moonID, MoonReveal{Kind: RevealDays, Start: dd(5, 1, 1), End: dd(5, 1, 1)}); err != nil || ok {
		t.Fatalf("AddReveal from another calendar = %v, %v; want not found", ok, err)
	}

	got, err := reveals.RevealsFor(ctx, cal.ID)
	if err != nil || len(got[moonID]) != 2 {
		t.Fatalf("RevealsFor = %+v, %v", got, err)
	}
	d, e := got[moonID][0], got[moonID][1]
	if d.ID != daysID || d.Kind != RevealDays || *d.Start != *dd(5, 1, 8) || *d.End != *dd(5, 1, 9) || d.EventID != nil {
		t.Errorf("days reveal read back as %+v", d)
	}
	if e.ID != eventRevealID || e.Kind != RevealEvent || e.EventID == nil || *e.EventID != evt.ID || e.Start != nil || e.End != nil {
		t.Errorf("event reveal read back as %+v", e)
	}
	if other, _ := reveals.RevealsFor(ctx, "another-calendar"); len(other) != 0 {
		t.Errorf("another calendar read %+v", other)
	}

	if ok, err := reveals.DeleteReveal(ctx, "another-calendar", moonID, daysID); err != nil || ok {
		t.Errorf("DeleteReveal from another calendar = %v, %v", ok, err)
	}
	if ok, err := reveals.DeleteReveal(ctx, cal.ID, moonID+1000, daysID); err != nil || ok {
		t.Errorf("DeleteReveal on another moon = %v, %v", ok, err)
	}
	if ok, err := reveals.DeleteReveal(ctx, cal.ID, moonID, daysID); err != nil || !ok {
		t.Errorf("DeleteReveal = %v, %v", ok, err)
	}

	// Deleting the event takes its reveal with it.
	if err := eventRepo.DeleteEvent(ctx, evt.ID); err != nil {
		t.Fatalf("DeleteEvent: %v", err)
	}
	if got, _ := reveals.RevealsFor(ctx, cal.ID); len(got[moonID]) != 0 {
		t.Errorf("deleting the event left %+v", got[moonID])
	}

	// Deleting the moon takes its reveals with it.
	if _, ok, err := reveals.AddReveal(ctx, cal.ID, moonID, MoonReveal{Kind: RevealDays, Start: dd(5, 1, 1), End: dd(5, 1, 1)}); err != nil || !ok {
		t.Fatalf("AddReveal: %v %v", ok, err)
	}
	if err := calRepo.SetMoons(ctx, cal.ID, nil); err != nil {
		t.Fatalf("SetMoons (delete): %v", err)
	}
	if got, _ := reveals.RevealsFor(ctx, cal.ID); len(got) != 0 {
		t.Errorf("deleting the moon left %+v", got)
	}
}
