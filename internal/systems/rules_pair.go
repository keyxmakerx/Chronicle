package systems

import (
	"fmt"
	"unicode/utf8"
)

// PairRoll is a roll of two dice that mean different things, for games where
// the higher of the two decides something besides the total. Chronicle knows
// only "first" and "second"; the package names them and says what each result
// is called.
type PairRoll struct {
	// Dice is the usual throw, always a pair ("2d12"). A roll may use other
	// sizes, since a feature can swap one die for a bigger one.
	Dice string `json:"dice"`
	// When is the crit tag a roll carries to be read as a pair. It is required
	// because the same dice also turn up in ordinary rolls, such as damage.
	When string `json:"when"`
	// First and Second name the dice in the order they are rolled.
	First  PairDie `json:"first"`
	Second PairDie `json:"second"`
	// Match is what equal dice give. Nil means nothing special.
	Match *PairMatch `json:"match,omitempty"`
}

// PairDie is one die of a pair. Key marks the die in the roll log, Label is
// its name and Outcome the words shown when it is the higher one.
type PairDie struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Outcome string `json:"outcome"`
}

// PairMatch is the result of two equal dice; Crit makes both a critical success.
type PairMatch struct {
	Outcome string `json:"outcome"`
	Crit    bool   `json:"crit,omitempty"`
}

const (
	maxPairLabel   = 40
	maxPairOutcome = 60
)

// Outcome is the words for two dice as they fell, and whether they are a
// critical success.
func (p *PairRoll) Outcome(first, second int) (words string, crit bool) {
	switch {
	case first > second:
		return p.First.Outcome, false
	case second > first:
		return p.Second.Outcome, false
	case p.Match != nil:
		return p.Match.Outcome, p.Match.Crit
	}
	return "", false
}

// PairRoll returns a copy of the system's pair roll, or nil when it has none.
func (m *SystemManifest) PairRoll() *PairRoll {
	if m == nil || m.Rules == nil {
		return nil
	}
	return m.Rules.Pair.copied()
}

func (p *PairRoll) copied() *PairRoll {
	if p == nil {
		return nil
	}
	out := *p
	if p.Match != nil {
		match := *p.Match
		out.Match = &match
	}
	return &out
}

// validatePair rejects a pair roll the roll log could not apply.
func validatePair(p *PairRoll) error {
	if p == nil {
		return nil
	}
	if count, _, ok := ParseDice(p.Dice); !ok || count != 2 {
		return fmt.Errorf("dice %q must be two dice of one size, like 2d12", p.Dice)
	}
	if !ValidCritTag(p.When) {
		return fmt.Errorf("when %q must be lowercase letters, digits and dashes, starting with a letter, at most 32 characters", p.When)
	}
	for _, d := range []struct {
		name string
		die  PairDie
	}{{"first", p.First}, {"second", p.Second}} {
		if !ValidCritTag(d.die.Key) {
			return fmt.Errorf("%s: key %q must be lowercase letters, digits and dashes, starting with a letter, at most 32 characters", d.name, d.die.Key)
		}
		if err := checkPairWords(d.die.Label, maxPairLabel); err != nil {
			return fmt.Errorf("%s: label %w", d.name, err)
		}
		if err := checkPairWords(d.die.Outcome, maxPairOutcome); err != nil {
			return fmt.Errorf("%s: outcome %w", d.name, err)
		}
	}
	if p.First.Key == p.Second.Key {
		return fmt.Errorf("both dice have the key %q", p.First.Key)
	}
	if p.Match != nil {
		if err := checkPairWords(p.Match.Outcome, maxPairOutcome); err != nil {
			return fmt.Errorf("match: outcome %w", err)
		}
	}
	return nil
}

func checkPairWords(s string, limit int) error {
	if s == "" || utf8.RuneCountInString(s) > limit {
		return fmt.Errorf("must be 1 to %d characters", limit)
	}
	return nil
}
