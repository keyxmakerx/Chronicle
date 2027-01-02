package herothreads

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// AIKind is the block an AI drafts a hero's threads with.
const AIKind = "hero-threads"

// AI is the hero threads' part of the AI engine (aiplug, ADR-071): the
// `hero-threads` lookup and block. A block only adds threads: rewording,
// settling, planning and removing stay with the hero's player and Directors.
type AI struct {
	svc   Service
	pages AIPages
}

// AIPages finds the pages a block names, and names the heroes' pages.
type AIPages interface {
	aiplug.PageFinder
	Names(ctx context.Context, campaignID string, ids []string) (map[string]string, error)
}

// NewAI builds the hero threads' AI part over their service.
func NewAI(svc Service, pages AIPages) *AI { return &AI{svc: svc, pages: pages} }

var (
	_ aiplug.Kind     = (*AI)(nil)
	_ aiplug.Briefed  = (*AI)(nil)
	_ aiplug.Lookup   = (*AI)(nil)
	_ aiplug.Undoable = (*AI)(nil)
)

const (
	aiDirectorsOnly = "every hero's threads together, with how long each has been quiet, are the Director's, so they are left out in Safe privacy and on a player's key; choose Permitted to include them"
	aiOff           = "Hero threads is off for this campaign; the owner can turn it on in Game & features"
)

func aiViewer(a aiplug.Actor) Viewer {
	return Viewer{UserID: a.UserID, Role: a.Role, Director: a.CanAuthorDmOnly()}
}

// party is every hero with open threads, for a Director's key only.
func (k *AI) party(ctx context.Context, campaignID string, a aiplug.Actor) (map[string]*HeroView, error) {
	if !a.CanAuthorDmOnly() {
		return nil, aiplug.BadRequestf(aiDirectorsOnly)
	}
	heroes, on, err := k.svc.Party(ctx, campaignID, aiViewer(a))
	if err != nil {
		return nil, err
	}
	if !on {
		return nil, aiplug.BadRequestf(aiOff)
	}
	return heroes, nil
}

// ---- lookup ----

func (*AI) LookupInfo() aiplug.LookupInfo {
	return aiplug.LookupInfo{
		What: "hero-threads", Aliases: []string{"hero-goals"}, Keys: "`page`: one hero's page, which also lists its settled threads",
		Brief: "what each hero still wants, owes or fears, and how long it has been since it came up (owner and co-DM only)",
		Tool: aiplug.Tool{
			Name: "hero_threads", Title: "Hero threads", Did: "Looked at the hero threads", Owner: true,
			Desc: "What each hero still wants, owes or fears, the page each is about, and how long since it came up. Name a hero's page to read its settled threads too.",
			Args: []aiplug.Arg{{Key: "page", Desc: "A hero's page, to read only that hero"}},
		},
	}
}

func (k *AI) Answer(ctx context.Context, campaignID string, a aiplug.Actor, r aiplug.Record) (string, string, error) {
	const chip = "Hero threads"
	heroes, err := k.party(ctx, campaignID, a)
	if err != nil {
		return chip, "", err
	}
	var b strings.Builder
	b.WriteString("## Hero threads\n\nA hero's player reads and writes their own. How long it has been is for Directors only. Draft more with the `hero-threads` block.\n\n")
	if r.Has("page") {
		p, err := aiplug.Page(ctx, k.pages, campaignID, aiplug.Record{}, r.Str("page"))
		if err != nil {
			return chip, "", err
		}
		h, err := k.hero(ctx, campaignID, a, p)
		if err != nil {
			return chip, "", err
		}
		aiplug.WriteLines(&b, heroLines(p.Name, h))
		return chip + " · " + p.Name, b.String(), nil
	}
	ids := make([]string, 0, len(heroes))
	for id := range heroes {
		ids = append(ids, id)
	}
	byID, err := k.pages.Names(ctx, campaignID, ids)
	if err != nil {
		return chip, "", err
	}
	var names []aiplug.NamedPage
	for id, n := range byID {
		names = append(names, aiplug.NamedPage{ID: id, Name: n})
	}
	sort.Slice(names, func(i, j int) bool {
		if names[i].Name != names[j].Name {
			return names[i].Name < names[j].Name
		}
		return names[i].ID < names[j].ID
	})
	if len(names) == 0 {
		b.WriteString("None yet.\n")
	}
	var lines []string
	for _, n := range names {
		lines = append(lines, heroLines(n.Name, heroes[n.ID])...)
	}
	aiplug.WriteLines(&b, lines)
	return fmt.Sprintf("%s · %d heroes", chip, len(names)), b.String(), nil
}

// hero is one hero's threads, settled ones included.
func (k *AI) hero(ctx context.Context, campaignID string, a aiplug.Actor, p aiplug.NamedPage) (*HeroView, error) {
	_, h, ok, err := k.svc.OnPage(ctx, campaignID, p.ID, aiViewer(a))
	if err != nil {
		return nil, err
	}
	if !ok || h == nil {
		return nil, aiplug.BadRequestf("%q is not a hero's page, so it holds no threads", p.Name)
	}
	return h, nil
}

func heroLines(name string, h *HeroView) []string {
	who := "nobody plays this hero yet"
	if h.Claimed {
		who = "played by " + h.PlayerName
		if h.PlayerName == "" {
			who = "played by a member"
		}
	}
	lines := []string{"### " + name + " (" + who + ")"}
	if len(h.Threads) == 0 {
		return append(lines, "No threads yet.")
	}
	for _, t := range h.Threads {
		line := "- " + t.Body
		if t.About != nil {
			line += " (about " + t.About.Name + ")"
		}
		switch {
		case t.Settled:
			line += ". Settled"
		case t.State != "":
			line += ". " + t.State
		}
		lines = append(lines, line)
	}
	return lines
}

// ---- block ----

func (*AI) Name() string  { return AIKind }
func (*AI) Label() string { return "Hero threads" }
func (*AI) Brief() string {
	return "what a hero still wants, owes or fears, added to the list on their page"
}

func (*AI) Doc() string {
	return "Threads for one hero: what they still want, owe or fear. `name` is the hero's page. `threads` is a list of `{thread, about}`: `thread` is one sentence of at most 200 characters, and `about` is optional, the page it is about. THE HERO'S PLAYER READS THESE on their own page, so write only what that hero knows, and never a secret. This block only adds; rewording, settling, planning and removing are for the player and the Directors. Read what is there first with the `hero_threads` tool (`what: hero-threads`).\n\n```\n---\nkind: hero-threads\nname: Orla\nthreads:\n  - {thread: Find out who sold her brother's ship, about: The Gull}\n  - thread: Owes the harbour master forty silver\n---\n```"
}

// aiDraft is the threads a block would add.
type aiDraft struct {
	hero     aiplug.NamedPage
	view     *HeroView
	threads  []aiThread
	warnings []string
}

type aiThread struct {
	body  string
	about aiplug.NamedPage // no name when it is about no page
}

// draft reads a block against the hero as it stands, checking every limit, so
// what the owner approves is what is written.
func (k *AI) draft(ctx context.Context, campaignID string, a aiplug.Actor, r aiplug.Record) (*aiDraft, error) {
	if _, err := k.party(ctx, campaignID, a); err != nil {
		return nil, err
	}
	if r.Action == aiplug.ActionDelete {
		return nil, aiplug.BadRequestf("only the hero's player or a Director removes a thread, on the hero's page")
	}
	d := &aiDraft{}
	var err error
	if d.hero, err = aiplug.Page(ctx, k.pages, campaignID, aiplug.Record{}, r.Name); err != nil {
		return nil, err
	}
	if d.view, err = k.hero(ctx, campaignID, a, d.hero); err != nil {
		return nil, err
	}
	items, err := aiplug.Items(r.Fields["threads"], "threads", "thread", "about")
	if err != nil {
		return nil, err
	}
	have := map[string]bool{}
	for _, t := range d.view.Threads {
		have[strings.ToLower(t.Body)] = true
	}
	for _, it := range items {
		t := aiThread{}
		if t.body, err = words(aiplug.LineOf(it, "thread")); err != nil {
			return nil, err
		}
		if have[strings.ToLower(t.body)] {
			continue
		}
		have[strings.ToLower(t.body)] = true
		if about := aiplug.LineOf(it, "about"); about != "" {
			if t.about, err = aiplug.Page(ctx, k.pages, campaignID, r, about); err != nil {
				return nil, err
			}
		}
		d.threads = append(d.threads, t)
	}
	if len(d.threads) == 0 {
		return nil, aiplug.BadRequestf("there is no thread to add that the hero doesn't have already")
	}
	if len(d.view.Threads)+len(d.threads) > MaxThreads {
		return nil, aiplug.BadRequestf("a hero holds at most %d threads; remove a settled one first", MaxThreads)
	}
	who := "Whoever plays " + d.hero.Name + " will read these on the hero's page"
	if d.view.Claimed && d.view.PlayerName != "" {
		who = d.view.PlayerName + " plays " + d.hero.Name + " and will read these on the hero's page"
	}
	d.warnings = append(d.warnings, who)
	d.warnings = append(d.warnings, aiplug.UnknownKeyWarnings(r, aiplug.KeySet("threads"), AIKind)...)
	return d, nil
}

func (k *AI) Plan(ctx context.Context, campaignID string, a aiplug.Actor, r aiplug.Record) aiplug.Plan {
	d, err := k.draft(ctx, campaignID, a, r)
	if err != nil {
		return aiplug.Plan{Error: aiplug.PlanError(err)}
	}
	said := make([]string, len(d.threads))
	for i, t := range d.threads {
		said[i] = aiplug.Quote(t.body)
		if t.about.Name != "" {
			said[i] += " (about " + t.about.Name + ")"
		}
	}
	return aiplug.Plan{Summary: "Add to " + d.hero.Name + "'s threads: " + strings.Join(said, "; "), Warnings: d.warnings}
}

// Apply writes the threads. One that fails takes back the ones before it.
func (k *AI) Apply(ctx context.Context, campaignID string, a aiplug.Actor, r aiplug.Record) error {
	d, err := k.draft(ctx, campaignID, a, r)
	if err != nil {
		return err
	}
	v := aiViewer(a)
	var made []int64
	for _, t := range d.threads {
		in := ThreadInput{Body: &t.body}
		if t.about.Name != "" {
			in.About = &t.about.ID
		}
		var id int64
		if t.about.Name != "" && t.about.ID == "" {
			err = apperror.NewBadRequest(fmt.Sprintf("there is no page called %q", t.about.Name))
		} else {
			id, err = k.svc.Add(ctx, campaignID, d.hero.ID, v, in)
		}
		if err != nil {
			for _, m := range made {
				_ = k.svc.Remove(ctx, campaignID, v, m)
			}
			return err
		}
		made = append(made, id)
	}
	return nil
}

// Export is empty: a hero's threads are read by asking for them.
func (*AI) Export(context.Context, string, aiplug.Actor) (string, error) { return "", nil }

// ---- undo ----

// Before keeps which threads the hero had, not their words.
func (k *AI) Before(ctx context.Context, campaignID string, a aiplug.Actor, r aiplug.Record) (*aiplug.Snapshot, error) {
	p, err := aiplug.Page(ctx, k.pages, campaignID, aiplug.Record{}, r.Name)
	if err != nil {
		return nil, err
	}
	h, err := k.hero(ctx, campaignID, a, p)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(h.Threads))
	for _, t := range h.Threads {
		ids = append(ids, t.ID)
	}
	data, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	return &aiplug.Snapshot{Target: p.ID, Name: p.Name, Data: string(data)}, nil
}

func (k *AI) Fingerprint(ctx context.Context, campaignID string, a aiplug.Actor, s aiplug.Snapshot) (string, error) {
	h, err := k.hero(ctx, campaignID, a, aiplug.NamedPage{ID: s.Target, Name: s.Name})
	if err != nil {
		return "", err
	}
	type row struct {
		PlayerThread
		Follows []Link
		Planned bool
		Was     string
	}
	rows := make([]row, 0, len(h.Threads))
	for _, t := range h.Threads {
		rows = append(rows, row{t.PlayerThread, t.Follows, t.Planned, t.Was})
	}
	return aiplug.Hash(rows), nil
}

// Restore takes off the threads the block added and nothing else.
func (k *AI) Restore(ctx context.Context, campaignID string, a aiplug.Actor, s aiplug.Snapshot) error {
	var ids []int64
	if err := json.Unmarshal([]byte(s.Data), &ids); err != nil {
		return apperror.NewInternal(fmt.Errorf("hero threads: reading what was kept: %w", err))
	}
	had := make(map[int64]bool, len(ids))
	for _, id := range ids {
		had[id] = true
	}
	h, err := k.hero(ctx, campaignID, a, aiplug.NamedPage{ID: s.Target, Name: s.Name})
	if err != nil {
		return err
	}
	for _, t := range h.Threads {
		if !had[t.ID] {
			if err := k.svc.Remove(ctx, campaignID, aiViewer(a), t.ID); err != nil {
				return err
			}
		}
	}
	return nil
}
