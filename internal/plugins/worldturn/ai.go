package worldturn

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// AIKind is the block an AI drafts a faction's plans with.
const AIKind = "faction-plan"

// AI is the world turn's part of the AI engine (aiplug, ADR-071): the
// `world-turn` lookup and the `faction-plan` block. A block fills in what a
// faction means to do. It never takes a turn, ticks a clock or posts news:
// news waits on its move until the Director keeps the turn it comes up in.
type AI struct {
	svc   Service
	pages aiplug.PageFinder
}

// NewAI builds the world turn's AI part over its service.
func NewAI(svc Service, pages aiplug.PageFinder) *AI { return &AI{svc: svc, pages: pages} }

var (
	_ aiplug.Kind     = (*AI)(nil)
	_ aiplug.Briefed  = (*AI)(nil)
	_ aiplug.Lookup   = (*AI)(nil)
	_ aiplug.Undoable = (*AI)(nil)
)

const (
	aiDirectorsOnly = "what the factions are planning is the Director's, so it is left out in Safe privacy and on a player's key; choose Permitted to include it"
	aiOff           = "World turn is off for this campaign; the owner can turn it on in Game & features"
)

var paceWords = map[string]string{
	PaceAlways: "moves every turn",
	PaceRoll:   fmt.Sprintf("rolls a d6 and moves on %d or more", RollNeed),
	PaceWait:   "waits, and is left out of turns",
}

func aiViewer(a aiplug.Actor) Viewer {
	return Viewer{UserID: a.UserID, Role: a.Role, Director: a.CanAuthorDmOnly()}
}

// screen is the whole card, for a Director's key only.
func (k *AI) screen(ctx context.Context, campaignID string, a aiplug.Actor) (*ScreenView, error) {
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

func (v *ScreenView) faction(entityID string) *FactionView {
	for i := range v.Factions {
		if v.Factions[i].EntityID == entityID {
			return &v.Factions[i]
		}
	}
	return nil
}

// ---- lookup ----

func (*AI) LookupInfo() aiplug.LookupInfo {
	return aiplug.LookupInfo{
		What: "world-turn", Aliases: []string{"factions", "faction-plans"}, Keys: "none",
		Brief: "what each faction wants and will do next when time passes, the turn waiting for the Director, and the news players have read (owner and co-DM only)",
		Tool: aiplug.Tool{
			Name: "world_turn", Title: "World turn", Did: "Looked at the world turn", Owner: true,
			Desc: "The factions that act when time passes: what each wants, how often it moves, its planned moves in order with the news each would bring, the turn waiting for the Director, and the news already posted for players.",
		},
	}
}

func (k *AI) Answer(ctx context.Context, campaignID string, a aiplug.Actor, _ aiplug.Record) (string, string, error) {
	const chip = "World turn"
	view, err := k.screen(ctx, campaignID, a)
	if err != nil {
		return chip, "", err
	}
	var b strings.Builder
	b.WriteString("## World turn\n\nFor Directors only, except the posted news. Plan more with the `faction-plan` block.\n\n")
	var lines []string
	if len(view.Factions) == 0 {
		lines = append(lines, "No factions yet.")
	}
	for _, f := range view.Factions {
		lines = append(lines, "### "+f.Name, "- Pace: "+paceWords[f.Pace])
		if f.Wants != "" {
			lines = append(lines, "- Wants: "+f.Wants)
		}
		if c := pick(f.Clocks, f.TrackerRef); c != nil {
			line := fmt.Sprintf("- Clock: %s, at %d", c.Name, c.Value)
			if c.Bounded {
				line += fmt.Sprintf(" of %d", c.Max)
			}
			lines = append(lines, line)
		}
		for i, m := range f.Moves {
			lines = append(lines, fmt.Sprintf("- Move %d: %s", i+1, moveWords(m.Body, m.News)))
		}
		if len(f.Moves) == 0 {
			lines = append(lines, "- No moves planned")
		}
	}
	if view.Turn != nil {
		lines = append(lines, "### Waiting for the Director")
		for _, st := range view.Turn.Steps {
			if st.Moves {
				lines = append(lines, "- "+st.Name+": "+moveWords(st.Body, st.News))
			} else {
				lines = append(lines, "- "+st.Name+": rolled and does not move")
			}
		}
	}
	if len(view.News) > 0 {
		lines = append(lines, "### News players have read")
		for _, n := range view.News {
			line := "- " + n.Body
			if n.GameLabel != "" {
				line += " (" + n.GameLabel + ")"
			}
			lines = append(lines, line)
		}
		if view.Older > 0 {
			lines = append(lines, fmt.Sprintf("- and %d older", view.Older))
		}
	}
	aiplug.WriteLines(&b, lines)
	return fmt.Sprintf("%s · %d factions", chip, len(view.Factions)), b.String(), nil
}

func moveWords(body, news string) string {
	if body == "" {
		body = "nothing planned"
	}
	if news == "" {
		return body + " (players hear nothing)"
	}
	return body + " (players will read: " + aiplug.Quote(news) + ")"
}

// ---- block ----

func (*AI) Name() string  { return AIKind }
func (*AI) Label() string { return "Faction plan" }
func (*AI) Brief() string {
	return "what a faction wants and the moves it makes as time passes, for the world turn"
}

func (*AI) Doc() string {
	return "What a faction means to do as time passes, for the Director's world turn. `name` is the faction's page; a page that isn't a faction there yet becomes one. `wants` is what they are after. `pace` is `always` (moves every turn), `roll` (rolls a d6 and moves on 4 or more) or `wait` (left out). `moves` is a list of `{does, news}` in the order they will happen: `does` is what they do, for the Director, and `news` is optional, the line players read once the Director keeps that move, so write in it only what word of mouth would carry. `wants` and `does` take 200 characters, `news` 280. Moves are added after the ones already planned; the block never changes or removes a move, takes a turn or posts news itself. Read what is there first with the `world_turn` tool (`what: world-turn`). The Director picks the clock a faction ticks.\n\n```\n---\nkind: faction-plan\nname: The Salt Guild\nwants: To own every well on the coast\npace: roll\nmoves:\n  - {does: Buys out the harbour well, news: The harbour well has a new gate and a toll}\n  - does: Bribes the reeve to lose the old deeds\n---\n```"
}

// aiDraft is what a block would change.
type aiDraft struct {
	page     aiplug.NamedPage
	cur      *FactionView // nil for a page that is not a faction yet
	in       FactionInput
	moves    []aiMove
	warnings []string
}

type aiMove struct{ does, news string }

// draft reads a block against the plans as they stand, checking every limit,
// so what the owner approves is what is written.
func (k *AI) draft(ctx context.Context, campaignID string, a aiplug.Actor, r aiplug.Record) (*aiDraft, error) {
	view, err := k.screen(ctx, campaignID, a)
	if err != nil {
		return nil, err
	}
	if r.Action == aiplug.ActionDelete {
		return nil, aiplug.BadRequestf("only the Director takes a faction out of the world turn, on the DM Screen")
	}
	d := &aiDraft{}
	if d.page, err = aiplug.Page(ctx, k.pages, campaignID, r, r.Name); err != nil {
		return nil, err
	}
	if d.page.ID != "" {
		d.cur = view.faction(d.page.ID)
	}
	if d.cur == nil && len(view.Factions) >= MaxFactions {
		return nil, aiplug.BadRequestf("a world turn holds at most %d factions", MaxFactions)
	}
	if r.Has("wants") {
		wants, err := clean(r.Str("wants"), MaxWants, "what they want")
		if err != nil {
			return nil, err
		}
		if wants == "" {
			return nil, aiplug.BadRequestf("`wants` needs words; leave it out to keep what is there")
		}
		if d.cur == nil || d.cur.Wants != wants {
			d.in.Wants = &wants
		}
	}
	if r.Has("pace") {
		pace := strings.ToLower(r.Str("pace"))
		if paceWords[pace] == "" {
			return nil, aiplug.BadRequestf("`pace` is always, roll or wait")
		}
		if d.cur == nil || d.cur.Pace != pace {
			d.in.Pace = &pace
		}
	}
	items, err := aiplug.Items(r.Fields["moves"], "moves", "does", "news")
	if err != nil {
		return nil, err
	}
	planned, had := map[string]bool{}, 0
	if d.cur != nil {
		had = len(d.cur.Moves)
		for _, m := range d.cur.Moves {
			planned[strings.ToLower(m.Body)] = true
		}
	}
	for _, it := range items {
		var m aiMove
		if m.does, err = clean(aiplug.LineOf(it, "does"), MaxMove, "a move"); err != nil {
			return nil, err
		}
		if m.does == "" {
			return nil, aiplug.BadRequestf("every entry of `moves` needs `does`")
		}
		if m.news, err = clean(aiplug.LineOf(it, "news"), MaxNews, "a line of news"); err != nil {
			return nil, err
		}
		if planned[strings.ToLower(m.does)] {
			d.warnings = append(d.warnings, aiplug.Quote(m.does)+" is planned already, so it is left as it is")
			continue
		}
		planned[strings.ToLower(m.does)] = true
		d.moves = append(d.moves, m)
	}
	if had+len(d.moves) > MaxMoves {
		return nil, aiplug.BadRequestf("a faction can plan at most %d moves", MaxMoves)
	}
	if d.cur != nil && d.in.Wants == nil && d.in.Pace == nil && len(d.moves) == 0 {
		return nil, aiplug.BadRequestf("everything in it is planned already, so there is nothing to change")
	}
	for _, m := range d.moves {
		if m.news != "" {
			d.warnings = append(d.warnings, "Players read the news once you keep the turn it comes up in, never before")
			break
		}
	}
	d.warnings = append(d.warnings, aiplug.UnknownKeyWarnings(r, aiplug.KeySet("wants", "pace", "moves"), AIKind)...)
	return d, nil
}

// seenPlan is the part a block replaces, so a change the Director made while
// reviewing is noticed and never overwritten.
func (d *aiDraft) seenPlan() string {
	if d.cur == nil || d.in.Wants == nil && d.in.Pace == nil {
		return ""
	}
	return aiplug.Hash([]string{d.cur.Wants, d.cur.Pace})
}

func (k *AI) Plan(ctx context.Context, campaignID string, a aiplug.Actor, r aiplug.Record) aiplug.Plan {
	d, err := k.draft(ctx, campaignID, a, r)
	if err != nil {
		return aiplug.Plan{Error: aiplug.PlanError(err)}
	}
	sum := fmt.Sprintf("Plan for %s, for Directors only.", d.page.Name)
	if d.cur == nil {
		sum = fmt.Sprintf("Add %s to the world turn as a faction, for Directors only.", d.page.Name)
	}
	if d.in.Wants != nil {
		sum += " Wants: " + aiplug.Quote(*d.in.Wants)
		if d.cur != nil && d.cur.Wants != "" {
			sum += " in place of " + aiplug.Quote(d.cur.Wants)
		}
		sum += "."
	}
	if d.in.Pace != nil {
		sum += " It " + paceWords[*d.in.Pace] + "."
	}
	for _, m := range d.moves {
		sum += " New move: " + moveWords(aiplug.Quote(m.does), m.news) + "."
	}
	return aiplug.Plan{Summary: sum, Warnings: d.warnings, Seen: d.seenPlan()}
}

// Apply writes the plan. A faction it only half made is taken out again.
func (k *AI) Apply(ctx context.Context, campaignID string, a aiplug.Actor, r aiplug.Record) (err error) {
	d, err := k.draft(ctx, campaignID, a, r)
	if err != nil {
		return err
	}
	if r.Seen != "" && r.Seen != d.seenPlan() {
		return apperror.NewBadRequest("the faction's plan changed while you were reviewing; check it again")
	}
	if d.page.ID == "" {
		return apperror.NewBadRequest(fmt.Sprintf("there is no page called %q", d.page.Name))
	}
	snap, err := k.Before(ctx, campaignID, a, r)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = k.Restore(ctx, campaignID, a, *snap)
		}
	}()
	v := aiViewer(a)
	if d.cur == nil {
		if err = k.svc.AddFaction(ctx, campaignID, v, d.page.ID); err != nil {
			return err
		}
	}
	if d.in.Wants != nil || d.in.Pace != nil {
		if err = k.svc.SaveFaction(ctx, campaignID, v, d.page.ID, d.in); err != nil {
			return err
		}
	}
	for _, m := range d.moves {
		if err = k.svc.AddMove(ctx, campaignID, v, d.page.ID, MoveInput{Body: &m.does, News: &m.news}); err != nil {
			return err
		}
	}
	return nil
}

// Export is empty: the plans are secrets, read by asking for them.
func (*AI) Export(context.Context, string, aiplug.Actor) (string, error) { return "", nil }

// ---- undo ----

// aiBefore is a faction before a block. Moves are only which ones were there.
type aiBefore struct {
	In    bool    `json:"in"` // false when the page was no faction yet
	Wants string  `json:"wants"`
	Pace  string  `json:"pace"`
	Moves []int64 `json:"moves"`
}

func (k *AI) Before(ctx context.Context, campaignID string, a aiplug.Actor, r aiplug.Record) (*aiplug.Snapshot, error) {
	view, err := k.screen(ctx, campaignID, a)
	if err != nil {
		return nil, err
	}
	p, err := aiplug.Page(ctx, k.pages, campaignID, aiplug.Record{}, r.Name)
	if err != nil {
		return nil, err
	}
	var was aiBefore
	if f := view.faction(p.ID); f != nil {
		was = aiBefore{In: true, Wants: f.Wants, Pace: f.Pace}
		for _, m := range f.Moves {
			was.Moves = append(was.Moves, m.ID)
		}
	}
	data, err := json.Marshal(was)
	if err != nil {
		return nil, err
	}
	return &aiplug.Snapshot{Target: p.ID, Name: p.Name, Data: string(data)}, nil
}

func (k *AI) Fingerprint(ctx context.Context, campaignID string, a aiplug.Actor, s aiplug.Snapshot) (string, error) {
	view, err := k.screen(ctx, campaignID, a)
	if err != nil {
		return "", err
	}
	f := view.faction(s.Target)
	if f == nil {
		return "", apperror.NewNotFound("that faction is gone from the world turn")
	}
	return aiplug.Hash([]any{f.Faction, f.Moves}), nil
}

// Restore puts the wants and pace back and takes off the moves the block
// added, leaving every other move alone.
func (k *AI) Restore(ctx context.Context, campaignID string, a aiplug.Actor, s aiplug.Snapshot) error {
	var was aiBefore
	if err := json.Unmarshal([]byte(s.Data), &was); err != nil {
		return apperror.NewInternal(fmt.Errorf("worldturn: reading what was kept: %w", err))
	}
	view, err := k.screen(ctx, campaignID, a)
	if err != nil {
		return err
	}
	f := view.faction(s.Target)
	if f == nil {
		return nil
	}
	v := aiViewer(a)
	if !was.In {
		return k.svc.RemoveFaction(ctx, campaignID, v, s.Target)
	}
	had := map[int64]bool{}
	for _, id := range was.Moves {
		had[id] = true
	}
	for _, m := range f.Moves {
		if !had[m.ID] {
			if err := k.svc.RemoveMove(ctx, campaignID, v, m.ID); err != nil {
				return err
			}
		}
	}
	return k.svc.SaveFaction(ctx, campaignID, v, s.Target, FactionInput{Wants: &was.Wants, Pace: &was.Pace})
}
