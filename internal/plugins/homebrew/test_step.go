package homebrew

// test_step.go is what a step like "The player makes a test" needs from the
// engine: steps held inside a step, a roll judged by its owner instead of
// against one target, the words shown to the hero, and the per-hero rule for
// trying again. The test itself (dice, skills, difficulty) belongs to its
// owner in internal/app; this file knows nothing about a game system.

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// TellAction is the "Tell the hero" step.
const TellAction = "tell"

// MaxTellChars bounds what a tell says to the hero.
const MaxTellChars = 500

// maxInnerDepth is how many steps may hold steps: a test whose result holds
// another test, once more. It bounds the recursion of a save, a share and a
// run alike.
const maxInnerDepth = 3

// maxInnerArgsBytes is the args size of a step that holds steps, whose lists
// are each as large as a rule's own.
const maxInnerArgsBytes = 48 << 10

// Inner is how a step hands the service the lists of steps in its args and
// takes them back, checked. Keys are the owner's own (a result's name).
type Inner struct {
	Read  func(args json.RawMessage) (map[string][]Do, error)
	Write func(args json.RawMessage, lists map[string][]Do) (json.RawMessage, error)
}

// argsLimit is how large an action's args may be.
func argsLimit(a ActionDef) int {
	if a.Inner != nil {
		return maxInnerArgsBytes
	}
	return MaxArgsBytes
}

// mapInner applies fn to every step held inside act's args, in a stable
// order, and returns the args with what fn returned. depth is how deep the
// step itself already sits; fn must go on into steps that hold steps.
func mapInner(act ActionDef, args json.RawMessage, depth int, fn func(label string, d Do, depth int) (Do, error)) (json.RawMessage, error) {
	if act.Inner == nil {
		return args, nil
	}
	if depth >= maxInnerDepth {
		return nil, errInvalid("steps are nested too deep")
	}
	lists, err := act.Inner.Read(args)
	if err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(lists))
	for k := range lists {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make(map[string][]Do, len(lists))
	for _, k := range keys {
		steps := lists[k]
		if len(steps) > MaxThen {
			return nil, errInvalid(fmt.Sprintf("%s holds at most %d steps", k, MaxThen))
		}
		done := make([]Do, 0, len(steps))
		for i, d := range steps {
			got, err := fn(fmt.Sprintf("%s, step %d", k, i+1), d, depth+1)
			if err != nil {
				return nil, err
			}
			done = append(done, got)
		}
		out[k] = done
	}
	return act.Inner.Write(args, out)
}

// Verdict is what a test's owner makes of a roll: which result it landed on
// and the steps to run for it.
type Verdict struct {
	// Result is the owner's key for it ("success_cost"); Words says it in
	// plain words ("succeeds, at a cost").
	Result string
	Words  string
	// Succeeded says whether it counts as a success; a failure's tells read
	// as true to the hero (the wrong answer a Director wrote).
	Succeeded bool
	Natural   int
	Steps     []Do
	// Try says how this hero may try the same test again.
	Try *TryRef
}

// Retry rules for a test, as stored in a step's args.
const (
	RetryManual  = "manual"  // when the Director allows it
	RetryRespite = "respite" // after the next respite
	RetryAny     = "any"     // any time
)

// TryRef names one hero's go at one step of one recipe, and the rule that
// says when they may go again.
type TryRef struct {
	Key  TryKey `json:"key"`
	Rule string `json:"rule"`
	Hero string `json:"hero,omitempty"`
	// At is when the go was recorded, which says it is still the hero's
	// latest.
	At time.Time `json:"at"`
}

// TryKey is one hero's try at one step.
type TryKey struct {
	CampaignID string
	RecipeID   string
	Step       string
	Hero       string
}

// Try is what is kept of a hero's last go at a step: when, and whether the
// Director has allowed another since.
type Try struct {
	At      time.Time
	Allowed bool
}

// TryStore keeps the retry rule's state per hero per step.
type TryStore interface {
	Get(ctx context.Context, k TryKey) (Try, bool, error)
	// Record notes a go now, taking back any allowance.
	Record(ctx context.Context, k TryKey, at time.Time) error
	// Allow lets the hero go again; false when they have not tried.
	Allow(ctx context.Context, k TryKey) (bool, error)
	// DeleteRecipe forgets every try a deleted recipe's tests kept.
	DeleteRecipe(ctx context.Context, campaignID, recipeID string) error
}

// WithTries sets where tries are kept. Without it a retry rule is never
// offered an "Allow another try" control.
func WithTries(t TryStore) Option { return func(s *service) { s.tries = t } }

// TestRecord is what a run keeps of a test, for the Director's drawer and
// the hero's screen.
type TestRecord struct {
	Result    string  `json:"result"`
	Words     string  `json:"words"`
	Succeeded bool    `json:"succeeded"`
	Natural   int     `json:"natural"`
	Try       *TryRef `json:"try,omitempty"`
	// Blocked is why the hero could not roll this time (a retry rule).
	Blocked string `json:"blocked,omitempty"`
}

// withOutcome adds a test's values to what a run carries, so an "Only if…"
// after it can read them.
func withOutcome(payload json.RawMessage, got Rolled, v Verdict) json.RawMessage {
	m := map[string]any{}
	if len(payload) > 0 {
		_ = json.Unmarshal(payload, &m)
	}
	if m == nil {
		m = map[string]any{}
	}
	passed := "no"
	if v.Succeeded {
		passed = "yes"
	}
	m["outcome"], m["passed"], m["total"], m["natural"] = v.Result, passed, got.Total, v.Natural
	b, err := json.Marshal(m)
	if err != nil {
		return payload
	}
	return b
}

// TestGives is what a test step adds to what its rule carries.
var TestGives = []Carried{
	{Name: "outcome", Label: "Test result"},
	{Name: "passed", Label: "Test passed (yes or no)"},
	{Name: "total", Label: "Test total", Number: true},
	{Name: "natural", Label: "Test dice alone", Number: true},
}

// Tell is the "Tell the hero" step: words the player who rolled reads on
// their roll result, and the run's record shows the Director.
func Tell() ActionDef {
	return ActionDef{
		Name: TellAction, Label: "Tell the hero",
		Fields: []Field{{Name: "text", Label: "Tell them", Type: FieldText}},
		Says:   "tell the hero: {text}",
		Check:  checkTell,
		Run: func(_ context.Context, _ string, a Act) (string, error) {
			return `Told the hero: "` + clip(tellText(a.Args), 120) + `"`, nil
		},
	}
}

type tellArgs struct {
	Text string `json:"text"`
}

func tellText(raw json.RawMessage) string {
	var a tellArgs
	_ = json.Unmarshal(raw, &a)
	return a.Text
}

func checkTell(_ context.Context, _ string, raw json.RawMessage) (json.RawMessage, error) {
	var a tellArgs
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&a); err != nil {
		return nil, errInvalid("the tell takes only the words to say")
	}
	t, err := cleanText("what to tell them", strings.Join(strings.Fields(a.Text), " "), MaxTellChars)
	if err != nil {
		return nil, err
	}
	if t == "" {
		return nil, errInvalid("write what the hero is told")
	}
	return json.Marshal(tellArgs{Text: t})
}

// execOpts is what a run being carried out collects for the hero.
type execOpts struct {
	// told gathers the words of each tell that ran.
	told *[]string
	// wrong marks a failed test, whose tells read as true to the hero but
	// are recorded as such for the Director.
	wrong bool
	// browser gathers the browser steps the rule got to, for the page to run.
	browser *[]Do
}

// optsFor is what a run's later steps collect, from what its test recorded.
func optsFor(r *Run, told *[]string) execOpts {
	o := execOpts{told: told}
	if r.Answer != nil && r.Answer.Test != nil {
		o.wrong = !r.Answer.Test.Succeeded
	}
	return o
}

// spliceResult puts a result's steps into the run's rule right after the
// test step, so the run goes on through them and then through what the rule
// had after the test. The step itself stays, so the rule reads as it ran.
func spliceResult(rule Rule, at int, result string, steps []Do) Rule {
	// Every step gets its place before the list shifts, so a test after
	// the splice is still the same test.
	base := make([]Do, len(rule.Then))
	for i, d := range rule.Then {
		d.Path = stepPath(d, i)
		base[i] = d
	}
	held := make([]Do, len(steps))
	for i, d := range steps {
		d.Path = fmt.Sprintf("%s/%s.%d", base[at].Path, result, i)
		held[i] = d
	}
	then := make([]Do, 0, len(base)+len(held))
	then = append(then, base[:at+1]...)
	then = append(then, held...)
	then = append(then, base[at+1:]...)
	rule.Then = then
	return rule
}

// stepPath is where a step sits: its own path once a run has given it one,
// else its place in the rule.
func stepPath(d Do, i int) string {
	if d.Path != "" {
		return d.Path
	}
	return strconv.Itoa(i)
}

// testLine is the run's line for a test the hero made.
func testLine(who string, got RollResult) string {
	what := rollName(RollOffer{Label: got.Label, Formula: got.Formula})
	return fmt.Sprintf("%s rolled %d on %s (dice alone %d): the test %s.", who, got.Total, what, got.Natural, got.Result)
}

// AllowRetry lets the hero of a finished test go again, for a test whose
// rule says "when you allow it". It is the Director's, on the run the test
// made.
func (s *service) AllowRetry(ctx context.Context, campaignID, id string, v Viewer) (*RunView, error) {
	if err := requireDirector(v); err != nil {
		return nil, err
	}
	if s.runs == nil || s.tries == nil || !validToken(id) {
		return nil, errNotFound("test")
	}
	r, ok, err := s.runs.GetRun(ctx, campaignID, id)
	if err != nil {
		return nil, errInternal(err)
	}
	if !ok || r.Answer == nil || r.Answer.Test == nil || r.Answer.Test.Try == nil {
		return nil, errNotFound("test")
	}
	ref := r.Answer.Test.Try
	if ref.Rule != RetryManual {
		return nil, errConflictMsg("this test is not set to wait for you")
	}
	if ref.Key.CampaignID != campaignID {
		return nil, errNotFound("test")
	}
	if _, err := s.tries.Allow(ctx, ref.Key); err != nil {
		return nil, errInternal(err)
	}
	out := s.view(r)
	s.fillTry(ctx, campaignID, &out, r)
	return &out, nil
}

// fillTry says on a finished test's view whether the Director may allow
// the hero another try.
func (s *service) fillTry(ctx context.Context, campaignID string, rv *RunView, r Run) {
	if s.tries == nil || r.Status == RunHeld || r.Answer == nil || r.Answer.Test == nil || r.Answer.Test.Try == nil {
		return
	}
	ref := r.Answer.Test.Try
	if ref.Rule != RetryManual {
		return
	}
	t, ok, err := s.tries.Get(ctx, ref.Key)
	if err != nil || !ok {
		return
	}
	// Only the hero's latest go can be allowed; an older run of the same
	// test has nothing to allow.
	if !t.Allowed && t.At.UTC().Truncate(time.Second).Equal(ref.At.UTC().Truncate(time.Second)) {
		rv.AllowRetry = &AllowRetry{Hero: ref.Hero}
	}
}

// AllowRetry on a view says the Director may allow this hero another try.
type AllowRetry struct {
	Hero string `json:"hero,omitempty"`
}

// ActionKit asks an action's owner what this campaign offers it.
func (s *service) ActionKit(ctx context.Context, campaignID, name string, v Viewer) (any, error) {
	if err := requireDirector(v); err != nil {
		return nil, err
	}
	a, ok := s.reg.action(name)
	if !ok || a.Kit == nil {
		return nil, errNotFound("step")
	}
	out, err := a.Kit(ctx, campaignID)
	if err != nil {
		return nil, errInternal(err)
	}
	return out, nil
}
