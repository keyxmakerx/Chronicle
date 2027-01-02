package homebrew

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"

	"github.com/google/uuid"
)

// Service is the Workshop's recipe store and rule engine. Its methods are for
// Directors except the ones that say otherwise (a person's own asks, a roll
// that waits on them, undoing their own move): players meet a recipe only
// through the widgets it places, which keep their own audience rules.
type Service interface {
	Catalog(v Viewer) (Catalog, error)
	// Choices lists the campaign's values for a Field's From; Directors only.
	Choices(ctx context.Context, campaignID, name string, v Viewer) ([]Choice, error)
	List(ctx context.Context, campaignID string, v Viewer) ([]RecipeSummary, error)
	Get(ctx context.Context, campaignID, id string, v Viewer) (*Recipe, error)
	Create(ctx context.Context, campaignID string, v Viewer, in RecipeInput) (*Recipe, error)
	Update(ctx context.Context, campaignID, id string, v Viewer, in RecipeInput) (*Recipe, error)
	// SwitchOff stops a saved recipe's rules and leaves everything else as it
	// is. Saving it again switches it on, so its checks run first.
	SwitchOff(ctx context.Context, campaignID, id string, v Viewer, version int) (*Recipe, error)
	Delete(ctx context.Context, campaignID, id string, v Viewer) error
	// Check says, without writing, whether Create (id "") or Update (the
	// recipe's id) would take in: the same checks, and every owner's word
	// on its parts. The AI review shows its answer before the owner approves.
	Check(ctx context.Context, campaignID, id string, v Viewer, in RecipeInput) error
	// Placements lists where the Customizer has placed a recipe.
	Placements(ctx context.Context, campaignID, id string, v Viewer) ([]Placement, error)
	// PartsOfKind lists saved recipes' parts of the given kinds whose data
	// holds dataHas (any data when ""), so an owner can find the parts that
	// point at one of its records without reading every recipe.
	PartsOfKind(ctx context.Context, campaignID string, v Viewer, dataHas string, kinds ...string) ([]RecipePart, error)
	// Package writes a recipe as the Store's package: its parts and rules
	// without Director-only text or links to this campaign's records, and
	// what it needs. StripPackage, ValidatePackage, PackageLacks and
	// AddPackaged are the other sides of it (package.go).
	Package(ctx context.Context, campaignID, recipeID string, v Viewer) (json.RawMessage, error)
	StripPackage(raw json.RawMessage) (json.RawMessage, error)
	ValidatePackage(raw json.RawMessage) (json.RawMessage, error)
	PackageLacks(ctx context.Context, campaignID string, raw json.RawMessage) ([]string, error)
	AddPackaged(ctx context.Context, campaignID string, v Viewer, raw json.RawMessage) (AddedRecipe, error)
	// SetAside keeps rules an owner found no longer check out (a field the
	// sheet dropped) in a recipe that is switched off and carries marker, so
	// the owner can keep saving its own rules and the Director finds these in
	// the Workshop, named name. The rules are stored as they are: they were
	// valid when saved and a Director's next save of that recipe checks them
	// again. A rule already kept there is not added twice.
	SetAside(ctx context.Context, campaignID string, v Viewer, marker, name string, rules []Rule) (*Recipe, error)
	// ShareBudget gives ctx one budget of rule runs, so several firings an
	// owner makes for one change stop together after the same 50 runs.
	ShareBudget(ctx context.Context) context.Context

	// Fire starts the saved rules an event meets (run.go). The rules are the
	// Director's own, so an owner calls it with a Director's standing and the
	// id of whoever made the move, a player included.
	Fire(ctx context.Context, campaignID string, v Viewer, f Fired) error
	// Drawer is what the Homebrew drawer shows about rules.
	Drawer(ctx context.Context, campaignID string, v Viewer) (*Drawer, error)
	// Press fires an event the drawer offers as a button; button is a named
	// button's name, "" for a registered press.
	Press(ctx context.Context, campaignID, event, button string, v Viewer) (*Drawer, error)
	// RunHeld runs a waiting rule now; Dismiss sets it aside.
	RunHeld(ctx context.Context, campaignID, id string, v Viewer) (*RunView, error)
	// EncounterEnded lets go of the rules that waited for an encounter to
	// end. fight names the one that ended, so a second report of it changes
	// nothing. v is a Director's standing, as in Fire.
	EncounterEnded(ctx context.Context, campaignID string, fight Occasion, v Viewer) error
	Dismiss(ctx context.Context, campaignID, id string, v Viewer) (*RunView, error)

	// Asks lists the runs waiting at an "Ask the Director" step (ask.go);
	// Answer answers one. Both are the Director's.
	Asks(ctx context.Context, campaignID string, v Viewer) ([]RunView, error)
	// CountAsks counts the asks waiting for a Director's answer, leaving out
	// rolls waiting on a player, without building the list.
	CountAsks(ctx context.Context, campaignID string, v Viewer) (int, error)
	Answer(ctx context.Context, campaignID, id string, v Viewer, in AnswerInput) (*RunView, error)
	// MyAsks lists the viewer's own asks and TakeBack withdraws one; these
	// are for whoever set the ask off, player or Director.
	MyAsks(ctx context.Context, campaignID string, v Viewer) ([]AskView, error)
	TakeBack(ctx context.Context, campaignID, id string, v Viewer) (*AskView, error)

	// AskFor puts an owner's own ask to the Directors (owner_ask.go), with
	// the steps of every saved rule on its event waiting behind it; it
	// returns the waiting run's id, "" when runs aren't kept. AnswerFor
	// answers the one waiting under the owner's key; found is false when
	// none does.
	AskFor(ctx context.Context, campaignID string, v Viewer, a OwnerAsk) (string, error)
	AnswerFor(ctx context.Context, campaignID, event, key string, v Viewer, in AnswerInput) (out *RunView, found bool, err error)
	// CloseFor ends the owner's ask waiting under key without an answer,
	// when what it asked about is gone; line says why, for the drawer.
	CloseFor(ctx context.Context, campaignID, event, key string, v Viewer, line string) (found bool, err error)
	// Roll makes the roll a "rolls first" step waits on (roll.go), only as
	// the player it waits on; the server rolls and judges it.
	Roll(ctx context.Context, campaignID, id string, v Viewer) (*AskView, error)
	// AllowRetry lets the hero of a finished test whose rule waits on the
	// Director try it again (test_step.go).
	AllowRetry(ctx context.Context, campaignID, id string, v Viewer) (*RunView, error)
	// EndStuckRuns ends every campaign's runs a restart left running.
	EndStuckRuns(ctx context.Context) error
	// ActionKit is what the campaign's game system offers a step's inspector
	// (a test's characteristics and difficulties); Directors only.
	ActionKit(ctx context.Context, campaignID, name string, v Viewer) (any, error)

	// Undo takes a done or failed run's steps back, once (undo.go): for a
	// Director, or, on a done run, the person whose move set it off when every
	// step's owner allows it.
	// SheetChanges lists a hero's undoable changes from the last twelve
	// hours, for a Director and the hero's player.
	Undo(ctx context.Context, campaignID, id string, v Viewer) (*UndoOutcome, error)
	SheetChanges(ctx context.Context, campaignID, heroID string, v Viewer) (*SheetChanges, error)
}

type service struct {
	repo   Repository
	reg    *Registry
	places PlacementFinder
	runs   RunStore
	newID  func() string
	// people, bell and live tell people about asks; each may be nil, and
	// the ask then still waits and is answered, just without that word.
	people AskPeople
	bell   Bell
	live   Live
	// players finds the player of a run's page, for a roll; nil means the
	// roll waits on whoever set the rule off.
	players Players
	// tries keeps a test's retry state per hero; nil means a test can always
	// be tried again and no "Allow another try" is offered.
	tries TryStore
	// pages names the page a run happened on; nil leaves it out.
	pages PageNames
}

// NewService builds the service over a repository and the registry the app
// filled at start. places may be nil when nothing can place a recipe; a
// recipe is then on no page. runs may be nil, and rules then never run.
func NewService(repo Repository, reg *Registry, places PlacementFinder, runs RunStore, opts ...Option) Service {
	s := &service{repo: repo, reg: reg, places: places, runs: runs, newID: newID}
	for _, o := range opts {
		o(s)
	}
	return s
}

// newID is a time-ordered id, so two runs made in the same second still sort
// in the order they were made.
func newID() string {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.NewString()
	}
	return id.String()
}

// PageNames names a campaign's pages for the Director's drawer.
type PageNames interface {
	PageName(ctx context.Context, campaignID, pageID string) (string, bool)
}

// WithPages sets who names the page a run happened on; without it the drawer
// leaves the name out.
func WithPages(p PageNames) Option { return func(s *service) { s.pages = p } }

func requireDirector(v Viewer) error {
	if !v.Director {
		return errForbidden("only a Director can use the Homebrew Workshop")
	}
	return nil
}

// maxChoices bounds one list, so a campaign of thousands of pages can't make
// the inspector unusable; a value past it can still be typed.
const maxChoices = 1000

func (s *service) Choices(ctx context.Context, campaignID, name string, v Viewer) ([]Choice, error) {
	if err := requireDirector(v); err != nil {
		return nil, err
	}
	list, ok := s.reg.choice(name)
	if !ok {
		return nil, errNotFound("list")
	}
	out, err := list(ctx, campaignID)
	if err != nil {
		return nil, errInternal(err)
	}
	if len(out) > maxChoices {
		out = out[:maxChoices]
	}
	if out == nil {
		out = []Choice{}
	}
	return out, nil
}

func (s *service) Catalog(v Viewer) (Catalog, error) {
	if err := requireDirector(v); err != nil {
		return Catalog{}, err
	}
	return s.reg.Catalog(), nil
}

func (s *service) List(ctx context.Context, campaignID string, v Viewer) ([]RecipeSummary, error) {
	if err := requireDirector(v); err != nil {
		return nil, err
	}
	rs, err := s.repo.List(ctx, campaignID)
	if err != nil {
		return nil, errInternal(err)
	}
	out := make([]RecipeSummary, 0, len(rs))
	for _, r := range rs {
		out = append(out, RecipeSummary{ID: r.ID, Name: r.Name, Parts: len(r.Doc.Parts), Rules: len(r.Doc.Rules),
			PartKinds: partKinds(r.Doc), Off: r.Doc.Off, Marker: r.Doc.Marker, Version: r.Version, UpdatedAt: r.UpdatedAt})
	}
	return out, nil
}

func (s *service) get(ctx context.Context, campaignID, id string) (Recipe, error) {
	if !validToken(id) {
		return Recipe{}, errNotFound("recipe")
	}
	r, ok, err := s.repo.Get(ctx, campaignID, id)
	if err != nil {
		return Recipe{}, errInternal(err)
	}
	if !ok {
		return Recipe{}, errNotFound("recipe")
	}
	return r, nil
}

func (s *service) Get(ctx context.Context, campaignID, id string, v Viewer) (*Recipe, error) {
	if err := requireDirector(v); err != nil {
		return nil, err
	}
	r, err := s.get(ctx, campaignID, id)
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// check validates a body into the recipe it describes.
func (s *service) check(ctx context.Context, campaignID string, in RecipeInput) (string, Doc, error) {
	name, err := cleanName("name", in.Name)
	if err != nil {
		return "", Doc{}, err
	}
	doc, err := validateDoc(ctx, s.reg, campaignID, in.Doc)
	if err != nil {
		return "", Doc{}, err
	}
	return name, doc, nil
}

// partKinds is the sorted kinds of part a doc has.
func partKinds(doc Doc) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, p := range doc.Parts {
		if !seen[p.Kind] {
			seen[p.Kind] = true
			out = append(out, p.Kind)
		}
	}
	sort.Strings(out)
	return out
}

func (s *service) PartsOfKind(ctx context.Context, campaignID string, v Viewer, dataHas string, kinds ...string) ([]RecipePart, error) {
	if err := requireDirector(v); err != nil {
		return nil, err
	}
	var rs []Recipe
	var err error
	if dataHas == "" {
		rs, err = s.repo.List(ctx, campaignID)
	} else {
		rs, err = s.repo.ListContaining(ctx, campaignID, dataHas)
	}
	if err != nil {
		return nil, errInternal(err)
	}
	var out []RecipePart
	for _, r := range rs {
		// An off recipe's parts are not live, so an owner never finds one
		// to fire its rules on.
		if r.Doc.Off {
			continue
		}
		for _, p := range r.Doc.Parts {
			if dataHas != "" && !strings.Contains(string(p.Data), dataHas) {
				continue
			}
			for _, k := range kinds {
				if p.Kind == k {
					out = append(out, RecipePart{RecipeID: r.ID, Part: p})
					break
				}
			}
		}
	}
	return out, nil
}

func (s *service) ShareBudget(ctx context.Context) context.Context {
	ctx, _ = withBudget(ctx)
	return ctx
}

func (s *service) Placements(ctx context.Context, campaignID, id string, v Viewer) ([]Placement, error) {
	if err := requireDirector(v); err != nil {
		return nil, err
	}
	if _, err := s.get(ctx, campaignID, id); err != nil {
		return nil, err
	}
	if s.places == nil {
		return []Placement{}, nil
	}
	out, err := s.places.Placements(ctx, campaignID, id)
	if err != nil {
		return nil, errInternal(err)
	}
	if out == nil {
		out = []Placement{}
	}
	return out, nil
}

// partsOf is a doc's parts of one kind.
func partsOf(doc Doc, kind string) []Part {
	out := []Part{}
	for _, p := range doc.Parts {
		if p.Kind == kind {
			out = append(out, p)
		}
	}
	return out
}

// syncCheck asks every owner that keeps records of its own whether it would
// take this recipe's parts, before anything is stored.
func (s *service) syncCheck(ctx context.Context, campaignID, id string, doc Doc) error {
	for _, k := range s.reg.synced() {
		if err := k.Sync.Check(ctx, campaignID, id, partsOf(doc, k.Name)); err != nil {
			return err
		}
	}
	return nil
}

// syncApply brings those owners' records in step with the stored recipe. A
// failure here leaves an updated recipe saved; saving it again repeats the
// sync.
func (s *service) syncApply(ctx context.Context, campaignID, id string, doc Doc) error {
	for _, k := range s.reg.synced() {
		if err := k.Sync.Apply(ctx, campaignID, id, partsOf(doc, k.Name)); err != nil {
			return err
		}
	}
	return nil
}

func dupName(err error, name string) error {
	if errors.Is(err, errDuplicate) {
		return errInvalid("this campaign already has a recipe called " + name)
	}
	return errInternal(err)
}

func (s *service) Create(ctx context.Context, campaignID string, v Viewer, in RecipeInput) (*Recipe, error) {
	if err := requireDirector(v); err != nil {
		return nil, err
	}
	name, doc, err := s.check(ctx, campaignID, in)
	if err != nil {
		return nil, err
	}
	n, err := s.repo.Count(ctx, campaignID)
	if err != nil {
		return nil, errInternal(err)
	}
	if n >= MaxRecipes {
		return nil, errInvalid(fmt.Sprintf("a campaign holds at most %d recipes", MaxRecipes))
	}
	// The marker is the owner's alone: validation built the doc without one, so
	// a body can never claim it.
	doc.Marker = markerFrom(ctx)
	r := Recipe{ID: s.newID(), CampaignID: campaignID, Name: name, Doc: doc, CreatedBy: v.UserID}
	if err := s.syncCheck(ctx, campaignID, r.ID, doc); err != nil {
		return nil, err
	}
	if err := s.repo.Create(ctx, r); err != nil {
		return nil, dupName(err, name)
	}
	if err := s.syncApply(ctx, campaignID, r.ID, doc); err != nil {
		// The caller never learns this recipe's id, so a second try would
		// make another one beside it: take it back instead.
		if _, derr := s.repo.Delete(ctx, campaignID, r.ID); derr != nil {
			slog.Warn("homebrew: a recipe that failed to save was left behind", slog.String("recipe_id", r.ID), slog.Any("error", derr))
		} else if derr := s.syncApply(ctx, campaignID, r.ID, Doc{}); derr != nil {
			slog.Warn("homebrew: a recipe that failed to save left records behind", slog.String("recipe_id", r.ID), slog.Any("error", derr))
		}
		return nil, err
	}
	return s.Get(ctx, campaignID, r.ID, v)
}

func (s *service) Update(ctx context.Context, campaignID, id string, v Viewer, in RecipeInput) (*Recipe, error) {
	if err := requireDirector(v); err != nil {
		return nil, err
	}
	cur, err := s.get(ctx, campaignID, id)
	if err != nil {
		return nil, err
	}
	if in.Version != cur.Version {
		return nil, errConflict()
	}
	name, doc, err := s.check(ctx, campaignID, in)
	if err != nil {
		return nil, err
	}
	if err := s.syncCheck(ctx, campaignID, id, doc); err != nil {
		return nil, err
	}
	// What marks a recipe as an owner's is kept across every save.
	doc.Marker = cur.Doc.Marker
	cur.Name, cur.Doc = name, doc
	ok, err := s.repo.Update(ctx, cur, in.Version)
	if err != nil {
		return nil, dupName(err, name)
	}
	if !ok {
		return nil, errConflict()
	}
	if err := s.syncApply(ctx, campaignID, id, doc); err != nil {
		return nil, err
	}
	return s.Get(ctx, campaignID, id, v)
}

func (s *service) SwitchOff(ctx context.Context, campaignID, id string, v Viewer, version int) (*Recipe, error) {
	if err := requireDirector(v); err != nil {
		return nil, err
	}
	cur, err := s.get(ctx, campaignID, id)
	if err != nil {
		return nil, err
	}
	if version != cur.Version {
		return nil, errConflict()
	}
	// No sync: the fields and words its parts put on pages stay there.
	cur.Doc.Off = true
	ok, err := s.repo.Update(ctx, cur, version)
	if err != nil {
		return nil, errInternal(err)
	}
	if !ok {
		return nil, errConflict()
	}
	return s.Get(ctx, campaignID, id, v)
}

func (s *service) Check(ctx context.Context, campaignID, id string, v Viewer, in RecipeInput) error {
	if err := requireDirector(v); err != nil {
		return err
	}
	if id != "" {
		if _, err := s.get(ctx, campaignID, id); err != nil {
			return err
		}
	} else {
		// A new recipe has no id yet; owners are asked about one that no
		// recipe holds, as Create asks before it stores.
		id = s.newID()
	}
	_, doc, err := s.check(ctx, campaignID, in)
	if err != nil {
		return err
	}
	return s.syncCheck(ctx, campaignID, id, doc)
}

func (s *service) Delete(ctx context.Context, campaignID, id string, v Viewer) error {
	if err := requireDirector(v); err != nil {
		return err
	}
	if !validToken(id) {
		return errNotFound("recipe")
	}
	ok, err := s.repo.Delete(ctx, campaignID, id)
	if err != nil {
		return errInternal(err)
	}
	if !ok {
		return errNotFound("recipe")
	}
	if s.tries != nil {
		if err := s.tries.DeleteRecipe(ctx, campaignID, id); err != nil {
			return errInternal(err)
		}
	}
	if s.runs != nil {
		if err := s.runs.ForgetOccasions(ctx, campaignID, id); err != nil {
			return errInternal(err)
		}
	}
	// Owners let go of the deleted recipe's records; one still on a page
	// stays as a hand-made record rather than vanishing.
	return s.syncApply(ctx, campaignID, id, Doc{})
}

func (s *service) SetAside(ctx context.Context, campaignID string, v Viewer, marker, name string, rules []Rule) (*Recipe, error) {
	if err := requireDirector(v); err != nil {
		return nil, err
	}
	if marker == "" || len(rules) == 0 {
		return nil, errInvalid("nothing to set aside")
	}
	all, err := s.repo.List(ctx, campaignID)
	if err != nil {
		return nil, errInternal(err)
	}
	known := map[string]bool{}
	taken := map[string]bool{}
	var into *Recipe
	for i := range all {
		taken[strings.ToLower(all[i].Name)] = true
		if all[i].Doc.Marker != marker {
			continue
		}
		for _, r := range all[i].Doc.Rules {
			known[ruleKey(r)] = true
		}
		// Only a recipe that is still off: one a Director fixed and saved runs,
		// and a rule that does not check out must not start running with it.
		if into == nil && all[i].Doc.Off && len(all[i].Doc.Rules) < MaxRules {
			into = &all[i]
		}
	}
	var fresh []Rule
	for _, r := range rules {
		if k := ruleKey(r); !known[k] {
			known[k] = true
			fresh = append(fresh, r)
		}
	}
	if len(fresh) == 0 {
		if into != nil {
			return s.Get(ctx, campaignID, into.ID, v)
		}
		return nil, nil
	}
	if into != nil && len(into.Doc.Rules)+len(fresh) <= MaxRules {
		cur := *into
		cur.Doc.Rules = append(append([]Rule{}, cur.Doc.Rules...), fresh...)
		ok, err := s.repo.Update(ctx, cur, cur.Version)
		if err != nil {
			return nil, errInternal(err)
		}
		if !ok {
			return nil, errConflict()
		}
		return s.Get(ctx, campaignID, cur.ID, v)
	}
	if len(fresh) > MaxRules {
		fresh = fresh[:MaxRules]
	}
	n, err := s.repo.Count(ctx, campaignID)
	if err != nil {
		return nil, errInternal(err)
	}
	if n >= MaxRecipes {
		return nil, errInvalid(fmt.Sprintf("a campaign holds at most %d recipes", MaxRecipes))
	}
	r := Recipe{ID: s.newID(), CampaignID: campaignID, CreatedBy: v.UserID, Doc: Doc{Rules: fresh, Off: true, Marker: marker}}
	for i := 1; ; i++ {
		r.Name = numberedName(name, i)
		if taken[strings.ToLower(r.Name)] {
			continue
		}
		if err := s.repo.Create(ctx, r); err != nil {
			if !errors.Is(err, errDuplicate) || i >= 20 {
				return nil, dupName(err, r.Name)
			}
			continue
		}
		break
	}
	return s.Get(ctx, campaignID, r.ID, v)
}

// ruleKey identifies a rule by its stored form, so a set-aside that is
// repeated after a retry does not add it twice.
func ruleKey(r Rule) string {
	raw, _ := json.Marshal(r)
	return string(raw)
}

type markerKey struct{}

// WithMarker marks the recipe Create is about to store as an owner's, so the
// owner finds it again by the marker and not by a name a Director may change.
// Only code holding the Service can call it; a request body cannot.
func WithMarker(ctx context.Context, marker string) context.Context {
	return context.WithValue(ctx, markerKey{}, marker)
}

func markerFrom(ctx context.Context) string {
	m, _ := ctx.Value(markerKey{}).(string)
	return m
}
