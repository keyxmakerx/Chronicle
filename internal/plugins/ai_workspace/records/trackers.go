package records

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// TrackersAPI is the Trackers block as AI Import writes and reads it,
// adapted in app wiring with the operator as the viewer, so this package
// does not import the plugin. The service applies its own Director rule,
// page access and limits.
type TrackersAPI interface {
	// Check says whether the service would accept a kind's settings,
	// without saving, so the review refuses a bad one before commit.
	Check(in TrackerSetup) error
	Kinds(ctx context.Context, campaignID string, a Actor) ([]TrackerSetup, []TrackerCategory, error)
	CreateKind(ctx context.Context, campaignID string, a Actor, in TrackerSetup) (*TrackerSetup, error)
	UpdateKind(ctx context.Context, campaignID, kindID string, a Actor, in TrackerSetup) (*TrackerSetup, error)
	DeleteKind(ctx context.Context, campaignID, kindID string, a Actor) error
	// Page is every tracker on a page, the hidden ones included.
	Page(ctx context.Context, campaignID, pageID string, a Actor) (*TrackerPage, error)
	Place(ctx context.Context, campaignID, pageID string, a Actor, in TrackerPlace) error
	Log(ctx context.Context, campaignID, pageID string, a Actor, in TrackerChange) error
	// Pages lists the pages that have trackers.
	Pages(ctx context.Context, campaignID string, a Actor) ([]TrackerPageRef, error)
	// HasBlock says whether a page's category layout shows the Trackers block.
	HasBlock(ctx context.Context, campaignID, pageID string) (bool, error)
	// SetSeen changes who sees one placed tracker. The service decides who
	// may: it refuses anyone who is not a Director.
	SetSeen(ctx context.Context, campaignID, trackerID string, a Actor, in TrackerSeen) error
	// Members is everyone in the campaign, Directors marked, so a name can be
	// matched to the person it means. Directors only.
	Members(ctx context.Context, campaignID string, a Actor) ([]TrackerMember, error)
}

// Trackers' shapes, who sees them and the two ways a value changes, in the
// plugin's own words.
const (
	trackerCount  = "count"
	trackerSteps  = "steps"
	trackerClock  = "clock"
	trackerPull   = "pull"
	trackerHidden = "directors"
	trackerShown  = "everyone"
	trackerChosen = "players"
	trackerAdd    = "add"
	trackerSet    = "set"
)

// TrackerSetup is a tracker kind: its shape and rules, saved once per
// campaign. Min and Max bound a count (nil is open); a clock's Max is its
// segments. EveryTypeID puts it on every page of one category, 0 none.
type TrackerSetup struct {
	ID, Name, Shape string
	Min, Max        *int
	Steps           []TrackerStep
	Bands           []TrackerBand
	Visibility      string
	EveryTypeID     int
	Version         int
	// Managed is a kind a Homebrew recipe keeps; InUse counts its trackers
	// on pages. Read only.
	Managed bool
	InUse   int
}

// TrackerStep is one named step; TrackerBand what a value means from At up.
type (
	TrackerStep struct{ Name, Text string }
	TrackerBand struct {
		At   int
		Text string
	}
)

// TrackerCategory is a page category a kind can be on every page of.
type TrackerCategory struct {
	ID   int
	Name string
}

// TrackerPage is the trackers on one page.
type TrackerPage struct{ Trackers []TrackerOnPage }

// TrackerOnPage is one tracker on a page, with its value. ID is "" for a
// kind a category puts on every page that nobody has changed there yet.
type TrackerOnPage struct {
	ID, KindID, Name, Shape, Visibility string
	// Players is who a `players` tracker is shown to, filled for a Director's
	// view only.
	Players []TrackerPlayer
	Value   int
	Max     *int
	Steps   []TrackerStep
	// Now is what the value means: the step's or band's text.
	Now string
	// Log is the latest changes first.
	Log []TrackerLogLine
}

// TrackerLogLine is one change in a tracker's log; When is the in-game date.
type TrackerLogLine struct {
	Op         string
	Amount     int
	Note, When string
	// By says what made the change: a rule's name, a player's, or "" for the
	// Director's own hand.
	By     string
	Struck bool
}

// TrackerPlayer is a player a tracker is shown to; CanChange lets them change
// its value too.
type TrackerPlayer struct {
	UserID, Name string
	CanChange    bool
}

// TrackerSeen is who sees one placed tracker: Visibility is `directors`,
// `everyone` or `players`, and Players is read only for the last.
type TrackerSeen struct {
	Visibility string
	Players    []TrackerPlayer
}

// TrackerMember is a campaign member as a name can mean them: by display name,
// by the character linked to them on the People page, or by a hero page they
// have claimed (Heroes). Director marks someone who already sees every tracker
// and so cannot be chosen.
type TrackerMember struct {
	UserID, Name, Character string
	Heroes                  []string
	Director                bool
}

// answersTo reports whether a name means this member, ignoring case.
func (m TrackerMember) answersTo(name string) bool {
	if sameName(m.Name, name) || (m.Character != "" && sameName(m.Character, name)) {
		return true
	}
	for _, h := range m.Heroes {
		if sameName(h, name) {
			return true
		}
	}
	return false
}

// TrackerPlace puts a kind on a page.
type TrackerPlace struct{ KindID, Visibility string }

// TrackerChange is one change of value: on a placed tracker by TrackerID, or
// on a category's every-page tracker that has no row yet by KindID.
type TrackerChange struct {
	TrackerID, KindID string
	Op                string
	Amount            int
	Note              string
}

// TrackerPageRef is a page that has trackers.
type TrackerPageRef struct{ ID, Name string }

// TrackerKind writes the campaign's trackers: a kind (a counter, named steps
// or a clock) put on pages or on every page of a category, and a change to
// its value on one page, logged with a note like a change made by hand.
type TrackerKind struct {
	Svc      TrackersAPI
	Entities EntityLookup
}

func (TrackerKind) Name() string  { return "tracker" }
func (TrackerKind) Label() string { return "Tracker" }
func (TrackerKind) Doc() string {
	return "A tracker (owner or co-DM only): a number, named steps or a clock kept on pages, with a dated log of every change. Matched by `name`. Keys: `shape` (`count`, the default; `steps`; `clock`; or `pull`, a tug of war between two sides), `min` and `max` (a count's ends, either optional; a clock's `max` is its segments, 2 to 24; a pull's `max` is how many pulls win it, 1 to 12), `steps` (2 to 20, in order, each `Name: what it means`; a pull takes exactly two, its left side then its right, each `Side: what it gets by winning`), `bands` (a count's or clock's meanings from a value up, each `3: what it means`), `players_see` (false, the default, keeps it hidden from players: a secret counter; true shows it on the page), `every` (a category's name: the tracker is on every page of it), and `pages` (page names to put it on). " +
		"To choose who sees it on a page, name the page with `page` (or `pages`) and add `shown_to`: `directors` (hidden), `everyone`, or a list of players, each by display name or by the name of their hero page, as `what: players` shows; the tracker is put on the page first if it isn't there, and a list is `shown_to: [Pat, Sam]` (a single name is a list of one). `may_change` lists the players from `shown_to` who may also change its value; the rest may only look. `players_see` is only the default for trackers put on pages later. `shown_to` and `may_change` are not undone by Undo. " +
		"To change its value on one page, add `page` with `add` (a step up or down, such as 1 or -1) or `set` (the new value), and a `note` saying why; a page that doesn't have the tracker yet gets it. A new tracker (`action: create`) can instead take `start` with `page`: the number it begins at on that page, which must fit its `min` and `max`, its steps (0 is the first step) or its clock's segments; it is logged as a change, noted \"Starting value\" unless a `note` says otherwise, and can't be combined with `add` or `set`. On update a key you leave out keeps what is there and `pages` adds pages. A tracker kept by a Homebrew recipe is changed through its recipe, not here. Removing one is refused while it is still on pages. A tracker shows on a page whose layout has a Trackers block, and on a hero's own sheet page in a tab under the sheet. Read today's values with `what: trackers`.\n\n" +
		"```\n---\nkind: tracker\nname: Counsel\nmin: 0\nmax: 5\nbands:\n  - \"0: Orrin has no counsel to give\"\n  - \"3: Orrin's advice comes unbidden\"\npages: [Orrin]\n---\n\n---\nkind: tracker\naction: update\nname: Counsel\npage: Orrin\nadd: 1\nnote: Counselled Saatraaol at the Lastwell gate\n---\n\n---\nkind: tracker\naction: update\nname: Hunger\npage: Sivin\nshown_to: [Sivin]\n---\n```"
}

// Title is the row's heading: "Counsel", or "Counsel on Orrin" for a change.
func (TrackerKind) Title(r Record) string {
	if r.Name == "" {
		return ""
	}
	if p := r.Str("page"); p != "" && (r.Has("add") || r.Has("set")) {
		return r.Name + " on " + p
	}
	return r.Name
}

// trackerKeys are the keys that change the kind itself, as opposed to one
// page's value.
var trackerKeys = []string{"shape", "min", "max", "steps", "bands", "players_see", "every", "rename_to"}

type trackerDraft struct {
	existing *TrackerSetup
	in       TrackerSetup
	kindSet  bool // the block changes the kind's settings
	places   []*entities.Entity
	missing  []string // pages this paste makes
	logPage  *entities.Entity
	logName  string
	log      *TrackerChange
	every    string
	// start is true when log is a new tracker's first value (`start:`) rather
	// than a later `set`, which only changes how the plan words it.
	start bool
	// seen is who `shown_to` and `may_change` ask to see the tracker on
	// seenPages (and seenMissing, pages this paste makes).
	seen        *trackerSeen
	seenPages   []*entities.Entity
	seenMissing []string
}

func (k TrackerKind) page(ctx context.Context, campaignID, name string) *entities.Entity {
	if k.Entities == nil || name == "" {
		return nil
	}
	e, err := k.Entities.GetBySlug(ctx, campaignID, entities.Slugify(name))
	if err != nil || e == nil || e.CampaignID != campaignID {
		return nil
	}
	return e
}

func intPtr(r Record, key string) (*int, error) {
	if !r.Has(key) || r.Fields[key] == nil {
		return nil, nil
	}
	n, _, err := r.Int(key)
	if err != nil {
		return nil, err
	}
	return &n, nil
}

// pairs reads a list of "key: text" items, written either as strings or as
// the one-key maps YAML makes of them, or as maps with the named keys.
func pairs(items []any, keyName, textName string) ([][2]string, error) {
	var out [][2]string
	for i, it := range items {
		switch t := it.(type) {
		case map[string]any:
			m := lowerMap(t)
			if m[keyName] != nil || m[textName] != nil {
				out = append(out, [2]string{strings.TrimSpace(fmt.Sprint(m[keyName])), strings.TrimSpace(fmt.Sprint(nilText(m[textName])))})
				continue
			}
			if len(t) != 1 {
				return nil, badRequestf("item %d must be one `%s: text`", i+1, keyName)
			}
			for kk, v := range t {
				out = append(out, [2]string{strings.TrimSpace(kk), strings.TrimSpace(fmt.Sprint(nilText(v)))})
			}
		case nil:
			return nil, badRequestf("item %d is empty", i+1)
		default:
			s := fmt.Sprint(t)
			key, text, _ := strings.Cut(s, ":")
			out = append(out, [2]string{strings.TrimSpace(key), strings.TrimSpace(text)})
		}
	}
	return out, nil
}

func nilText(v any) any {
	if v == nil {
		return ""
	}
	return v
}

func (k TrackerKind) read(ctx context.Context, campaignID string, a Actor, r Record) (trackerDraft, error) {
	var d trackerDraft
	if !a.CanAuthorDmOnly() {
		return d, apperror.NewBadRequest("only the owner or a co-DM can change trackers")
	}
	if k.Svc == nil {
		return d, apperror.NewBadRequest("trackers aren't available on this server")
	}
	if r.Name == "" {
		return d, apperror.NewBadRequest("a tracker needs a name")
	}
	kinds, types, err := k.Svc.Kinds(ctx, campaignID, a)
	if err != nil {
		return d, apperror.NewBadRequest("could not read the campaign's trackers")
	}
	for i := range kinds {
		if sameName(kinds[i].Name, r.Name) {
			d.existing = &kinds[i]
			break
		}
	}
	if r.Action == ActionDelete {
		return d, nil
	}

	in := TrackerSetup{Name: r.Name, Shape: trackerCount, Visibility: trackerHidden}
	if d.existing != nil {
		in = *d.existing
	}
	for _, key := range trackerKeys {
		if r.Has(key) {
			d.kindSet = true
		}
	}
	if v := r.Str("rename_to"); v != "" {
		in.Name = v
	}
	if r.Has("shape") {
		in.Shape = strings.ToLower(r.Str("shape"))
	}
	if r.Has("min") {
		if in.Min, err = intPtr(r, "min"); err != nil {
			return d, err
		}
	}
	if r.Has("max") {
		if in.Max, err = intPtr(r, "max"); err != nil {
			return d, err
		}
	}
	if r.Has("steps") {
		ps, err := pairs(r.List("steps"), "name", "text")
		if err != nil {
			return d, badRequestf("steps: %s", planError(err))
		}
		in.Steps = nil
		for _, p := range ps {
			in.Steps = append(in.Steps, TrackerStep{Name: p[0], Text: p[1]})
		}
	}
	if r.Has("bands") {
		ps, err := pairs(r.List("bands"), "at", "text")
		if err != nil {
			return d, badRequestf("bands: %s", planError(err))
		}
		in.Bands = nil
		for _, p := range ps {
			at, err := strconv.Atoi(p[0])
			if err != nil {
				return d, badRequestf("bands: %q doesn't start with a whole number", p[0]+": "+p[1])
			}
			in.Bands = append(in.Bands, TrackerBand{At: at, Text: p[1]})
		}
	}
	if r.Has("players_see") {
		see, _ := r.Bool("players_see")
		in.Visibility = map[bool]string{true: trackerShown, false: trackerHidden}[see]
	}
	if r.Has("every") {
		d.every = r.Str("every")
		in.EveryTypeID = 0
		if d.every != "" && !strings.EqualFold(d.every, "none") {
			for _, t := range types {
				if sameName(t.Name, d.every) {
					in.EveryTypeID = t.ID
				}
			}
			if in.EveryTypeID == 0 {
				return d, badRequestf("no category called %s", quote(d.every))
			}
		}
	}
	if err := k.Svc.Check(in); err != nil {
		return d, err
	}
	d.in = in

	for _, it := range r.List("pages") {
		name := strings.TrimSpace(fmt.Sprint(it))
		if p := k.page(ctx, campaignID, name); p != nil {
			d.places = append(d.places, p)
		} else {
			d.missing = append(d.missing, name)
		}
	}

	if r.Has("shown_to") || r.Has("may_change") {
		if err := k.readSeen(ctx, campaignID, a, r, &d); err != nil {
			return d, err
		}
		if err := k.seenTargets(ctx, campaignID, r, &d); err != nil {
			return d, err
		}
	}

	_, hasAdd := r.Fields["add"]
	_, hasSet := r.Fields["set"]
	if r.Has("start") {
		if err := k.readStart(ctx, campaignID, r, hasAdd || hasSet, &d); err != nil {
			return d, err
		}
	} else if hasAdd || hasSet {
		if hasAdd && hasSet {
			return d, apperror.NewBadRequest("a change is `add` or `set`, not both")
		}
		d.logName = r.Str("page")
		if d.logName == "" {
			return d, apperror.NewBadRequest("say which page's value changes with `page`")
		}
		d.logPage = k.page(ctx, campaignID, d.logName)
		op, key := trackerAdd, "add"
		if hasSet {
			op, key = trackerSet, "set"
		}
		n, _, err := r.Int(key)
		if err != nil {
			return d, err
		}
		if op == trackerAdd && n == 0 {
			return d, apperror.NewBadRequest("`add` must move the value: 1, -1 or more")
		}
		d.log = &TrackerChange{Op: op, Amount: n, Note: r.Str("note")}
	} else if r.Has("page") && d.seen == nil {
		return d, apperror.NewBadRequest("to change a value on `page`, add `add` or `set`; to put the tracker on pages, use `pages`")
	}
	return d, nil
}

// readStart reads `start`: a new tracker's first value on `page`, logged as a
// set. It is read like `set` (a whole number, a page that must be named), and
// then held to the tracker's own ends, so a start the tracker would silently
// pull back inside them is refused instead.
func (k TrackerKind) readStart(ctx context.Context, campaignID string, r Record, changes bool, d *trackerDraft) error {
	if r.Action != ActionCreate {
		return apperror.NewBadRequest("`start` is the first value of a new tracker (action: create); to change an existing one's value use `add` or `set` with `page`")
	}
	if changes {
		return apperror.NewBadRequest("`start` can't be combined with `add` or `set`; start is the first value")
	}
	d.logName = r.Str("page")
	if d.logName == "" {
		return apperror.NewBadRequest("say which page the tracker starts on with `page`")
	}
	n, ok, err := r.Int("start")
	if err != nil {
		return err
	}
	if !ok {
		return apperror.NewBadRequest("`start` is the number the tracker begins at")
	}
	if lo, hi, hasLo, hasHi := trackerEnds(d.in); (hasLo && n < lo) || (hasHi && n > hi) {
		return badRequestf("`start: %d` is outside what %s allows (%s)", n, quote(r.Name), trackerEndsLine(d.in, lo, hi, hasLo, hasHi))
	}
	d.logPage = k.page(ctx, campaignID, d.logName)
	d.start = true
	note := r.Str("note")
	if note == "" {
		note = "Starting value"
	}
	d.log = &TrackerChange{Op: trackerSet, Amount: n, Note: note}
	return nil
}

// trackerEnds are the lowest and highest value a tracker allows, as the
// plugin bounds them: steps run from 0 to the last step, a clock from 0 to
// its segments, a count between its own min and max, either of which may be
// open.
func trackerEnds(in TrackerSetup) (lo, hi int, hasLo, hasHi bool) {
	switch in.Shape {
	case trackerSteps:
		return 0, len(in.Steps) - 1, true, true
	case trackerClock:
		if in.Max != nil {
			return 0, *in.Max, true, true
		}
		return 0, 0, true, true
	}
	if in.Min != nil {
		lo, hasLo = *in.Min, true
	}
	if in.Max != nil {
		hi, hasHi = *in.Max, true
	}
	return lo, hi, hasLo, hasHi
}

func trackerEndsLine(in TrackerSetup, lo, hi int, hasLo, hasHi bool) string {
	switch in.Shape {
	case trackerSteps:
		return fmt.Sprintf("%d to %d, one per step", lo, hi)
	case trackerClock:
		return fmt.Sprintf("%d to %d segments", lo, hi)
	}
	switch {
	case hasLo && hasHi:
		return fmt.Sprintf("%d to %d", lo, hi)
	case hasLo:
		return fmt.Sprintf("%d or more", lo)
	}
	return fmt.Sprintf("%d or less", hi)
}

func trackerShapeLine(in TrackerSetup) string {
	switch in.Shape {
	case trackerSteps:
		names := make([]string, len(in.Steps))
		for i, s := range in.Steps {
			names[i] = s.Name
		}
		return "steps " + strings.Join(names, ", ")
	case trackerClock:
		return fmt.Sprintf("a clock of %d segments", *in.Max)
	}
	if in.Shape == trackerPull && len(in.Steps) == 2 && in.Max != nil {
		return fmt.Sprintf("a tug of war between %s and %s, won by %d", in.Steps[0].Name, in.Steps[1].Name, *in.Max)
	}
	switch {
	case in.Min != nil && in.Max != nil:
		return fmt.Sprintf("a count from %d to %d", *in.Min, *in.Max)
	case in.Min != nil:
		return fmt.Sprintf("a count from %d", *in.Min)
	case in.Max != nil:
		return fmt.Sprintf("a count up to %d", *in.Max)
	}
	return "a count"
}

func (k TrackerKind) Plan(ctx context.Context, campaignID string, a Actor, r Record) Plan {
	d, err := k.read(ctx, campaignID, a, r)
	if err != nil {
		return Plan{Error: planError(err)}
	}
	needed := append(append([]string(nil), d.missing...), d.seenMissing...)
	if d.log != nil && d.logPage == nil {
		needed = append(needed, d.logName)
	}
	for _, m := range needed {
		if !r.Made[entities.Slugify(m)] {
			return Plan{Error: "no page called " + quote(m) + "; add it to this paste, or name a page that exists"}
		}
	}
	var parts []string
	switch r.Action {
	case ActionCreate:
		if d.existing != nil {
			return Plan{Error: "a tracker called " + quote(r.Name) + " already exists; use action: update"}
		}
		parts = append(parts, "new tracker: "+trackerShapeLine(d.in))
	case ActionUpdate:
		if d.existing == nil {
			return Plan{Error: "no tracker called " + quote(r.Name) + "; use action: create"}
		}
		if d.kindSet {
			parts = append(parts, "changes it to "+trackerShapeLine(d.in))
		}
	case ActionDelete:
		if d.existing == nil {
			return Plan{Error: "no tracker called " + quote(r.Name)}
		}
		if d.existing.InUse > 0 {
			return Plan{Error: fmt.Sprintf("%s is still on %s; take it off them in Chronicle first", r.Name, plural(d.existing.InUse, "page", "pages"))}
		}
		return Plan{Summary: "removes the tracker"}
	}
	if d.kindSet || r.Action == ActionCreate {
		if d.in.Visibility == trackerShown {
			parts = append(parts, "players see it")
		} else {
			parts = append(parts, "hidden from players")
		}
		if d.in.EveryTypeID != 0 {
			parts = append(parts, "on every "+d.every+" page")
		}
	}
	if n := len(d.places) + len(d.missing); n > 0 {
		parts = append(parts, "put on "+plural(n, "page", "pages"))
	}
	if d.log != nil {
		line := fmt.Sprintf("%s %+d", d.logName, d.log.Amount)
		if d.log.Op == trackerSet {
			line = fmt.Sprintf("%s set to %d", d.logName, d.log.Amount)
		}
		if d.start {
			line = fmt.Sprintf("%s starts at %d", d.logName, d.log.Amount)
		}
		if d.log.Note != "" {
			line += " (" + d.log.Note + ")"
		}
		parts = append(parts, line)
	}
	if d.seen != nil {
		parts = append(parts, k.seenPart(ctx, campaignID, a, d))
	}
	if len(parts) == 0 {
		return Plan{Error: "say what to change: the tracker's settings, `pages`, `shown_to`, or `page` with `add` or `set`"}
	}
	p := Plan{Summary: strings.Join(parts, "; ")}
	for _, pg := range append(append([]*entities.Entity(nil), d.places...), d.logPage) {
		if pg == nil {
			continue
		}
		if ok, err := k.Svc.HasBlock(ctx, campaignID, pg.ID); err == nil && !ok {
			p.Warnings = append(p.Warnings, pg.Name+"'s layout has no Trackers block, so the tracker won't show there until one is added in the Customizer.")
		}
	}
	return p
}

func (k TrackerKind) Apply(ctx context.Context, campaignID string, a Actor, r Record) error {
	d, err := k.read(ctx, campaignID, a, r)
	if err != nil {
		return err
	}
	if r.Action == ActionDelete {
		if d.existing == nil {
			return badRequestf("no tracker called %s", quote(r.Name))
		}
		return k.Svc.DeleteKind(ctx, campaignID, d.existing.ID, a)
	}
	// Pages this paste made exist by now.
	for _, m := range d.missing {
		p := k.page(ctx, campaignID, m)
		if p == nil {
			return badRequestf("no page called %s", quote(m))
		}
		d.places = append(d.places, p)
	}
	if d.log != nil && d.logPage == nil {
		if d.logPage = k.page(ctx, campaignID, d.logName); d.logPage == nil {
			return badRequestf("no page called %s", quote(d.logName))
		}
	}
	var kind *TrackerSetup
	switch {
	case r.Action == ActionCreate:
		if d.existing != nil {
			return badRequestf("a tracker called %s already exists", quote(r.Name))
		}
		if kind, err = k.Svc.CreateKind(ctx, campaignID, a, d.in); err != nil {
			return err
		}
	case d.existing == nil:
		return badRequestf("no tracker called %s", quote(r.Name))
	case d.kindSet:
		if kind, err = k.Svc.UpdateKind(ctx, campaignID, d.existing.ID, a, d.in); err != nil {
			return err
		}
	default:
		kind = d.existing
	}
	for _, pg := range d.places {
		if _, err := k.placed(ctx, campaignID, pg.ID, a, kind, "", false); err != nil {
			return err
		}
	}
	if d.seen != nil {
		for _, m := range d.seenMissing {
			p := k.page(ctx, campaignID, m)
			if p == nil {
				return badRequestf("no page called %s", quote(m))
			}
			d.seenPages = append(d.seenPages, p)
		}
		if err := k.applySeen(ctx, campaignID, a, d, kind); err != nil {
			return err
		}
	}
	if d.log == nil {
		return nil
	}
	in := *d.log
	tv, err := k.placed(ctx, campaignID, d.logPage.ID, a, kind, "", false)
	if err != nil {
		return err
	}
	if tv.ID != "" {
		in.TrackerID = tv.ID
	} else {
		in.KindID = kind.ID
	}
	return k.Svc.Log(ctx, campaignID, d.logPage.ID, a, in)
}

// placed is the page's tracker of kind, put on the page first when it has
// none, with vis when given instead of the kind's default. A kind on every
// page of the page's category answers its virtual tracker (no id), whose first
// change creates it; real makes it a row now, for a caller that must patch it.
func (k TrackerKind) placed(ctx context.Context, campaignID, pageID string, a Actor, kind *TrackerSetup, vis string, real bool) (TrackerOnPage, error) {
	find := func() (TrackerOnPage, bool, error) {
		pv, err := k.Svc.Page(ctx, campaignID, pageID, a)
		if err != nil {
			return TrackerOnPage{}, false, err
		}
		for _, t := range pv.Trackers {
			if t.KindID == kind.ID {
				return t, true, nil
			}
		}
		return TrackerOnPage{}, false, nil
	}
	if t, ok, err := find(); err != nil || (ok && (t.ID != "" || !real)) {
		return t, err
	}
	if vis == "" {
		vis = kind.Visibility
	}
	if err := k.Svc.Place(ctx, campaignID, pageID, a, TrackerPlace{KindID: kind.ID, Visibility: vis}); err != nil {
		return TrackerOnPage{}, err
	}
	t, ok, err := find()
	if err == nil && !ok {
		err = apperror.NewBadRequest("the tracker could not be put on the page")
	}
	return t, err
}

// Export writes each tracker as a block, with the pages it is on.
func (k TrackerKind) Export(ctx context.Context, campaignID string, a Actor) (string, error) {
	if k.Svc == nil || !a.CanAuthorDmOnly() {
		return "", nil
	}
	kinds, types, err := k.Svc.Kinds(ctx, campaignID, a)
	if err != nil {
		return "", err
	}
	onPages, placements, err := trackerPages(ctx, k.Svc, campaignID, a)
	if err != nil {
		return "", err
	}
	typeName := map[int]string{}
	for _, t := range types {
		typeName[t.ID] = t.Name
	}
	var b strings.Builder
	for _, kd := range kinds {
		if kd.Managed {
			continue
		}
		b.WriteString(trackerBlock(kd, typeName[kd.EveryTypeID], onPages[kd.ID]))
		for _, pl := range placements[kd.ID] {
			b.WriteString(seenBlock(kd.Name, pl.page, pl.t))
		}
	}
	return b.String(), nil
}

// trackerPlacement is one tracker on a named page.
type trackerPlacement struct {
	page string
	t    TrackerOnPage
}

// trackerPages maps each kind to the names of the pages it was placed on, and
// to those placements in the same order, for who sees each.
func trackerPages(ctx context.Context, svc TrackersAPI, campaignID string, a Actor) (map[string][]string, map[string][]trackerPlacement, error) {
	pages, err := svc.Pages(ctx, campaignID, a)
	if err != nil {
		return nil, nil, err
	}
	out := map[string][]string{}
	placed := map[string][]trackerPlacement{}
	for _, pg := range pages {
		pv, err := svc.Page(ctx, campaignID, pg.ID, a)
		if err != nil {
			return nil, nil, err
		}
		for _, t := range pv.Trackers {
			if t.ID != "" {
				out[t.KindID] = append(out[t.KindID], pg.Name)
				placed[t.KindID] = append(placed[t.KindID], trackerPlacement{pg.Name, t})
			}
		}
	}
	for _, names := range out {
		sort.Strings(names)
	}
	for _, pls := range placed {
		sort.Slice(pls, func(i, j int) bool { return pls[i].page < pls[j].page })
	}
	return out, placed, nil
}

func trackerBlock(kd TrackerSetup, every string, pages []string) string {
	var b strings.Builder
	b.WriteString("---\nkind: tracker\naction: update\nname: " + yamlStr(kd.Name) + "\nshape: " + kd.Shape + "\n")
	if kd.Min != nil && kd.Shape == trackerCount {
		fmt.Fprintf(&b, "min: %d\n", *kd.Min)
	}
	if kd.Max != nil {
		fmt.Fprintf(&b, "max: %d\n", *kd.Max)
	}
	if len(kd.Steps) > 0 {
		b.WriteString("steps:\n")
		for _, s := range kd.Steps {
			b.WriteString("  - " + quote(s.Name+": "+s.Text) + "\n")
		}
	}
	if len(kd.Bands) > 0 {
		b.WriteString("bands:\n")
		for _, bd := range kd.Bands {
			b.WriteString("  - " + quote(fmt.Sprintf("%d: %s", bd.At, bd.Text)) + "\n")
		}
	}
	fmt.Fprintf(&b, "players_see: %t\n", kd.Visibility == trackerShown)
	if every != "" {
		b.WriteString("every: " + yamlStr(every) + "\n")
	}
	if len(pages) > 0 {
		quoted := make([]string, len(pages))
		for i, p := range pages {
			quoted[i] = yamlStr(p)
		}
		b.WriteString("pages: [" + strings.Join(quoted, ", ") + "]\n")
	}
	b.WriteString("---\n\n")
	return b.String()
}

// trackerLogShown is how many of a tracker's latest log lines the lookup
// quotes: enough to see where a count came from, not its whole history.
const trackerLogShown = 3

// trackersLookup lists each page's trackers with their values, the hidden
// ones marked, for the Director's AI only.
func (run *lookupRun) trackersLookup(page string) (LookupAnswer, error) {
	ans := LookupAnswer{Chip: "Trackers"}
	if run.l.Trackers == nil {
		return ans, badRequestf("trackers can't be looked up on this server")
	}
	if !run.director() {
		return ans, badRequestf("trackers are left out in Safe privacy; choose Permitted to include them")
	}
	pages, err := run.l.Trackers.Pages(run.ctx, run.campaignID, run.a)
	if err != nil {
		return ans, err
	}
	var lines []string
	count := 0
	for _, pg := range pages {
		if page != "" && !sameName(pg.Name, page) {
			continue
		}
		pv, err := run.l.Trackers.Page(run.ctx, run.campaignID, pg.ID, run.a)
		if err != nil {
			return ans, err
		}
		for _, t := range pv.Trackers {
			if t.ID == "" {
				continue
			}
			count++
			line := fmt.Sprintf("- %s on %s: %s", t.Name, pg.Name, trackerValue(t))
			if t.Now != "" {
				line += " (" + t.Now + ")"
			}
			line += "; who sees it: " + seenLine(t)
			lines = append(lines, line)
			for i, e := range t.Log {
				if i >= trackerLogShown {
					break
				}
				l := fmt.Sprintf("  - %s %d", e.Op, e.Amount)
				if e.When != "" {
					l += " on " + e.When
				}
				if e.By != "" {
					l += " by " + e.By
				} else {
					l += " by hand"
				}
				if e.Note != "" {
					l += ": " + e.Note
				}
				if e.Struck {
					l += " (struck out)"
				}
				lines = append(lines, l)
			}
		}
	}
	ans.Chip = fmt.Sprintf("Trackers · %d", count)
	var b strings.Builder
	fmt.Fprintf(&b, "## Trackers (%d)\n\nChange one with a `kind: tracker` block: `page`, then `add` or `set`, and a `note`; change who sees one with `shown_to` and `page`. A tracker a category puts on every page shows here once it has been changed.\n\n", count)
	if len(lines) == 0 {
		b.WriteString("None yet.\n")
	}
	run.writeLines(&b, lines)
	ans.Text = b.String()
	return ans, nil
}

// trackerValue is a tracker's value in its own shape's words.
func trackerValue(t TrackerOnPage) string {
	switch t.Shape {
	case trackerSteps:
		if t.Value >= 0 && t.Value < len(t.Steps) {
			return "at " + t.Steps[t.Value].Name
		}
	case trackerClock:
		if t.Max != nil {
			return fmt.Sprintf("%d of %d segments", t.Value, *t.Max)
		}
	}
	if t.Shape == trackerPull && t.Now != "" {
		return t.Now
	}
	return strconv.Itoa(t.Value)
}

var _ aiplug.Undoable = TrackerKind{}

// trackerFingerprint is what a kind's settings are, without the counters the
// service moves on its own (its version and how many pages use it).
func trackerFingerprint(t TrackerSetup) string {
	t.Version, t.InUse, t.Managed = 0, 0, false
	return aiplug.Hash(t)
}

// Before keeps a tracker kind's settings when the record changes them. Only
// that is kept: the pages a record places a tracker on and the lines it logs
// stay as they are.
func (k TrackerKind) Before(ctx context.Context, campaignID string, a Actor, r Record) (*aiplug.Snapshot, error) {
	if r.Action != ActionUpdate {
		return nil, nil
	}
	d, err := k.read(ctx, campaignID, a, r)
	if err != nil || d.existing == nil || !d.kindSet || d.existing.Managed {
		return nil, nil
	}
	b, err := json.Marshal(d.existing)
	if err != nil {
		return nil, err
	}
	name := d.existing.Name
	if d.seen != nil {
		// Undo puts the kind's settings back and cannot put an audience back;
		// the name is what the undo screen tells the owner it restores.
		name += " (its settings, not who sees it)"
	}
	return &aiplug.Snapshot{Target: d.existing.ID, Name: name, Data: string(b)}, nil
}

func (k TrackerKind) current(ctx context.Context, campaignID string, a Actor, id string) (*TrackerSetup, error) {
	kinds, _, err := k.Svc.Kinds(ctx, campaignID, a)
	if err != nil {
		return nil, err
	}
	for i := range kinds {
		if kinds[i].ID == id {
			return &kinds[i], nil
		}
	}
	return nil, badRequestf("that tracker is gone")
}

// Fingerprint is the kind's settings now.
func (k TrackerKind) Fingerprint(ctx context.Context, campaignID string, a Actor, s aiplug.Snapshot) (string, error) {
	t, err := k.current(ctx, campaignID, a, s.Target)
	if err != nil {
		return "", err
	}
	return trackerFingerprint(*t), nil
}

// Restore saves the kept settings again over the kind as it is now; the
// version is the live one, so the service's own clash check passes.
func (k TrackerKind) Restore(ctx context.Context, campaignID string, a Actor, s aiplug.Snapshot) error {
	var was TrackerSetup
	if err := json.Unmarshal([]byte(s.Data), &was); err != nil {
		return err
	}
	now, err := k.current(ctx, campaignID, a, s.Target)
	if err != nil {
		return err
	}
	was.Version = now.Version
	_, err = k.Svc.UpdateKind(ctx, campaignID, s.Target, a, was)
	return err
}
