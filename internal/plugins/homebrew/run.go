package homebrew

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// What happened to a run.
const (
	RunDone      = "done"
	RunHeld      = "held" // waits in the Homebrew drawer for the Director
	RunFailed    = "failed"
	RunDismissed = "dismissed"
	RunStopped   = "stopped"   // rules kept setting each other off
	RunRunning   = "running"   // claimed by a Director pressing Run or answering
	RunDeclined  = "declined"  // the Director said no to an ask
	RunReplied   = "replied"   // the Director wrote back instead of answering yes
	RunWithdrawn = "withdrawn" // the asker took the ask back
	RunMissed    = "missed"    // the player's roll fell short of the target
)

const (
	// maxRunSteps bounds one chain of rules setting each other off, as the
	// Workshop's preview does.
	maxRunSteps = 50
	// keepRuns is how many finished runs a campaign keeps.
	keepRuns = 200
	// recentRuns and maxWaiting are what the drawer shows.
	recentRuns = 20
	maxWaiting = 50
	// maxHeldRuns is how many runs may wait in one campaign. A held run stays
	// until a Director answers it, so without a bound anything that can set a
	// held rule off again and again would fill the table.
	maxHeldRuns = 200
)

// Fired is an event an owner says happened.
type Fired struct {
	Event string
	// RecipeID limits the firing to one recipe's rules, for an event a
	// recipe's own part fires; "" reaches every recipe (a respite).
	RecipeID string
	// Part is the part key it came from; "" for an event from no part.
	Part string
	// Scope is the page it happened on; "" for none.
	Scope string
	// Payload is what happened, for the event's Match.
	Payload json.RawMessage
	// Occasions is set, in place of Payload, for an event that can be
	// reported more than once or for a stretch of time: a day the calendar
	// was moved past, a fight two programs both say is over. A rule runs once
	// for the whole firing, and never for occasions it already ran for.
	Occasions []Occasion
	// Once is for an event a player can set off as often as they like: a rule
	// it would hold is not held again while the same rule already waits for
	// the same scope and payload. The Director answers it once.
	Once bool
}

// Occasion is one time the event happened: a name for it that every report of
// it shares, and what happened.
type Occasion struct {
	Key string
	// Also is what else it was reported as, when two programs each name the
	// same thing their own way: one used under any of its names is used.
	Also    []string
	Payload json.RawMessage
}

// Run is one rule set off by one firing, with what it did.
type Run struct {
	ID         string
	CampaignID string
	RecipeID   string
	RecipeName string
	What       string
	// Rule is the rule as it was when its event fired.
	Rule      Rule
	Scope     string
	Payload   json.RawMessage
	Status    string
	Lines     []string
	CreatedBy string
	CreatedAt time.Time
	DoneBy    string
	DoneAt    *time.Time
	// Asked is the "Ask the Director" step the run waits at, or last waited
	// at, counted from 1; 0 for a run that never asked. A held run with it
	// set is waiting for an answer rather than for Run.
	Asked int
	// Answer is the Director's answer to that ask, once given, and the
	// player's roll at a "rolls first" step, once made.
	Answer *Answer
	// WaitFor is who a held run waits on when that is a player (their roll);
	// "" while it waits on a Director.
	WaitFor string
	// Undo is what the steps that ran left to take them back, in step order;
	// empty for a run with nothing to undo or whose undo has finished.
	Undo []UndoStep
	// AtFightEnd is set on a run held until a fight ends that the fight's end
	// lets go of. A run stored before fights did that lacks it and stays the
	// Director's, so old ones don't all run at the first fight's end.
	AtFightEnd bool
	// UndoneAt and UndoneBy are set when someone claims the undo, which is
	// once: a claim that fails to finish is released again.
	UndoneAt *time.Time
	UndoneBy string
}

// RunStore keeps runs.
type RunStore interface {
	CreateRun(ctx context.Context, r Run) error
	GetRun(ctx context.Context, campaignID, id string) (Run, bool, error)
	// FinishRun writes a run's new status, lines and who finished it, only
	// while its stored status is still from, and reports whether it did.
	FinishRun(ctx context.Context, r Run, from string) (bool, error)
	// ListRuns lists held runs, or finished ones, newest first.
	ListRuns(ctx context.Context, campaignID string, held bool, limit int) ([]Run, error)
	// ListAsks lists the runs one person set off, or that wait or waited on
	// their roll, that stopped for an ask or a roll, newest first.
	ListAsks(ctx context.Context, campaignID, userID string, limit int) ([]Run, error)
	// ListRunningAsks lists the runs that asked and are being answered right
	// now (claimed by a Yes, not yet finished), newest first.
	ListRunningAsks(ctx context.Context, campaignID string, limit int) ([]Run, error)
	// EndRunning ends as failed, at now and with line added to what they say,
	// every campaign's runs still running that were claimed before
	// claimedBefore; it reports how many.
	EndRunning(ctx context.Context, claimedBefore, now time.Time, line string) (int64, error)
	// ClaimOccasions marks the occasions as used by one rule and reports how
	// many weren't yet; one used before freeBefore counts as not used.
	ClaimOccasions(ctx context.Context, campaignID, recipeID, rule string, keys []string, now time.Time) (int, error)
	// ForgetOccasions drops a deleted recipe's occasions.
	ForgetOccasions(ctx context.Context, campaignID, recipeID string) error
	// PruneRuns deletes all but the newest keep finished runs.
	PruneRuns(ctx context.Context, campaignID string, keep int) error
	// ClaimUndo marks a done or failed run's undo as taken by userID, only
	// while it has undo data and no one has claimed it; false is a lost race.
	ClaimUndo(ctx context.Context, campaignID, id, userID string) (bool, error)
	// ReleaseUndo gives a claim back after an undo that stopped, keeping left,
	// the steps still to take back, so a second try does not repeat the ones
	// already done.
	ReleaseUndo(ctx context.Context, campaignID, id string, left []UndoStep) error
	// FinishUndo ends a claimed undo: the run's lines now say what was taken
	// back and it has nothing left to undo.
	FinishUndo(ctx context.Context, campaignID, id string, lines []string) error
	// ListUndoable lists the done, not-undone runs with undo data for one
	// scope page created at or after since, newest first; withFailed adds the
	// runs that failed after some step had already changed something.
	ListUndoable(ctx context.Context, campaignID, scope string, since time.Time, limit int, withFailed bool) ([]Run, error)
}

// RunView is a run as the drawer shows it.
type RunView struct {
	ID     string    `json:"id"`
	Recipe string    `json:"recipe"`
	What   string    `json:"what"`
	Status string    `json:"status"`
	Lines  []string  `json:"lines"`
	At     time.Time `json:"at"`
	// Waits says why a held run is waiting.
	Waits string `json:"waits,omitempty"`
	// Steps are a held run's actions, so the drawer can say what Run will
	// do and run the browser ones itself.
	Steps []RunStep `json:"steps,omitempty"`
	// RecipeID and Scope tell a held run's browser steps which recipe they
	// belong to and the page the event happened on, so an owner's browser
	// action can read its part and act on that page.
	RecipeID string `json:"recipeId,omitempty"`
	Scope    string `json:"scope,omitempty"`
	// Page is the name of the page the event happened on, so two heroes'
	// waiting rules can be told apart.
	Page string `json:"page,omitempty"`
	// Ask is set on a run that asked the Director: who asked, for what, the
	// steps an answer may change, and the answer once given. It is not set
	// while the run waits on a player's roll, which no Director answers.
	Ask *AskDetail `json:"ask,omitempty"`
	// Kind says what a held run that stopped at a step waits for: "ask" (a
	// Director's answer) or "roll" (a player's roll).
	Kind string `json:"kind,omitempty"`
	// Roll is who a run waiting on a roll waits for and what they roll.
	Roll *RollWait `json:"roll,omitempty"`
	// InBrowser are the browser steps the rule got to when it was just run or
	// answered, for the page to run now. A step past a failed "Only if", a
	// failed step or a question still waiting is not among them.
	InBrowser []RunStep `json:"inBrowser,omitempty"`
	// CanUndo is set on a finished run a Director may take back, so the
	// drawer offers Undo; Undone says it was.
	CanUndo bool `json:"canUndo,omitempty"`
	Undone  bool `json:"undone,omitempty"`
	// AllowRetry is set on a finished test whose hero waits for the Director
	// to let them try again, so the drawer offers "Allow another try".
	AllowRetry *AllowRetry `json:"allowRetry,omitempty"`
}

// RunStep is one action of a held run.
type RunStep struct {
	Action  string          `json:"action"`
	Label   string          `json:"label"`
	Part    string          `json:"part,omitempty"`
	Args    json.RawMessage `json:"args,omitempty"`
	Browser bool            `json:"browser,omitempty"`
	// ByHand is an action no one can run for the Director.
	ByHand bool `json:"byHand,omitempty"`
	// Rolls is a step the player rolls for on their own screen.
	Rolls bool `json:"rolls,omitempty"`
	// Asks is an "Ask the Director" step, answered rather than run.
	Asks bool `json:"asks,omitempty"`
}

// Press is an event the Director sets off from the drawer.
type Press struct {
	Event string `json:"event"`
	Label string `json:"label"`
	// Button is a named button's name, sent back with the press; Arg is the
	// event's field that holds it. Both are empty for a registered press.
	Button string `json:"button,omitempty"`
	Arg    string `json:"arg,omitempty"`
	// Rules counts the saved rules it would start.
	Rules int `json:"rules"`
}

// Drawer is the Homebrew drawer's rule sections.
type Drawer struct {
	Presses []Press   `json:"presses"`
	Waiting []RunView `json:"waiting"`
	// Held is how many rules wait in all, which can be more than Waiting
	// lists, and Full says no more will be held until some are answered.
	Held   int       `json:"held"`
	Full   bool      `json:"full,omitempty"`
	Recent []RunView `json:"recent"`
}

// budget is the steps left in one chain, carried in the context so a rule
// whose action changes a part that sets off another rule shares it.
type budget struct {
	left    int
	stopped bool
}

type budgetKey struct{}

func withBudget(ctx context.Context) (context.Context, *budget) {
	if b, ok := ctx.Value(budgetKey{}).(*budget); ok {
		return ctx, b
	}
	b := &budget{left: maxRunSteps}
	return context.WithValue(ctx, budgetKey{}, b), b
}

// Fire starts every saved rule whose When the firing meets. A rule timed
// for now runs at once when the server can do all it says; any other waits
// in the drawer. v carries a Director's standing even when a player made the
// move, since the rules are the Director's own; its caller vouches for that.
func (s *service) Fire(ctx context.Context, campaignID string, v Viewer, f Fired) error {
	if err := requireDirector(v); err != nil {
		return err
	}
	if s.runs == nil {
		return nil
	}
	def, ok := s.reg.event(f.Event)
	if !ok {
		return fmt.Errorf("homebrew: fired an unknown event %q", f.Event)
	}
	if def.Ask != nil {
		return fmt.Errorf("homebrew: %q is an owner's ask, put through AskFor", f.Event)
	}
	recipes, err := s.recipesFor(ctx, campaignID, f.RecipeID)
	if err != nil {
		return err
	}
	ctx, b := withBudget(ctx)
	wrote := false
	var waiting *[]Run
	for _, r := range recipes {
		names := ruleNames(r.Doc.Rules)
		for i, rule := range r.Doc.Rules {
			if rule.When.Event != f.Event || rule.When.Part != f.Part {
				continue
			}
			met, err := meets(def, rule, f)
			if err != nil {
				// One rule that can't be read must not keep the others
				// from hearing what happened.
				slog.Warn("homebrew: a rule's When could not be matched", slog.String("campaign_id", campaignID),
					slog.String("recipe_id", r.ID), slog.String("event", f.Event), slog.Any("error", err))
				continue
			}
			if len(met) == 0 {
				continue
			}
			f := f
			f.Payload = met[len(met)-1].Payload
			run := Run{ID: s.newID(), CampaignID: campaignID, RecipeID: r.ID, RecipeName: r.Name,
				What: whatLine(s.what(r.Doc, rule), len(met)), Rule: rule, Scope: f.Scope, Payload: f.Payload, CreatedBy: v.UserID, CreatedAt: time.Now().UTC(),
				AtFightEnd: rule.Timing == TimingEncounterEnd}
			if b.left <= 0 {
				if b.stopped {
					return nil
				}
				b.stopped = true
				run.Status = RunStopped
				run.Lines = []string{fmt.Sprintf("Stopped after %d rules: these rules keep setting each other off.", maxRunSteps)}
				return s.saveRun(ctx, run)
			}
			b.left--
			// A test that fails before anything has run ends the rule where it
			// stands: no run is stored, so a rule that watches every draw does
			// not fill the drawer with the draws it ignored.
			if s.failsAtOnce(rule, f.Payload) {
				continue
			}
			if len(f.Occasions) > 0 {
				fresh, err := s.claim(ctx, campaignID, r.ID, names[i], met)
				if err != nil {
					return err
				}
				if !fresh {
					continue
				}
			}
			if s.holds(rule) || s.stopAt(rule, 0) >= 0 {
				if waiting == nil {
					held, err := s.runs.ListRuns(ctx, campaignID, true, maxHeldRuns)
					if err != nil {
						return fmt.Errorf("homebrew: list held runs: %w", err)
					}
					waiting = &held
				}
				if len(*waiting) >= maxHeldRuns {
					slog.Warn("homebrew: a rule was not held because too many already wait",
						slog.String("campaign_id", campaignID), slog.String("event", f.Event))
					continue
				}
				if f.Once && alreadyWaits(*waiting, run) {
					continue
				}
				*waiting = append(*waiting, run)
			}
			if s.holds(rule) {
				run.Status = RunHeld
			} else {
				var at int
				run.Status, run.Lines, at, run.Undo = s.execute(ctx, campaignID, r, rule, 0, f.Scope, f.Payload, v)
				if run.Status == RunHeld {
					s.settle(ctx, &run, &run.Status, &run.Lines, at)
				}
				if run.Status != RunHeld {
					now := run.CreatedAt
					run.DoneBy, run.DoneAt = v.UserID, &now
				}
			}
			if err := s.saveRun(ctx, run); err != nil {
				return err
			}
			if run.Status == RunHeld && run.Asked > 0 {
				s.announce(ctx, run, true)
			}
			wrote = true
		}
	}
	if wrote {
		if err := s.runs.PruneRuns(ctx, campaignID, keepRuns); err != nil {
			return fmt.Errorf("homebrew: prune runs: %w", err)
		}
	}
	return nil
}

// meets lists the occasions of a firing that a rule's When is about, in order.
func meets(def EventDef, rule Rule, f Fired) ([]Occasion, error) {
	all := f.Occasions
	if len(all) == 0 {
		all = []Occasion{{Payload: f.Payload}}
	}
	if def.Match == nil {
		return all, nil
	}
	var met []Occasion
	for _, o := range all {
		ok, err := def.Match(rule.When.Args, o.Payload)
		if err != nil {
			return nil, err
		}
		if ok {
			met = append(met, o)
		}
	}
	return met, nil
}

// claim uses the occasions up for one rule; fresh is false when it already ran
// for every one of them.
func (s *service) claim(ctx context.Context, campaignID, recipeID, rule string, met []Occasion) (fresh bool, err error) {
	now := time.Now().UTC()
	use := func(keys []string) (int, error) {
		n, err := s.runs.ClaimOccasions(ctx, campaignID, recipeID, rule, keys, now)
		if err != nil {
			return 0, fmt.Errorf("homebrew: claim occasions: %w", err)
		}
		return n, nil
	}
	var single []string
	for _, o := range met {
		if len(o.Also) == 0 {
			if !slices.Contains(single, o.Key) {
				single = append(single, o.Key)
			}
			continue
		}
		names := append([]string{o.Key}, o.Also...)
		n, err := use(names)
		if err != nil {
			return false, err
		}
		fresh = fresh || n == len(names)
	}
	if len(single) == 0 {
		return fresh, nil
	}
	n, err := use(single)
	return fresh || n > 0, err
}

// ruleNames names each rule of a recipe by what it says, so an edited rule
// counts as a new one and moving rules around does not. Two that say the same
// are told apart by their order.
func ruleNames(rules []Rule) []string {
	out := make([]string, len(rules))
	seen := map[string]int{}
	for i, r := range rules {
		k := ruleKey(r)
		sum := sha256.Sum256([]byte(k))
		out[i] = fmt.Sprintf("%x-%d", sum, seen[k])
		seen[k]++
	}
	return out
}

// whatLine is what set a run off, saying so when the time that passed held
// more than one occasion for it.
func whatLine(what string, times int) string {
	if times < 2 {
		return clip(what, maxWhatChars)
	}
	more := fmt.Sprintf(" (came up %d times in the days that passed; runs once)", times)
	return clip(what, maxWhatChars-utf8.RuneCountInString(more)) + more
}

// alreadyWaits says whether a held run of the same rule, for the same scope
// and payload, is among those waiting.
func alreadyWaits(waiting []Run, run Run) bool {
	rule, err := json.Marshal(run.Rule)
	if err != nil {
		return false
	}
	for _, w := range waiting {
		if w.RecipeID != run.RecipeID || w.Scope != run.Scope || !sameJSON(w.Payload, run.Payload) {
			continue
		}
		if got, err := json.Marshal(w.Rule); err == nil && sameJSON(got, rule) {
			return true
		}
	}
	return false
}

// sameJSON compares two JSON values by what they say, not how they are
// written, since a stored value may come back spaced differently.
func sameJSON(a, b json.RawMessage) bool {
	if len(a) == 0 || len(b) == 0 {
		return len(a) == len(b)
	}
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	return reflect.DeepEqual(x, y)
}

func (s *service) saveRun(ctx context.Context, run Run) error {
	if err := s.runs.CreateRun(ctx, run); err != nil {
		return fmt.Errorf("homebrew: save run: %w", err)
	}
	return nil
}

// running drops the recipes that are switched off, whose rules never fire
// and whose buttons the drawer never offers.
func running(rs []Recipe) []Recipe {
	out := make([]Recipe, 0, len(rs))
	for _, r := range rs {
		if !r.Doc.Off {
			out = append(out, r)
		}
	}
	return out
}

func (s *service) recipesFor(ctx context.Context, campaignID, recipeID string) ([]Recipe, error) {
	if recipeID == "" {
		rs, err := s.repo.List(ctx, campaignID)
		if err != nil {
			return nil, fmt.Errorf("homebrew: list recipes: %w", err)
		}
		return running(rs), nil
	}
	if !validToken(recipeID) {
		return nil, nil
	}
	r, ok, err := s.repo.Get(ctx, campaignID, recipeID)
	if err != nil {
		return nil, fmt.Errorf("homebrew: get recipe: %w", err)
	}
	if !ok || r.Doc.Off {
		return nil, nil
	}
	return []Recipe{r}, nil
}

// holds says whether a rule waits for the Director: it is timed for later,
// carries a test only a person can judge, does something the server can't, or
// uses an action that is the Director's call even though the server can run it.
//
// Only the steps before the first ask count: the ask itself stops the run
// for the Director, so what comes after it is the Director's to allow.
func (s *service) holds(rule Rule) bool {
	if rule.Timing != TimingNow || rule.When.Test != "" {
		return true
	}
	for _, d := range rule.Then {
		a, ok := s.reg.action(d.Action)
		if ok && stops(a) {
			return false
		}
		if ok && a.Gate != nil {
			continue
		}
		if !ok || a.ClientRun || a.Run == nil || a.Waits {
			return true
		}
	}
	return false
}

// failsAtOnce says whether the tests at the head of a rule, before any step
// that does something, already fail for this payload. A test that can't be
// read is left for the run to report.
func (s *service) failsAtOnce(rule Rule, payload json.RawMessage) bool {
	for _, d := range rule.Then {
		a, ok := s.reg.action(d.Action)
		if !ok || a.Gate == nil {
			return false
		}
		if pass, _, err := a.Gate(d.Args, payload); err == nil && !pass {
			return true
		}
	}
	return false
}

// stops says whether an action stops a run to wait on a person: a
// Director's answer or a player's roll.
func stops(a ActionDef) bool { return a.Asks || a.Rolls != nil }

// stopAt is the first step at or after from that stops a run, or -1.
func (s *service) stopAt(rule Rule, from int) int {
	for i := from; i < len(rule.Then); i++ {
		if a, ok := s.reg.action(rule.Then[i].Action); ok && stops(a) {
			return i
		}
	}
	return -1
}

// waitsOnPurpose says whether a rule has an action that is the Director's
// call, so the drawer can say that is why it waits.
func (s *service) waitsOnPurpose(rule Rule) bool {
	for _, d := range rule.Then {
		if a, ok := s.reg.action(d.Action); ok && a.Waits {
			return true
		}
	}
	return false
}

// execute runs a rule's actions in order from step from and stops at the
// first that fails. Actions the server can't run are listed for the
// Director. payload is what set the rule off, kept with a held run so its
// note is the same later. A run that reaches an "Ask the Director" step or a
// player's roll stops there, held, and the step's index comes back as at
// (-1 otherwise).
func (s *service) execute(ctx context.Context, campaignID string, r Recipe, rule Rule, from int, scope string, payload json.RawMessage, v Viewer) (status string, lines []string, at int, undo []UndoStep) {
	return s.executeWith(ctx, campaignID, r, rule, from, scope, payload, v, execOpts{})
}

// executeWith is execute for a run that collects what the hero is told.
func (s *service) executeWith(ctx context.Context, campaignID string, r Recipe, rule Rule, from int, scope string, payload json.RawMessage, v Viewer, opts execOpts) (status string, lines []string, at int, undo []UndoStep) {
	lines = []string{}
	docs := s.stepRecipes(ctx, campaignID, r)
	for i := from; i < len(rule.Then); i++ {
		d := rule.Then[i]
		rec := docs.of(d)
		a, ok := s.reg.action(d.Action)
		if !ok {
			lines = append(lines, "An action this server no longer has was skipped.")
			continue
		}
		if stops(a) {
			return RunHeld, lines, i, undo
		}
		if a.Gate != nil {
			pass, said, err := a.Gate(d.Args, payload)
			if err != nil {
				lines = append(lines, a.Label+" did not run: "+plainError(err))
				return RunFailed, lines, -1, undo
			}
			if !pass {
				// Not an error: the rule's condition was not met, so what is
				// left of it is skipped and the run is done.
				return RunDone, append(lines, said), -1, undo
			}
			continue
		}
		if a.ClientRun && opts.browser != nil {
			*opts.browser = append(*opts.browser, d)
		}
		if a.ClientRun || a.Run == nil {
			lines = append(lines, a.Label+": "+map[bool]string{true: "run in your browser", false: "for you to do"}[a.ClientRun]+".")
			continue
		}
		act := Act{RecipeID: rec.ID, RecipeName: rec.Name, Event: rule.When.Event, Payload: payload, Args: d.Args, Scope: scope, By: v, Note: s.note(rec, rule, payload)}
		if d.Part != "" {
			p, ok := partByKey(rec.Doc, d.Part)
			if !ok {
				lines = append(lines, a.Label+" did not run: its part is no longer in the recipe.")
				return RunFailed, lines, -1, undo
			}
			act.Part = &p
		}
		var line string
		var err error
		if a.RunUndoable != nil {
			var left json.RawMessage
			line, left, err = a.RunUndoable(ctx, campaignID, act)
			if err == nil && len(left) > 0 {
				undo = append(undo, UndoStep{Step: i, Action: d.Action, Line: line, Data: left})
			}
		} else {
			line, err = a.Run(ctx, campaignID, act)
		}
		if err != nil {
			lines = append(lines, a.Label+" did not run: "+plainError(err))
			return RunFailed, lines, -1, undo
		}
		if d.Action == TellAction {
			if opts.told != nil {
				*opts.told = append(*opts.told, tellText(d.Args))
			}
			if opts.wrong {
				line = `Told the hero, and it reads as true: "` + clip(tellText(d.Args), 120) + `"`
			}
		}
		lines = append(lines, splitLine(line)...)
	}
	return RunDone, lines, -1, undo
}

// note names the rule in the line an owner writes to its own log. A rule
// set off by a named button says the button ("Dose, from Remnant need"), so
// the log reads as the Director's act rather than a rule acting alone.
func (s *service) note(r Recipe, rule Rule, payload json.RawMessage) string {
	if e, ok := s.reg.event(rule.When.Event); ok && e.PressArg != "" {
		if name := buttonName(payload, e.PressArg); name != "" {
			return name + ", from " + r.Name
		}
	}
	return "Rule from " + r.Name
}

// buttonName reads a named button's name from a rule's args or a press's
// payload, single-spaced; "" when it is missing, not text or too long to
// be a button.
func buttonName(raw json.RawMessage, arg string) string {
	var m map[string]any
	if len(raw) == 0 || json.Unmarshal(raw, &m) != nil {
		return ""
	}
	s, _ := m[arg].(string)
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > MaxNameChars {
		return ""
	}
	return s
}

// namedButtons lists the buttons the saved rules name for an event with a
// PressArg: each distinct name, compared without case, with the first
// spelling met and how many rules use it, in the order first met.
func namedButtons(recipes []Recipe, e EventDef) []Press {
	out := []Press{}
	at := map[string]int{}
	for _, r := range recipes {
		for _, rule := range r.Doc.Rules {
			if rule.When.Event != e.Name {
				continue
			}
			name := buttonName(rule.When.Args, e.PressArg)
			if name == "" {
				continue
			}
			k := strings.ToLower(name)
			if i, ok := at[k]; ok {
				out[i].Rules++
				continue
			}
			at[k] = len(out)
			out = append(out, Press{Event: e.Name, Label: name, Button: name, Arg: e.PressArg, Rules: 1})
		}
	}
	return out
}

// plainError is an error as the Director may read it: an owner's own
// message, never a raw internal one.
func plainError(err error) string {
	var ae *apperror.AppError
	if errors.As(err, &ae) && ae.Code < 500 {
		return ae.Message
	}
	return "something went wrong."
}

func partByKey(doc Doc, key string) (Part, bool) {
	for _, p := range doc.Parts {
		if p.Key == key {
			return p, true
		}
	}
	return Part{}, false
}

// maxWhatChars is the stored "what" line's length.
const maxWhatChars = 200

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// what says in a line what set a rule off: the event, its part, its args.
func (s *service) what(doc Doc, rule Rule) string {
	label := rule.When.Event
	var fields []Field
	if e, ok := s.reg.event(rule.When.Event); ok {
		label, fields = e.Label, e.Fields
	}
	if p, ok := partByKey(doc, rule.When.Part); ok && rule.When.Part != "" {
		label += ": " + p.Label
	}
	var args map[string]any
	_ = json.Unmarshal(rule.When.Args, &args)
	for _, f := range fields {
		if v, ok := args[f.Name]; ok {
			label += fmt.Sprintf(", %s %v", strings.ToLower(f.Label), v)
		}
	}
	return label
}

func (s *service) view(r Run) RunView {
	out := RunView{ID: r.ID, Recipe: r.RecipeName, What: r.What, Status: r.Status, Lines: r.Lines, At: r.CreatedAt}
	if out.Lines == nil {
		out.Lines = []string{}
	}
	if r.DoneAt != nil {
		out.At = *r.DoneAt
	}
	// The views are a Director's: a done run with something left to take back
	// offers Undo, and one that was taken back says so.
	out.CanUndo = undoableStatus(r.Status) && len(r.Undo) > 0 && r.UndoneAt == nil
	out.Undone = r.UndoneAt != nil
	rolling := s.waitsOnRoll(r)
	if r.Asked > 0 && !rolling {
		out.Ask = s.askDetail(r)
	}
	if r.Status != RunHeld {
		return out
	}
	out.RecipeID, out.Scope = r.RecipeID, r.Scope
	switch {
	case rolling:
		out.Kind, out.Roll = KindRoll, &RollWait{PlayerID: r.WaitFor}
		out.Waits = "Waits for the player's roll; only they can make it."
	case r.Asked > 0:
		out.Kind = KindAsk
		out.Waits = "Asks you before it goes on."
	case r.Rule.When.Test != "":
		out.Waits = "Only if: " + r.Rule.When.Test
	case r.Rule.Timing == TimingEncounterEnd && !r.AtFightEnd:
		out.Waits = "Has waited since before fights ran these; run it or set it aside."
	case r.Rule.Timing == TimingEncounterEnd:
		out.Waits = "Waits for the encounter to end."
	case r.Rule.Timing == TimingHeld:
		out.Waits = "Set to wait for you."
	case s.waitsOnPurpose(r.Rule):
		out.Waits = "Part of it is your call, so it waits for you."
	default:
		out.Waits = "Part of it is yours to run."
	}
	for i, d := range r.Rule.Then {
		// A run that stopped part way has done the steps before the stop
		// (an answered ask among them), so only what is left is listed.
		if r.Asked > 0 && i < r.Asked-1 {
			continue
		}
		out.Steps = append(out.Steps, s.runStep(d))
	}
	return out
}

// runStep is one action as the drawer shows and runs it.
func (s *service) runStep(d Do) RunStep {
	st := RunStep{Action: d.Action, Label: d.Action, Part: d.Part, Args: d.Args}
	if a, ok := s.reg.action(d.Action); ok {
		st.Label, st.Browser, st.ByHand, st.Rolls, st.Asks = a.Label, a.ClientRun, !a.ClientRun && a.Run == nil && !stops(a) && a.Gate == nil, a.Rolls != nil, a.Asks
	}
	return st
}

func (s *service) runSteps(ds []Do) []RunStep {
	out := make([]RunStep, 0, len(ds))
	for _, d := range ds {
		out = append(out, s.runStep(d))
	}
	return out
}

// Drawer lists what the drawer shows about rules.
func (s *service) Drawer(ctx context.Context, campaignID string, v Viewer) (*Drawer, error) {
	if err := requireDirector(v); err != nil {
		return nil, err
	}
	out := &Drawer{Presses: []Press{}, Waiting: []RunView{}, Recent: []RunView{}}
	recipes, err := s.repo.List(ctx, campaignID)
	if err != nil {
		return nil, errInternal(err)
	}
	recipes = running(recipes)
	for _, e := range s.reg.presses() {
		p := Press{Event: e.Name, Label: e.Press}
		for _, r := range recipes {
			for _, rule := range r.Doc.Rules {
				if rule.When.Event == e.Name {
					p.Rules++
				}
			}
		}
		out.Presses = append(out.Presses, p)
	}
	for _, e := range s.reg.named() {
		out.Presses = append(out.Presses, namedButtons(recipes, e)...)
	}
	if s.runs == nil {
		return out, nil
	}
	names := map[string]string{}
	for _, held := range []bool{true, false} {
		limit := recentRuns
		if held {
			limit = maxHeldRuns
		}
		rs, err := s.runs.ListRuns(ctx, campaignID, held, limit)
		if err != nil {
			return nil, errInternal(err)
		}
		if held {
			if out.Held, out.Full = len(rs), len(rs) >= maxHeldRuns; len(rs) > maxWaiting {
				rs = rs[:maxWaiting]
			}
		}
		for _, r := range rs {
			rv := s.view(r)
			rv.Page = s.pageName(ctx, campaignID, r.Scope, names)
			s.fillAsk(ctx, campaignID, r, &rv, recipes, v)
			s.fillRoll(ctx, campaignID, &rv, r)
			s.fillTry(ctx, campaignID, &rv, r)
			if held {
				out.Waiting = append(out.Waiting, rv)
			} else {
				out.Recent = append(out.Recent, rv)
			}
		}
	}
	return out, nil
}

// pageName is a page's name as the Director reads it, looked up once per
// drawer; "" for no page, or one that is gone.
func (s *service) pageName(ctx context.Context, campaignID, id string, seen map[string]string) string {
	if id == "" || s.pages == nil {
		return ""
	}
	name, ok := seen[id]
	if !ok {
		name, _ = s.pages.PageName(ctx, campaignID, id)
		seen[id] = name
	}
	return name
}

// EncounterEnded lets go of every rule that waited for an encounter to end: one the
// server can do runs now, and one with a part that is the Director's stays in
// the drawer, now waiting for them alone. So does one whose recipe was deleted
// or switched off since. Chronicle follows one fight at a time, so the fight
// that ended is the one they waited for. A second report of the same fight lets
// go of nothing.
func (s *service) EncounterEnded(ctx context.Context, campaignID string, fight Occasion, v Viewer) error {
	if err := requireDirector(v); err != nil {
		return err
	}
	if s.runs == nil {
		return nil
	}
	if fresh, err := s.claim(ctx, campaignID, "", "", []Occasion{fight}); err != nil || !fresh {
		return err
	}
	held, err := s.runs.ListRuns(ctx, campaignID, true, maxHeldRuns)
	if err != nil {
		return fmt.Errorf("homebrew: list held runs: %w", err)
	}
	recipes, err := s.repo.List(ctx, campaignID)
	if err != nil {
		return fmt.Errorf("homebrew: list recipes: %w", err)
	}
	on := map[string]bool{}
	for _, r := range running(recipes) {
		on[r.ID] = true
	}
	// The list is newest first; the rules run in the order they came up.
	for i := len(held) - 1; i >= 0; i-- {
		r := held[i]
		if r.Rule.Timing != TimingEncounterEnd || !r.AtFightEnd || r.Asked > 0 {
			continue
		}
		if !on[r.RecipeID] {
			r.Rule.Timing = TimingHeld
			if _, err := s.runs.FinishRun(ctx, r, RunHeld); err != nil {
				return fmt.Errorf("homebrew: keep a run whose recipe is gone: %w", err)
			}
			continue
		}
		r.Rule.Timing = TimingNow
		if s.holds(r.Rule) {
			// Still held, so FinishRun only writes the rule back.
			if _, err := s.runs.FinishRun(ctx, r, RunHeld); err != nil {
				return fmt.Errorf("homebrew: release a held run: %w", err)
			}
			continue
		}
		if _, err := s.runClaimed(ctx, campaignID, r, v); err != nil {
			slog.Warn("homebrew: a rule that waited for the encounter did not run", slog.String("campaign_id", campaignID),
				slog.String("run_id", r.ID), slog.Any("error", err))
		}
	}
	return nil
}

// Press sets off an event the Director starts from the drawer. button is ""
// for a registered press and a named button's name otherwise; a name no
// saved rule uses is not a button, so a stray request can't fire any text.
func (s *service) Press(ctx context.Context, campaignID, event, button string, v Viewer) (*Drawer, error) {
	if err := requireDirector(v); err != nil {
		return nil, err
	}
	e, ok := s.reg.event(event)
	if !ok {
		return nil, errNotFound("button")
	}
	f := Fired{Event: e.Name}
	switch {
	case e.Press != "" && button == "":
		if e.Pressed != nil {
			if err := e.Pressed(ctx, campaignID, v); err != nil {
				return nil, errInternal(err)
			}
		}
	case e.PressArg != "" && button != "":
		recipes, err := s.repo.List(ctx, campaignID)
		if err != nil {
			return nil, errInternal(err)
		}
		recipes = running(recipes)
		want := strings.ToLower(strings.Join(strings.Fields(button), " "))
		var found *Press
		for _, p := range namedButtons(recipes, e) {
			if strings.ToLower(p.Button) == want {
				found = &p
				break
			}
		}
		if found == nil {
			return nil, errNotFound("button")
		}
		// The first spelling goes out, so the note and the run say the
		// button as the drawer shows it.
		if f.Payload, err = json.Marshal(map[string]string{e.PressArg: found.Button}); err != nil {
			return nil, errInternal(err)
		}
	default:
		return nil, errNotFound("button")
	}
	if err := s.Fire(ctx, campaignID, v, f); err != nil {
		return nil, errInternal(err)
	}
	return s.Drawer(ctx, campaignID, v)
}

// heldRun loads a run the Director is acting on.
func (s *service) heldRun(ctx context.Context, campaignID, id string, v Viewer) (Run, error) {
	if err := requireDirector(v); err != nil {
		return Run{}, err
	}
	if s.runs == nil || !validToken(id) {
		return Run{}, errNotFound("rule")
	}
	r, ok, err := s.runs.GetRun(ctx, campaignID, id)
	if err != nil {
		return Run{}, errInternal(err)
	}
	if !ok {
		return Run{}, errNotFound("rule")
	}
	if r.Status != RunHeld {
		return Run{}, errConflictMsg("this rule was already run or set aside")
	}
	return r, nil
}

// claimedBudget bounds the work on a run already claimed.
const claimedBudget = 2 * time.Minute

// claimed detaches a run's work from the request before claiming it: a closed
// tab or dropped connection would otherwise leave it running for ever.
func claimed(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), claimedBudget)
}

// stuckAfter is how long a claimed run may read as running before it is taken
// for one whose process died: well past the time its work is given.
const stuckAfter = 5 * claimedBudget

// stuckLine is what a run ended by EndStuckRuns says.
const stuckLine = "Stopped part way: Chronicle restarted while this ran. Check what it changed before doing it again."

// EndStuckRuns ends, as failed, every campaign's runs that were claimed and
// never finished. Which of their steps ran is not known, so none is repeated.
func (s *service) EndStuckRuns(ctx context.Context) error {
	if s.runs == nil {
		return nil
	}
	now := time.Now().UTC()
	n, err := s.runs.EndRunning(ctx, now.Add(-stuckAfter), now, stuckLine)
	if err != nil {
		return fmt.Errorf("homebrew: end stuck runs: %w", err)
	}
	if n > 0 {
		slog.Warn("homebrew: ended rules left running by a restart", slog.Int64("runs", n))
	}
	return nil
}

// SweepStuckRuns runs EndStuckRuns now and every few minutes until ctx ends.
func SweepStuckRuns(ctx context.Context, svc Service) {
	t := time.NewTicker(stuckAfter)
	defer t.Stop()
	for {
		if err := svc.EndStuckRuns(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("homebrew: sweeping stuck rules", slog.Any("error", err))
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// finish moves a run on from status from, refusing if someone else got
// there first.
func (s *service) finish(ctx context.Context, r Run, from, status string, lines []string, v Viewer) (*RunView, error) {
	now := time.Now().UTC()
	r.Status, r.Lines, r.DoneBy, r.DoneAt = status, lines, v.UserID, &now
	if from == RunRunning {
		// Recorded even when the work used up its time.
		ctx = context.WithoutCancel(ctx)
	}
	ok, err := s.runs.FinishRun(ctx, r, from)
	if err != nil {
		return nil, errInternal(err)
	}
	if !ok {
		return nil, errConflictMsg("this rule was already run or set aside")
	}
	out := s.view(r)
	return &out, nil
}

// RunHeld runs a waiting rule now, as it was when its event fired. A rule
// that is asking is answered instead, so Run can't skip the question.
func (s *service) RunHeld(ctx context.Context, campaignID, id string, v Viewer) (*RunView, error) {
	r, err := s.heldRun(ctx, campaignID, id, v)
	if err != nil {
		return nil, err
	}
	if r.Asked > 0 {
		return nil, errConflictMsg("this rule is asking you; answer it instead")
	}
	return s.runClaimed(ctx, campaignID, r, v)
}

// runClaimed claims a held run and does what it says.
func (s *service) runClaimed(ctx context.Context, campaignID string, r Run, v Viewer) (*RunView, error) {
	recipe := Recipe{ID: r.RecipeID, Name: r.RecipeName}
	if got, ok, err := s.repo.Get(ctx, campaignID, r.RecipeID); err != nil {
		return nil, errInternal(err)
	} else if ok {
		recipe = got
	}
	ctx, cancel := claimed(ctx)
	defer cancel()
	// Claim it first, so two Directors pressing Run can't both run it.
	if _, err := s.finish(ctx, r, RunHeld, RunRunning, nil, v); err != nil {
		return nil, err
	}
	ctx, _ = withBudget(ctx)
	browser := []Do{}
	status, lines, at, undo := s.executeWith(ctx, campaignID, recipe, r.Rule, 0, r.Scope, r.Payload, v, execOpts{browser: &browser})
	r.Undo = append(r.Undo, undo...)
	if status == RunHeld {
		s.settle(ctx, &r, &status, &lines, at)
	}
	out, err := s.finish(ctx, r, RunRunning, status, lines, v)
	if err == nil {
		out.InBrowser = s.runSteps(browser)
		if status == RunHeld {
			s.announce(ctx, r, true)
		}
	}
	return out, err
}

// Dismiss sets a waiting rule aside without running it. An ask set aside
// reads to its asker as a no; a roll set aside tells its player so.
func (s *service) Dismiss(ctx context.Context, campaignID, id string, v Viewer) (*RunView, error) {
	r, err := s.heldRun(ctx, campaignID, id, v)
	if err != nil {
		return nil, err
	}
	if s.waitsOnRoll(r) {
		return s.setRollAside(ctx, r, v)
	}
	if r.Asked > 0 {
		return s.Answer(ctx, campaignID, id, v, AnswerInput{Answer: AnswerNo})
	}
	return s.finish(ctx, r, RunHeld, RunDismissed, []string{"Set aside."}, v)
}
