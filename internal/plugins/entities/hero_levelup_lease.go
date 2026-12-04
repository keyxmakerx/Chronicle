package entities

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// A hero is levelled up on one side at a time. Whoever opens a level-up takes
// a hold; the other side shows it and waits. The hold lapses by itself when
// its holder stops renewing it, so a closed browser frees the hero.

// LevelUpLeaseTTL is how long a hold lasts without a renewal.
const LevelUpLeaseTTL = 2 * time.Minute

// The sides that can hold a hero.
const (
	LeaseChronicle = "chronicle"
	LeaseFoundry   = "foundry"
)

// LevelUpLease is one hero's hold.
type LevelUpLease struct {
	EntityID  string
	Side      string
	UserID    string
	ExpiresAt time.Time
}

// Active reports whether the hold still stands at now.
func (l *LevelUpLease) Active(now time.Time) bool {
	return l != nil && l.ExpiresAt.After(now)
}

// LeaseVerdict is the outcome of asking for a hold.
type LeaseVerdict int

// The outcomes of asking for a hold.
const (
	LeaseGranted LeaseVerdict = iota + 1 // a new hold, the hero was free or taken over
	LeaseRenewed                         // the holder's own hold, extended
	LeaseHeld                            // someone else holds it
	LeaseRefused                         // the request itself is not valid
)

// LeaseDecision is the verdict and, when granted or renewed, the hold to store.
type LeaseDecision struct {
	Verdict LeaseVerdict
	Lease   LevelUpLease
}

// DecideLease judges a request for a hold. Pure: the caller stores a granted
// or renewed hold and must do so atomically against the stored one. The same
// person on the other side is held out like anyone else, since that is the
// point of the hold. Only a Director can take over, and only by asking to.
func DecideLease(cur *LevelUpLease, entityID string, now time.Time, side, userID string, director, takeover bool) LeaseDecision {
	if (side != LeaseChronicle && side != LeaseFoundry) || userID == "" {
		return LeaseDecision{Verdict: LeaseRefused}
	}
	mine := LevelUpLease{EntityID: entityID, Side: side, UserID: userID, ExpiresAt: now.Add(LevelUpLeaseTTL)}
	switch {
	case !cur.Active(now):
		return LeaseDecision{Verdict: LeaseGranted, Lease: mine}
	case cur.Side == side && cur.UserID == userID:
		return LeaseDecision{Verdict: LeaseRenewed, Lease: mine}
	case director && takeover:
		return LeaseDecision{Verdict: LeaseGranted, Lease: mine}
	}
	return LeaseDecision{Verdict: LeaseHeld, Lease: *cur}
}

// MayReleaseLease reports whether userID may end the hold: its holder or a
// Director. Releasing a hero nothing holds is harmless.
func MayReleaseLease(cur *LevelUpLease, userID string, director bool) bool {
	return cur == nil || director || cur.UserID == userID
}

// LevelUpLeaseStore owns the hero_levelup_lease table.
type LevelUpLeaseStore interface {
	// Get returns the hero's stored hold, or nil when it has none.
	Get(ctx context.Context, entityID string) (*LevelUpLease, error)
	// Put stores the hold only if the stored one is still cur (nil: none), so
	// two sides asking at once cannot both win. It reports whether it stored.
	Put(ctx context.Context, campaignID string, cur *LevelUpLease, next LevelUpLease) (bool, error)
	// Delete removes the hold only if it is still cur.
	Delete(ctx context.Context, cur *LevelUpLease) error
}

type levelUpLeaseRepository struct{ db *sql.DB }

// NewLevelUpLeaseStore returns the MariaDB-backed store.
func NewLevelUpLeaseStore(db *sql.DB) LevelUpLeaseStore { return &levelUpLeaseRepository{db: db} }

func (r *levelUpLeaseRepository) Get(ctx context.Context, entityID string) (*LevelUpLease, error) {
	l := LevelUpLease{EntityID: entityID}
	err := r.db.QueryRowContext(ctx,
		`SELECT side, user_id, expires_at FROM hero_levelup_lease WHERE entity_id = ?`, entityID).
		Scan(&l.Side, &l.UserID, &l.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading level-up hold: %w", err)
	}
	return &l, nil
}

func (r *levelUpLeaseRepository) Put(ctx context.Context, campaignID string, cur *LevelUpLease, next LevelUpLease) (bool, error) {
	var err error
	if cur == nil {
		// Insert-or-nothing: a live row is left as it is, an expired one replaced.
		_, err = r.db.ExecContext(ctx,
			`INSERT INTO hero_levelup_lease (entity_id, campaign_id, side, user_id, expires_at) VALUES (?, ?, ?, ?, ?)
			 ON DUPLICATE KEY UPDATE
			   side = IF(expires_at <= UTC_TIMESTAMP(3), VALUES(side), side),
			   user_id = IF(expires_at <= UTC_TIMESTAMP(3), VALUES(user_id), user_id),
			   expires_at = IF(expires_at <= UTC_TIMESTAMP(3), VALUES(expires_at), expires_at)`,
			next.EntityID, campaignID, next.Side, next.UserID, next.ExpiresAt.UTC())
	} else {
		_, err = r.db.ExecContext(ctx,
			`UPDATE hero_levelup_lease SET side = ?, user_id = ?, expires_at = ?
			 WHERE entity_id = ? AND side = ? AND user_id = ? AND expires_at = ?`,
			next.Side, next.UserID, next.ExpiresAt.UTC(), next.EntityID, cur.Side, cur.UserID, cur.ExpiresAt.UTC())
	}
	if err != nil {
		return false, fmt.Errorf("storing level-up hold: %w", err)
	}
	// Read back rather than trust the affected-row count: a connection flag
	// changes what that count means, and a lost race must never read as a win.
	got, err := r.Get(ctx, next.EntityID)
	if err != nil || got == nil {
		return false, err
	}
	return got.Side == next.Side && got.UserID == next.UserID && got.ExpiresAt.Equal(next.ExpiresAt.UTC().Truncate(time.Millisecond)), nil
}

func (r *levelUpLeaseRepository) Delete(ctx context.Context, cur *LevelUpLease) error {
	if _, err := r.db.ExecContext(ctx,
		`DELETE FROM hero_levelup_lease WHERE entity_id = ? AND side = ? AND user_id = ? AND expires_at = ?`,
		cur.EntityID, cur.Side, cur.UserID, cur.ExpiresAt.UTC()); err != nil {
		return fmt.Errorf("releasing level-up hold: %w", err)
	}
	return nil
}
