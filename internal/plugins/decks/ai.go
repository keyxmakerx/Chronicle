package decks

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// AI is the card decks' part of the AI engine (aiplug, ADR-071): the `deck`
// and `card` blocks an AI can ask to write and the `decks` lookup. Every read
// and write goes through Service, so the Director-only rules, the sight rules
// the screens already obey and the one check of a card's tests are the
// service's own; this file words them for a review screen and decides nothing
// a screen would not.
type AI struct {
	deck *deckKind
	card *cardKind
	look *decksLookup
}

// PageFinder finds a page by the name an AI wrote. It is implemented in
// internal/app over the entities service, so decks imports no other plugin.
type PageFinder interface {
	// FindPage is the page's id and stored name, ok false when there is none.
	FindPage(ctx context.Context, campaignID, name string) (id, stored string, ok bool, err error)
}

// NewAI builds the AI part. on reports whether the campaign has the Card
// decks add-on switched on: the service does not ask, because its routes are
// gated where they are mounted.
func NewAI(svc Service, pages PageFinder, on func(ctx context.Context, campaignID string) bool) *AI {
	c := &aiCore{svc: svc, pages: pages, on: on}
	return &AI{deck: &deckKind{c}, card: &cardKind{c}, look: &decksLookup{c}}
}

// Kinds are the blocks, deck first so a card row of the same paste can name it.
func (a *AI) Kinds() []aiplug.Kind { return []aiplug.Kind{a.deck, a.card} }

// Lookup is the `decks` lookup, also a tool on a connected AI app.
func (a *AI) Lookup() aiplug.Lookup { return a.look }

var (
	_ aiplug.Kind    = (*deckKind)(nil)
	_ aiplug.Briefed = (*deckKind)(nil)
	_ aiplug.Staged  = (*deckKind)(nil)
	_ aiplug.Kind    = (*cardKind)(nil)
	_ aiplug.Briefed = (*cardKind)(nil)
	_ aiplug.Lookup  = (*decksLookup)(nil)
)

// aiCore is what the two kinds and the lookup share.
type aiCore struct {
	svc   Service
	pages PageFinder
	on    func(ctx context.Context, campaignID string) bool
}

// directorViewer is the actor as the service sees a Director. Plan and Apply
// reach it only after CanAuthorDmOnly, so the role is never claimed for
// someone who is not one.
func directorViewer(a aiplug.Actor) Viewer {
	return Viewer{UserID: a.UserID, MemberRole: permissions.RoleOwner, VisibilityRole: a.Role, Director: true}
}

// gate is the refusal that comes before anything is read: the add-on is off,
// or the key is not a Director's. "" lets the row go on.
func (c *aiCore) gate(ctx context.Context, campaignID string, a aiplug.Actor) string {
	if !c.on(ctx, campaignID) {
		return "Card decks are switched off in this campaign"
	}
	if !a.CanAuthorDmOnly() {
		return "only the Director changes card decks"
	}
	return ""
}

// deckNamed is the campaign's deck of that name, nil when there is none. Two
// of one name is refused, so a change never lands on the wrong deck.
func (c *aiCore) deckNamed(ctx context.Context, campaignID string, v Viewer, name string) (*DirectorDeck, error) {
	view, err := c.svc.List(ctx, campaignID, v)
	if err != nil {
		return nil, err
	}
	list, ok := view.(DirectorList)
	if !ok {
		return nil, aiplug.BadRequestf("the decks could not be read")
	}
	var hits []DirectorDeck
	for _, d := range list.Decks {
		if aiplug.SameName(d.Name, name) {
			hits = append(hits, d)
		}
	}
	switch len(hits) {
	case 0:
		return nil, nil
	case 1:
		return &hits[0], nil
	}
	return nil, aiplug.BadRequestf("more than one deck is called %s", aiplug.Quote(name))
}

// ---- keys ----------------------------------------------------------------

// aiKey makes a key comparable: case, underscores, hyphens and spaces do not
// matter, so `others_see`, `othersSee` and `OthersSee` are one key, and the
// workshop's own camelCase names work as well as the block's snake_case.
func aiKey(k string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(k) {
		if r == '_' || r == '-' || r == ' ' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// aiAliases are spellings an AI is likely to use for a key.
var aiAliases = map[string]string{"backcolor": "backcolour"}

// aiEngineKeys are the front-matter keys the engine itself reads.
var aiEngineKeys = map[string]bool{"kind": true, "action": true, "name": true, "reason": true}

// What the AI never does, said once. A refused key is named in the plan, so
// the Director sees why the row stopped rather than a key quietly ignored.
const (
	whyNext  = "which card comes up next and which is kept for last are chosen in the deck workshop"
	whyMoves = "moving a card (draw, deal, play, shuffle, gather) is done at the table, never by the AI"
)

var aiRefused = map[string]string{
	"next": whyNext, "last": whyNext, "nextcard": whyNext, "lastcard": whyNext, "comesupnext": whyNext, "keptforlast": whyNext,
	"nextcardid": whyNext, "lastcardid": whyNext,
	"draw": whyMoves, "deal": whyMoves, "dealcard": whyMoves, "play": whyMoves, "shuffle": whyMoves, "gather": whyMoves,
	"putback": whyMoves, "takeback": whyMoves, "takeoff": whyMoves, "show": whyMoves, "approve": whyMoves, "another": whyMoves,
	"keep": whyMoves,
}

// aiNormalise returns the record with its keys normalised and aliases folded,
// refusing a key the AI may not set and a key this kind does not take. An
// unknown key is refused by name because a quietly ignored key could be a
// rule the AI believes it set.
func aiNormalise(r aiplug.Record, label string, own map[string]bool) (aiplug.Record, error) {
	raw := make([]string, 0, len(r.Fields))
	for k := range r.Fields {
		raw = append(raw, k)
	}
	sort.Strings(raw)
	for _, k := range raw {
		if why := aiRefused[aiKey(k)]; why != "" {
			return r, aiplug.BadRequestf("`%s` is not something the AI sets: %s", k, why)
		}
	}
	f := make(map[string]any, len(raw))
	seen := map[string]string{}
	for _, k := range raw {
		n := aiKey(k)
		if a, ok := aiAliases[n]; ok {
			n = a
		}
		if !own[n] && !aiEngineKeys[n] {
			return r, aiplug.BadRequestf("`%s` is not a key a %s block takes", k, label)
		}
		if prev, dup := seen[n]; dup {
			return r, aiplug.BadRequestf("`%s` and `%s` are the same key; write one", prev, k)
		}
		seen[n] = k
		f[n] = r.Fields[k]
	}
	r.Fields = f
	return r, nil
}

// aiText reads a text key; nil when absent. A key written with no value
// clears where clearing means something, and is refused where it does not.
func aiText(r aiplug.Record, key, show string, clearable bool) (*string, error) {
	v, ok := r.Fields[key]
	if !ok {
		return nil, nil
	}
	switch v.(type) {
	case nil:
		if !clearable {
			return nil, aiplug.BadRequestf("%s needs a value", show)
		}
		return ptr2(""), nil
	case map[string]any, map[any]any, []any:
		return nil, aiplug.BadRequestf("%s must be plain text", show)
	}
	s := r.Str(key)
	return &s, nil
}

// aiYesNo reads a yes or no; anything else is refused rather than read as no.
func aiYesNo(r aiplug.Record, key, show string) (*bool, error) {
	v, ok := r.Fields[key]
	if !ok {
		return nil, nil
	}
	switch t := v.(type) {
	case bool:
		return &t, nil
	case string:
		switch strings.ToLower(strings.TrimSpace(t)) {
		case "true", "yes", "on":
			return ptr2(true), nil
		case "false", "no", "off":
			return ptr2(false), nil
		}
	}
	return nil, aiplug.BadRequestf("%s must be yes or no", show)
}

// jsonable turns YAML's map[any]any, which encoding/json refuses, into
// map[string]any, all the way down.
func jsonable(v any) any {
	switch t := v.(type) {
	case map[any]any:
		m := make(map[string]any, len(t))
		for k, x := range t {
			m[fmt.Sprint(k)] = jsonable(x)
		}
		return m
	case map[string]any:
		m := make(map[string]any, len(t))
		for k, x := range t {
			m[k] = jsonable(x)
		}
		return m
	case []any:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = jsonable(x)
		}
		return out
	}
	return v
}

// ---- staging: a card may name a deck an earlier row of the paste makes ------

// stagedDeck is what a deck row that planned cleanly will make, as much as a
// card row needs to be checked against it.
type stagedDeck struct {
	Name   string
	Kind   string
	Holder string
	Look   Look
}

type stagedDecksKey struct{}

func stagedName(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

// withStagedDeck returns a context that also knows the deck. The map is
// copied, so a context handed out earlier never changes.
func withStagedDeck(ctx context.Context, d stagedDeck) context.Context {
	m := map[string]stagedDeck{stagedName(d.Name): d}
	for k, v := range stagedDecks(ctx) {
		m[k] = v
	}
	return context.WithValue(ctx, stagedDecksKey{}, m)
}

func stagedDecks(ctx context.Context) map[string]stagedDeck {
	m, _ := ctx.Value(stagedDecksKey{}).(map[string]stagedDeck)
	return m
}

// ---- kind: deck -------------------------------------------------------------

type deckKind struct{ *aiCore }

func (*deckKind) Name() string  { return "deck" }
func (*deckKind) Label() string { return "Card deck" }
func (*deckKind) Brief() string {
	return "card decks: make a hero, party or event deck in one of the starting styles and change its rules and look, choose which players draw and how many draws each has left, or delete it with its cards (the review warns what players lose); which card comes up next and moving cards stay with the Director at the table"
}

// aiPick is one rule or look key a deck block takes: the key as the block
// spells it and how it lands on the service's own input types.
type aiPick struct {
	key string
	set func(s *SettingsInput, l *LookInput, v string)
}

func lookBack(l *LookInput) *BackInput {
	if l.Back == nil {
		l.Back = &BackInput{}
	}
	return l.Back
}

// aiPicks are every rule and look key, in the order a summary lists them.
// Their values are checked by the service's own lists (applySettings and
// applyLook), never by a second list here.
var aiPicks = []aiPick{
	{"draws", func(s *SettingsInput, _ *LookInput, v string) { s.Draws = &v }},
	{"knows", func(s *SettingsInput, _ *LookInput, v string) { s.Knows = &v }},
	{"others_see", func(s *SettingsInput, _ *LookInput, v string) { s.OthersSee = &v }},
	{"arrives", func(s *SettingsInput, _ *LookInput, v string) { s.Arrives = &v }},
	{"fate", func(s *SettingsInput, _ *LookInput, v string) { s.Fate = &v }},
	{"empty", func(s *SettingsInput, _ *LookInput, v string) { s.Empty = &v }},
	{"notice", func(s *SettingsInput, _ *LookInput, v string) { s.Notice = &v }},
	{"shape", func(_ *SettingsInput, l *LookInput, v string) { l.Shape = &v }},
	{"border", func(_ *SettingsInput, l *LookInput, v string) { l.Border = &v }},
	{"turn", func(_ *SettingsInput, l *LookInput, v string) { l.Turn = &v }},
	{"window", func(_ *SettingsInput, l *LookInput, v string) { l.Window = &v }},
	// The look's `name` (where a card's name sits) would collide with the
	// block's own `name`, so it is `name_position`.
	{"name_position", func(_ *SettingsInput, l *LookInput, v string) { l.Name = &v }},
	{"lettering", func(_ *SettingsInput, l *LookInput, v string) { l.Lettering = &v }},
	{"corner", func(_ *SettingsInput, l *LookInput, v string) { l.Corner = &v }},
	{"marker", func(_ *SettingsInput, l *LookInput, v string) { l.Marker = &v }},
	{"finish", func(_ *SettingsInput, l *LookInput, v string) { l.Finish = &v }},
	{"back_pattern", func(_ *SettingsInput, l *LookInput, v string) { lookBack(l).Pattern = &v }},
	{"back_sign", func(_ *SettingsInput, l *LookInput, v string) { lookBack(l).Sign = &v }},
	{"back_colour", func(_ *SettingsInput, l *LookInput, v string) { lookBack(l).Colour = &v }},
	{"back_words", func(_ *SettingsInput, l *LookInput, v string) { lookBack(l).Words = &v }},
}

func isRule(key string) bool {
	switch key {
	case "draws", "knows", "others_see", "arrives", "fate", "empty", "notice", "discard", "slip", "peek", "show_everyone":
		return true
	}
	return false
}

// deckOwn is the set of normalised keys a deck block takes.
var deckOwn = func() map[string]bool {
	m := map[string]bool{"for": true, "hero": true, "description": true, "style": true, "renameto": true, "discard": true, "slip": true, "peek": true, "showeveryone": true, "sameroom": true, "kinds": true, "fightdeal": true, "players": true}
	for _, p := range aiPicks {
		m[aiKey(p.key)] = true
	}
	return m
}()

// deckKinds maps what a block says a deck is for onto the stored kind.
var deckKinds = map[string]string{"hero": KindHero, "party": KindParty, "events": KindEvent, "event": KindEvent}

// deckEdit is what a deck block asks for, read and resolved.
type deckEdit struct {
	rename   *string
	kind     *string
	hero     *string // a page id; "" takes the deck off its hero
	heroName string
	// description is what the deck is for; "" clears it.
	description *string
	settings    *SettingsInput
	look        *LookInput
	style       *DeckStyle
	rules       []string // for the summary
	looks       []string
	// players replaces the deck's chosen players; nil leaves them be.
	players *chosenPlayers
	// sameRoom is the whole campaign's, carried by any deck's block.
	sameRoom *bool
}

// styleNamed finds a starting style by key or by name.
func styleNamed(s string) (DeckStyle, bool) {
	want := strings.ToLower(strings.Join(strings.Fields(strings.ReplaceAll(s, "-", " ")), " "))
	for _, st := range deckStyles {
		if strings.ToLower(strings.ReplaceAll(st.Key, "-", " ")) == want || strings.ToLower(st.Name) == want {
			return st, true
		}
	}
	return DeckStyle{}, false
}

func styleKeys() string {
	keys := make([]string, 0, len(deckStyles))
	for _, s := range deckStyles {
		keys = append(keys, s.Key)
	}
	return strings.Join(keys, ", ")
}

// kindDefs reads the `kinds` list strictly: a key a kind does not have is
// refused by name.
func kindDefs(v any) ([]KindDef, error) {
	items, ok := jsonable(v).([]any)
	if v != nil && !ok {
		return nil, aiplug.BadRequestf("kinds must be a list of {key, name, colour, sign}")
	}
	out := make([]KindDef, 0, len(items))
	for i, it := range items {
		raw, err := json.Marshal(it)
		if err != nil {
			return nil, aiplug.BadRequestf("kinds: entry %d can't be read", i+1)
		}
		dec := json.NewDecoder(strings.NewReader(string(raw)))
		dec.DisallowUnknownFields()
		var kd KindDef
		if err := dec.Decode(&kd); err != nil {
			if rest, found := strings.CutPrefix(err.Error(), "json: unknown field "); found {
				return nil, aiplug.BadRequestf("kinds: entry %d has no key %s; a kind has key, name, colour and sign", i+1, rest)
			}
			return nil, aiplug.BadRequestf("kinds: entry %d must be {key, name, colour, sign}", i+1)
		}
		out = append(out, kd)
	}
	return out, nil
}

// parse reads a deck block's keys. The hero page is found by name; every
// other value is only carried, for the service's own lists to check.
func (k *deckKind) parse(ctx context.Context, campaignID string, v Viewer, r aiplug.Record) (deckEdit, error) {
	var e deckEdit
	var err error
	if e.rename, err = aiText(r, "renameto", "rename_to", false); err != nil {
		return e, err
	}
	if e.rename != nil && *e.rename == "" {
		e.rename = nil
	}
	if d, err := aiText(r, "description", "description", true); err != nil {
		return e, err
	} else if d != nil {
		// The service's own words and limit, from the function its writes run.
		s, err := plainText("the description", *d, MaxDescriptionChars)
		if err != nil {
			return e, err
		}
		if strings.EqualFold(s, "none") {
			s = ""
		}
		e.description = &s
	}
	if s, err := aiText(r, "for", "for", false); err != nil {
		return e, err
	} else if s != nil {
		kind, ok := deckKinds[aiKey(*s)]
		if !ok {
			return e, aiplug.BadRequestf("for: %q is not hero, party or events", *s)
		}
		e.kind = &kind
	}
	if h, err := aiText(r, "hero", "hero", true); err != nil {
		return e, err
	} else if h != nil {
		if name := strings.TrimSpace(*h); name == "" || strings.EqualFold(name, "none") {
			e.hero = ptr2("")
		} else {
			id, stored, ok, err := k.pages.FindPage(ctx, campaignID, name)
			if err != nil {
				return e, err
			}
			if !ok {
				return e, aiplug.BadRequestf("no page called %q for the hero", name)
			}
			e.hero, e.heroName = &id, stored
		}
	}
	var in SettingsInput
	var look LookInput
	for _, p := range aiPicks {
		v, err := aiText(r, aiKey(p.key), p.key, false)
		if err != nil {
			return e, err
		}
		if v == nil {
			continue
		}
		p.set(&in, &look, *v)
		if isRule(p.key) {
			e.rules = append(e.rules, p.key+" "+*v)
		} else {
			e.looks = append(e.looks, p.key+" "+*v)
		}
	}
	if d, err := aiYesNo(r, "discard", "discard"); err != nil {
		return e, err
	} else if d != nil {
		in.Discard = d
		e.rules = append(e.rules, fmt.Sprintf("discard %t", *d))
	}
	if d, err := aiYesNo(r, "slip", "slip"); err != nil {
		return e, err
	} else if d != nil {
		in.Slip = d
		e.rules = append(e.rules, fmt.Sprintf("slip %t", *d))
	}
	for _, b := range []struct {
		key string
		dst **bool
	}{{"peek", &in.Peek}, {"show_everyone", &in.ShowAll}} {
		if d, err := aiYesNo(r, aiKey(b.key), b.key); err != nil {
			return e, err
		} else if d != nil {
			*b.dst = d
			e.rules = append(e.rules, fmt.Sprintf("%s %t", b.key, *d))
		}
	}
	if d, err := aiYesNo(r, "sameroom", "same_room"); err != nil {
		return e, err
	} else if d != nil {
		e.sameRoom = d
	}
	if r.Has("fightdeal") {
		// The range is the service's own (applySettings); this only reads a
		// whole number so a word is refused by name rather than as a type.
		n, ok, err := r.Int("fightdeal")
		if err != nil {
			return e, err
		}
		if !ok {
			return e, aiplug.BadRequestf("fight_deal needs a whole number, 0 to %d", MaxFightDeal)
		}
		in.FightDeal = &n
		e.rules = append(e.rules, fmt.Sprintf("fight_deal %d", n))
	}
	if r.Has("kinds") {
		kinds, err := kindDefs(r.Fields["kinds"])
		if err != nil {
			return e, err
		}
		look.Kinds = kinds
		e.looks = append(e.looks, fmt.Sprintf("%d card %s", len(kinds), plural(len(kinds), "kind", "kinds")))
	}
	if s, err := aiText(r, "style", "style", false); err != nil {
		return e, err
	} else if s != nil {
		st, ok := styleNamed(*s)
		if !ok {
			return e, aiplug.BadRequestf("style: %q is not one of %s", *s, styleKeys())
		}
		e.style = &st
	}
	if r.Has("players") {
		cp, err := k.readPlayers(ctx, campaignID, v, r.Fields["players"])
		if err != nil {
			return e, err
		}
		e.players = &cp
	}
	if in != (SettingsInput{}) {
		e.settings = &in
	}
	if look.Shape != nil || look.Border != nil || look.Turn != nil || look.Window != nil || look.Name != nil || look.Lettering != nil ||
		look.Corner != nil || look.Marker != nil || look.Finish != nil || look.Back != nil || look.Kinds != nil {
		e.look = &look
	}
	return e, nil
}

// styledLook is the look a block asks for: the style fills it first and the
// single look keys written beside it override.
func (e deckEdit) styledLook() *LookInput {
	if e.style == nil {
		return e.look
	}
	base := e.style.LookInput()
	if e.look == nil {
		return &base
	}
	o := *e.look
	pick := func(dst **string, v *string) {
		if v != nil {
			*dst = v
		}
	}
	pick(&base.Shape, o.Shape)
	pick(&base.Border, o.Border)
	pick(&base.Turn, o.Turn)
	pick(&base.Window, o.Window)
	pick(&base.Name, o.Name)
	pick(&base.Lettering, o.Lettering)
	pick(&base.Corner, o.Corner)
	pick(&base.Marker, o.Marker)
	pick(&base.Finish, o.Finish)
	if o.Back != nil {
		b := *base.Back
		pick(&b.Pattern, o.Back.Pattern)
		pick(&b.Sign, o.Back.Sign)
		pick(&b.Colour, o.Back.Colour)
		pick(&b.Words, o.Back.Words)
		base.Back = &b
	}
	base.Kinds = o.Kinds
	return &base
}

// deckWork is a deck block planned: what the review shows and, when it can
// be applied, the one service call that writes it.
type deckWork struct {
	plan   aiplug.Plan
	id     string
	create *CreateDeckInput
	update *UpdateDeckInput
	staged *stagedDeck
	remove bool
	// players is written after the deck itself, so a new deck can be given
	// its players in the same block.
	players  *chosenPlayers
	sameRoom *bool
}

func refuse(msg string) deckWork { return deckWork{plan: aiplug.Plan{Error: msg}} }

func (k *deckKind) work(ctx context.Context, campaignID string, a aiplug.Actor, r aiplug.Record) deckWork {
	if msg := k.gate(ctx, campaignID, a); msg != "" {
		return refuse(msg)
	}
	if r.Action == aiplug.ActionDelete {
		return k.workDelete(ctx, campaignID, a, r)
	}
	rec, err := aiNormalise(r, "deck", deckOwn)
	if err != nil {
		return refuse(aiplug.PlanError(err))
	}
	if r.Name == "" {
		return refuse("a deck needs a name")
	}
	v := directorViewer(a)
	e, err := k.parse(ctx, campaignID, v, rec)
	if err != nil {
		return refuse(aiplug.PlanError(err))
	}
	hit, err := k.deckNamed(ctx, campaignID, v, r.Name)
	if err != nil {
		return refuse(aiplug.PlanError(err))
	}
	if r.Action == aiplug.ActionUpdate {
		return k.workUpdate(e, hit, r)
	}
	return k.workCreate(e, hit, r)
}

// workDelete plans removing a deck. A delete takes the deck's name and nothing
// else, so a pasted row cannot carry a change along with the removal.
func (k *deckKind) workDelete(ctx context.Context, campaignID string, a aiplug.Actor, r aiplug.Record) deckWork {
	keys := make([]string, 0, len(r.Fields))
	for key := range r.Fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if !aiEngineKeys[aiKey(key)] {
			return refuse("a delete takes a deck's name and nothing else; remove `" + key + "` from the block")
		}
	}
	if r.Name == "" {
		return refuse("a deck needs a name")
	}
	hit, err := k.deckNamed(ctx, campaignID, directorViewer(a), r.Name)
	if err != nil {
		return refuse(aiplug.PlanError(err))
	}
	if hit == nil {
		return refuse("no deck called " + aiplug.Quote(r.Name))
	}
	// The list's counts are copies by zone: their sum is every card the deck
	// holds as players count them, and hands plus the table are what players
	// lose with it.
	c := hit.Counts
	total := c.Pile + c.Shown + c.Hand + c.Play + c.Used + c.Gone
	held := c.Hand + c.Play
	s := fmt.Sprintf("deletes the deck %s for good: %d %s, %d of them in hands or on the table",
		aiplug.Quote(hit.Name), total, plural(total, "card", "cards"), held)
	return deckWork{plan: aiplug.Plan{Summary: s, Warnings: []string{
		"Deleting this deck removes its cards and anything players hold from it.",
		"This cannot be undone.",
	}, Seen: aiplug.Hash(struct {
		ID      string
		Version int
		Counts  ZoneCounts
	}{hit.ID, hit.Version, hit.Counts})}, id: hit.ID, remove: true}
}

func (k *deckKind) workCreate(e deckEdit, hit *DirectorDeck, r aiplug.Record) deckWork {
	if hit != nil {
		return refuse("a deck called " + aiplug.Quote(r.Name) + " already exists; use action: update")
	}
	if e.kind == nil {
		return refuse("a deck needs `for`: hero, party or events")
	}
	kind := *e.kind
	switch {
	case kind == KindHero && (e.hero == nil || *e.hero == ""):
		return refuse("a hero deck needs `hero`, the page name of the hero it is for")
	case kind != KindHero && e.hero != nil && *e.hero != "":
		return refuse("only a hero deck belongs to a hero page")
	}
	// The service's own words, from the functions its Create runs.
	name, err := plainText("the deck's name", r.Name, MaxNameChars)
	if err != nil {
		return refuse(aiplug.PlanError(err))
	}
	if err := validKind(kind); err != nil {
		return refuse(aiplug.PlanError(err))
	}
	if _, err := applySettings(defaultSettings(kind), e.settings); err != nil {
		return refuse(aiplug.PlanError(err))
	}
	li := e.styledLook()
	look, err := applyLook(defaultLook(), li)
	if err != nil {
		return refuse(aiplug.PlanError(err))
	}
	in := CreateDeckInput{Name: name, Kind: kind, Settings: e.settings, Look: li}
	holder := ""
	if e.hero != nil {
		holder = *e.hero
		in.HolderEntityID = holder
	}
	s := fmt.Sprintf("makes the %s deck %s", deckNoun(kind), aiplug.Quote(name))
	if e.heroName != "" {
		s += " for " + e.heroName
	}
	if e.description != nil && *e.description != "" {
		in.Description = *e.description
		s += ", described as " + aiplug.Quote(in.Description)
	}
	if e.style != nil {
		s += ", in the " + e.style.Name + " style"
	}
	if len(e.rules) > 0 {
		s += "; rules: " + strings.Join(e.rules, ", ")
	}
	if len(e.looks) > 0 {
		s += "; look: " + strings.Join(e.looks, ", ")
	}
	var warns []string
	if e.players != nil {
		s += "; " + e.players.words()
		draws := defaultSettings(kind).Draws
		if e.settings != nil && e.settings.Draws != nil {
			draws = *e.settings.Draws
		}
		warns = e.players.warnings(draws)
	}
	if e.sameRoom != nil {
		s += "; " + roomWords(*e.sameRoom)
	}
	return deckWork{plan: aiplug.Plan{Summary: s, Warnings: warns}, create: &in, players: e.players, sameRoom: e.sameRoom,
		staged: &stagedDeck{Name: name, Kind: kind, Holder: holder, Look: look}}
}

func (k *deckKind) workUpdate(e deckEdit, hit *DirectorDeck, r aiplug.Record) deckWork {
	if hit == nil {
		return refuse("no deck called " + aiplug.Quote(r.Name))
	}
	in := UpdateDeckInput{Version: patch.Of(hit.Version)}
	var parts []string
	var warns []string
	if e.rename != nil {
		in.Name = patch.Of(*e.rename)
		parts = append(parts, "renames it to "+aiplug.Quote(*e.rename))
	}
	if e.description != nil && *e.description != hit.Description {
		in.Description = patch.Of(*e.description)
		if *e.description == "" {
			parts = append(parts, "clears its description")
		} else {
			parts = append(parts, "describes it as "+aiplug.Quote(*e.description))
		}
	}
	kind := hit.Kind
	if e.kind != nil {
		kind = *e.kind
		in.Kind = patch.Of(kind)
		parts = append(parts, "makes it "+say(deckKindWords, kind))
		if kind != hit.Kind {
			warns = append(warns, "Who a deck is for decides which players can see it and its used cards.")
		}
	}
	holder := hit.HolderEntityID
	if e.hero != nil {
		holder = *e.hero
		if holder == "" {
			in.HolderEntityID = patch.Null[string]()
			parts = append(parts, "takes it off its hero")
		} else {
			in.HolderEntityID = patch.Of(holder)
			parts = append(parts, "for "+e.heroName)
		}
	}
	if kind != KindHero && holder != "" {
		return refuse("only a hero deck belongs to a hero page; add `hero: none` to take it off its hero")
	}
	if e.settings != nil {
		if _, err := applySettings(hit.Settings, e.settings); err != nil {
			return refuse(aiplug.PlanError(err))
		}
		in.Settings = patch.Of(*e.settings)
		parts = append(parts, "rules: "+strings.Join(e.rules, ", "))
		if e.settings.Peek != nil || e.settings.ShowAll != nil {
			warns = append(warns, "This changes who can see the face of a card a player holds.")
		}
		if e.settings.Knows != nil || e.settings.OthersSee != nil {
			warns = append(warns, "This changes what players are told about the pile or about each other's cards.")
		}
	}
	if li := e.styledLook(); li != nil {
		if _, err := applyLook(hit.Look, li); err != nil {
			return refuse(aiplug.PlanError(err))
		}
		in.Look = patch.Of(*li)
		if e.style != nil {
			parts = append(parts, "applies the "+e.style.Name+" style")
			warns = append(warns, "A style replaces the eleven look choices; the card kinds and the back's words stay.")
		}
		if len(e.looks) > 0 {
			parts = append(parts, "look: "+strings.Join(e.looks, ", "))
		}
	}
	var upd *UpdateDeckInput
	if len(parts) > 0 {
		upd = &in
	}
	if e.players != nil {
		parts = append(parts, e.players.words())
		draws := hit.Settings.Draws
		if e.settings != nil && e.settings.Draws != nil {
			draws = *e.settings.Draws
		}
		warns = append(warns, e.players.warnings(draws)...)
	}
	if e.sameRoom != nil {
		parts = append(parts, roomWords(*e.sameRoom))
	}
	if len(parts) == 0 {
		return refuse("nothing to change: name a key to change")
	}
	return deckWork{plan: aiplug.Plan{Summary: "changes the deck " + aiplug.Quote(hit.Name) + ": " + strings.Join(parts, "; "), Warnings: warns},
		id: hit.ID, update: upd, players: e.players, sameRoom: e.sameRoom}
}

func roomWords(same bool) string {
	if same {
		return "for the whole campaign: everyone plays in the same room, so no deck offers peeking"
	}
	return "for the whole campaign: not everyone plays in the same room, so decks that allow peeking offer it"
}

func deckNoun(kind string) string {
	if kind == KindEvent {
		return "event"
	}
	return kind
}

func (k *deckKind) Plan(ctx context.Context, campaignID string, a aiplug.Actor, r aiplug.Record) aiplug.Plan {
	return k.work(ctx, campaignID, a, r).plan
}

// Stage notes the deck a clean create row will make, so a card row after it
// in the same paste is checked against it. Commit applies rows in order, so
// by then the deck exists.
func (k *deckKind) Stage(ctx context.Context, campaignID string, a aiplug.Actor, r aiplug.Record) context.Context {
	if r.Action != aiplug.ActionCreate {
		return ctx
	}
	if w := k.work(ctx, campaignID, a, r); w.plan.Error == "" && w.staged != nil {
		return withStagedDeck(ctx, *w.staged)
	}
	return ctx
}

// Apply re-plans, because the campaign may have changed since review, then
// writes through the service as a Director.
func (k *deckKind) Apply(ctx context.Context, campaignID string, a aiplug.Actor, r aiplug.Record) error {
	w := k.work(ctx, campaignID, a, r)
	if w.plan.Error != "" {
		return apperror.NewBadRequest(w.plan.Error)
	}
	v := directorViewer(a)
	if w.remove {
		// The owner said yes to this deck as it was reviewed; one that has since
		// gained cards or had a card move is a different removal. An empty Seen
		// fails closed.
		if r.Seen == "" || r.Seen != w.plan.Seen {
			return apperror.NewBadRequest("this deck changed since its removal was reviewed; nothing was removed. Ask for the change again to review it as it is now.")
		}
		return k.svc.Delete(ctx, campaignID, w.id, v)
	}
	var dv DeckView
	var err error
	switch {
	case w.create != nil:
		dv, err = k.svc.Create(ctx, campaignID, v, *w.create)
	case w.update != nil:
		dv, err = k.svc.Update(ctx, campaignID, w.id, v, *w.update)
	default:
		dv, err = k.svc.Get(ctx, campaignID, w.id, v)
	}
	if err != nil {
		return err
	}
	if w.sameRoom != nil {
		if err := k.svc.SetSameRoom(ctx, campaignID, v, *w.sameRoom); err != nil {
			return err
		}
	}
	if w.players == nil {
		return nil
	}
	// The players go on the deck as just written, at its new version, so a
	// change made in between is never overwritten.
	d, ok := dv.(DirectorDeck)
	if !ok {
		return apperror.NewBadRequest("the deck could not be read back to choose its players")
	}
	if _, err = k.svc.SetPlayers(ctx, campaignID, d.ID, v, SetPlayersInput{Version: d.Version, Players: w.players.list}); err != nil {
		// The deck itself is already written; say so, so the owner knows to
		// ask again for the players only.
		return apperror.NewBadRequest("the deck " + aiplug.Quote(d.Name) + " was saved, but its players were not: " + aiplug.PlanError(err) + ". Ask for the players again.")
	}
	return nil
}

// Export is empty: decks are read with `what: decks`, which also says what
// the Director may not ask the AI to change (the deck block's format says so).
func (*deckKind) Export(context.Context, string, aiplug.Actor) (string, error) { return "", nil }

func (*deckKind) Doc() string {
	return fmt.Sprintf("A deck of cards, matched by `name`. Keys: `for` (hero, party or events; needed to make one), `hero` (the page name of a hero deck's hero, needed for a hero deck; `none` takes a deck off its hero), `description` (one line on what the deck is for, at most %d characters; only Directors read it, and `none` clears it), `style` (a starting look: %s; it fills the whole look first and the single look keys below then override it), `rename_to`. Rules, each with the values the deck workshop offers: `knows` (what a player who sees the deck may know: %s), `others_see` (what others see of a card dealt to one hero: %s), `arrives` (how a card dealt to a hero lands: %s), `fate` (where a played card goes: %s), `empty` (a draw from an empty pile: %s), `discard` (yes or no, may players discard from their own hand), `slip` (yes or no, may players hand a card from their hand to another hero), `peek` (yes or no, may players look at a face-down card they hold without turning it over; the Director sees who did), `show_everyone` (yes or no, does a card a player shows reach every player in the campaign rather than only those with the deck), `fight_deal` (how many cards from this deck each hero holds when a fight starts, 0 to %d; 0 deals none), `notice` (how loudly a card's moment tells the Director: %s). Look: `shape` (%s), `border` (%s), `turn` (%s), `window` (%s), `name_position` (%s), `lettering` (%s), `corner` (the corner mark: %s), `marker` (%s), `finish` (%s), `back_pattern` (%s), `back_sign` (%s), `back_colour` (a palette colour: %s; empty is the campaign's colour), `back_words` (at most %d characters), and `kinds`, a list of `{key, name, colour, sign}` that replaces the deck's whole list (at most %d; the key is lowercase letters, digits and hyphens, the sign is one of %s). `draws` (who draws from the deck: %s) and `players`, the players chosen to draw for themselves, which replaces the deck's whole list: each entry is a player (their name, or the name of the hero page they play) or `{player, draws_left}`, where `draws_left` is 0 to %d and left out means no limit; `players: []` clears the list. A Director is never chosen, since they already draw from every deck, and chosen players draw only while `draws` is players. `same_room` (yes or no) is for the whole campaign, whichever deck's block carries it: the group plays in one room, so no deck offers peeking. On update only the keys written change. The AI does not choose which card comes up next or is kept for last, or move a card (draw, deal, play, shuffle, gather): a block naming any of these is refused, and those are done in the deck workshop and at the table. `action: delete` removes the deck named by `name` and takes no other key; the review line says how many cards go and how many are in hands or on the table, warns that the deck's cards and anything players hold from it go with it and that this cannot be undone, and nothing is removed until the owner says yes. The AI never deals, draws, plays, shuffles or gathers, and it does not remove a single card. Cards go in `card` blocks.\n\n```\n---\nkind: deck\nname: Omens\nfor: events\nstyle: iron-omens\nknows: count\nfate: used\nborder: metal\nkinds:\n  - {key: bane, name: Bane, colour: rose}\n---\n```",
		MaxDescriptionChars, styleKeys(), strings.Join(knowsValues, ", "), strings.Join(othersSeeValues, ", "), strings.Join(arrivesValues, ", "),
		strings.Join(fateValues, ", "), strings.Join(emptyValues, ", "), MaxFightDeal, strings.Join(noticeValues, ", "),
		strings.Join(shapeValues, ", "), strings.Join(borderValues, ", "), strings.Join(turnValues, ", "), strings.Join(windowValues, ", "),
		strings.Join(nameValues, ", "), strings.Join(letteringValues, ", "), strings.Join(cornerValues, ", "), strings.Join(markerValues, ", "),
		strings.Join(finishValues, ", "), strings.Join(patternValues, ", "), strings.Join(backSignValues, ", "), strings.Join(Palette, ", "),
		MaxBackWordsChars, MaxKinds, strings.Join(signValues, ", "), strings.Join(drawsValues, ", "), MaxDraws)
}
