package pagetests

import (
	"context"
	"testing"
)

// Montage is what a map's sandstorm reads: the tally for the server, and
// "shown" only when the test is marked shown on a page the viewer may open.
func TestMontageForTheSandstorm(t *testing.T) {
	svc, _, pages := newTestService(fakeCal{ok: true})
	ctx := context.Background()
	hidden, err := svc.Create(ctx, "c1", "page1", dm, lastwell())
	if err != nil {
		t.Fatal(err)
	}
	shownIn := lastwell()
	shownIn.Shown = true
	shown, err := svc.Create(ctx, "c1", "page1", dm, shownIn)
	if err != nil {
		t.Fatal(err)
	}
	onSecret, err := svc.Create(ctx, "c1", "page2", dm, shownIn)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Tally(ctx, "c1", shown.ID, dm, TallyInput{Side: SideSuccess, Step: 1, Version: intp(shown.Version)}); err != nil {
		t.Fatal(err)
	}
	pages.hidden["page2"] = true

	tests := []struct {
		name      string
		campaign  string
		id        string
		v         Viewer
		found     bool
		shownTo   bool
		successes int
	}{
		{"a hidden test is found but not shown to a player", "c1", hidden.ID, player, true, false, 0},
		{"a shown test on a page the player sees", "c1", shown.ID, player, true, true, 1},
		{"a shown test on a page the player cannot open", "c1", onSecret.ID, player, true, false, 0},
		{"another campaign's test is not found", "c2", shown.ID, dm, false, false, 0},
		{"a malformed id is not found", "c1", "not a token!", dm, false, false, 0},
		{"a missing id is not found", "c1", "00000000-0000-0000-0000-000000000000", dm, false, false, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m, err := svc.Montage(ctx, tc.campaign, tc.id, tc.v)
			if err != nil {
				t.Fatal(err)
			}
			if m.Found != tc.found || m.ShownTo != tc.shownTo || m.Successes != tc.successes {
				t.Errorf("got %+v", m)
			}
			if m.Found && (m.Needed != 5 || m.Recorded) {
				t.Errorf("needed and recorded come from the stored test: %+v", m)
			}
		})
	}

	cur, err := svc.reread(ctx, "c1", shown.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Record(ctx, "c1", shown.ID, dm, RecordInput{Result: "part", Version: intp(cur.Version)}); err != nil {
		t.Fatal(err)
	}
	if m, _ := svc.Montage(ctx, "c1", shown.ID, player); !m.Recorded {
		t.Errorf("a recorded result ends the montage: %+v", m)
	}
}
