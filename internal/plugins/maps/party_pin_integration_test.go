package maps

import (
	"context"
	"errors"
	"sync"
	"testing"
)

// Many party pins saved at once onto one map: exactly one is written, the
// rest get ErrPartyTaken, and moving the party pin itself still saves.
func TestPartyPin_ConcurrentCreates_Integration(t *testing.T) {
	db := newMapsScratchDB(t)
	ctx := context.Background()
	repo := NewMapRepository(db)
	userID, campaignID, mapID := newMapsDBID(t), newMapsDBID(t), newMapsDBID(t)
	mustExecMaps(t, db, `INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, ?, ?)`,
		userID, userID+"@example.test", "Party Test", "x")
	mustExecMaps(t, db, `INSERT INTO campaigns (id, name, slug, created_by) VALUES (?, ?, ?, ?)`,
		campaignID, "Party Test", campaignID, userID)
	mustExecMaps(t, db, `INSERT INTO maps (id, campaign_id, name) VALUES (?, ?, ?)`, mapID, campaignID, "Party Map")

	const n = 8
	party := "party"
	pins := make([]*Marker, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range pins {
		pins[i] = &Marker{ID: newMapsDBID(t), MapID: mapID, Name: "Us", X: 1, Y: 1, Icon: "fa-flag", Color: "#9a3412", PinCategory: &party, Visibility: "everyone"}
		wg.Add(1)
		go func(i int) { defer wg.Done(); errs[i] = repo.CreateMarker(ctx, pins[i]) }(i)
	}
	wg.Wait()
	var made int
	var kept *Marker
	for i, err := range errs {
		switch {
		case err == nil:
			made++
			kept = pins[i]
		case !errors.Is(err, ErrPartyTaken):
			t.Fatalf("pin %d: unexpected error %v", i, err)
		}
	}
	if made != 1 {
		t.Fatalf("%d party pins written, want 1", made)
	}
	kept.X = 50
	if err := repo.UpdateMarker(ctx, kept); err != nil {
		t.Errorf("moving the party pin failed: %v", err)
	}
}
