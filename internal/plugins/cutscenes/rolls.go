package cutscenes

import (
	"context"
	"fmt"
	"hash/fnv"
	"strconv"
	"strings"
	"sync"
)

// A moment that asks for a roll is answered by the server rolling the
// viewer's own hero, never by a number from a browser. This file holds what a
// roll means (its tier, how it is stored) and the seam to the roll log.

// Draw Steel's tiers of a power roll: 11 or less is tier 1, 12 to 16 tier 2,
// 17 or more tier 3, and a natural 19 or 20 on the two d10s is tier 3
// whatever the total.
const (
	tier1Max = 11
	tier2Max = 16
	// CritFrom is the lowest natural total of the two d10s that is a crit.
	CritFrom = 19
)

// TierOf is the tier (1 to 3) a total lands on.
func TierOf(total int, crit bool) int {
	switch {
	case crit || total > tier2Max:
		return 3
	case total > tier1Max:
		return 2
	}
	return 1
}

// RollText is a roll as cutscene_moment_answers keeps it in `text`: the total,
// the tier as t1 to t3, and "crit" when the dice alone made it tier 3, e.g.
// "14 t2" or "19 t3 crit". No migration: the way column says it is a roll.
func RollText(total, tier int, crit bool) string {
	s := strconv.Itoa(total) + " t" + strconv.Itoa(tier)
	if crit {
		s += " crit"
	}
	return s
}

// ParseRollText reads RollText back; false for anything else.
func ParseRollText(s string) (total, tier int, crit, ok bool) {
	f := strings.Fields(s)
	if len(f) < 2 || len(f) > 3 || len(f[1]) != 2 || f[1][0] != 't' {
		return 0, 0, false, false
	}
	total, err := strconv.Atoi(f[0])
	if err != nil {
		return 0, 0, false, false
	}
	tier = int(f[1][1] - '0')
	if tier < 1 || tier > RollTiers {
		return 0, 0, false, false
	}
	if len(f) == 3 {
		if f[2] != "crit" {
			return 0, 0, false, false
		}
		crit = true
	}
	return total, tier, crit, true
}

// Rolled is what the roll log made for a viewer's hero: the total, and the
// two d10s added together as they fell, which is what a crit is read from.
type Rolled struct {
	Total   int
	Natural int
}

// Roller rolls a test for the viewer's own claimed hero, as the Table's power
// roll does (the game system's dice and the hero's own number for the
// characteristic, no edges or banes), and puts it in the campaign's roll log
// under label. Implemented in internal/app over the rolls service, so this
// plugin never reaches the roll log itself. It refuses, in words a player may
// read, when the viewer has no hero to roll for.
type Roller interface {
	RollTest(ctx context.Context, campaignID string, v Viewer, test, label string) (Rolled, error)
}

// WithRoller wires moments that ask for a roll; without it they answer that
// rolling isn't available.
func WithRoller(r Roller) Option { return func(s *service) { s.roller = r } }

// ReportedRoll is a total the Foundry module rolled with Draw Steel's own
// test, relayed by the GM key; only the sync API builds one.
type ReportedRoll struct {
	Total int
	Crit  bool
}

// maxReportedTotal bounds a reported total: far past anything two d10 and a
// characteristic can make, so a typo can't store nonsense.
const maxReportedTotal = 100

// rollLabel names the roll in the log. The log is the whole table's, and a
// scene shown to some players can be a secret from the rest, so the label
// never names the scene.
func rollLabel(m Moment) string {
	return fmt.Sprintf("%s test (%s), cut scene", kindName(RollTests, m.Roll.Test), m.Roll.Difficulty)
}

// lineFor is the line a tier reads on a moment, or "" when it has none.
func (r Roll) lineFor(tier int) string {
	if tier < 1 || tier > len(r.Lines) {
		return ""
	}
	return r.Lines[tier-1]
}

// myRollAnswer is a stored roll as its roller reads it: the numbers, and the
// line only when each player reads their own.
func myRollAnswer(m Moment, a Answer) (MyAnswer, bool) {
	total, tier, crit, ok := ParseRollText(a.Text)
	if !ok {
		return MyAnswer{}, false
	}
	out := MyAnswer{Moment: a.Moment, Way: WayRoll, Total: &total, Tier: tier, Crit: crit}
	if m.Roll != nil && m.Roll.Picks == PicksOwn {
		out.Line = m.Roll.lineFor(tier)
	}
	return out, true
}

// bestRoll picks the party's best roll at a moment: the highest tier, the
// earliest answer winning a tie.
func bestRoll(answers []Answer, moment int) (a Answer, total, tier int, found bool) {
	for _, x := range answers {
		if x.Moment != moment || x.Way != WayRoll {
			continue
		}
		t, tr, _, ok := ParseRollText(x.Text)
		if ok && (!found || tr > tier) {
			a, total, tier, found = x, t, tr, true
		}
	}
	return
}

// rollLocks serialise one viewer's roll at one moment, so two presses at
// once can't roll twice and keep the better; the repository refuses a second
// roll too, as the last guard.
type rollLocks struct{ stripes [64]sync.Mutex }

func (l *rollLocks) lock(showingID string, moment int, userID string) func() {
	h := fnv.New32a()
	_, _ = h.Write([]byte(showingID + "|" + strconv.Itoa(moment) + "|" + userID))
	m := &l.stripes[h.Sum32()%uint32(len(l.stripes))]
	m.Lock()
	return m.Unlock
}
