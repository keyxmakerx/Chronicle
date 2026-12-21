package encounters

import (
	"context"
	"testing"
	"time"
)

// partyNight is a campaign whose fights are played on a clock the test moves.
type partyNight struct {
	t    *testing.T
	repo *memRunRepo
	enc  Service
	page *fakePages
	id   string
	runs RunService
	now  time.Time
}

func newPartyNight(t *testing.T) *partyNight {
	t.Helper()
	runs, enc, pages, id := newRunTest(t)
	pages.fight = drawSteelRules()
	n := &partyNight{t: t, repo: runs.(*runService).repo.(*memRunRepo), enc: enc, page: pages, id: id,
		now: time.Date(2026, 5, 1, 19, 0, 0, 0, time.UTC)}
	n.restart()
	return n
}

// restart builds a new service over the same storage, as a restarted app does.
func (n *partyNight) restart() {
	n.runs = NewRunService(n.repo, n.enc, n.page)
	n.runs.(*runService).now = func() time.Time { return n.now }
}

func (n *partyNight) start() *RunView {
	n.t.Helper()
	v, err := n.runs.Start(context.Background(), "c1", dm, RunStart{EncounterID: n.id})
	if err != nil {
		n.t.Fatalf("start: %v", err)
	}
	return v
}

func (n *partyNight) save(v *RunView, edit func(*Run)) *RunView {
	n.t.Helper()
	r := *v.Run
	edit(&r)
	out, err := n.runs.Save(context.Background(), "c1", dm, RunSave{Version: v.Version, Run: &r})
	if err != nil {
		n.t.Fatalf("save: %v", err)
	}
	return out
}

func (n *partyNight) end() {
	n.t.Helper()
	if _, err := n.runs.End(context.Background(), "c1", dm); err != nil {
		n.t.Fatalf("end: %v", err)
	}
}

func (n *partyNight) want(v *RunView, party int, left *int) {
	n.t.Helper()
	r := v.Run
	if r.Party == nil || *r.Party != party {
		n.t.Errorf("hero tokens = %v, want %d", r.Party, party)
	}
	if (r.PartyLeft == nil) != (left == nil) || (left != nil && *r.PartyLeft != *left) {
		n.t.Errorf("left over = %v, want %v", r.PartyLeft, left)
	}
}

func TestHeroTokensCarryOverUntilALongBreak(t *testing.T) {
	n := newPartyNight(t)
	v := n.start()
	n.want(v, 2, nil)
	n.save(v, func(r *Run) { r.Party = intp(1) })

	// A restart in the middle of a fight, and between two, refills nothing.
	n.restart()
	cur, err := n.runs.Current(context.Background(), "c1", dm)
	if err != nil {
		t.Fatal(err)
	}
	n.want(cur, 1, nil)
	n.end()
	n.restart()
	n.now = n.now.Add(partyBreak - time.Minute)
	v = n.start()
	n.want(v, 1, nil)
	if *v.Run.Director != 3 {
		t.Errorf("Malice = %d, want this fight's own 3", *v.Run.Director)
	}
	n.end()

	n.now = n.now.Add(partyBreak)
	v = n.start()
	n.want(v, 2, intp(1))

	// The number is the DM's: put the old one back, or type any other.
	v = n.save(v, func(r *Run) { r.Party, r.PartyLeft = r.PartyLeft, nil })
	n.want(v, 1, nil)
	v = n.save(v, func(r *Run) { r.Party = intp(7) })
	n.want(v, 7, nil)
	n.end()
	n.want(n.start(), 7, nil)
}

func TestHeroTokensAFightLeftOpenOvernightIsLastNights(t *testing.T) {
	n := newPartyNight(t)
	n.save(n.start(), func(r *Run) { r.Party = intp(0) })
	n.now = n.now.Add(24 * time.Hour)
	n.end()
	n.want(n.start(), 2, intp(0))
}

// Going back to a save point can remove a running fight without ending it.
func TestHeroTokensOutliveAFightThatVanishes(t *testing.T) {
	n := newPartyNight(t)
	n.save(n.start(), func(r *Run) { r.Party = intp(1) })
	delete(n.repo.rows, "c1")
	n.want(n.start(), 1, nil)
}

func TestHeroTokensLeftOverCantBeInventedByASave(t *testing.T) {
	n := newPartyNight(t)
	v := n.save(n.start(), func(r *Run) { r.PartyLeft = intp(50) })
	n.want(v, 2, nil)
	n.end()
	n.now = n.now.Add(partyBreak)
	v = n.save(n.start(), func(r *Run) { r.PartyLeft = intp(50) })
	n.want(v, 2, intp(2))
}

func TestHeroTokensOtherPoolsAreLaidOutFresh(t *testing.T) {
	now := time.Date(2026, 5, 1, 19, 0, 0, 0, time.UTC)
	last := PartyLeft{Label: "Hero tokens", Amount: 1, PlayedAt: now.Add(-time.Hour)}
	for name, tc := range map[string]struct {
		label string
		rules *FightRules
	}{
		"another game's pool": {"Bennies", &FightRules{Party: &FightPool{Label: "Bennies", StartHeroes: true}}},
		"not one per hero":    {"Hero tokens", &FightRules{Party: &FightPool{Label: "Hero tokens"}}},
	} {
		run := &Run{Party: intp(3), PartyLabel: tc.label}
		carryParty(run, tc.rules, last, now)
		if *run.Party != 3 || run.PartyLeft != nil {
			t.Errorf("%s: party %d left %v", name, *run.Party, run.PartyLeft)
		}
	}
}
