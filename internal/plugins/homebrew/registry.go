package homebrew

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// CheckFunc validates one owner's JSON and returns it normalised. Its error
// is shown to the Director, so it says what to fix in plain words.
type CheckFunc func(ctx context.Context, campaignID string, raw json.RawMessage) (json.RawMessage, error)

// PartKind is a kind of part, registered by the plugin that owns its data.
type PartKind struct {
	Name  string // e.g. "tracker"; what a part's kind field holds
	Label string // what the Workshop's palette calls it
	// ForceSee, when set, is the only audience the kind allows (a creature
	// recipe is always the Director's).
	ForceSee string
	// Preview, when PreviewShape, says data is a trackers shape, so the
	// Workshop's live preview can show the part as a number it can change.
	Preview string
	// Widget, when set, names a widget the owner registered in the browser
	// that draws and edits the part's data, so the Workshop shows the
	// owner's own editor without knowing what it holds. See the
	// plugin's .ai.md, "Owner-drawn parts".
	Widget string
	Check  CheckFunc
	// Fields, when set, are the part's data as the inspector asks for it, so
	// a kind needs no editor of its own. Check still has the last word.
	Fields []Field
	// Sync, when set, keeps records the owner holds for this kind's parts
	// in step with the recipes that hold them.
	Sync *PartSync
	// Share, when set, is the owner's say over what leaves the campaign in a
	// shared recipe: it returns the data without any Director-only text and
	// without links to the campaign's own records (ids mean nothing in
	// another campaign), plus what to pick to restore each dropped link. It
	// holds no campaign, so it can't read one. waiting is what the sender
	// wrote as already waiting to be chosen; the owner keeps only the ones it
	// would itself have made (a link it names that the data really lacks), so
	// a marker is always the owner's word, never the sender's. A kind without
	// Share holds only names, is shared as it is, and may carry no markers.
	Share func(raw json.RawMessage, waiting []Unlinked) (json.RawMessage, []Unlinked, error)
}

// ShareArgsFunc is an event's or action's say over what leaves the campaign
// in a shared recipe: the args without Director-only text, or an error
// saying why the step can't be shared at all. Args hold names, never ids.
type ShareArgsFunc func(raw json.RawMessage) (json.RawMessage, error)

// PartSync keeps an owner's own records in step with a kind's parts: a
// tracker part is saved as a tracker kind. Each call gets every part of the
// kind in one recipe, none when the recipe is deleted, so a call is a whole
// picture and a repeat changes nothing.
type PartSync struct {
	// Check says, without writing, whether Apply would refuse these parts.
	// Its error is shown to the Director.
	Check func(ctx context.Context, campaignID, recipeID string, parts []Part) error
	// Apply makes the owner's records match. It runs after the recipe is
	// stored.
	Apply func(ctx context.Context, campaignID, recipeID string, parts []Part) error
}

// EventDef is something that can start a rule.
type EventDef struct {
	Name  string // e.g. "tracker.reached"
	Label string
	// PartKinds are the kinds of part that fire it; empty means it comes from
	// outside any part (a moon changing, a respite).
	PartKinds []string
	Fields    []Field // the args the Workshop asks for; nil when there are none
	// Carries names the values a firing's payload holds, so an "Only if…"
	// step can test one and a save refuses a test the event never carried.
	// An event that declares none carries nothing to test.
	Carries []Carried
	// Preview lets the live preview act the event out; nil makes it a
	// button the Director presses to say it happened.
	Preview *Preview
	Check   CheckFunc
	// Share, when set, strips the args for a shared recipe (ShareArgsFunc).
	Share ShareArgsFunc
	// Press, when set, is the label of a drawer button the Director uses to
	// say the event happened ("Log a respite"). Only an event from no part
	// can have one.
	Press string
	// Pressed, when set, is the owner's own record of a press, run before
	// any rule (Crafting gives every project a roll for a respite). An
	// error stops the press before anything else happens.
	Pressed func(ctx context.Context, campaignID string, by Viewer) error
	// PressArg, when set, names one of the event's text Fields: each distinct
	// value of it among the saved rules is a drawer button of its own,
	// labelled with that value ("Dose"), so the Director names a button by
	// writing a rule. A press fires the event with {"<PressArg>": value}.
	// It needs a Match, or every button would start every rule; only an
	// event from no part can have it, and not with Press or Pressed.
	PressArg string
	// Match, when set, says whether a firing meets a rule's stored args,
	// given what happened (the payload the owner fired it with). Nil
	// matches every firing.
	Match func(args, payload json.RawMessage) (bool, error)
	// Ask, when set, makes the event an owner's own ask: the owner puts it to
	// the Director through Service.AskFor instead of firing it, and every
	// saved rule on it waits behind that one ask, its steps running on Yes.
	Ask *EventAsk
	// Unfired marks an event nothing in Chronicle fires yet: a saved rule
	// keeps it, and it is not offered for a new one, which would never run.
	Unfired bool
	// PlayerUndo marks an event that is a player's own move (a card they
	// play): the player whose move set a run off may take it back, when each
	// step's owner allows it. Any other event's runs are the Director's to undo.
	PlayerUndo bool
}

// Carried is one value an event's payload holds: its key in the payload, a
// label for the Director, and whether it is a number (which a test may
// compare with "15 or more") rather than a name.
//
// An Id is a record the firing names for a step to act on (the project that
// was rolled): a step may need it, but it is no use to test, so "Only if…"
// does not offer it.
type Carried struct {
	Name   string `json:"name"`
	Label  string `json:"label,omitempty"`
	Number bool   `json:"number,omitempty"`
	Id     bool   `json:"id,omitempty"`
}

// HasCarried says whether a list of carried values names one, for a step
// whose Needs requires the firing to carry a record.
func HasCarried(carries []Carried, name string) bool {
	for _, c := range carries {
		if c.Name == name {
			return true
		}
	}
	return false
}

// Field is one arg of an event or action, or one value in a part's data, as
// the Workshop's inspector asks for it. The owner's Check still has the last
// word on its value.
type Field struct {
	Name  string `json:"name"`  // the arg's JSON key
	Label string `json:"label"` // what the inspector calls it
	Type  string `json:"type"`  // one of the Field types below
	// Optional fields start empty on a new When or Then, where a whole
	// number otherwise starts at 1 and a choice at its first option.
	Optional bool `json:"optional,omitempty"`
	// Hint is a line of help under the control.
	Hint string `json:"hint,omitempty"`
	// Options are a FieldChoice's values. A choice without any takes them
	// From the campaign.
	Options []Choice `json:"options,omitempty"`
	// From names the registered choices the value comes from: a FieldChoice
	// or FieldMany may only hold one of them, a FieldText offers them as the
	// Director types.
	From string `json:"from,omitempty"`
	// Of names the sibling field that narrows From: only the choices whose
	// Of is that field's value are offered (a deck's cards).
	Of string `json:"of,omitempty"`
	// Show, when set, draws the field only while a sibling holds one of some
	// values; hiding it clears it, since an owner refuses stray values.
	Show *ShowWhen `json:"show,omitempty"`
	// Fields are what a FieldRows row or a FieldGroup holds.
	Fields []Field `json:"fields,omitempty"`
	// Row names one row of a FieldRows, for its add and remove buttons.
	Row string `json:"row,omitempty"`
}

// ShowWhen is the test for a Field's Show: the sibling Field and the values
// it may hold.
type ShowWhen struct {
	Field string   `json:"field"`
	In    []string `json:"in"`
}

// Choice is one value a Field may take and the words for it.
type Choice struct {
	Value string `json:"value"`
	Label string `json:"label"`
	// Of is what the choice belongs to, for a Field that is narrowed by
	// another (a card's deck).
	Of string `json:"of,omitempty"`
}

// ChoicesFunc lists a campaign's choices for a Director.
type ChoicesFunc func(ctx context.Context, campaignID string) ([]Choice, error)

// FromCarried is the one From that is not a campaign's list: the values the
// rule's own When carries, which the editor knows.
const FromCarried = "carried"

// Field types the inspector can draw.
const (
	FieldWhole = "whole" // a whole number
	FieldText  = "text"  // one line of text
	// FieldList is a list of settings the inspector shows but does not edit;
	// the step's owner writes it, as a card's several effects.
	FieldList = "list"
	// FieldNumber is a number that may have a fraction.
	FieldNumber = "number"
	// FieldChoice is one of a set of values, a string.
	FieldChoice = "choice"
	// FieldMany is a list of values, each From the campaign.
	FieldMany = "many"
	// FieldValue is a text or a number, whichever is typed.
	FieldValue = "value"
	// FieldYes is a yes or no.
	FieldYes = "yes"
	// FieldLines is a list of short texts, written one a line.
	FieldLines = "lines"
	// FieldRows is a list of objects, each drawn through Fields.
	FieldRows = "rows"
	// FieldGroup is one object drawn through Fields.
	FieldGroup = "group"
)

// ActionDef is something a rule can do.
type ActionDef struct {
	Name  string // e.g. "step"
	Label string
	// PartKinds are the kinds of part it acts on; empty means it takes no part.
	PartKinds []string
	// ClientRun actions run in the Director's browser, through a handler a
	// system package registered there, only when the Director presses Run.
	// The server records and validates them but never runs them.
	ClientRun bool
	Fields    []Field
	// Preview lets the live preview act the action out; nil makes it a
	// line saying what would happen.
	Preview *Preview
	Check   CheckFunc
	// Share, when set, strips the args for a shared recipe (ShareArgsFunc).
	Share ShareArgsFunc
	// Run carries the action out on the server and says in one line what
	// changed. Without it, and always for a ClientRun action, a rule that
	// uses the action waits in the Homebrew drawer for the Director.
	Run func(ctx context.Context, campaignID string, a Act) (string, error)
	// RunUndoable is Run for an action that can be taken back: it also returns
	// what Undo needs, which the run keeps. Its line and Undo's may hold
	// several sentences separated by a newline; each is a line of its own. Set it instead of Run, never with
	// it, and always with Undo. The service treats the action as one with a
	// server Run everywhere else.
	RunUndoable func(ctx context.Context, campaignID string, a Act) (line string, undo json.RawMessage, err error)
	// Undo takes one earlier RunUndoable back from the state as it is now,
	// given the data that run returned, and says in one line what it did. Its
	// Act carries the run's scope and who is undoing, who may not be a
	// Director. Its error is shown as the owner's own sentence.
	Undo func(ctx context.Context, campaignID string, a Act, undo json.RawMessage) (line string, err error)
	// MayUndo says whether a member who is not a Director (Act.By) may take
	// their own run of this action back; nil means only a Director may. The
	// service has already checked they are the person whose move set it off.
	MayUndo func(ctx context.Context, campaignID string, a Act) (bool, error)
	// Credit words where an undoable step's change came from ("card: Pact"),
	// from the data it left, for the list of a hero's recent changes. Nil
	// leaves it unsaid.
	Credit func(undo json.RawMessage) string
	// Marks says, from the data a step left, which numbers and conditions
	// it moved, so a sheet can wear a mark on each. Nil marks nothing.
	Marks func(undo json.RawMessage) []Mark
	// Waits marks an action that is the Director's call even though the
	// server can run it: a rule that uses it is held in the drawer however
	// it is timed, and Run does it when the Director presses Run. It is for
	// anything bigger than a number moving, which runs at once.
	Waits bool
	// Asks marks the step that puts the rule to the Director: a run stops
	// there until a Director answers, having done the steps before it, and
	// runs the steps after it only on Yes. It has no Run of its own.
	Asks bool
	// Says, when set, is the line the Workshop's preview writes for the
	// action instead of its label: each {field} is that arg's value and
	// {part} the label of the part it acts on, so the preview reads like the
	// table without knowing the owner.
	Says string
	// Rolls marks a step a player rolls for on their own screen: a run stops
	// there, waiting on that player rather than a Director, and goes on only
	// if the server's roll meets the step's target.
	Rolls *PlayerRoll
	// Gate marks a step that tests what the firing carried instead of doing
	// anything: when it fails, the rest of the rule is skipped and the run
	// ends quietly. It says whether the payload passes and, when it does
	// not, the line to record. It takes no part and can't run, wait, ask,
	// roll or preview, and it needs Needs.
	Gate func(args, payload json.RawMessage) (pass bool, said string, err error)
	// Needs, for a Gate, checks the step's args against the values the
	// rule's When carries, at save time and again on a "Yes, and…" change.
	Needs func(args json.RawMessage, carries []Carried) error
	// Inner, when set, says the step's args hold lists of further steps (a
	// test's steps per result). The service checks, shares and runs them
	// through this same registry, so every action works inside one.
	Inner *Inner
	// Gives names the values the step adds to what the rest of its rule
	// carries once it has stopped and been answered (a test's outcome), so
	// an "Only if…" after it, or inside its lists, may test them.
	Gives []Carried
	// Kit, when set, tells the Workshop's inspector what this campaign's
	// game system offers the step (characteristics, difficulties, results).
	Kit func(ctx context.Context, campaignID string) (any, error)
}

// PlayerRoll is how a "rolls first" step's owner makes its roll. Both run as
// the player who rolls (Act.By), so the owner can use that player's hero.
type PlayerRoll struct {
	// Offer says what the player would roll now, worked out for them, so
	// their button can name it; an error is shown instead of the button.
	Offer func(ctx context.Context, campaignID string, a Act) (RollOffer, error)
	// Roll makes the roll on the server, through the owner's own record of
	// rolls, and says what it came to. The homebrew service judges it
	// against the target; nothing a client sends is a result.
	Roll func(ctx context.Context, campaignID string, a Act) (Rolled, error)
	// Judge, when set, replaces the target: the owner reads the roll against
	// its own rules and says which steps run (a test's result). The roll is
	// still made by Roll on the server, never by the client.
	Judge func(ctx context.Context, campaignID string, a Act, got Rolled) (Verdict, error)
	// Admit, when set, is asked before a run stops for the roll: a non-empty
	// answer says why this player may not roll it now, in words they read.
	Admit func(ctx context.Context, campaignID string, a Act) (string, error)
}

// RollOffer is a roll as a player is offered it: "Might", "2d10+2", 12.
type RollOffer struct {
	Label   string `json:"label,omitempty"`
	Formula string `json:"formula"`
	Target  int    `json:"target"`
	// Test marks a roll that is judged as a test, with no single target.
	Test bool `json:"test,omitempty"`
}

// Rolled is a roll the owner made, with the target it was made against.
type Rolled struct {
	RollOffer
	Total  int    `json:"total"`
	RollID string `json:"rollId,omitempty"`
	// Natural is the dice alone, before any modifier; a Judge that reads it
	// (a critical total) gets it here.
	Natural int `json:"natural,omitempty"`
}

// Act is one action a rule is carrying out.
type Act struct {
	RecipeID string
	// Part is the part the action is on; nil when it takes none.
	Part *Part
	Args json.RawMessage
	// Scope is the page the event happened on; "" when it came from no page
	// (a respite), which an owner may read as "everywhere it applies".
	Scope string
	// By is who set the rule off, with a Director's standing even when a
	// player made the move; for an Offer, Roll or Admit it is the player.
	By Viewer
	// Note names the rule, for the line the owner writes in its own log.
	Note string
	// RecipeName, Event and Payload say which recipe, which event and what
	// happened (the JSON its owner fired it with: the project rolled, the
	// card drawn), so an action can act on it and an owner can word its
	// change after its cause. Payload is nil for a press or an ask that
	// carried nothing.
	RecipeName string
	Event      string
	Payload    json.RawMessage
	// Path is the step's place in the recipe (Do.Path), for a step that
	// has to tell itself apart from an identical one elsewhere.
	Path string
}

// Preview says how the Workshop's live preview acts out an event or action
// on a part's number, so a recipe can be tried without the server and
// without the preview knowing any owner by name.
type Preview struct {
	Op string `json:"op"`
	// Arg is the whole-number field holding the amount; empty means 1 for
	// PreviewAdd. PreviewReach and PreviewSet need one.
	Arg string `json:"arg,omitempty"`
	// Every, for PreviewReach only, is an optional whole-number field that
	// repeats the value: reach 3, again every 3, fires at 3, 6, 9 and on.
	Every string `json:"every,omitempty"`
}

// Preview ops. An event can only reach; an action can only add or set.
const (
	PreviewShape = "shape" // a part kind whose data is a trackers shape
	PreviewReach = "reach" // the part's number moves onto or past Arg
	PreviewAdd   = "add"   // add Arg (or 1) to the part's number
	PreviewSet   = "set"   // set the part's number to Arg
)

// checkPreview keeps a preview the Workshop can act out: an op that fits,
// over a part with a number, reading a whole-number field the def declares.
func checkPreview(what, name string, p *Preview, fields []Field, partKinds []string, ops ...string) error {
	if p == nil {
		return nil
	}
	ok := false
	for _, o := range ops {
		ok = ok || p.Op == o
	}
	if !ok {
		return fmt.Errorf("homebrew: %s %q has a preview op %q it can't use", what, name, p.Op)
	}
	if len(partKinds) == 0 {
		return fmt.Errorf("homebrew: %s %q previews a number but takes no part", what, name)
	}
	if p.Every != "" && (p.Op != PreviewReach || !hasWhole(fields, p.Every)) {
		return fmt.Errorf("homebrew: %s %q preview repeats by %q, which only a reach on a whole-number field can", what, name, p.Every)
	}
	if p.Arg == "" {
		if p.Op != PreviewAdd {
			return fmt.Errorf("homebrew: %s %q preview %q needs an arg", what, name, p.Op)
		}
		return nil
	}
	if hasWhole(fields, p.Arg) {
		return nil
	}
	return fmt.Errorf("homebrew: %s %q preview reads %q, which is not one of its whole-number fields", what, name, p.Arg)
}

func hasWhole(fields []Field, name string) bool {
	for _, f := range fields {
		if f.Name == name && f.Type == FieldWhole {
			return true
		}
	}
	return false
}

// Registry holds what other plugins have plugged into the Workshop. It is
// filled once while the app starts and read for every request after.
type Registry struct {
	mu      sync.RWMutex
	parts   map[string]PartKind
	events  map[string]EventDef
	actions map[string]ActionDef
	choices map[string]ChoicesFunc
	// system names a campaign's game system, for the Store's "needs".
	system func(ctx context.Context, campaignID string) string
}

type waitingKey struct{}

// WithWaiting marks, on ctx, the links a part is still waiting to have chosen,
// by their pick. Only a recipe added from the Store has any.
func WithWaiting(ctx context.Context, picks []Unlinked) context.Context {
	set := map[string]bool{}
	for _, u := range picks {
		set[u.Pick] = true
	}
	return context.WithValue(ctx, waitingKey{}, set)
}

// Waiting says whether the part being checked is waiting to have the link
// with this pick chosen. An owner's Check honours it for exactly that field,
// leaving the field empty and checking every other one as usual.
func Waiting(ctx context.Context, pick string) bool {
	set, _ := ctx.Value(waitingKey{}).(map[string]bool)
	return set[pick]
}

// SetSystem tells the registry how to read a campaign's game system; without
// it a shared recipe records no system.
func (r *Registry) SetSystem(fn func(ctx context.Context, campaignID string) string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.system = fn
}

func (r *Registry) systemOf(ctx context.Context, campaignID string) string {
	r.mu.RLock()
	fn := r.system
	r.mu.RUnlock()
	if fn == nil {
		return ""
	}
	return fn(ctx, campaignID)
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{parts: map[string]PartKind{}, events: map[string]EventDef{}, actions: map[string]ActionDef{}, choices: map[string]ChoicesFunc{}}
}

// A name is lower case words joined by - or ., so it is safe in a URL, a log
// and a data attribute, and two owners can't register look-alikes.
var nameRe = regexp.MustCompile(`^[a-z][a-z0-9]*([.-][a-z0-9]+)*$`)

func checkName(what, name string, check CheckFunc) error {
	if len(name) > 40 || !nameRe.MatchString(name) {
		return fmt.Errorf("homebrew: %s name %q is not a lower-case dotted or dashed word", what, name)
	}
	if check == nil {
		return fmt.Errorf("homebrew: %s %q has no Check", what, name)
	}
	return nil
}

var fieldNameRe = regexp.MustCompile(`^[a-z][a-zA-Z0-9]{0,39}$`)

// maxFieldDepth keeps nested fields readable in the inspector's one column.
const maxFieldDepth = 4

// checkFields keeps an owner's arg list drawable: camelCase keys, each once,
// with a label and a type the inspector knows.
func checkFields(what, name string, fields []Field) error {
	return checkFieldsAt(what, name, fields, 1)
}

func checkFieldsAt(what, name string, fields []Field, depth int) error {
	bad := func(f Field, why string) error {
		return fmt.Errorf("homebrew: %s %q field %q %s", what, name, f.Name, why)
	}
	if depth > maxFieldDepth {
		return fmt.Errorf("homebrew: %s %q nests its fields too deep", what, name)
	}
	seen := map[string]bool{}
	for _, f := range fields {
		if !fieldNameRe.MatchString(f.Name) || seen[f.Name] {
			return fmt.Errorf("homebrew: %s %q has a bad or repeated field %q", what, name, f.Name)
		}
		seen[f.Name] = true
	}
	for _, f := range fields {
		if strings.TrimSpace(f.Label) == "" {
			return bad(f, "needs a label and a known type")
		}
		nested := false
		switch f.Type {
		case FieldWhole, FieldText, FieldList, FieldNumber, FieldYes, FieldLines, FieldValue:
		case FieldChoice:
			if (len(f.Options) == 0) == (f.From == "") {
				return bad(f, "is a choice, which has either Options or From")
			}
		case FieldMany:
			if f.From == "" {
				return bad(f, "is a list of choices with no From")
			}
		case FieldRows, FieldGroup:
			nested = true
		default:
			return bad(f, "needs a label and a known type")
		}
		if nested != (len(f.Fields) > 0) {
			return bad(f, "must have Fields when, and only when, it is rows or a group")
		}
		if (f.Of != "" && (!seen[f.Of] || f.From == "")) || (f.Show != nil && (!seen[f.Show.Field] || len(f.Show.In) == 0)) {
			return bad(f, "depends on a field that isn't beside it")
		}
		if nested {
			if err := checkFieldsAt(what, name, f.Fields, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

// RegisterChoices adds a named list of a campaign's own things (its decks, its
// creatures) that a Field may offer through From.
func (r *Registry) RegisterChoices(name string, list ChoicesFunc) error {
	if len(name) > 40 || !nameRe.MatchString(name) || list == nil {
		return fmt.Errorf("homebrew: choices %q need a lower-case dashed name and a list", name)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, dup := r.choices[name]; dup {
		return fmt.Errorf("homebrew: choices %q are already registered", name)
	}
	r.choices[name] = list
	return nil
}

func (r *Registry) choice(name string) (ChoicesFunc, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	f, ok := r.choices[name]
	return f, ok
}

// RegisterPart adds a kind of part. A second registration of a name is an
// error: two owners for one kind would make validation ambiguous.
func (r *Registry) RegisterPart(k PartKind) error {
	if err := checkName("part kind", k.Name, k.Check); err != nil {
		return err
	}
	if k.ForceSee != "" && !validSee(k.ForceSee) {
		return fmt.Errorf("homebrew: part kind %q forces an unknown audience %q", k.Name, k.ForceSee)
	}
	if k.Sync != nil && (k.Sync.Check == nil || k.Sync.Apply == nil) {
		return fmt.Errorf("homebrew: part kind %q has a Sync without Check and Apply", k.Name)
	}
	if err := checkFields("part kind", k.Name, k.Fields); err != nil {
		return err
	}
	if k.Preview != "" && k.Preview != PreviewShape {
		return fmt.Errorf("homebrew: part kind %q has an unknown preview %q", k.Name, k.Preview)
	}
	if k.Widget != "" && !nameRe.MatchString(k.Widget) {
		return fmt.Errorf("homebrew: part kind %q names a widget %q that isn't a plain name", k.Name, k.Widget)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, dup := r.parts[k.Name]; dup {
		return fmt.Errorf("homebrew: part kind %q is already registered", k.Name)
	}
	r.parts[k.Name] = k
	return nil
}

// RegisterEvent adds an event.
func (r *Registry) RegisterEvent(e EventDef) error {
	if err := checkName("event", e.Name, e.Check); err != nil {
		return err
	}
	if err := checkFields("event", e.Name, e.Fields); err != nil {
		return err
	}
	if err := checkCarries(e); err != nil {
		return err
	}
	if err := checkPreview("event", e.Name, e.Preview, e.Fields, e.PartKinds, PreviewReach); err != nil {
		return err
	}
	if e.Press != "" && len(e.PartKinds) > 0 {
		return fmt.Errorf("homebrew: event %q comes from a part, so it can't be a drawer button", e.Name)
	}
	if err := checkPressArg(e); err != nil {
		return err
	}
	if err := checkEventAsk(e); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, dup := r.events[e.Name]; dup {
		return fmt.Errorf("homebrew: event %q is already registered", e.Name)
	}
	r.events[e.Name] = e
	return nil
}

// checkCarries keeps an event's carried values nameable and each once.
func checkCarries(e EventDef) error {
	seen := map[string]bool{}
	for _, c := range e.Carries {
		if !fieldNameRe.MatchString(c.Name) || seen[c.Name] {
			return fmt.Errorf("homebrew: event %q carries a bad or repeated value %q", e.Name, c.Name)
		}
		seen[c.Name] = true
	}
	return nil
}

// checkPressArg keeps a named-button event sound: its buttons come from a
// text field, its Match tells one button from another, and nothing else
// claims the drawer for it.
func checkPressArg(e EventDef) error {
	if e.PressArg == "" {
		return nil
	}
	switch {
	case len(e.PartKinds) > 0:
		return fmt.Errorf("homebrew: event %q comes from a part, so it can't be a drawer button", e.Name)
	case e.Press != "" || e.Pressed != nil:
		return fmt.Errorf("homebrew: event %q names its buttons, so it can't also have Press or Pressed", e.Name)
	case e.Match == nil:
		return fmt.Errorf("homebrew: event %q names its buttons but has no Match, so every button would start every rule", e.Name)
	}
	for _, f := range e.Fields {
		if f.Name == e.PressArg && f.Type == FieldText {
			return nil
		}
	}
	return fmt.Errorf("homebrew: event %q names its buttons by %q, which is not one of its text fields", e.Name, e.PressArg)
}

// RegisterAction adds an action.
func (r *Registry) RegisterAction(a ActionDef) error {
	if err := checkName("action", a.Name, a.Check); err != nil {
		return err
	}
	if err := checkFields("action", a.Name, a.Fields); err != nil {
		return err
	}
	if a.ClientRun && a.Preview != nil {
		return fmt.Errorf("homebrew: action %q runs in the browser, so it can't preview", a.Name)
	}
	if a.ClientRun && a.Waits {
		return fmt.Errorf("homebrew: action %q runs in the browser, which already waits for the Director, so it can't also be marked Waits", a.Name)
	}
	if a.ClientRun && a.Run != nil {
		return fmt.Errorf("homebrew: action %q runs in the browser, so it can't run on the server", a.Name)
	}
	if err := checkUndo(&a); err != nil {
		return err
	}
	if a.Asks && (a.ClientRun || a.Run != nil || a.Waits || a.Preview != nil || len(a.PartKinds) > 0) {
		return fmt.Errorf("homebrew: action %q asks the Director, so it takes no part and can't run, wait or preview", a.Name)
	}
	if a.Gate != nil && (a.Needs == nil || a.Asks || a.Rolls != nil || a.ClientRun || a.Run != nil || a.Waits || a.Preview != nil || len(a.PartKinds) > 0) {
		return fmt.Errorf("homebrew: action %q is a test, so it needs Needs and takes no part and can't ask, roll, run, wait or preview", a.Name)
	}
	if a.Inner != nil && (a.Inner.Read == nil || a.Inner.Write == nil) {
		return fmt.Errorf("homebrew: action %q has inner steps without both Read and Write", a.Name)
	}
	if a.Rolls != nil && (a.Rolls.Offer == nil || a.Rolls.Roll == nil) {
		return fmt.Errorf("homebrew: action %q has a player roll without both Offer and Roll", a.Name)
	}
	if a.Rolls != nil && (a.Asks || a.ClientRun || a.Run != nil || a.Waits || a.Preview != nil || len(a.PartKinds) > 0) {
		return fmt.Errorf("homebrew: action %q waits on a player's roll, so it takes no part and can't ask, run, wait or preview", a.Name)
	}
	if err := checkPreview("action", a.Name, a.Preview, a.Fields, a.PartKinds, PreviewAdd, PreviewSet); err != nil {
		return err
	}
	if err := checkSays(a); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, dup := r.actions[a.Name]; dup {
		return fmt.Errorf("homebrew: action %q is already registered", a.Name)
	}
	r.actions[a.Name] = a
	return nil
}

// checkUndo keeps an undoable action whole: it runs on the server, has both
// halves, and the helpers that need an undo have one. Past this, RunUndoable
// is also presented as Run, so every check for "the server can run it" holds.
func checkUndo(a *ActionDef) error {
	if a.RunUndoable == nil {
		if a.Undo != nil || a.MayUndo != nil || a.Credit != nil || a.Marks != nil {
			return fmt.Errorf("homebrew: action %q has an undo but no RunUndoable", a.Name)
		}
		return nil
	}
	switch {
	case a.Run != nil:
		return fmt.Errorf("homebrew: action %q sets both Run and RunUndoable", a.Name)
	case a.Undo == nil:
		return fmt.Errorf("homebrew: action %q can run but has no Undo", a.Name)
	case a.ClientRun || a.Asks || a.Rolls != nil:
		return fmt.Errorf("homebrew: action %q is undoable, so it runs on the server and can't be run in the browser, ask or roll", a.Name)
	}
	run := a.RunUndoable
	a.Run = func(ctx context.Context, campaignID string, act Act) (string, error) {
		line, _, err := run(ctx, campaignID, act)
		return line, err
	}
	return nil
}

var saysSlotRe = regexp.MustCompile(`\{([^{}]*)\}`)

// checkSays keeps a preview line fillable: every {slot} names one of the
// action's fields, or {part} on an action that takes a part.
func checkSays(a ActionDef) error {
	for _, m := range saysSlotRe.FindAllStringSubmatch(a.Says, -1) {
		slot := m[1]
		if slot == "part" && len(a.PartKinds) > 0 {
			continue
		}
		found := false
		for _, f := range a.Fields {
			found = found || f.Name == slot
		}
		if !found {
			return fmt.Errorf("homebrew: action %q says {%s}, which is not one of its fields or its part", a.Name, slot)
		}
	}
	return nil
}

func (r *Registry) part(name string) (PartKind, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	k, ok := r.parts[name]
	return k, ok
}

// synced lists the part kinds that keep records of their own, by name, so
// they are always visited in the same order.
func (r *Registry) synced() []PartKind {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := []PartKind{}
	for _, k := range r.parts {
		if k.Sync != nil {
			out = append(out, k)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (r *Registry) event(name string) (EventDef, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	e, ok := r.events[name]
	return e, ok
}

// presses lists the events the drawer offers as buttons, by name.
func (r *Registry) presses() []EventDef {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := []EventDef{}
	for _, e := range r.events {
		if e.Press != "" {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// named lists the events whose buttons the saved rules name, by name.
func (r *Registry) named() []EventDef {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := []EventDef{}
	for _, e := range r.events {
		if e.PressArg != "" {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (r *Registry) action(name string) (ActionDef, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	a, ok := r.actions[name]
	return a, ok
}

// Catalog is what the Workshop's palette and When/Then lists offer.
type Catalog struct {
	Parts   []CatalogEntry `json:"parts"`
	Events  []CatalogEntry `json:"events"`
	Actions []CatalogEntry `json:"actions"`
}

// CatalogEntry is one registered name, as the Workshop shows it.
type CatalogEntry struct {
	Name      string   `json:"name"`
	Label     string   `json:"label"`
	ForceSee  string   `json:"forceSee,omitempty"`
	Widget    string   `json:"widget,omitempty"`
	PartKinds []string `json:"partKinds,omitempty"`
	ClientRun bool     `json:"clientRun,omitempty"`
	// Waits is an action's Waits, so the editor can say a rule that ends in it
	// is held for the Director however it is timed.
	Waits bool `json:"waits,omitempty"`
	// Asks is an action's Asks, so the editor can say the rule stops there
	// for the Director's answer.
	Asks bool `json:"asks,omitempty"`
	// Rolls is set on an action a player rolls for, so the editor can say
	// the rule stops there for the player's roll.
	Rolls bool `json:"rolls,omitempty"`
	// Inner says the step holds lists of further steps; Gives is what it
	// adds to what the steps after it, and inside it, carry; Kit says the
	// editor may ask for the step's per-campaign options.
	Inner  bool      `json:"inner,omitempty"`
	Gives  []Carried `json:"gives,omitempty"`
	Kit    bool      `json:"kit,omitempty"`
	Fields []Field   `json:"fields,omitempty"`
	// PressArg is an event's PressArg, so the Workshop can name the drawer
	// button a When stands for.
	PressArg string `json:"pressArg,omitempty"`
	// Says is an action's Says, the preview's line for it.
	Says string `json:"says,omitempty"`
	// Carries is an event's carried values, which an "Only if…" step may test.
	Carries []Carried `json:"carries,omitempty"`
	// After lists the events a step can follow, when what it needs isn't
	// carried by every one; the editor doesn't offer it under another.
	After []string `json:"after,omitempty"`
	// Gate is set on a step that tests rather than does ("Only if…").
	Gate bool `json:"gate,omitempty"`
	// Unfired is an event's Unfired.
	Unfired bool `json:"unfired,omitempty"`
	// Preview is a part kind's PreviewShape, or an event's or action's op.
	Preview any `json:"preview,omitempty"`
}

// Catalog lists everything registered, sorted by name so the palette is
// stable between restarts.
func (r *Registry) Catalog() Catalog {
	r.mu.RLock()
	defer r.mu.RUnlock()
	c := Catalog{Parts: []CatalogEntry{}, Events: []CatalogEntry{}, Actions: []CatalogEntry{}}
	for _, k := range r.parts {
		e := CatalogEntry{Name: k.Name, Label: k.Label, ForceSee: k.ForceSee, Widget: k.Widget, Fields: k.Fields}
		if k.Preview != "" {
			e.Preview = k.Preview
		}
		c.Parts = append(c.Parts, e)
	}
	for _, e := range r.events {
		ce := CatalogEntry{Name: e.Name, Label: e.Label, PartKinds: e.PartKinds, Fields: e.Fields, PressArg: e.PressArg, Carries: e.Carries, Unfired: e.Unfired}
		if e.Preview != nil {
			ce.Preview = e.Preview
		}
		c.Events = append(c.Events, ce)
	}
	for _, a := range r.actions {
		ce := CatalogEntry{Name: a.Name, Label: a.Label, PartKinds: a.PartKinds, ClientRun: a.ClientRun, Waits: a.Waits, Asks: a.Asks, Rolls: a.Rolls != nil, Inner: a.Inner != nil, Gives: a.Gives, Kit: a.Kit != nil, Fields: a.Fields, Says: a.Says, Gate: a.Gate != nil}
		if a.Preview != nil {
			ce.Preview = a.Preview
		}
		// A test's need depends on what it tests, which the editor reads
		// from what an event carries.
		if a.Needs != nil && a.Gate == nil {
			ce.After = []string{}
			for _, e := range r.events {
				if a.Needs(json.RawMessage("{}"), e.Carries) == nil {
					ce.After = append(ce.After, e.Name)
				}
			}
			sort.Strings(ce.After)
		}
		c.Actions = append(c.Actions, ce)
	}
	for _, l := range [][]CatalogEntry{c.Parts, c.Events, c.Actions} {
		sort.Slice(l, func(i, j int) bool { return l[i].Name < l[j].Name })
	}
	return c
}
