package app

import (
	"context"
	"math"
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

// Row is the class table's row plus the package's own class features for the
// level. Both feed one list, so a name the table already gives is not given
// twice.
func (a levelTableAdapter) Row(ctx context.Context, campaignID string, hero dmscreen.LevelUpHero, userID string, level int) (*dmscreen.LevelRow, error) {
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
	classWords := sheetWords(hero.Fields[decl.ClassField])
	if a.entries != nil {
		for _, w := range classWords {
			if e, err := a.entries.FindByName(ctx, campaignID, decl.ClassField, w, systems.EntryActor{UserID: userID}); err == nil && e != nil && e.Status == systems.EntryStatusAccepted {
				classWords = append(classWords, e.Name, e.Slug)
				break
			}
		}
	}
	items, err := s.DataProvider().List(decl.Category())
	if err != nil {
		return nil
	}
	return systems.MatchCreatorFeatures(items, decl, classWords, pickWords(hero.Fields[decl.SubclassField]), level, true)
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
