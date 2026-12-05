package entities

import (
	"context"
	"fmt"
	"time"
)

// LevelUpHoldService applies the level-up hold rule to the stored hold. It
// decides nothing the rule in hero_levelup_lease.go does not; it adds who may
// ask (the hero's own player or a Director) and the store's atomic write.
type LevelUpHoldService struct {
	store LevelUpLeaseStore
	now   func() time.Time
}

// NewLevelUpHoldService creates the service over a store.
func NewLevelUpHoldService(store LevelUpLeaseStore) *LevelUpHoldService {
	return &LevelUpHoldService{store: store, now: time.Now}
}

// mayLevel reports whether userID may level this hero up: its claimed player
// or a Director.
func mayLevel(e *Entity, userID string, director bool) bool {
	if director {
		return true
	}
	return e != nil && e.OwnerUserID != nil && userID != "" && *e.OwnerUserID == userID
}

// Hold asks for the hero's hold, or renews the caller's own. A person who may
// not level this hero is refused. Losing a race to another asker reads as held
// by whoever won, never as an error.
func (s *LevelUpHoldService) Hold(ctx context.Context, e *Entity, side, userID string, director, takeover bool) (LeaseDecision, error) {
	if !mayLevel(e, userID, director) {
		return LeaseDecision{Verdict: LeaseRefused}, nil
	}
	cur, err := s.store.Get(ctx, e.ID)
	if err != nil {
		return LeaseDecision{}, err
	}
	d := DecideLease(cur, e.ID, s.now(), side, userID, director, takeover)
	if d.Verdict != LeaseGranted && d.Verdict != LeaseRenewed {
		return d, nil
	}
	stored, err := s.store.Put(ctx, e.CampaignID, cur, d.Lease)
	if err != nil {
		return LeaseDecision{}, err
	}
	if stored {
		return d, nil
	}
	now, err := s.store.Get(ctx, e.ID)
	if err != nil {
		return LeaseDecision{}, err
	}
	if now == nil {
		return LeaseDecision{Verdict: LeaseHeld}, nil
	}
	// The same person's own renewal that landed first: still theirs.
	if now.Side == side && now.UserID == userID && now.Active(s.now()) {
		return LeaseDecision{Verdict: LeaseRenewed, Lease: *now}, nil
	}
	return LeaseDecision{Verdict: LeaseHeld, Lease: *now}, nil
}

// Status is the hold standing on the hero now, or nil when it is free.
func (s *LevelUpHoldService) Status(ctx context.Context, e *Entity) (*LevelUpLease, error) {
	cur, err := s.store.Get(ctx, e.ID)
	if err != nil || !cur.Active(s.now()) {
		return nil, err
	}
	return cur, nil
}

// Release ends the hold when the caller holds it or is a Director. It reports
// whether the hero is now free by the caller's doing.
func (s *LevelUpHoldService) Release(ctx context.Context, e *Entity, userID string, director bool) (bool, error) {
	cur, err := s.store.Get(ctx, e.ID)
	if err != nil {
		return false, err
	}
	if cur.Active(s.now()) && !MayReleaseLease(cur, userID, director) {
		return false, nil
	}
	if cur == nil {
		return true, nil
	}
	// Only the hold that was read is removed, so a hold taken in between lives.
	return true, s.store.Delete(ctx, cur)
}

// levelUpHeldKeys are the hero fields a level-up changes, and so the ones the
// hold keeps the other side from writing.
var levelUpHeldKeys = []string{HeroLevelKey, "class"}

// LevelUpHeldReason is why a field is refused while the other side holds the hero.
const LevelUpHeldReason = "being levelled up on the other side"

// GuardKeys says which keys of patch the writer's side may not store while the
// other side holds the hero's level-up: class and level only. The holding side,
// a free hero and a lapsed hold hold nothing. A failure to read the hold holds
// nothing back (a write is never lost to a database blip), and is returned for
// the caller to log.
func (s *LevelUpHoldService) GuardKeys(ctx context.Context, e *Entity, writerSide string, patch map[string]any) (map[string]string, error) {
	// A key sent with the value the hero already has changes nothing, so it is
	// never held (a full-page save or a module re-push carries them all).
	changes := func(k string) bool {
		v, ok := patch[k]
		return ok && fmt.Sprint(v) != fmt.Sprint(e.FieldsData[k])
	}
	touched := false
	for _, k := range levelUpHeldKeys {
		if changes(k) {
			touched = true
		}
	}
	if !touched {
		return nil, nil
	}
	cur, err := s.Status(ctx, e)
	if err != nil || cur == nil || cur.Side == writerSide {
		return nil, err
	}
	held := map[string]string{}
	for _, k := range levelUpHeldKeys {
		if changes(k) {
			held[k] = LevelUpHeldReason
		}
	}
	return held, nil
}
