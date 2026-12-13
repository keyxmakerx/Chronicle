package pagetests

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// A step up can name the roll that earned it; the roll is kept for the DM,
// never sent to a player, and cleared when the test starts again.
func TestRollsAreKeptWithTheTally(t *testing.T) {
	svc, _, _ := newTestService(fakeCal{ok: true})
	ctx := context.Background()
	in := lastwell()
	in.Shown = true
	tt, err := svc.Create(ctx, "c1", "page1", dm, in)
	if err != nil {
		t.Fatal(err)
	}
	roll := &RollInput{Hero: "Orrin", What: "Medium Reason test", Total: 15, Result: "Success with a consequence"}
	tt, err = svc.Tally(ctx, "c1", tt.ID, dm, TallyInput{Side: SideSuccess, Step: 1, Roll: roll, Version: intp(tt.Version)})
	if err != nil {
		t.Fatal(err)
	}
	if tt.Successes != 1 || len(tt.Rolls) != 1 || tt.Rolls[0].Hero != "Orrin" || tt.Rolls[0].Side != SideSuccess || tt.Rolls[0].At.IsZero() {
		t.Fatalf("after a counted roll: %+v", tt)
	}

	bad := []struct {
		name string
		in   TallyInput
	}{
		{"a step down cannot carry a roll", TallyInput{Side: SideSuccess, Step: -1, Roll: roll}},
		{"a roll names its hero", TallyInput{Side: SideFailure, Step: 1, Roll: &RollInput{Total: 9}}},
		{"a total out of range", TallyInput{Side: SideFailure, Step: 1, Roll: &RollInput{Hero: "Tyne", Total: 500}}},
		{"no control characters", TallyInput{Side: SideFailure, Step: 1, Roll: &RollInput{Hero: "Ty\x00ne"}}},
		{"a hero name too long", TallyInput{Side: SideFailure, Step: 1, Roll: &RollInput{Hero: strings.Repeat("a", MaxHeroChars+1)}}},
	}
	for _, b := range bad {
		t.Run(b.name, func(t *testing.T) {
			b.in.Version = intp(tt.Version)
			if _, err := svc.Tally(ctx, "c1", tt.ID, dm, b.in); statusOf(err) != http.StatusBadRequest && statusOf(err) != http.StatusUnprocessableEntity {
				t.Fatalf("got %v", err)
			}
		})
	}

	// A roll on a side that is already full doesn't move the count, so it
	// isn't logged either.
	full := tt
	for i := 0; i < 5; i++ {
		if full, err = svc.Tally(ctx, "c1", tt.ID, dm, TallyInput{Side: SideSuccess, Step: 1, Roll: roll, Version: intp(full.Version)}); err != nil {
			t.Fatal(err)
		}
	}
	if full.Successes != 5 || len(full.Rolls) != 5 {
		t.Fatalf("a full side logged a roll: %d successes, %d rolls", full.Successes, len(full.Rolls))
	}
	tt = full

	list, err := svc.ListForPage(ctx, "c1", "page1", player)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(list)
	if strings.Contains(string(raw), "Orrin") {
		t.Fatalf("a player was sent a roll: %s", raw)
	}

	cur, err := svc.Get(ctx, "c1", tt.ID, dm)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Get(ctx, "c1", tt.ID, player); statusOf(err) != http.StatusForbidden {
		t.Fatalf("a player read a test: %v", err)
	}
	cur, err = svc.Record(ctx, "c1", tt.ID, dm, RecordInput{Reset: true, Version: intp(cur.Version)})
	if err != nil {
		t.Fatal(err)
	}
	if len(cur.Rolls) != 0 || cur.Successes != 0 {
		t.Fatalf("starting again keeps rolls: %+v", cur)
	}
}

// Only the newest MaxRolls are kept, so a long montage can't grow the
// stored document without end.
func TestRollsAreCapped(t *testing.T) {
	d := doc{}
	for i := 0; i < MaxRolls+5; i++ {
		addRoll(&d, &Roll{Hero: "h", Total: i})
	}
	if len(d.Rolls) != MaxRolls || d.Rolls[0].Total != 5 {
		t.Fatalf("kept %d, first %d", len(d.Rolls), d.Rolls[0].Total)
	}
}

// ListAll is the Director's whole list, with page names; nobody else's.
func TestListAllIsTheDirectors(t *testing.T) {
	svc, _, pages := newTestService(fakeCal{ok: true})
	ctx := context.Background()
	if _, err := svc.Create(ctx, "c1", "page1", dm, lastwell()); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, "c1", "page2", dm, lastwell()); err != nil {
		t.Fatal(err)
	}
	pages.hidden["page2"] = true
	all, truncated, err := svc.ListAll(ctx, "c1", dm)
	if err != nil {
		t.Fatal(err)
	}
	if truncated || len(all) != 1 || all[0].Page.ID != "page1" || all[0].Page.Name == "" || all[0].Rolls == nil {
		t.Fatalf("got %+v", all)
	}
	if _, _, err := svc.ListAll(ctx, "c1", player); statusOf(err) != http.StatusForbidden {
		t.Fatalf("a player listed tests: %v", err)
	}
}
