package rolls

import (
	"context"

	"github.com/keyxmakerx/chronicle/internal/systems"
)

// pairRoll is the game system's pair roll when tags say this roll is one, else
// nil and the roll is an ordinary one.
func (s *service) pairRoll(ctx context.Context, campaignID string, tags []string) *systems.PairRoll {
	if s.crits == nil || len(tags) == 0 {
		return nil
	}
	p := s.crits.PairRoll(ctx, campaignID)
	if p == nil || !containsStr(tags, p.When) {
		return nil
	}
	return p
}

// markPair reads the first two dice as the pair: it names them, gives them the
// pair's crit verdict in place of any the crit rules gave, and returns the
// words for the result. A roll with fewer than two dice is left as it is.
//
// The sizes aren't checked against the usual throw, because a feature can swap
// one die for a bigger one. Run it after markCrits.
func markPair(p *systems.PairRoll, dice []Die) string {
	if p == nil || len(dice) < 2 {
		return ""
	}
	words, crit := p.Outcome(dice[0].Value, dice[1].Value)
	verdict := ""
	if crit {
		verdict = CritSucc
	}
	dice[0].Role, dice[1].Role = p.First.Key, p.Second.Key
	dice[0].Crit, dice[1].Crit = verdict, verdict
	return words
}

// startsWithPair is whether a formula's first two dice are both added, so a
// pair can be read from it.
func startsWithPair(terms []term) bool {
	added := 0
	for _, t := range terms {
		if t.sides == 0 {
			continue
		}
		if t.sign < 0 {
			return false
		}
		if added += t.count; added >= 2 {
			return true
		}
	}
	return false
}
