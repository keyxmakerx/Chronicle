package homebrew

// undo.go takes a run's steps back. An action that can be undone (ActionDef's
// RunUndoable) hands the run what it needs; the run keeps it, and Undo plays
// the steps back in reverse. A done or failed run with undo data is undoable,
// once.

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// UndoStep is what one step of a run left to take it back by, kept on the run.
// Data belongs to the step's owner. Line is the step's own sentence, kept so a
// player is shown only the sentences of the changes made to their hero, never
// the other lines of a run that also touched a Director's hidden tracker.
type UndoStep struct {
	Step   int             `json:"step"`
	Action string          `json:"action"`
	Line   string          `json:"line,omitempty"`
	Data   json.RawMessage `json:"data"`
}

// undoableStatus is whether a run in this status can hold something to take
// back: a failed run does when a step before the failing one changed something.
func undoableStatus(status string) bool { return status == RunDone || status == RunFailed }

// cardSourcePrefix is how the sheet step words a change that came from a card;
// only such a source is named to a player.
const cardSourcePrefix = "card: "

// changeWindow is how far back a hero's recent changes reach, and the
// runs listed are cut at changeLimit (one more is read to say so).
const (
	changeWindow = 12 * time.Hour
	changeLimit  = 12
)

// Mark is one number or condition a change moved, by the sheet's own field
// key, so the sheet can wear a mark on that field. By is what a number really
// moved (a clamped number moved less than was asked); Condition is the one put on.
type Mark struct {
	Field     string  `json:"field"`
	Label     string  `json:"label,omitempty"`
	By        float64 `json:"by,omitempty"`
	Condition string  `json:"condition,omitempty"`
}

// SheetChange is one undoable run of a hero's recent changes, as that hero's
// owner or a Director reads it. Source and the lines are the owner's own
// words; the rule and its recipe are not named to a player.
type SheetChange struct {
	ID     string    `json:"id"`
	Source string    `json:"source,omitempty"`
	By     string    `json:"by,omitempty"`
	Lines  []string  `json:"lines"`
	At     time.Time `json:"at"`
	// Marks are the fields it moved, for a mark on each number.
	Marks []Mark `json:"marks"`
	// CanUndo is whether the viewer may take this change back.
	CanUndo bool `json:"canUndo"`
}

// SheetChanges is a hero's recent changes. Truncated says more were made than
// are listed.
type SheetChanges struct {
	Changes   []SheetChange `json:"changes"`
	Truncated bool          `json:"truncated"`
}

// undoAct rebuilds the Act an undone step is given, from the run as it ran and
// the person undoing.
func (s *service) undoAct(r Run, st UndoStep, v Viewer) Act {
	act := Act{RecipeID: r.RecipeID, RecipeName: r.RecipeName, Event: r.Rule.When.Event, Payload: r.Payload, Scope: r.Scope, By: v}
	if st.Step >= 0 && st.Step < len(r.Rule.Then) {
		act.Args = r.Rule.Then[st.Step].Args
	}
	return act
}

// mayUndo says whether a person may take a run back: a Director always, and
// otherwise only the person whose move set it off, when the event is a
// player's own move (a card play, not a tracker rule dealt to them), the run
// is done and the owner of every step that can be undone says that person may.
func (s *service) mayUndo(ctx context.Context, r Run, v Viewer) bool {
	if v.Director {
		return true
	}
	if v.UserID == "" || v.UserID != r.CreatedBy {
		return false
	}
	if ev, ok := s.reg.event(r.Rule.When.Event); !ok || !ev.PlayerUndo {
		return false
	}
	// An undone run keeps no steps; its own player still hears "already undone"
	// rather than "nothing here".
	if r.UndoneAt != nil {
		return true
	}
	// A run that stopped part way is the Director's to judge.
	if r.Status != RunDone || len(r.Undo) == 0 {
		return false
	}
	for _, st := range r.Undo {
		a, ok := s.reg.action(st.Action)
		if !ok || a.MayUndo == nil {
			return false
		}
		ok, err := a.MayUndo(ctx, r.CampaignID, s.undoAct(r, st, v))
		if err != nil || !ok {
			return false
		}
	}
	return true
}

// Undo takes a finished run's steps back, once. The claim is a conditional update
// first, so two presses can't both change the sheet; the steps are then
// undone last to first, and a step that fails stops there and gives the claim
// back with what is left, so a second try does not repeat what was done.
// Someone who may not undo it is told there is nothing, as for any run they
// may not see.
func (s *service) Undo(ctx context.Context, campaignID, id string, v Viewer) (*UndoOutcome, error) {
	if s.runs == nil || !validToken(id) {
		return nil, errNotFound("change")
	}
	r, ok, err := s.runs.GetRun(ctx, campaignID, id)
	if err != nil {
		return nil, errInternal(err)
	}
	if !ok || !s.mayUndo(ctx, r, v) {
		return nil, errNotFound("change")
	}
	if r.UndoneAt != nil {
		return nil, errConflictMsg("this change was already undone")
	}
	if !undoableStatus(r.Status) || len(r.Undo) == 0 {
		return nil, errConflictMsg("this change can't be undone")
	}
	// The work after the claim must outlive a closed tab, or a half-undone
	// run would be left claimed.
	ctx = context.WithoutCancel(ctx)
	won, err := s.runs.ClaimUndo(ctx, campaignID, r.ID, v.UserID)
	if err != nil {
		return nil, errInternal(err)
	}
	if !won {
		return nil, errConflictMsg("this change was already undone")
	}
	left := append([]UndoStep(nil), r.Undo...)
	lines := append([]string{}, r.Lines...)
	var undone []string
	for len(left) > 0 {
		st := left[len(left)-1]
		line, err := s.undoStep(ctx, r, st, v)
		if err != nil {
			if rerr := s.runs.ReleaseUndo(ctx, campaignID, r.ID, left); rerr != nil {
				slog.Error("homebrew: an undo failed and its claim could not be released", slog.String("campaign_id", campaignID), slog.String("run", r.ID), slog.Any("error", rerr))
			}
			var ae *apperror.AppError
			if errors.As(err, &ae) && ae.Code < 500 {
				return nil, err
			}
			return nil, errInternal(err)
		}
		for _, l := range splitLine(line) {
			lines = append(lines, "Undone: "+l)
			undone = append(undone, l)
		}
		left = left[:len(left)-1]
	}
	// Every step is back, so the undo happened and the claim stands; only the
	// run's last line is lost. Answering an error would send a retry that can
	// only meet "already undone".
	if err := s.runs.FinishUndo(ctx, campaignID, r.ID, lines); err != nil {
		slog.Error("homebrew: an undo finished but its run could not be updated", slog.String("campaign_id", campaignID), slog.String("run", r.ID), slog.Any("error", err))
	}
	now := time.Now().UTC()
	r.Lines, r.Undo, r.UndoneAt, r.UndoneBy = lines, nil, &now, v.UserID
	if v.Director {
		view := s.view(r)
		return &UndoOutcome{Run: &view}, nil
	}
	if undone == nil {
		undone = []string{}
	}
	return &UndoOutcome{Reply: &UndoReply{ID: r.ID, Lines: undone, Undone: true}}, nil
}

// UndoReply is all a person who is not a Director is told of an undo: the run's
// id and the sentences that were taken back. The rule, its recipe and what set
// it off are the Director's.
type UndoReply struct {
	ID     string   `json:"id"`
	Lines  []string `json:"lines"`
	Undone bool     `json:"undone"`
}

// UndoOutcome is an undo's answer: the Director's run view, or a player's
// UndoReply. Exactly one is set.
type UndoOutcome struct {
	Run   *RunView
	Reply *UndoReply
}

// Body is what the handler sends.
func (o *UndoOutcome) Body() any {
	if o.Run != nil {
		return o.Run
	}
	return o.Reply
}

// undoStep asks one step's owner to take it back.
func (s *service) undoStep(ctx context.Context, r Run, st UndoStep, v Viewer) (string, error) {
	a, ok := s.reg.action(st.Action)
	if !ok || a.Undo == nil {
		return "", apperror.NewConflict("This server can no longer take that step back.")
	}
	return a.Undo(ctx, r.CampaignID, s.undoAct(r, st, v), st.Data)
}

// SheetChanges lists a hero's undoable changes from the last twelve hours,
// newest first, for a Director and the hero's player. Anyone else is told
// there is no such hero, as for a page they may not see.
func (s *service) SheetChanges(ctx context.Context, campaignID, heroID string, v Viewer) (*SheetChanges, error) {
	if s.runs == nil || !validToken(heroID) {
		return nil, errNotFound("hero")
	}
	if !v.Director {
		if v.UserID == "" || s.players == nil || s.players.PlayerOf(ctx, campaignID, heroID) != v.UserID {
			return nil, errNotFound("hero")
		}
	}
	// A run that stopped part way is shown to a Director only.
	runs, err := s.runs.ListUndoable(ctx, campaignID, heroID, time.Now().UTC().Add(-changeWindow), changeLimit+1, v.Director)
	if err != nil {
		return nil, errInternal(err)
	}
	out := &SheetChanges{Changes: []SheetChange{}}
	if len(runs) > changeLimit {
		runs, out.Truncated = runs[:changeLimit], true
	}
	for _, r := range runs {
		c := SheetChange{ID: r.ID, Lines: r.Lines, At: r.CreatedAt, CanUndo: s.mayUndo(ctx, r, v)}
		if !v.Director {
			c.Lines = stepLines(r)
		}
		if c.Lines == nil {
			c.Lines = []string{}
		}
		if r.DoneAt != nil {
			c.At = *r.DoneAt
		}
		c.Source = s.creditOf(r)
		if !v.Director && !strings.HasPrefix(c.Source, cardSourcePrefix) {
			c.Source = ""
		}
		c.Marks = s.marksOf(r)
		if r.CreatedBy != "" {
			c.By = s.nameOf(ctx, campaignID, r.CreatedBy)
		}
		out.Changes = append(out.Changes, c)
	}
	return out, nil
}

// splitLine is the sentences of a step's one line: an action that did several
// things on one call (a card's effects) puts each on its own line of the
// answer, separated by a newline. An empty line says nothing.
func splitLine(line string) []string {
	var out []string
	for _, l := range strings.Split(line, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// stepLines are the sentences of a run's undoable steps alone: what changed the
// hero's sheet, and nothing the run's other steps said.
func stepLines(r Run) []string {
	out := []string{}
	for _, st := range r.Undo {
		out = append(out, splitLine(st.Line)...)
	}
	return out
}

// creditOf words where a run's undoable steps came from, from the first
// step whose owner says.
func (s *service) creditOf(r Run) string {
	for _, st := range r.Undo {
		if a, ok := s.reg.action(st.Action); ok && a.Credit != nil {
			if c := a.Credit(st.Data); c != "" {
				return c
			}
		}
	}
	return ""
}

// marksOf collects the fields a run's undoable steps moved, in step order.
func (s *service) marksOf(r Run) []Mark {
	out := []Mark{}
	for _, st := range r.Undo {
		if a, ok := s.reg.action(st.Action); ok && a.Marks != nil {
			out = append(out, a.Marks(st.Data)...)
		}
	}
	return out
}
