package entities

import (
	"testing"
	"time"
)

func TestDecideLease(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	held := func(side, user string, age time.Duration) *LevelUpLease {
		return &LevelUpLease{Side: side, UserID: user, ExpiresAt: now.Add(LevelUpLeaseTTL - age)}
	}
	cases := []struct {
		name     string
		cur      *LevelUpLease
		side     string
		user     string
		director bool
		takeover bool
		want     LeaseVerdict
	}{
		{"free hero is granted", nil, LeaseFoundry, "u1", false, false, LeaseGranted},
		{"an expired hold is free", held(LeaseChronicle, "u1", LevelUpLeaseTTL+time.Second), LeaseFoundry, "u1", false, false, LeaseGranted},
		{"the holder renews on the same side", held(LeaseFoundry, "u1", time.Minute), LeaseFoundry, "u1", false, false, LeaseRenewed},
		{"the same person on the other side is held out", held(LeaseFoundry, "u1", time.Minute), LeaseChronicle, "u1", false, false, LeaseHeld},
		{"another player is held out", held(LeaseFoundry, "u1", time.Minute), LeaseFoundry, "u2", false, false, LeaseHeld},
		{"a director wanting the hero is still held out without take over", held(LeaseFoundry, "u1", time.Minute), LeaseChronicle, "gm", true, false, LeaseHeld},
		{"a director can take over", held(LeaseFoundry, "u1", time.Minute), LeaseChronicle, "gm", true, true, LeaseGranted},
		{"a player cannot take over", held(LeaseFoundry, "u1", time.Minute), LeaseChronicle, "u2", false, true, LeaseHeld},
		{"an unknown side is refused", nil, "web", "u1", false, false, LeaseRefused},
		{"no user is refused", nil, LeaseFoundry, "", false, false, LeaseRefused},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := DecideLease(c.cur, "e1", now, c.side, c.user, c.director, c.takeover)
			if got.Verdict != c.want {
				t.Fatalf("verdict = %v, want %v", got.Verdict, c.want)
			}
			if got.Verdict == LeaseGranted || got.Verdict == LeaseRenewed {
				if !got.Lease.ExpiresAt.Equal(now.Add(LevelUpLeaseTTL)) {
					t.Fatalf("expiry = %v, want now + ttl", got.Lease.ExpiresAt)
				}
				if got.Lease.EntityID != "e1" {
					t.Fatalf("entity = %q, want e1", got.Lease.EntityID)
				}
				if got.Lease.Side != c.side || got.Lease.UserID != c.user {
					t.Fatalf("lease = %+v, want held by %s/%s", got.Lease, c.side, c.user)
				}
			}
		})
	}
}

func TestMayReleaseLease(t *testing.T) {
	now := time.Now()
	cur := &LevelUpLease{Side: LeaseFoundry, UserID: "u1", ExpiresAt: now.Add(time.Minute)}
	if !MayReleaseLease(cur, "u1", false) {
		t.Fatal("the holder releases")
	}
	if MayReleaseLease(cur, "u2", false) {
		t.Fatal("another player cannot release")
	}
	if !MayReleaseLease(cur, "gm", true) {
		t.Fatal("a director can release")
	}
	if !MayReleaseLease(nil, "u2", false) {
		t.Fatal("nothing held: releasing is harmless")
	}
}
