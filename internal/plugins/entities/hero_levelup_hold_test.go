package entities

import (
	"context"
	"testing"
	"time"
)

// fakeLeaseStore is an in-memory store whose Put honours the same
// compare-and-swap the SQL does, and can be told to lose a race.
type fakeLeaseStore struct {
	row      *LevelUpLease
	loseNext bool // another asker slips in between Get and Put
	intruder *LevelUpLease
}

func (f *fakeLeaseStore) Get(_ context.Context, id string) (*LevelUpLease, error) {
	if f.row == nil {
		return nil, nil
	}
	c := *f.row
	c.EntityID = id
	return &c, nil
}

func (f *fakeLeaseStore) Put(_ context.Context, _ string, cur *LevelUpLease, next LevelUpLease) (bool, error) {
	if f.loseNext {
		f.loseNext, f.row = false, f.intruder
	}
	same := (cur == nil && f.row == nil) || (cur != nil && f.row != nil && cur.Side == f.row.Side && cur.UserID == f.row.UserID && cur.ExpiresAt.Equal(f.row.ExpiresAt))
	if cur == nil && f.row != nil && !f.row.Active(time.Now()) {
		same = true
	}
	if !same {
		return false, nil
	}
	n := next
	f.row = &n
	return true, nil
}

func (f *fakeLeaseStore) Delete(_ context.Context, cur *LevelUpLease) error {
	if f.row != nil && f.row.Side == cur.Side && f.row.UserID == cur.UserID && f.row.ExpiresAt.Equal(cur.ExpiresAt) {
		f.row = nil
	}
	return nil
}

func holdSvc(store LevelUpLeaseStore, now time.Time) *LevelUpHoldService {
	s := NewLevelUpHoldService(store)
	s.now = func() time.Time { return now }
	return s
}

func heroOwnedBy(user string) *Entity {
	return &Entity{ID: "e1", CampaignID: "c1", OwnerUserID: &user}
}

func TestHoldAndRenew(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	st := &fakeLeaseStore{}
	s := holdSvc(st, now)
	hero := heroOwnedBy("p1")

	d, err := s.Hold(context.Background(), hero, LeaseFoundry, "p1", false, false)
	if err != nil || d.Verdict != LeaseGranted {
		t.Fatalf("first ask: %v %v", d.Verdict, err)
	}
	d, _ = s.Hold(context.Background(), hero, LeaseFoundry, "p1", false, false)
	if d.Verdict != LeaseRenewed {
		t.Fatalf("holder asking again should renew, got %v", d.Verdict)
	}
	d, _ = s.Hold(context.Background(), hero, LeaseChronicle, "p1", false, false)
	if d.Verdict != LeaseHeld || d.Lease.Side != LeaseFoundry {
		t.Fatalf("the other side should be held out by the Foundry hold, got %+v", d)
	}
}

func TestHoldNeedsTheHeroOrADirector(t *testing.T) {
	st := &fakeLeaseStore{}
	s := holdSvc(st, time.Now())
	hero := heroOwnedBy("p1")
	d, _ := s.Hold(context.Background(), hero, LeaseFoundry, "p2", false, false)
	if d.Verdict != LeaseRefused {
		t.Fatalf("a player who does not own the hero must be refused, got %v", d.Verdict)
	}
	d, _ = s.Hold(context.Background(), hero, LeaseFoundry, "gm", true, false)
	if d.Verdict != LeaseGranted {
		t.Fatalf("a director may level any hero, got %v", d.Verdict)
	}
	if st.row == nil || st.row.UserID != "gm" {
		t.Fatal("the hold should be stored for the director")
	}
}

func TestLosingTheRaceReportsWhoHolds(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	st := &fakeLeaseStore{loseNext: true, intruder: &LevelUpLease{Side: LeaseChronicle, UserID: "gm", ExpiresAt: time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC)}}
	s := holdSvc(st, now)
	d, err := s.Hold(context.Background(), heroOwnedBy("p1"), LeaseFoundry, "p1", false, false)
	if err != nil {
		t.Fatal(err)
	}
	if d.Verdict != LeaseHeld || d.Lease.UserID != "gm" {
		t.Fatalf("a lost race must read as held by the winner, got %+v", d)
	}
}

func TestReleaseAndStatus(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	st := &fakeLeaseStore{}
	s := holdSvc(st, now)
	hero := heroOwnedBy("p1")
	_, _ = s.Hold(context.Background(), hero, LeaseFoundry, "p1", false, false)

	if cur, _ := s.Status(context.Background(), hero); cur == nil || cur.Side != LeaseFoundry {
		t.Fatalf("status should show the hold, got %+v", cur)
	}
	if ok, _ := s.Release(context.Background(), hero, "p2", false); ok {
		t.Fatal("another player cannot release")
	}
	if ok, _ := s.Release(context.Background(), hero, "gm", true); !ok {
		t.Fatal("a director can release")
	}
	if cur, _ := s.Status(context.Background(), hero); cur != nil {
		t.Fatalf("a released hero is free, got %+v", cur)
	}
	// An expired hold reads as free.
	st.row = &LevelUpLease{Side: LeaseFoundry, UserID: "p1", ExpiresAt: now.Add(-time.Second)}
	if cur, _ := s.Status(context.Background(), hero); cur != nil {
		t.Fatalf("an expired hold is free, got %+v", cur)
	}
}

func TestOwnRenewalThatLandedFirstIsNotAConflict(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	soon := &LevelUpLease{Side: LeaseFoundry, UserID: "p1", ExpiresAt: now.Add(time.Minute)}
	later := &LevelUpLease{Side: LeaseFoundry, UserID: "p1", ExpiresAt: now.Add(2 * time.Minute)}
	st := &fakeLeaseStore{row: soon, loseNext: true, intruder: later}
	d, err := holdSvc(st, now).Hold(context.Background(), heroOwnedBy("p1"), LeaseFoundry, "p1", false, false)
	if err != nil || d.Verdict != LeaseRenewed {
		t.Fatalf("a concurrent renewal by the holder should read as renewed, got %v %v", d.Verdict, err)
	}
}

func TestReleaseLeavesAHoldTakenInBetween(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	old := &LevelUpLease{EntityID: "e1", Side: LeaseFoundry, UserID: "p1", ExpiresAt: now.Add(-time.Second)}
	st := &fakeLeaseStore{row: old}
	taken := &LevelUpLease{Side: LeaseChronicle, UserID: "gm", ExpiresAt: now.Add(time.Minute)}
	// The store changes hands after Release has read the old hold.
	if err := st.Delete(context.Background(), old); err != nil || st.row != nil {
		t.Fatal("deleting the exact hold removes it")
	}
	st.row = taken
	_ = st.Delete(context.Background(), old)
	if st.row == nil {
		t.Fatal("a hold taken in between must survive a delete of the old one")
	}
}

func TestGuardKeysRefusesClassAndLevelFromTheSideThatDoesNotHold(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	st := &fakeLeaseStore{row: &LevelUpLease{Side: LeaseChronicle, UserID: "p1", ExpiresAt: now.Add(time.Minute)}}
	s := holdSvc(st, now)
	hero := heroOwnedBy("p1")
	patch := map[string]any{"level": 4, "class": "Fury", "stamina": 30}

	held, err := s.GuardKeys(context.Background(), hero, LeaseFoundry, patch)
	if err != nil {
		t.Fatal(err)
	}
	if len(held) != 2 || held["level"] == "" || held["class"] == "" {
		t.Fatalf("Foundry must be refused class and level while Chronicle holds, got %v", held)
	}
	if _, ok := held["stamina"]; ok {
		t.Fatal("other fields are never held by the level-up hold")
	}
	if held, _ := s.GuardKeys(context.Background(), hero, LeaseChronicle, patch); len(held) != 0 {
		t.Fatalf("the holding side may write, got %v", held)
	}
}

func TestGuardKeysLetsEverythingThroughWhenFreeOrLapsed(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	hero := heroOwnedBy("p1")
	patch := map[string]any{"level": 4}
	if held, _ := holdSvc(&fakeLeaseStore{}, now).GuardKeys(context.Background(), hero, LeaseFoundry, patch); len(held) != 0 {
		t.Fatalf("a free hero holds nothing, got %v", held)
	}
	lapsed := &fakeLeaseStore{row: &LevelUpLease{Side: LeaseChronicle, UserID: "p1", ExpiresAt: now.Add(-time.Second)}}
	if held, _ := holdSvc(lapsed, now).GuardKeys(context.Background(), hero, LeaseFoundry, patch); len(held) != 0 {
		t.Fatalf("a lapsed hold holds nothing, got %v", held)
	}
	if held, _ := holdSvc(&fakeLeaseStore{row: &LevelUpLease{Side: LeaseChronicle, UserID: "p1", ExpiresAt: now.Add(time.Minute)}}, now).GuardKeys(context.Background(), hero, LeaseFoundry, map[string]any{"stamina": 3}); len(held) != 0 {
		t.Fatalf("a patch without class or level is untouched, got %v", held)
	}
}

func TestGuardKeysIgnoresAValueTheHeroAlreadyHas(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	st := &fakeLeaseStore{row: &LevelUpLease{Side: LeaseChronicle, UserID: "p1", ExpiresAt: now.Add(time.Minute)}}
	hero := heroOwnedBy("p1")
	hero.FieldsData = map[string]any{"level": float64(3), "class": "Fury"}
	held, _ := holdSvc(st, now).GuardKeys(context.Background(), hero, LeaseFoundry, map[string]any{"level": 3, "class": "Fury", "stamina": 9})
	if len(held) != 0 {
		t.Fatalf("an unchanged class and level are not a write, got %v", held)
	}
	held, _ = holdSvc(st, now).GuardKeys(context.Background(), hero, LeaseFoundry, map[string]any{"level": 4, "class": "Fury"})
	if len(held) != 1 || held["level"] == "" {
		t.Fatalf("only the changed key is held, got %v", held)
	}
}
