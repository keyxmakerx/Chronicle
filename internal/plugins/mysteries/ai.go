package mysteries

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// AIKind is the block an AI drafts a mystery with.
const AIKind = "mystery"

// AI is the mysteries' part of the AI engine (aiplug, ADR-071): the
// `mysteries` lookup and the `mystery` block. A block only ever adds: it never
// changes or removes the Director's words, marks an answer found or shows
// players anything, so those stay the Director's own act at the table.
type AI struct {
	svc   Service
	pages aiplug.PageFinder
}

// NewAI builds the mysteries' AI part over their service.
func NewAI(svc Service, pages aiplug.PageFinder) *AI { return &AI{svc: svc, pages: pages} }

var (
	_ aiplug.Kind     = (*AI)(nil)
	_ aiplug.Briefed  = (*AI)(nil)
	_ aiplug.Lookup   = (*AI)(nil)
	_ aiplug.Undoable = (*AI)(nil)
)

const (
	aiDirectorsOnly = "mysteries and their answers are the Director's, so they are left out in Safe privacy and on a player's key; choose Permitted to include them"
	aiOff           = "Mysteries is off for this campaign; the owner can turn it on in Game & features"
)

// board is every mystery, for a Director's key only.
func (k *AI) board(ctx context.Context, campaignID string, a aiplug.Actor) (*BoardView, error) {
	if !a.CanAuthorDmOnly() {
		return nil, aiplug.BadRequestf(aiDirectorsOnly)
	}
	view, on, err := k.svc.Screen(ctx, campaignID, aiViewer(a))
	if err != nil {
		return nil, err
	}
	if !on {
		return nil, aiplug.BadRequestf(aiOff)
	}
	return view, nil
}

func aiViewer(a aiplug.Actor) Viewer {
	return Viewer{UserID: a.UserID, Role: a.Role, Director: a.CanAuthorDmOnly()}
}

// ---- lookup ----

func (*AI) LookupInfo() aiplug.LookupInfo {
	return aiplug.LookupInfo{
		What: "mysteries", Aliases: []string{"mystery-board"}, Keys: "none",
		Brief: "what the party still has to work out: each mystery's answers, which are found, and the pages that give each away (owner and co-DM only)",
		Tool: aiplug.Tool{
			Name: "mysteries", Title: "Mysteries", Did: "Looked at the mysteries", Owner: true,
			Desc: "The mysteries: each question, its true answers, whether the party has found them, what players were told, and the pages that give each answer away with what gives it away. These are secrets; never repeat an answer where players may read it.",
		},
	}
}

func (k *AI) Answer(ctx context.Context, campaignID string, a aiplug.Actor, _ aiplug.Record) (string, string, error) {
	const chip = "Mysteries"
	view, err := k.board(ctx, campaignID, a)
	if err != nil {
		return chip, "", err
	}
	var b strings.Builder
	b.WriteString("## Mysteries\n\nFor Directors only. Draft more with the `mystery` block.\n\n")
	if len(view.Mysteries) == 0 {
		b.WriteString("None yet.\n")
	}
	var lines []string
	for _, m := range view.Mysteries {
		lines = append(lines, "### "+m.Title)
		if len(m.Answers) == 0 {
			lines = append(lines, "No answers written yet.")
		}
		for _, an := range m.Answers {
			line := "- Answer: " + an.Body
			if an.FoundAt != nil {
				line += " (found"
				if an.FoundOn != "" {
					line += " on " + an.FoundOn
				}
				line += ")"
			}
			if an.Told != "" {
				line += ". Players read: " + aiplug.Quote(an.Told)
			}
			lines = append(lines, line)
			for _, w := range an.Ways {
				lines = append(lines, "  - "+wayLine(w))
			}
			if an.FoundAt == nil && an.Sub != "" {
				lines = append(lines, "  - "+an.Sub)
			}
		}
	}
	aiplug.WriteLines(&b, lines)
	return fmt.Sprintf("%s · %d", chip, len(view.Mysteries)), b.String(), nil
}

func wayLine(w WayView) string {
	if w.Trashed {
		return "Given away by a page that is in the Trash"
	}
	line := "Given away by " + w.Name
	if w.Hint != "" {
		line += ": " + w.Hint
	}
	if w.Heard != "" {
		line += " (by the rumour " + aiplug.Quote(w.Heard) + ")"
	}
	return line
}

// ---- block ----

func (*AI) Name() string  { return AIKind }
func (*AI) Label() string { return "Mystery" }
func (*AI) Brief() string {
	return "mysteries for the Director's board: a question, its true answers, and the pages that can give each away"
}

func (*AI) Doc() string {
	return "A mystery on the Director's board: a question the party has to work out. Players never see it. `name` is the question. `answers` is a list of `{answer, ways}`: `answer` is one thing to work out, and `ways` a list of `{page, hint}`, where `page` is an existing page (or one in the same answer) that can give it away and `hint` is what gives it away there. Give each answer three ways in, so one missed clue can't stall the game. Up to 200 characters each. This block only adds: for a mystery that exists it adds the answers and ways that aren't there yet, and changes nothing else. Marking an answer found, showing it to players, rewording and removing are the Director's own. Read what is there first with the `mysteries` tool (`what: mysteries`). Keep the answers out of `reason` and out of any page players can open.\n\n```\n---\nkind: mystery\nname: Who poisoned the well?\nanswers:\n  - answer: The miller, for the water rights\n    ways:\n      - {page: Old Mill, hint: a stained ladle behind the grindstone}\n      - {page: Ferryman, hint: he rowed the miller over that night}\n      - {page: Town Hall, hint: the claim was filed a day early}\n---\n```"
}

// aiAnswer is one answer a block adds to. id is 0 for a new one.
type aiAnswer struct {
	id   int64
	body string
	ways []aiWay
}

type aiWay struct {
	page aiplug.NamedPage
	hint string
}

// aiDraft is what a block would add.
type aiDraft struct {
	id       int64 // 0 for a new mystery
	title    string
	answers  []aiAnswer
	warnings []string
}

// draft reads a block against the board as it stands, checking every limit, so
// what the owner approves is what is written.
func (k *AI) draft(ctx context.Context, campaignID string, a aiplug.Actor, r aiplug.Record) (*aiDraft, error) {
	view, err := k.board(ctx, campaignID, a)
	if err != nil {
		return nil, err
	}
	if r.Action == aiplug.ActionDelete {
		return nil, aiplug.BadRequestf("only the Director removes a mystery, on the DM Screen")
	}
	d := &aiDraft{}
	if d.title, err = line(r.Name, MaxTitle, "a mystery", "needs `name`, the question"); err != nil {
		return nil, err
	}
	var cur *MysteryView
	for i := range view.Mysteries {
		if aiplug.SameName(view.Mysteries[i].Title, d.title) {
			cur = &view.Mysteries[i]
			break
		}
	}
	if cur == nil {
		if r.Action == aiplug.ActionUpdate {
			return nil, aiplug.BadRequestf("there is no mystery called %q to add to", d.title)
		}
		if len(view.Mysteries) >= MaxMysteries {
			return nil, aiplug.BadRequestf("a campaign holds at most %d mysteries", MaxMysteries)
		}
	} else {
		d.id, d.title = cur.ID, cur.Title
	}
	items, err := aiplug.Items(r.Fields["answers"], "answers", "answer", "ways")
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	added := 0
	for _, it := range items {
		body, err := line(aiplug.LineOf(it, "answer"), MaxAnswer, "an answer", "every entry of `answers` needs `answer`")
		if err != nil {
			return nil, err
		}
		if seen[strings.ToLower(body)] {
			return nil, aiplug.BadRequestf("an answer is written twice; put all its ways in under one")
		}
		seen[strings.ToLower(body)] = true
		an := aiAnswer{body: body}
		var have []WayView
		if cur != nil {
			for _, old := range cur.Answers {
				if aiplug.SameName(old.Body, body) {
					an.id, an.body, have = old.ID, old.Body, old.Ways
					break
				}
			}
		}
		if an.ways, err = k.ways(ctx, campaignID, r, it["ways"], have); err != nil {
			return nil, err
		}
		if an.id != 0 && len(an.ways) == 0 {
			continue
		}
		if an.id == 0 {
			added++
		}
		total := len(an.ways)
		for _, w := range have {
			if !w.Trashed {
				total++
			}
		}
		if total < SafeWays {
			d.warnings = append(d.warnings, fmt.Sprintf("%q will have %s; three is a safe number", an.body, plural(total, "way in", "ways in")))
		}
		d.answers = append(d.answers, an)
	}
	old := 0
	if cur != nil {
		old = len(cur.Answers)
	}
	if old+added > MaxAnswers {
		return nil, aiplug.BadRequestf("a mystery holds at most %d answers", MaxAnswers)
	}
	if cur != nil && len(d.answers) == 0 {
		return nil, aiplug.BadRequestf("everything in it is on the board already, so there is nothing to add")
	}
	d.warnings = append(d.warnings, aiplug.UnknownKeyWarnings(r, aiplug.KeySet("answers"), AIKind)...)
	return d, nil
}

// ways reads the pages an answer's entry names, leaving out those already
// there.
func (k *AI) ways(ctx context.Context, campaignID string, r aiplug.Record, v any, have []WayView) ([]aiWay, error) {
	items, err := aiplug.Items(v, "ways", "page", "hint")
	if err != nil {
		return nil, err
	}
	taken := map[string]bool{}
	for _, w := range have {
		taken[w.EntityID] = true
	}
	var out []aiWay
	for _, it := range items {
		p, err := aiplug.Page(ctx, k.pages, campaignID, r, aiplug.LineOf(it, "page"))
		if err != nil {
			return nil, err
		}
		key := p.ID
		if key == "" {
			key = "new:" + k.pages.Slug(p.Name)
		}
		if taken[key] {
			continue
		}
		taken[key] = true
		hint, err := line(aiplug.LineOf(it, "hint"), MaxHint, "what gives it away", "")
		if err != nil {
			return nil, err
		}
		out = append(out, aiWay{page: p, hint: hint})
	}
	if len(have)+len(out) > MaxWays {
		return nil, aiplug.BadRequestf("an answer holds at most %d ways in", MaxWays)
	}
	return out, nil
}

// Plan words the whole block, answers included: the review page is the
// owner's, and a co-Director reads the same answers on the board.
func (k *AI) Plan(ctx context.Context, campaignID string, a aiplug.Actor, r aiplug.Record) aiplug.Plan {
	d, err := k.draft(ctx, campaignID, a, r)
	if err != nil {
		return aiplug.Plan{Error: aiplug.PlanError(err)}
	}
	sum := fmt.Sprintf("Add the mystery %q to the board, for Directors only.", d.title)
	if d.id != 0 {
		sum = fmt.Sprintf("Add to the mystery %q, for Directors only.", d.title)
	}
	for _, an := range d.answers {
		sum += " New answer: "
		if an.id != 0 {
			sum = strings.TrimSuffix(sum, " New answer: ") + " More ways to: "
		}
		sum += aiplug.Quote(an.body)
		var ways []string
		for _, w := range an.ways {
			s := w.page.Name
			if w.hint != "" {
				s += " (" + w.hint + ")"
			}
			ways = append(ways, s)
		}
		if len(ways) > 0 {
			sum += ", given away by " + strings.Join(ways, "; ")
		}
		sum += "."
	}
	return aiplug.Plan{Summary: sum, Warnings: d.warnings}
}

// Apply writes the block. A step that fails takes back the ones before it, so
// half a mystery is never left on the board.
func (k *AI) Apply(ctx context.Context, campaignID string, a aiplug.Actor, r aiplug.Record) (err error) {
	d, err := k.draft(ctx, campaignID, a, r)
	if err != nil {
		return err
	}
	v := aiViewer(a)
	var undo []func()
	defer func() {
		if err != nil {
			for i := len(undo) - 1; i >= 0; i-- {
				undo[i]()
			}
		}
	}()
	id := d.id
	if id == 0 {
		if id, err = k.svc.AddMystery(ctx, campaignID, v, d.title); err != nil {
			return err
		}
		undo = append(undo, func() { _ = k.svc.RemoveMystery(ctx, campaignID, v, id) })
	}
	for _, an := range d.answers {
		aid := an.id
		if aid == 0 {
			if aid, err = k.svc.AddAnswer(ctx, campaignID, v, id, an.body); err != nil {
				return err
			}
			undo = append(undo, func() { _ = k.svc.RemoveAnswer(ctx, campaignID, v, aid) })
		}
		for _, w := range an.ways {
			if w.page.ID == "" {
				return apperror.NewBadRequest(fmt.Sprintf("there is no page called %q", w.page.Name))
			}
			hint := w.hint
			wid, werr := k.svc.AddWay(ctx, campaignID, v, aid, WayInput{Page: w.page.ID, Hint: &hint})
			if werr != nil {
				return werr
			}
			undo = append(undo, func() { _ = k.svc.RemoveWay(ctx, campaignID, v, wid) })
		}
	}
	return nil
}

// Export is empty: the mysteries are secrets, read by asking for them.
func (*AI) Export(context.Context, string, aiplug.Actor) (string, error) { return "", nil }

// ---- undo ----

// aiBefore is what was on the board before a block: nothing of the words, only
// which rows were there.
type aiBefore struct {
	Mystery int64   `json:"mystery"` // 0 when the block made it
	Rows    []int64 `json:"rows"`    // answers
	Ways    []int64 `json:"ways"`
}

func (k *AI) titled(ctx context.Context, campaignID string, a aiplug.Actor, title string) (*MysteryView, error) {
	view, err := k.board(ctx, campaignID, a)
	if err != nil {
		return nil, err
	}
	for i := range view.Mysteries {
		if aiplug.SameName(view.Mysteries[i].Title, title) {
			return &view.Mysteries[i], nil
		}
	}
	return nil, nil
}

func (k *AI) Before(ctx context.Context, campaignID string, a aiplug.Actor, r aiplug.Record) (*aiplug.Snapshot, error) {
	title := strings.Join(strings.Fields(r.Name), " ")
	m, err := k.titled(ctx, campaignID, a, title)
	if err != nil {
		return nil, err
	}
	var was aiBefore
	if m != nil {
		was.Mystery = m.ID
		for _, an := range m.Answers {
			was.Rows = append(was.Rows, an.ID)
			for _, w := range an.Ways {
				was.Ways = append(was.Ways, w.ID)
			}
		}
	}
	data, err := json.Marshal(was)
	if err != nil {
		return nil, err
	}
	// A question can be longer than a target may be, so its hash stands in.
	return &aiplug.Snapshot{Target: aiplug.Hash(strings.ToLower(title))[:32], Name: title, Data: string(data)}, nil
}

func (k *AI) Fingerprint(ctx context.Context, campaignID string, a aiplug.Actor, s aiplug.Snapshot) (string, error) {
	m, err := k.titled(ctx, campaignID, a, s.Name)
	if err != nil {
		return "", err
	}
	if m == nil {
		return "", apperror.NewNotFound("that mystery is gone")
	}
	type row struct {
		ID         int64
		Body, Told string
		Found      bool
		Ways       []Way
	}
	var rows []row
	for _, an := range m.Answers {
		x := row{ID: an.ID, Body: an.Body, Told: an.Told, Found: an.FoundAt != nil}
		for _, w := range an.Ways {
			x.Ways = append(x.Ways, w.Way)
		}
		rows = append(rows, x)
	}
	return aiplug.Hash([]any{m.ID, m.Title, rows}), nil
}

// Restore takes off what the block added and nothing else.
func (k *AI) Restore(ctx context.Context, campaignID string, a aiplug.Actor, s aiplug.Snapshot) error {
	var was aiBefore
	if err := json.Unmarshal([]byte(s.Data), &was); err != nil {
		return apperror.NewInternal(fmt.Errorf("mysteries: reading what was kept: %w", err))
	}
	m, err := k.titled(ctx, campaignID, a, s.Name)
	if err != nil || m == nil {
		return err
	}
	v := aiViewer(a)
	if was.Mystery == 0 {
		return k.svc.RemoveMystery(ctx, campaignID, v, m.ID)
	}
	rows, ways := idSet(was.Rows), idSet(was.Ways)
	for _, an := range m.Answers {
		if !rows[an.ID] {
			if err := k.svc.RemoveAnswer(ctx, campaignID, v, an.ID); err != nil {
				return err
			}
			continue
		}
		for _, w := range an.Ways {
			if !ways[w.ID] {
				if err := k.svc.RemoveWay(ctx, campaignID, v, w.ID); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func idSet(ids []int64) map[int64]bool {
	out := make(map[int64]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out
}
