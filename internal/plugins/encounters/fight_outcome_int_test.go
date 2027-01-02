package encounters

import (
	"context"
	"testing"
)

// TestDB_FightOutcome proves the end a Director gives a fight survives a late
// report that says nothing about it, gives way to one that does, and is only
// ever set on the campaign's own fights.
func TestDB_FightOutcome(t *testing.T) {
	ctx := context.Background()
	fx := newEncFixture(t)
	campID := fx.campaign
	s := NewFightRecordService(NewFightRecordRepository(fx.db))
	body := func(more string) []byte {
		return []byte(`{"name":"Ramparts","status":"ended","startedAt":"2026-03-01T19:00:00Z","endedAt":"2026-03-01T20:00:00Z","round":3,` + more + `"combatants":[{"key":"a","name":"A","side":"heroes","hidden":false}],"events":[]}`)
	}
	outcome := func() string {
		t.Helper()
		recs, err := s.Find(ctx, campID, FightFilter{}, 5)
		if err != nil || len(recs) != 1 {
			t.Fatalf("find = %+v, %v", recs, err)
		}
		return recs[0].Outcome
	}
	put, err := s.Put(ctx, campID, "fight1", body(""))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetOutcome(ctx, campID, put.ID, FightOutcomes[0]); err != nil || outcome() != FightOutcomes[0] {
		t.Fatalf("set: %v", err)
	}
	if _, err := s.Put(ctx, campID, "fight1", body("")); err != nil || outcome() != FightOutcomes[0] {
		t.Errorf("a late report without an end took it away: %v", err)
	}
	if _, err := s.Put(ctx, campID, "fight1", body(`"outcome":"They fled",`)); err != nil || outcome() != "They fled" {
		t.Errorf("a report's own end was not kept: %v", err)
	}
	if err := s.SetOutcome(ctx, campID, put.ID, "Everyone died"); err == nil {
		t.Error("took an end that is not offered")
	}
	if err := s.SetOutcome(ctx, "another-campaign", put.ID, FightOutcomes[1]); err == nil || outcome() != "They fled" {
		t.Error("set another campaign's fight")
	}
	if err := s.SetOutcome(ctx, campID, put.ID, ""); err != nil || outcome() != "" {
		t.Errorf("take back: %v", err)
	}
}
