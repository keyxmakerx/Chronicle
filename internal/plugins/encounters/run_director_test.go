package encounters

import (
	"testing"
	"time"
)

// newDreadNight is a game whose Director's pool starts at the number of
// heroes, holds twelve at most and lasts the campaign.
func newDreadNight(t *testing.T) *partyNight {
	t.Helper()
	n := newPartyNight(t)
	n.page.fight = &FightRules{Director: &FightPool{Label: "Dread", StartHeroes: true, Max: 12, Lasts: true}}
	return n
}

func (n *partyNight) wantDirector(v *RunView, want int) {
	n.t.Helper()
	if v.Run.Director == nil || *v.Run.Director != want {
		n.t.Fatalf("Director's pool = %v, want %d", v.Run.Director, want)
	}
}

func TestLastingDirectorPoolCarriesOver(t *testing.T) {
	n := newDreadNight(t)
	v := n.start()
	n.wantDirector(v, 2)
	n.save(v, func(r *Run) { r.Director = intp(7) })
	n.end()
	n.restart()
	n.now = n.now.Add(30 * 24 * time.Hour)
	v = n.start()
	n.wantDirector(v, 7)

	// Spent to nothing is a number too, and is not refilled.
	n.save(v, func(r *Run) { r.Director = intp(0) })
	n.end()
	n.wantDirector(n.start(), 0)
}

func TestDirectorPoolStopsAtItsMax(t *testing.T) {
	n := newDreadNight(t)
	v := n.save(n.start(), func(r *Run) { r.Director, r.DirectorMax = intp(40), 0 })
	n.wantDirector(v, 12)
	if v.Run.DirectorMax != 12 {
		t.Fatalf("a save changed the max to %d", v.Run.DirectorMax)
	}
}

func TestDirectorPoolStaysInItsOwnGame(t *testing.T) {
	n := newDreadNight(t)
	n.save(n.start(), func(r *Run) { r.Director = intp(9) })
	n.end()

	n.page.fight.Director.Label = "Gloom"
	n.wantDirector(n.start(), 2)
	n.end()

	// A pool that doesn't last neither reads nor writes the kept number.
	n.repo.director["c1"] = DirectorLeft{Label: "Malice", Amount: 9}
	n.page.fight = drawSteelRules()
	v := n.start()
	n.wantDirector(v, 3)
	n.save(v, func(r *Run) { r.Director = intp(5) })
	if got := n.repo.director["c1"].Amount; got != 9 {
		t.Fatalf("a pool that doesn't last was kept: %d", got)
	}
}
