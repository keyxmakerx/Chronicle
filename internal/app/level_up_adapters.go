package app

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/changesource"
	"github.com/keyxmakerx/chronicle/internal/plugins/dmscreen"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/systems"
)

// levelUpEntities is the part of the entities service a level-up reads and
// writes a hero through.
type levelUpEntities interface {
	GetByID(ctx context.Context, id string) (*entities.Entity, error)
	MergeFields(ctx context.Context, entityID string, patch map[string]any) error
}

// levelUpSheetAdapter gives the DM Screen's level-up story the hero's sheet.
// The web fields door refuses `level`, so Finish writes server-side, once the
// service has checked the picks.
type levelUpSheetAdapter struct {
	entities levelUpEntities
}

var _ dmscreen.LevelUpSheet = levelUpSheetAdapter{}

func (a levelUpSheetAdapter) Hero(ctx context.Context, campaignID, entityID string) (*dmscreen.LevelUpHero, error) {
	e, err := a.entities.GetByID(ctx, entityID)
	if err != nil {
		if apperror.SafeCode(err) == 404 {
			return nil, nil
		}
		return nil, err
	}
	if e == nil || e.CampaignID != campaignID {
		return nil, nil
	}
	h := &dmscreen.LevelUpHero{ID: e.ID, Name: e.Name, Fields: e.FieldsData}
	if e.OwnerUserID != nil && entities.PlayerHolds(ctx, a.entities, e, *e.OwnerUserID) {
		h.OwnerUserID = *e.OwnerUserID
	}
	return h, nil
}

// Apply merges one patch. The owner is read again here so a page whose claim
// moved between the check and the write is never changed for the old player.
// The claim is checked against ownerID and the change is recorded as actorID's,
// so a Director's Allow is not credited to the player.
func (a levelUpSheetAdapter) Apply(ctx context.Context, campaignID, entityID, ownerID, actorID string, patch map[string]any) error {
	e, err := a.entities.GetByID(ctx, entityID)
	if err != nil {
		return err
	}
	if e == nil || e.CampaignID != campaignID || !entities.PlayerHolds(ctx, a.entities, e, ownerID) {
		return apperror.NewNotFound("that level-up is not open")
	}
	wctx := changesource.With(entities.WithActor(ctx, actorID), changesource.Source{Kind: changesource.KindWeb, UserID: actorID})
	return a.entities.MergeFields(wctx, entityID, patch)
}

// levelUpSystems names the campaign's enabled game system.
type levelUpSystems interface {
	EnabledSystem(ctx context.Context, campaignID string) systems.System
}

// levelUpEntryFinder finds a system entry by name as an actor may see it.
type levelUpEntryFinder interface {
	FindByName(ctx context.Context, campaignID, fieldKey, name string, actor systems.EntryActor) (*systems.SystemEntry, error)
}

// levelTableAdapter reads the class table's row from the hero's class entry.
// The class field is the system's own (the first of the hero-choice keys, the
// same the Foundry sync reads), and the entry is looked up as the player, so
// Director-only entries stay hidden and the story degrades.
type levelTableAdapter struct {
	sys     levelUpSystems
	entries levelUpEntryFinder
	// choices reads the pick lists, which hold the package's printed entries
	// as well as the campaign's own. Without it no numbers are added.
	choices levelUpChoices
	// linked says a hero is synced to a Foundry actor, whose own sheet works
	// its numbers out, so a level-up here leaves them to it.
	linked func(ctx context.Context, campaignID, entityID string) bool
}

// levelUpChoices reads a character field's pick list as the context's viewer.
type levelUpChoices interface {
	CharacterChoiceList(ctx context.Context, campaignID, fieldKey string) (*systems.ChoiceList, error)
}

var _ dmscreen.LevelTable = levelTableAdapter{}

func (a levelTableAdapter) classKey(ctx context.Context, campaignID string) string {
	if a.sys != nil {
		if s := a.sys.EnabledSystem(ctx, campaignID); s != nil && s.Info() != nil {
			return s.Info().CharacterPreset().HeroPickKeys()[0]
		}
	}
	return (*systems.EntityPresetDef)(nil).HeroPickKeys()[0]
}

// Row is the class table's row plus the package's own class features and
// numbers for the level. The features feed one list, so a name the table
// already gives is not given twice.
func (a levelTableAdapter) Row(ctx context.Context, campaignID string, hero dmscreen.LevelUpHero, userID string, level int) (*dmscreen.LevelRow, error) {
	row, err := a.featureRow(ctx, campaignID, hero, userID, level)
	if err != nil {
		return nil, err
	}
	row = a.addChoices(ctx, campaignID, hero, userID, level, row)
	row = a.addNumbers(ctx, campaignID, hero, userID, level, row)
	row = a.addPicks(ctx, campaignID, hero, userID, level, row)
	return a.addSums(ctx, campaignID, hero, userID, row), nil
}

// addChoices puts the abilities the package's class features give at the level
// after the row's own, and asks for the ones the player picks. Level 1 is the
// hero creator's, which asks and gives its own. A hero synced to a Foundry
// actor is left alone: Foundry's own level-up asks the same choices, and
// answering both would give the hero each one twice. A class table that asks
// its own choices at this level is the Director's word on them.
func (a levelTableAdapter) addChoices(ctx context.Context, campaignID string, hero dmscreen.LevelUpHero, userID string, level int, row *dmscreen.LevelRow) *dmscreen.LevelRow {
	if a.sys == nil || level < 2 || (row != nil && len(row.Asks) > 0) {
		return row
	}
	s := a.sys.EnabledSystem(ctx, campaignID)
	if s == nil || s.Info() == nil || s.DataProvider() == nil {
		return row
	}
	decl := s.Info().CreatorFeatures
	if !decl.Valid() || s.Info().DirectorOnly(decl.Category()) {
		return row
	}
	if hero.ID != "" && a.linked != nil && a.linked(ctx, campaignID, hero.ID) {
		return row
	}
	features, err := s.DataProvider().List(decl.Category())
	if err != nil {
		slog.Warn("class features unreadable for a level-up", "campaign", campaignID, "error", err)
		return row
	}
	lists := map[string][]systems.ReferenceItem{"feature": features}
	list := func(kind string) []systems.ReferenceItem {
		if _, ok := lists[kind]; !ok {
			lists[kind] = levelUpSkills{sys: a.sys}.list(ctx, campaignID, kind)
		}
		return lists[kind]
	}
	has := map[string]map[string]bool{}
	held := func(kind, name string) bool {
		if has[kind] == nil {
			has[kind] = map[string]bool{}
			addListNames(has[kind], hero.Fields[dmscreen.ListField(kind)])
		}
		return has[kind][wordKey(name)]
	}
	class, sub := a.classWords(ctx, campaignID, decl, hero, userID), pickWords(hero.Fields[decl.SubclassField])

	given := decl.LevelAbilities(level, features, class, sub, list("ability"))
	asks := decl.LevelChoices(level, features, class, sub, list, held)
	if row == nil {
		row = &dmscreen.LevelRow{Level: level}
	}
	for _, g := range given {
		if !held("ability", g.Name) {
			row.Gives = append(row.Gives, printedAbility(g))
		}
	}
	for _, c := range asks {
		la := dmscreen.LevelAsk{ID: c.ID, Kind: c.Kind, Count: c.Count, Distinct: true}
		for _, o := range c.Options {
			lo := dmscreen.LevelOption{Name: o.Name, Group: o.Group}
			switch c.Kind {
			case "ability":
				lo.Ability, lo.Printed = shownBookAbility(o), true
			case "feature":
				lo.Description = dmscreen.PlainRefs(o.Item.Description)
				for _, g := range decl.GrantedAbilities(o.Item, list("ability")) {
					lo.Gives = append(lo.Gives, printedAbility(g))
				}
			default:
				lo.Description = dmscreen.PlainRefs(o.Item.Description)
				la.From = append(la.From, o.Name)
			}
			la.Options = append(la.Options, lo)
		}
		row.Asks = append(row.Asks, la)
	}
	if len(row.Gives)+len(row.Asks) == 0 {
		return nil
	}
	return row
}

func printedAbility(o systems.LevelChoiceOption) dmscreen.LevelGive {
	return dmscreen.LevelGive{Kind: "ability", Name: o.Name, Ability: shownBookAbility(o), Printed: true}
}

// shownBookAbility is a package ability as the story reads one: each part's
// plain-text twin where the package has it.
func shownBookAbility(o systems.LevelChoiceOption) map[string]any {
	out := map[string]any{"name": o.Name, "flavor": dmscreen.PlainRefs(o.Item.Description)}
	for k, v := range o.Item.Properties {
		if strings.HasSuffix(k, "_display") {
			continue
		}
		if t, ok := o.Item.Properties[k+"_display"].(string); ok && t != "" {
			v = t
		}
		if t, ok := v.(string); ok {
			v = dmscreen.PlainRefs(t)
		}
		out[k] = v
	}
	return out
}

func (a levelTableAdapter) featureRow(ctx context.Context, campaignID string, hero dmscreen.LevelUpHero, userID string, level int) (*dmscreen.LevelRow, error) {
	row, err := a.tableRow(ctx, campaignID, hero, userID, level)
	if err != nil {
		return nil, err
	}
	extra := a.packageFeatures(ctx, campaignID, hero, userID, level)
	if len(extra) == 0 {
		return row, nil
	}
	if row == nil {
		row = &dmscreen.LevelRow{Level: level}
	}
	have := map[string]bool{}
	for _, g := range row.Gives {
		have[strings.ToLower(strings.TrimSpace(g.Name))] = true
	}
	for _, f := range extra {
		k := strings.ToLower(strings.TrimSpace(f.Name))
		if have[k] {
			continue
		}
		have[k] = true
		row.Gives = append(row.Gives, dmscreen.LevelGive{Kind: "feature", Name: f.Name, Description: f.Description, Level: f.Level})
	}
	return row, nil
}

// packageFeatures reads the features the system's package lists for the
// hero's class and subclass at one level. The class is matched by every
// spelling the entry goes by, since a sheet may hold the name or the slug.
// A system with no declaration, or a file only Directors may read, gives none.
func (a levelTableAdapter) packageFeatures(ctx context.Context, campaignID string, hero dmscreen.LevelUpHero, userID string, level int) []systems.CreatorFeature {
	if a.sys == nil {
		return nil
	}
	s := a.sys.EnabledSystem(ctx, campaignID)
	if s == nil || s.Info() == nil || s.DataProvider() == nil {
		return nil
	}
	decl := s.Info().CreatorFeatures
	if !decl.Valid() || s.Info().DirectorOnly(decl.Category()) {
		return nil
	}
	classWords := a.classWords(ctx, campaignID, decl, hero, userID)
	items, err := s.DataProvider().List(decl.Category())
	if err != nil {
		return nil
	}
	return systems.MatchCreatorFeatures(items, decl, classWords, pickWords(hero.Fields[decl.SubclassField]), level, true)
}

// classWords is every spelling the hero's class goes by.
func (a levelTableAdapter) classWords(ctx context.Context, campaignID string, decl *systems.CreatorFeatures, hero dmscreen.LevelUpHero, userID string) []string {
	words := sheetWords(hero.Fields[decl.ClassField])
	if a.entries != nil {
		for _, w := range words {
			if e, err := a.entries.FindByName(ctx, campaignID, decl.ClassField, w, systems.EntryActor{UserID: userID}); err == nil && e != nil && e.Status == systems.EntryStatusAccepted {
				return append(words, e.Name, e.Slug)
			}
		}
	}
	return words
}

// addNumbers puts what the level adds to the hero's numbers in front of the
// row, and the scores the player may raise after its other choices.
func (a levelTableAdapter) addNumbers(ctx context.Context, campaignID string, hero dmscreen.LevelUpHero, userID string, level int, row *dmscreen.LevelRow) *dmscreen.LevelRow {
	if a.sys == nil || a.choices == nil {
		return row
	}
	s := a.sys.EnabledSystem(ctx, campaignID)
	if s == nil || s.Info() == nil {
		return row
	}
	preset := s.Info().CharacterPreset()
	if preset == nil || preset.CreatorNumbers == nil || preset.CreatorNumbers.Levels == nil {
		return row
	}
	if hero.ID != "" && a.linked != nil && a.linked(ctx, campaignID, hero.ID) {
		return row
	}
	h, held, features := a.levelHero(ctx, campaignID, hero, userID, s, preset, row)
	decl := s.Info().CreatorFeatures
	incs, asks := preset.LevelNumbers(level, h, decl, features, a.classKey(ctx, campaignID))
	// A feature picked at this very level may raise a number at once.
	if row != nil {
		for i := range row.Asks {
			if !row.Asks[i].Distinct || row.Asks[i].Kind != "feature" {
				continue
			}
			for j := range row.Asks[i].Options {
				o := &row.Asks[i].Options[j]
				with := h
				with.Holds = func(name string) bool { return held[wordKey(name)] || wordKey(name) == wordKey(o.Name) }
				raised, _ := preset.LevelNumbers(level, with, decl, features, a.classKey(ctx, campaignID))
				o.Gives = append(o.Gives, extraRaises(raised, incs)...)
			}
		}
	}
	if len(incs)+len(asks) == 0 {
		return row
	}
	if row == nil {
		row = &dmscreen.LevelRow{Level: level}
	}
	gives := make([]dmscreen.LevelGive, 0, len(incs)+len(row.Gives))
	for _, in := range incs {
		gives = append(gives, dmscreen.LevelGive{Kind: "increase", Stat: in.Field, Label: fieldLabel(preset, in.Field), Amount: in.Amount, Quiet: in.Quiet})
	}
	row.Gives = append(gives, row.Gives...)
	for i, ask := range asks {
		la := dmscreen.LevelAsk{ID: fmt.Sprintf("raise-%d-%d", level, i+1), Kind: "raise", Count: ask.Count, Amount: ask.By, Max: ask.Max}
		for _, f := range ask.Fields {
			la.From = append(la.From, f.Label)
			la.Stats = append(la.Stats, f.Key)
			// Where a score is read by its modifier, the player sees both.
			if m := preset.CreatorNumbers.Modifier; m != nil {
				v, _ := h.Number(f.Key)
				la.Options = append(la.Options, dmscreen.LevelOption{Name: f.Label, Description: strings.Replace(fmt.Sprintf("Now %d (%+d)", v, m.Of(v)), "-", "−", 1)})
			}
		}
		row.Asks = append(row.Asks, la)
	}
	for _, f := range preset.CreatorNumbers.Levels.Follow {
		row.Follows = append(row.Follows, dmscreen.LevelFollow{Field: f.Field, Of: f.Of, Moves: func(was, total, cur int) int {
			return f.Moves(preset.CreatorNumbers.Modifier, was, total, cur, level)
		}})
	}
	return row
}

// addSums hands on the sums the package keeps in step with the hero (Armor
// Class without armor), worked out over the sheet as the level leaves it.
func (a levelTableAdapter) addSums(ctx context.Context, campaignID string, hero dmscreen.LevelUpHero, userID string, row *dmscreen.LevelRow) *dmscreen.LevelRow {
	if row == nil || a.sys == nil || a.choices == nil {
		return row
	}
	s := a.sys.EnabledSystem(ctx, campaignID)
	if s == nil || s.Info() == nil || s.Info().CharacterPreset() == nil || s.Info().CharacterPreset().CreatorNumbers == nil {
		return row
	}
	if hero.ID != "" && a.linked != nil && a.linked(ctx, campaignID, hero.ID) {
		return row
	}
	n := s.Info().CharacterPreset().CreatorNumbers
	for _, sum := range n.Sums {
		if !sum.Keep {
			continue
		}
		row.Sums = append(row.Sums, dmscreen.LevelSum{Fields: sum.Fields, Total: func(fields map[string]any) (int, bool) {
			at := hero
			at.Fields = fields
			return sum.Total(n.Modifier, func(f string) (int, bool) { return sheetInt(fields[f]) },
				func(step string) []map[string]any { return a.picked(ctx, campaignID, at, userID, step) })
		}})
	}
	return row
}

func fieldLabel(p *systems.EntityPresetDef, key string) string {
	for _, f := range p.Fields {
		if f.Key == key {
			return strings.TrimSpace(f.Label)
		}
	}
	return ""
}

// addPicks asks for the picks a preset makes at a level rather than at the
// start (a subclass), while the sheet has none: at that level, or at the next
// one a hero without it reaches. Each option brings what it gives up to this
// level. A hero synced to a Foundry actor is asked there.
func (a levelTableAdapter) addPicks(ctx context.Context, campaignID string, hero dmscreen.LevelUpHero, userID string, level int, row *dmscreen.LevelRow) *dmscreen.LevelRow {
	if a.sys == nil || a.choices == nil {
		return row
	}
	s := a.sys.EnabledSystem(ctx, campaignID)
	if s == nil || s.Info() == nil || s.Info().CharacterPreset() == nil {
		return row
	}
	preset, decl := s.Info().CharacterPreset(), s.Info().CreatorFeatures
	var asks []dmscreen.LevelAsk
	for _, f := range preset.Fields {
		if f.Creator == nil || f.Creator.At < 2 || len(pickWords(hero.Fields[f.Key])) > 0 {
			continue
		}
		if hero.ID != "" && a.linked != nil && a.linked(ctx, campaignID, hero.ID) {
			return row
		}
		vctx := systems.WithChoiceViewerUser(systems.WithChoiceViewer(ctx, false), userID)
		list, err := a.choices.CharacterChoiceList(vctx, campaignID, f.Key)
		if err != nil || list == nil {
			slog.Warn("pick list unreadable for a level-up", "campaign", campaignID, "field", f.Key, "error", err)
			continue
		}
		parents := map[string]bool{}
		if f.Creator.From != nil {
			for _, w := range pickWords(hero.Fields[f.Creator.From.Step]) {
				parents[wordKey(w)] = true
			}
		}
		ask := dmscreen.LevelAsk{ID: "pick-" + f.Key, Kind: "pick", Verb: "Choose your " + strings.ToLower(strings.TrimSpace(f.Label)), Count: 1, Field: f.Key}
		for _, c := range list.Choices {
			due := cmp.Or(c.At, f.Creator.At)
			if due > level || c.State == systems.ChoiceStateAskFirst || c.Status != "" || (f.Creator.From != nil && !parents[wordKey(c.Parent)]) {
				continue
			}
			o := dmscreen.LevelOption{Name: c.Name, Description: dmscreen.PlainRefs(cmp.Or(c.Description, c.Summary))}
			if decl.Valid() && f.Key == decl.SubclassField {
				o.Gives = a.subclassGives(ctx, campaignID, hero, userID, s, preset, c.Name, due, level)
				var names []string
				for _, g := range o.Gives {
					if g.Kind == "feature" {
						names = append(names, g.Name)
					}
				}
				if len(names) > 0 {
					o.Description = strings.TrimSpace(o.Description + "\n\nYou gain " + strings.Join(names, ", ") + ".")
				}
			}
			ask.Options = append(ask.Options, o)
		}
		if len(ask.Options) > 0 {
			asks = append(asks, ask)
		}
	}
	if len(asks) == 0 {
		return row
	}
	if row == nil {
		row = &dmscreen.LevelRow{Level: level}
	}
	row.Asks = append(asks, row.Asks...)
	return row
}

// subclassGives is what a hero gains by taking a subclass now: its features
// and raises from the level it is due to this one.
func (a levelTableAdapter) subclassGives(ctx context.Context, campaignID string, hero dmscreen.LevelUpHero, userID string, s systems.System, preset *systems.EntityPresetDef, name string, from, to int) []dmscreen.LevelGive {
	decl := s.Info().CreatorFeatures
	with := hero
	with.Fields = map[string]any{}
	maps.Copy(with.Fields, hero.Fields)
	with.Fields[decl.SubclassField] = name
	var out []dmscreen.LevelGive
	for lv := from; lv <= to; lv++ {
		without := map[string]bool{}
		for _, f := range a.packageFeatures(ctx, campaignID, hero, userID, lv) {
			without[wordKey(f.Name)] = true
		}
		for _, f := range a.packageFeatures(ctx, campaignID, with, userID, lv) {
			if !without[wordKey(f.Name)] {
				out = append(out, dmscreen.LevelGive{Kind: "feature", Name: f.Name, Description: f.Description, Level: f.Level})
			}
		}
		if preset.CreatorNumbers == nil {
			continue
		}
		h, _, features := a.levelHero(ctx, campaignID, hero, userID, s, preset, nil)
		plain, _ := preset.LevelNumbers(lv, h, decl, features, a.classKey(ctx, campaignID))
		h.Subclass = pickWords(name)
		raised, _ := preset.LevelNumbers(lv, h, decl, features, a.classKey(ctx, campaignID))
		out = append(out, extraRaises(raised, plain)...)
	}
	return out
}

// levelHero reads the hero for LevelNumbers, with the names its lists hold
// and the package's class features.
func (a levelTableAdapter) levelHero(ctx context.Context, campaignID string, hero dmscreen.LevelUpHero, userID string, s systems.System, preset *systems.EntityPresetDef, row *dmscreen.LevelRow) (systems.LevelHero, map[string]bool, []systems.ReferenceItem) {
	h := systems.LevelHero{
		Number: func(field string) (int, bool) { return sheetInt(hero.Fields[field]) },
		Picks:  func(step string) []map[string]any { return a.picked(ctx, campaignID, hero, userID, step) },
		Told:   map[string]bool{},
	}
	if row != nil {
		for _, g := range row.Gives {
			if g.Kind == "increase" {
				h.Told[g.Stat] = true
			}
		}
	}
	held := map[string]bool{}
	if n := preset.CreatorNumbers; n != nil && n.Levels != nil {
		for _, t := range n.Levels.Traits {
			addListNames(held, hero.Fields[t.Step+"_choices_json"])
		}
	}
	decl := s.Info().CreatorFeatures
	var features []systems.ReferenceItem
	if decl.Valid() && !s.Info().DirectorOnly(decl.Category()) && s.DataProvider() != nil {
		addListNames(held, hero.Fields[decl.Field])
		h.Class = a.classWords(ctx, campaignID, decl, hero, userID)
		h.Subclass = pickWords(hero.Fields[decl.SubclassField])
		items, err := s.DataProvider().List(decl.Category())
		if err != nil {
			slog.Warn("class features unreadable for a level-up", "campaign", campaignID, "error", err)
		}
		features = items
	}
	h.Holds = func(name string) bool { return held[wordKey(name)] }
	return h, held, features
}

// extraRaises is what one list of raises has over another, field by field.
func extraRaises(with, without []systems.LevelIncrease) []dmscreen.LevelGive {
	had := map[string]int{}
	for _, in := range without {
		had[in.Field] = in.Amount
	}
	var out []dmscreen.LevelGive
	for _, in := range with {
		if n := in.Amount - had[in.Field]; n != 0 {
			out = append(out, dmscreen.LevelGive{Kind: "increase", Stat: in.Field, Amount: n, Quiet: in.Quiet})
		}
	}
	return out
}

// picked is the properties of the entries the hero holds at a step, read as
// the player may read them. A campaign's own entry counts only once a
// Director accepted it, because its numbers are written to the sheet.
func (a levelTableAdapter) picked(ctx context.Context, campaignID string, hero dmscreen.LevelUpHero, userID, step string) []map[string]any {
	names := pickWords(hero.Fields[step])
	if len(names) == 0 {
		return nil
	}
	vctx := systems.WithChoiceViewerUser(systems.WithChoiceViewer(ctx, false), userID)
	list, err := a.choices.CharacterChoiceList(vctx, campaignID, step)
	if err != nil || list == nil {
		slog.Warn("pick list unreadable for a level-up", "campaign", campaignID, "field", step, "error", err)
		return nil
	}
	var out []map[string]any
	for _, name := range names {
		for _, c := range slices.Concat(list.Choices, list.Excluded) {
			if wordKey(c.Name) != wordKey(name) && wordKey(c.Slug) != wordKey(name) {
				continue
			}
			if c.Source == systems.ChoiceSourceCampaign {
				if a.entries == nil {
					break
				}
				e, err := a.entries.FindByName(ctx, campaignID, step, c.Name, systems.EntryActor{UserID: userID})
				if err != nil || e == nil || e.Status != systems.EntryStatusAccepted {
					break
				}
			}
			out = append(out, c.Properties)
			break
		}
	}
	return out
}

// addListNames collects the names in a sheet list, kept as JSON text of plain
// names or of objects with one.
func addListNames(into map[string]bool, v any) {
	var list []any
	switch t := v.(type) {
	case []any:
		list = t
	case string:
		if json.Unmarshal([]byte(t), &list) != nil {
			return
		}
	}
	for _, it := range list {
		name, _ := it.(string)
		if m, ok := it.(map[string]any); ok {
			name = strOf(m, "name")
		}
		if k := wordKey(name); k != "" {
			into[k] = true
		}
	}
}

// sheetInt reads a whole number a sheet holds, as a number or as text.
func sheetInt(v any) (int, bool) {
	if s, ok := v.(string); ok {
		n, err := strconv.Atoi(strings.TrimSpace(s))
		return n, err == nil
	}
	return wholeInt(v)
}

// pickWords is a sheet field's picks: a multi-pick field (a conduit's two
// domains) joins them with MultiPickSeparator, and each counts on its own.
func pickWords(v any) []string {
	var out []string
	for _, w := range strings.Split(strings.Join(sheetWords(v), ""), systems.MultiPickSeparator) {
		if w = strings.TrimSpace(w); w != "" {
			out = append(out, w)
		}
	}
	return out
}

// sheetWords is a sheet field's text as a one-word list, empty for anything
// that is not text.
func sheetWords(v any) []string {
	if s, _ := v.(string); strings.TrimSpace(s) != "" {
		return []string{s}
	}
	return nil
}

func (a levelTableAdapter) tableRow(ctx context.Context, campaignID string, hero dmscreen.LevelUpHero, userID string, level int) (*dmscreen.LevelRow, error) {
	key := a.classKey(ctx, campaignID)
	class, _ := hero.Fields[key].(string)
	if class == "" || a.entries == nil {
		return nil, nil
	}
	entry, err := a.entries.FindByName(ctx, campaignID, key, class, systems.EntryActor{UserID: userID})
	if err != nil || entry == nil {
		return nil, err
	}
	// Finish writes this table's numbers and abilities to the sheet on the
	// server, so only an entry a Director accepted may drive it: a player's
	// own draft class (their entry, visible to them) must not.
	if entry.Status != systems.EntryStatusAccepted {
		return nil, nil
	}
	rows, _ := entry.Properties[systems.EntryLevelsKey].([]any)
	for _, raw := range rows {
		m, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if n, ok := wholeInt(m["level"]); ok && n == level {
			return levelRowOf(level, m), nil
		}
	}
	return nil, nil
}

func wholeInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		if n == math.Trunc(n) {
			return int(n), true
		}
	}
	return 0, false
}

func strOf(m map[string]any, k string) string {
	s, _ := m[k].(string)
	return s
}

func levelRowOf(level int, m map[string]any) *dmscreen.LevelRow {
	row := &dmscreen.LevelRow{Level: level}
	gives, _ := m["gives"].([]any)
	for _, raw := range gives {
		g, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		lg := dmscreen.LevelGive{ID: strOf(g, "id"), Kind: strOf(g, "kind"), Name: strOf(g, "name"), Description: strOf(g, "description"), Stat: strOf(g, "stat")}
		lg.Amount, _ = wholeInt(g["amount"])
		if ab, ok := g["ability"].(map[string]any); ok {
			lg.Ability, lg.Name = ab, strOf(ab, "name")
		}
		row.Gives = append(row.Gives, lg)
	}
	asks, _ := m["asks"].([]any)
	for _, raw := range asks {
		x, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		la := dmscreen.LevelAsk{ID: strOf(x, "id"), Kind: strOf(x, "kind")}
		la.Count, _ = wholeInt(x["count"])
		from, _ := x["from"].([]any)
		for _, w := range from {
			if s, ok := w.(string); ok {
				la.From = append(la.From, s)
			}
		}
		opts, _ := x["options"].([]any)
		for _, o := range opts {
			om, ok := o.(map[string]any)
			if !ok {
				continue
			}
			lo := dmscreen.LevelOption{Name: strOf(om, "name"), Description: strOf(om, "description")}
			if ab, ok := om["ability"].(map[string]any); ok {
				lo.Ability, lo.Name = ab, strOf(ab, "name")
				if strOf(om, "name") != "" {
					lo.Name = strOf(om, "name")
				}
			}
			la.Options = append(la.Options, lo)
		}
		row.Asks = append(row.Asks, la)
	}
	return row
}

// levelUpHolder is the part of the hold service the player's story uses.
type levelUpHolder interface {
	Hold(ctx context.Context, e *entities.Entity, side, userID string, director, takeover bool) (entities.LeaseDecision, error)
	Release(ctx context.Context, e *entities.Entity, userID string, director bool) (bool, error)
}

// levelUpPlayerHold gives a level-up the hold on the Chronicle side. The
// player's story uses it as the player; the Director's Allow sets director.
// Neither ever takes over, so a Foundry window that holds the level-up keeps
// it and the Director is told so.
type levelUpPlayerHold struct {
	entities levelUpEntities
	holds    levelUpHolder
	director bool
}

var _ dmscreen.LevelUpHold = levelUpPlayerHold{}

func (a levelUpPlayerHold) hero(ctx context.Context, campaignID, entityID string) (*entities.Entity, error) {
	e, err := a.entities.GetByID(ctx, entityID)
	if err != nil {
		return nil, err
	}
	if e == nil || e.CampaignID != campaignID {
		return nil, apperror.NewNotFound("that level-up is not open")
	}
	return e, nil
}

// Hold maps the rule's verdict: granted or renewed is ours; held names the
// side that has it (empty when a lost race left it unknown); a refusal means
// this person may not level the hero, which is an error rather than "held".
func (a levelUpPlayerHold) Hold(ctx context.Context, campaignID, entityID, userID string) (string, dmscreen.HoldResult, error) {
	e, err := a.hero(ctx, campaignID, entityID)
	if err != nil {
		return "", dmscreen.HoldDenied, err
	}
	d, err := a.holds.Hold(ctx, e, entities.LeaseChronicle, userID, a.director, false)
	if err != nil {
		return "", dmscreen.HoldDenied, err
	}
	switch d.Verdict {
	case entities.LeaseGranted:
		return "", dmscreen.HoldGranted, nil
	case entities.LeaseRenewed:
		return "", dmscreen.HoldRenewed, nil
	case entities.LeaseHeld:
		return d.Lease.Side, dmscreen.HoldDenied, nil
	}
	return "", dmscreen.HoldDenied, apperror.NewForbidden("you cannot level this hero up")
}

// Release ends the caller's own hold. It never passes the Director override,
// even for a Director's Allow: that override would end a hold some other
// window took, such as a Foundry window that took over after this one lapsed.
func (a levelUpPlayerHold) Release(ctx context.Context, campaignID, entityID, userID string) error {
	e, err := a.hero(ctx, campaignID, entityID)
	if err != nil {
		return err
	}
	_, err = a.holds.Release(ctx, e, userID, false)
	return err
}

// levelUpSkills names the campaign system's skill ids from its reference data.
type levelUpSkills struct {
	sys levelUpSystems
}

var (
	_ dmscreen.SkillCatalog = levelUpSkills{}
	_ dmscreen.PerkCatalog  = levelUpSkills{}
)

// list reads the system's own words of one kind: from the data file its
// levels hint names for that kind, else, for skills, the one called skills.
func (a levelUpSkills) list(ctx context.Context, campaignID, kind string) []systems.ReferenceItem {
	if a.sys == nil {
		return nil
	}
	s := a.sys.EnabledSystem(ctx, campaignID)
	if s == nil || s.DataProvider() == nil {
		return nil
	}
	category := ""
	if info := s.Info(); info != nil {
		category = info.CharacterPreset().LevelWordList(kind)
	}
	if category == "" && kind == "skill" {
		category = "skills"
	}
	// A level-up writes to a player's sheet, so a list only Directors may
	// read is never searched.
	if category == "" || (s.Info() != nil && s.Info().DirectorOnly(category)) {
		return nil
	}
	items, err := s.DataProvider().List(category)
	if err != nil {
		return nil
	}
	return items
}

// wordKey is a word with case, spaces and joining marks taken out, so
// "Arcane Trick" and "arcane-trick" are one.
func wordKey(w string) string {
	return strings.NewReplacer(" ", "", "-", "", "_", "").Replace(strings.ToLower(strings.TrimSpace(w)))
}

// Perk finds a perk the system has by its name or id, and gives the
// system's spelling and text.
func (a levelUpSkills) Perk(ctx context.Context, campaignID, word string) (string, string, bool) {
	k := wordKey(word)
	if k == "" {
		return "", "", false
	}
	for _, it := range a.list(ctx, campaignID, "perk") {
		id := it.ID
		if id == "" {
			id = it.Slug
		}
		if it.Name != "" && (wordKey(it.Name) == k || wordKey(id) == k) {
			return it.Name, it.Description, true
		}
	}
	return "", "", false
}

// SkillIDs are the ids of the system's skills; the sheet keeps skills as
// those ids. A system with no data, or none called skills, gives none, and
// the story then saves a skill word as typed.
func (a levelUpSkills) SkillIDs(ctx context.Context, campaignID string) []string {
	items := a.list(ctx, campaignID, "skill")
	if len(items) == 0 {
		return nil
	}
	ids := make([]string, 0, len(items))
	for _, it := range items {
		id := it.ID
		if id == "" {
			id = it.Slug
		}
		ids = append(ids, id)
	}
	return ids
}

// lazyHeroStart hands a new hero's fields to the level tables once the
// service that reads them exists; before that, and without it, it adds
// nothing.
type lazyHeroStart struct {
	svc interface {
		StartingGives(ctx context.Context, campaignID, userID string, fields map[string]any, level int, picks map[string][]string) (map[string]any, error)
		StartingAsks(ctx context.Context, campaignID, userID string, fields map[string]any) []dmscreen.StartAsk
		PastStart(ctx context.Context, campaignID, userID string, fields map[string]any) bool
	}
}

var _ entities.HeroStart = (*lazyHeroStart)(nil)

func (l *lazyHeroStart) StartingGives(ctx context.Context, campaignID, userID string, fields map[string]any, level int, picks map[string][]string) (map[string]any, error) {
	if l == nil || l.svc == nil {
		if len(picks) > 0 {
			return nil, apperror.NewBadRequest("this campaign has no level 1 choices to make")
		}
		return nil, nil
	}
	return l.svc.StartingGives(ctx, campaignID, userID, fields, level, picks)
}

func (l *lazyHeroStart) PastStart(ctx context.Context, campaignID, userID string, fields map[string]any) bool {
	return l != nil && l.svc != nil && l.svc.PastStart(ctx, campaignID, userID, fields)
}

func (l *lazyHeroStart) StartingAsks(ctx context.Context, campaignID, userID string, fields map[string]any) []entities.HeroLevelAsk {
	if l == nil || l.svc == nil {
		return nil
	}
	var out []entities.HeroLevelAsk
	for _, a := range l.svc.StartingAsks(ctx, campaignID, userID, fields) {
		ask := entities.HeroLevelAsk{ID: a.ID, Kind: a.Kind, Verb: a.Verb, Count: a.Count}
		for _, o := range a.Options {
			ask.Options = append(ask.Options, entities.HeroLevelOption{Name: o.Name, Description: o.Description, Ability: o.Ability})
		}
		out = append(out, ask)
	}
	return out
}
