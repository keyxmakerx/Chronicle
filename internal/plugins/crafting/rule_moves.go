package crafting

import (
	"context"
	"sync"
	"time"
)

// A Homebrew rule set off by a roll runs just after the roll is stored, and
// may move the same project's points. Rule moves carry what it did back to
// that roll's answer, so the sum the player reads is the one on the project.

// ruleMovesWait is how long a roll's answer waits for the rules it set off.
// A slower rule still does its work; the answer just goes out without it.
const ruleMovesWait = time.Second

// ruleMoveText names a rule's points to the player. It never names the rule:
// a rule may be the Director's secret.
const ruleMoveText = "A rule your Director set"

// ruleMove is one stored change of a project's points by a rule, and what
// the project delivered when that finished it.
type ruleMove struct {
	project   Project
	delta     int
	delivered *RollResult
}

// ruleMoves collects one roll's rule moves. Rules run on another goroutine,
// so a move that lands after the answer was built is dropped here.
type ruleMoves struct {
	mu     sync.Mutex
	closed bool
	moves  []ruleMove
}

func (m *ruleMoves) add(mv ruleMove) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.closed {
		m.moves = append(m.moves, mv)
	}
}

func (m *ruleMoves) take() []ruleMove {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed = true
	return m.moves
}

type ruleMovesKey struct{}

// CarryRuleMoves returns ctx carrying the roll that from was told about, for
// ProjectEvents to run its rules on a context that outlives the request.
func CarryRuleMoves(ctx, from context.Context) context.Context {
	if m := ruleMovesOf(from); m != nil {
		return context.WithValue(ctx, ruleMovesKey{}, m)
	}
	return ctx
}

func ruleMovesOf(ctx context.Context) *ruleMoves {
	m, _ := ctx.Value(ruleMovesKey{}).(*ruleMoves)
	return m
}

// noteRuleMove records a move on p when a roll is waiting to hear of it.
func noteRuleMove(ctx context.Context, p Project, delta int, delivered *RollResult) {
	if m := ruleMovesOf(ctx); m != nil {
		m.add(ruleMove{project: p, delta: delta, delivered: delivered})
	}
}

// waitRules waits for done, up to ruleMovesWait and no longer than ctx, and
// returns the moves made to project id meanwhile.
func waitRules(ctx context.Context, done <-chan struct{}, m *ruleMoves, id string) []ruleMove {
	if done != nil {
		t := time.NewTimer(ruleMovesWait)
		defer t.Stop()
		select {
		case <-done:
		case <-t.C:
		case <-ctx.Done():
		}
	}
	var out []ruleMove
	for _, mv := range m.take() {
		if mv.project.ID == id {
			out = append(out, mv)
		}
	}
	return out
}

// addRuleMoves adds the moves to a roll's answer as one term, and returns the
// project as the last of them left it.
func addRuleMoves(res *RollResult, p Project, moves []ruleMove) Project {
	if len(moves) == 0 {
		return p
	}
	sum := 0
	for _, mv := range moves {
		sum += mv.delta
		p = mv.project
		if d := mv.delivered; d != nil {
			res.Finished = true
			res.Made, res.Item = d.Made, d.Item
			res.Notes = append(res.Notes, d.Notes...)
		}
	}
	res.Terms = append(res.Terms, Term{Text: ruleMoveText, N: sum})
	res.Total += sum
	res.To = p.Points
	return p
}
