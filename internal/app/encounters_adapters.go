package app

// encounters_adapters.go bridges the encounters plugin to the entities
// service and the sync API. The plugins own the narrow interfaces; the
// adapters live here so neither imports another plugin.

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"strconv"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/records"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/dmscreen"
	"github.com/keyxmakerx/chronicle/internal/plugins/encounters"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/syncapi"
	"github.com/keyxmakerx/chronicle/internal/plugins/transformations"
	"github.com/keyxmakerx/chronicle/internal/systems"
	ws "github.com/keyxmakerx/chronicle/internal/websocket"
)

// encountersPageAdapter implements encounters.PageDirectory.
type encountersPageAdapter struct {
	svc   entities.EntityService
	cards entities.PageCards
	lists entities.CharacterListReader
	// sys is the campaign's game system, for its stat block widgets; nil
	// leaves the fold-out to a page's own fields.
	sys enabledSystemResolver
	// layers and addons are set once the transformations plugin is up; while
	// either is nil a practice reads the page's own numbers.
	layers interface {
		ListForPage(ctx context.Context, campaignID, entityID string, v transformations.Viewer) (*transformations.PageLayers, error)
	}
	addons interface {
		IsEnabledForCampaign(ctx context.Context, campaignID, addonSlug string) (bool, error)
	}
}

// Access applies the rules the page itself uses: a page of another campaign
// is absent and CheckEntityAccess decides viewing and editing. The page
// blocks also require Scribe or above to edit; the encounters service
// already requires Owner visibility, which is higher.
func (a *encountersPageAdapter) Access(ctx context.Context, campaignID, entityID string, v encounters.Viewer) (encounters.PageAccess, error) {
	cards, err := a.cards.InCampaign(ctx, campaignID, []string{entityID})
	if err != nil {
		return encounters.PageAccess{}, err
	}
	if _, ok := cards[entityID]; !ok {
		return encounters.PageAccess{}, nil
	}
	ep, err := a.svc.CheckEntityAccess(ctx, entityID, v.VisibilityRole, v.UserID)
	if err != nil {
		return encounters.PageAccess{}, err
	}
	return encounters.PageAccess{
		Exists:  true,
		CanView: ep.CanView,
		CanEdit: ep.CanView && ep.CanEdit,
	}, nil
}

// Names names the live pages of the campaign among ids that the viewer may
// see, in one query for the names and one for visibility.
func (a *encountersPageAdapter) Names(ctx context.Context, campaignID string, ids []string, v encounters.Viewer) (map[string]string, error) {
	cards, err := a.cards.InCampaign(ctx, campaignID, ids)
	if err != nil {
		return nil, err
	}
	if len(cards) == 0 {
		return map[string]string{}, nil
	}
	live := make([]string, 0, len(cards))
	for id := range cards {
		live = append(live, id)
	}
	ok, err := a.svc.FilterViewableEntityIDs(ctx, campaignID, live, v.VisibilityRole, v.UserID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(ok))
	for id, card := range cards {
		if ok[id] {
			out[id] = card.Name
		}
	}
	return out, nil
}

// PickerTypes offers heroes from the characters list (The Party's), and
// creatures from the creature types plus the NPC list, so a named villain
// can join a fight as a page and not only by name.
func (a *encountersPageAdapter) PickerTypes(ctx context.Context, campaignID string) (encounters.PickerTypes, error) {
	heroes, err := a.lists.CharacterTypeIDs(ctx, campaignID)
	if err != nil {
		return encounters.PickerTypes{}, err
	}
	npcs, err := a.lists.NPCTypeIDs(ctx, campaignID)
	if err != nil {
		return encounters.PickerTypes{}, err
	}
	types, err := a.svc.GetEntityTypes(ctx, campaignID)
	if err != nil {
		return encounters.PickerTypes{}, err
	}
	creatures := entities.CreatureTypeIDs(types)
	return encounters.PickerTypes{
		Heroes:     heroes,
		Creatures:  unionIDs(creatures, npcs),
		StatBlocks: a.statBlocks(ctx, campaignID, creatures, npcs),
		Fight:      a.fightRules(ctx, campaignID),
		Practice:   a.practiceRules(ctx, campaignID, heroes),
		Conditions: a.conditionNames(ctx, campaignID),
	}, nil
}

// conditionNames is the enabled system's conditions as the DM Screen lists
// them; nil without a system, a list or its data.
func (a *encountersPageAdapter) conditionNames(ctx context.Context, campaignID string) []string {
	if a.sys == nil {
		return nil
	}
	active := a.sys.EnabledSystem(ctx, campaignID)
	if active == nil || active.Info() == nil || active.Info().DMScreen == nil || active.Info().DMScreen.Conditions == nil {
		return nil
	}
	dp := active.DataProvider()
	if dp == nil {
		return nil
	}
	items, err := dp.List(active.Info().DMScreen.Conditions.Category)
	if err != nil {
		slog.Warn("encounters: conditions unavailable", slog.String("campaign_id", campaignID), slog.Any("error", err))
		return nil
	}
	return dmscreen.ConditionNames(items, active.Info().DMScreen.Conditions)
}

// practiceRules copies the enabled game system's fight_practice block; nil
// without a system or without the block.
func (a *encountersPageAdapter) practiceRules(ctx context.Context, campaignID string, heroes []int) *encounters.PracticeRules {
	if a.sys == nil {
		return nil
	}
	active := a.sys.EnabledSystem(ctx, campaignID)
	if active == nil || active.Info() == nil || active.Info().FightPractice == nil {
		return nil
	}
	fp := active.Info().FightPractice
	return &encounters.PracticeRules{
		PrivateRolls: append([]string{}, fp.PrivateRolls...),
		HeroView:     fp.HeroView, HeroTypes: heroes,
		HeroStamina: fp.HeroStamina, HeroStaminaNow: fp.HeroStaminaNow,
		SystemID: active.Info().ID,
	}
}

// fightRules copies the enabled game system's Fight tab rules into the
// encounters plugin's own type; nil without a system or without rules.
func (a *encountersPageAdapter) fightRules(ctx context.Context, campaignID string) *encounters.FightRules {
	if a.sys == nil {
		return nil
	}
	active := a.sys.EnabledSystem(ctx, campaignID)
	if active == nil || active.Info() == nil || active.Info().DMScreen == nil {
		return nil
	}
	award := ""
	if aw := active.Info().DMScreen.Award; aw != nil {
		award = aw.Label
	}
	f := active.Info().DMScreen.Fight
	if f == nil {
		if award == "" {
			return nil
		}
		return &encounters.FightRules{Award: award}
	}
	pool := func(p *systems.FightPool) *encounters.FightPool {
		if p == nil {
			return nil
		}
		out := &encounters.FightPool{Label: p.Label, StartHeroes: p.Start == systems.PoolStartHeroes, GrowHeroesPlusRound: p.Grow == systems.PoolGrowHeroesPlusRound, Max: p.Max, Lasts: p.Lasts}
		if p.Start == systems.PoolStartAverage {
			out.AverageOf = p.StartField
		}
		return out
	}
	return &encounters.FightRules{
		Sides:    f.Turns == systems.FightTurnsSides,
		Director: pool(f.DirectorPool), Party: pool(f.PartyPool),
		Stamina: f.CreatureStamina, Organization: f.Organization,
		Squads: lowerAll(f.Squads), Villains: lowerAll(f.Villains), VillainActions: f.VillainActions,
		TwoTurns: lowerAll(f.TwoTurns),
		Award:    award,
	}
}

// lowerAll lower-cases and trims organization names, the way the tab
// compares a creature's own organization.
func lowerAll(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		out = append(out, strings.ToLower(strings.TrimSpace(s)))
	}
	return out
}

// Fields reads page fields for a fight's start: only pages of the campaign
// the viewer may see (Names), each read whole and its named fields turned
// to text (fieldText). A fight holds at most MaxRunLines pages, so one read a page is
// bounded.
func (a *encountersPageAdapter) Fields(ctx context.Context, campaignID string, ids, keys []string, v encounters.Viewer) (map[string]map[string]string, error) {
	out := map[string]map[string]string{}
	if len(ids) == 0 || len(keys) == 0 {
		return out, nil
	}
	if len(ids) > encounters.MaxRunLines {
		ids = ids[:encounters.MaxRunLines]
	}
	visible, err := a.Names(ctx, campaignID, ids, v)
	if err != nil {
		return nil, err
	}
	for id := range visible {
		e, err := a.svc.GetByID(ctx, id)
		if err != nil || e == nil || e.CampaignID != campaignID {
			continue
		}
		for _, k := range keys {
			if s := strings.TrimSpace(fieldText(e.FieldsData[k])); s != "" {
				if out[id] == nil {
					out[id] = map[string]string{}
				}
				out[id][k] = s
			}
		}
	}
	return out, nil
}

// LayeredFields is Fields with each page's transformation layers applied
// to the numbers, the way the hero sheet shows them. With the add-on off, or
// a page's layers unreadable, that page's own numbers stand.
func (a *encountersPageAdapter) LayeredFields(ctx context.Context, campaignID string, ids, keys []string, v encounters.Viewer) (map[string]map[string]string, error) {
	out, err := a.Fields(ctx, campaignID, ids, keys, v)
	if err != nil || a.layers == nil || a.addons == nil || len(keys) == 0 {
		return out, err
	}
	if on, err := a.addons.IsEnabledForCampaign(ctx, campaignID, transformations.AddonSlug); err != nil || !on {
		return out, nil
	}
	if len(ids) > encounters.MaxRunLines {
		ids = ids[:encounters.MaxRunLines]
	}
	tv := transformations.Viewer{UserID: v.UserID, VisibilityRole: v.VisibilityRole}
	for _, id := range ids {
		pl, err := a.layers.ListForPage(ctx, campaignID, id, tv)
		if err != nil || pl == nil || len(pl.Layers) == 0 {
			if err != nil && apperror.SafeCode(err) != 404 && apperror.SafeCode(err) != 403 {
				slog.Warn("encounters: a hero's layers unavailable; using the page's numbers", slog.String("campaign_id", campaignID), slog.Any("error", err))
			}
			continue
		}
		// A layer may set a key from another field ("@might"), so those are
		// read too; only the keys asked for go back.
		own := out[id]
		if more := layerRefs(pl.Layers, keys); len(more) > 0 {
			extra, err := a.Fields(ctx, campaignID, []string{id}, append(append([]string{}, keys...), more...), v)
			if err != nil {
				slog.Warn("encounters: a hero's fields unavailable; using the page's numbers", slog.String("campaign_id", campaignID), slog.Any("error", err))
				continue
			}
			own = extra[id]
		}
		if got := layeredFieldText(own, keys, pl.Layers); len(got) > 0 {
			out[id] = got
		} else {
			delete(out, id)
		}
	}
	return out, nil
}

// layerRefs is the fields the layers' "@key" values name that keys leaves
// out.
func layerRefs(layers []transformations.Layer, keys []string) []string {
	have := map[string]bool{}
	for _, k := range keys {
		have[k] = true
	}
	var out []string
	for _, l := range layers {
		for _, c := range l.Changes {
			var ref string
			if c.Op != transformations.OpSet || json.Unmarshal(c.Value, &ref) != nil || !strings.HasPrefix(ref, "@") {
				continue
			}
			if k := ref[1:]; k != "" && !have[k] {
				have[k] = true
				out = append(out, k)
			}
		}
	}
	return out
}

// layeredFieldText is one page's field text with the layers applied to the
// keys' numbers, only those keys; a key with no number is left out.
func layeredFieldText(own map[string]string, keys []string, layers []transformations.Layer) map[string]string {
	raw := map[string]any{}
	for k, s := range own {
		raw[k] = s
	}
	num := layeredNumbers(raw, layers)
	want := map[string]string{}
	for _, k := range keys {
		if n, ok := num(k); ok {
			want[k] = strconv.Itoa(n)
		}
	}
	return want
}

// Heroes walks every page of typeIDs the viewer may see, a page of results
// at a time with no cap, and keeps the heroes (entities.IsHeroPage), so a
// campaign's NPCs on the same characters list never crowd the picker.
func (a *encountersPageAdapter) Heroes(ctx context.Context, campaignID string, typeIDs []int, v encounters.Viewer) ([]encounters.HeroPage, error) {
	types, err := a.svc.GetEntityTypes(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	pcType := map[int]bool{}
	for _, t := range types {
		if entities.IsPlayerCharacterType(t) {
			pcType[t.ID] = true
		}
	}
	keys := a.heroPickKeys(ctx, campaignID)
	out := []encounters.HeroPage{}
	seen := map[string]bool{}
	for _, tid := range typeIDs {
		for page := 1; ; page++ {
			items, total, err := a.svc.List(ctx, campaignID, tid, v.VisibilityRole, v.UserID, entities.ListOptions{Page: page, PerPage: heroPageSize})
			if err != nil {
				return nil, err
			}
			for i := range items {
				e := &items[i]
				if seen[e.ID] || !entities.IsHeroPage(e, pcType[e.EntityTypeID], keys) {
					continue
				}
				seen[e.ID] = true
				out = append(out, encounters.HeroPage{ID: e.ID, Name: e.Name})
			}
			if len(items) < heroPageSize || page*heroPageSize >= total {
				break
			}
		}
	}
	slices.SortFunc(out, func(x, y encounters.HeroPage) int {
		return strings.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name))
	})
	return out, nil
}

// heroPageSize is the list API's largest page.
const heroPageSize = 100

// heroPickKeys is the enabled game system's class and hero-choice fields;
// without a system only a "class" field counts.
func (a *encountersPageAdapter) heroPickKeys(ctx context.Context, campaignID string) []string {
	if a.sys != nil {
		if s := a.sys.EnabledSystem(ctx, campaignID); s != nil && s.Info() != nil {
			m := s.Info()
			// The preset the sync API sends Foundry, so both read one mapping.
			return m.CharacterPreset().HeroPickKeys()
		}
	}
	return (*systems.EntityPresetDef)(nil).HeroPickKeys()
}

// statBlocks lists the game system's stat block widgets with the page types
// each draws for. A stat block is a panel the system aims at creature pages;
// where the same widget is also aimed at NPC pages it draws for those too,
// the same pages the page itself would show it on (newSystemPanelResolver).
// Other NPC panels (Draw Steel's negotiation tracker) are not stat blocks.
func (a *encountersPageAdapter) statBlocks(ctx context.Context, campaignID string, creatures, npcs []int) []encounters.StatBlock {
	if a.sys == nil {
		return nil
	}
	active := a.sys.EnabledSystem(ctx, campaignID)
	if active == nil || active.Info() == nil {
		return nil
	}
	m := active.Info()
	var out []encounters.StatBlock
	for _, p := range m.EntityPanels {
		if p.AppliesTo != systems.EntityPanelAppliesCreature || slices.ContainsFunc(out, func(b encounters.StatBlock) bool { return b.Widget == p.Widget }) {
			continue
		}
		ids := creatures
		for _, q := range m.EntityPanels {
			if q.Widget == p.Widget && q.AppliesTo == systems.EntityPanelAppliesNPC {
				ids = unionIDs(creatures, npcs)
			}
		}
		out = append(out, encounters.StatBlock{Widget: p.Widget, SystemID: m.ID, TypeIDs: unionIDs(ids)})
	}
	return out
}

// unionIDs joins id lists in order, dropping repeats.
func unionIDs(lists ...[]int) []int {
	seen := map[int]bool{}
	out := []int{}
	for _, l := range lists {
		for _, id := range l {
			if !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	return out
}

// syncEncounterAPIAdapter implements syncapi.EncounterAPIService. The sync
// API handler has already checked that the caller is the owner or a co-DM,
// so the caller reads as the DM. The routes are registered before the
// encounters plugin is built, so the service is attached afterwards; until
// then (or when the plugin is degraded) every call reads as not found.
type syncEncounterAPIAdapter struct {
	svc    encounters.Service
	fights encounters.FightRecordService
}

var _ syncapi.EncounterAPIService = (*syncEncounterAPIAdapter)(nil)

func (a *syncEncounterAPIAdapter) attach(svc encounters.Service) { a.svc = svc }

// attachFights gives the adapter the fight log, once the encounters plugin is built.
func (a *syncEncounterAPIAdapter) attachFights(f encounters.FightRecordService) { a.fights = f }

// PutFight stores a fight Foundry reports. The route has already checked that
// the caller is the owner or a co-DM, and the log is not shaped per person.
func (a *syncEncounterAPIAdapter) PutFight(ctx context.Context, campaignID, _, fightKey string, body []byte) (any, error) {
	if a.fights == nil {
		return nil, apperror.NewNotFound("the fight log is not available")
	}
	return a.fights.Put(ctx, campaignID, fightKey, body)
}

func encounterAPIViewer(userID string) encounters.Viewer {
	return encounters.Viewer{UserID: userID, VisibilityRole: permissions.RoleOwner}
}

func (a *syncEncounterAPIAdapter) Search(ctx context.Context, campaignID, userID, q string, limit int) (any, int, error) {
	if a.svc == nil {
		return nil, 0, apperror.NewNotFound("encounters are not available")
	}
	list, total, err := a.svc.Search(ctx, campaignID, q, limit, encounterAPIViewer(userID))
	if err != nil {
		return nil, 0, err
	}
	// Foundry loads fights; a scene has nothing for it to set up.
	out := make([]encounters.Summary, 0, len(list))
	for _, s := range list {
		if s.Kind == encounters.KindScene {
			total--
			continue
		}
		out = append(out, s)
	}
	return out, total, nil
}

func (a *syncEncounterAPIAdapter) Get(ctx context.Context, campaignID, userID, id string) (any, error) {
	if a.svc == nil {
		return nil, apperror.NewNotFound("encounters are not available")
	}
	return a.svc.Get(ctx, campaignID, id, encounterAPIViewer(userID))
}

// aiEncountersAdapter implements records.EncountersAPI over the encounters
// service, acting as the operator; the service applies its own DM rule.
type aiEncountersAdapter struct{ svc encounters.Service }

var _ records.EncountersAPI = aiEncountersAdapter{}

func aiEncounterViewer(a records.Actor) encounters.Viewer {
	return encounters.Viewer{UserID: a.UserID, VisibilityRole: a.Role}
}

func aiEncounterRef(e encounters.Encounter) records.EncounterRef {
	ref := records.EncounterRef{ID: e.ID, Name: e.Name, PageName: e.Page.Name, Ready: e.Ready, Version: e.Version}
	for _, h := range e.Heroes {
		ref.Heroes = append(ref.Heroes, h.Name)
		ref.HeroIDs = append(ref.HeroIDs, h.ID)
	}
	for _, c := range e.Creatures {
		ref.Creatures = append(ref.Creatures, aiCreatureRef(c))
	}
	names := map[string]string{}
	for _, ver := range e.Versions {
		names[ver.ID] = ver.Name
		rv := records.EncounterVersion{Name: ver.Name, Creatures: aiVersionRows(e.Creatures, ver)}
		if ver.Pick != nil {
			rv.Test, rv.Result = ver.Pick.TestName, ver.Pick.ResultLabel
		}
		ref.Versions = append(ref.Versions, rv)
	}
	if e.Picked != nil {
		ref.Playing = names[e.Picked.Version]
		ref.Open = e.Picked.Open
	}
	return ref
}

func aiCreatureRef(c encounters.Creature) records.EncounterCreature {
	return records.EncounterCreature{EntityID: c.EntityID, Name: c.Name, Count: c.Count, Group: c.Group, Start: c.Start}
}

// aiVersionRows is every creature a version plays: the base rows it keeps,
// at its counts, then the rows it adds.
func aiVersionRows(base []encounters.Creature, ver encounters.Version) []records.EncounterCreature {
	removed := map[string]bool{}
	for _, id := range ver.Remove {
		removed[id] = true
	}
	counts := map[string]int{}
	for _, cc := range ver.Counts {
		counts[cc.Row] = cc.Count
	}
	out := []records.EncounterCreature{}
	for _, c := range base {
		if removed[c.ID] {
			continue
		}
		if n, ok := counts[c.ID]; ok {
			c.Count = n
		}
		out = append(out, aiCreatureRef(c))
	}
	for _, c := range ver.Add {
		out = append(out, aiCreatureRef(c))
	}
	return out
}

// aiRowKey is what makes a version's line the same row as a base one: the
// same creature, group and start. Only the count may differ.
func aiRowKey(entityID, name, group, start string) string {
	who := "p:" + entityID
	if entityID == "" {
		who = "n:" + strings.ToLower(strings.TrimSpace(name))
	}
	return who + "|" + group + "|" + start
}

// aiVersions turns each version's whole creature list into what the plugin
// stores: changes from the base rows. A version named as before keeps its
// id, and so does an added row it had, so stages naming them still find
// them; every other id is one no row of the fight had, before or now.
func aiVersions(in []records.EncounterVersionInput, base []encounters.Creature, old []encounters.Version, oldRows []encounters.Creature) []encounters.Version {
	taken, inBase := map[string]bool{}, map[string]bool{}
	for _, c := range base {
		taken[c.ID], inBase[c.ID] = true, true
	}
	for _, c := range oldRows {
		taken[c.ID] = true
	}
	vtaken := map[string]bool{}
	oldByName := map[string]encounters.Version{}
	for _, v := range old {
		vtaken[v.ID] = true
		oldByName[strings.ToLower(v.Name)] = v
		for _, c := range v.Add {
			taken[c.ID] = true
		}
	}
	fresh := func(prefix string, used map[string]bool) string {
		for n := 1; ; n++ {
			if id := prefix + strconv.Itoa(n); !used[id] {
				used[id] = true
				return id
			}
		}
	}
	out := make([]encounters.Version, 0, len(in))
	for _, v := range in {
		prev, had := oldByName[strings.ToLower(v.Name)]
		ver := encounters.Version{Name: v.Name, Add: []encounters.Creature{}, Remove: []string{}, Counts: []encounters.CountChange{}}
		if had {
			ver.ID = prev.ID
		} else {
			ver.ID = fresh("v", vtaken)
		}
		if v.TestID != "" {
			ver.Pick = &encounters.Pick{Test: v.TestID, Result: v.ResultID}
		}
		used := make([]bool, len(base))
		reused := map[string]bool{}
		for _, c := range v.Creatures {
			key := aiRowKey(c.EntityID, c.Name, c.Group, c.Start)
			matched := false
			for i, b := range base {
				if !used[i] && aiRowKey(b.EntityID, b.Name, b.Group, b.Start) == key {
					used[i], matched = true, true
					if b.Count != c.Count {
						ver.Counts = append(ver.Counts, encounters.CountChange{Row: b.ID, Count: c.Count})
					}
					break
				}
			}
			if matched {
				continue
			}
			row := encounters.Creature{EntityID: c.EntityID, Name: c.Name, Count: c.Count, Group: c.Group, Start: c.Start}
			for _, pa := range prev.Add {
				if !reused[pa.ID] && !inBase[pa.ID] && aiRowKey(pa.EntityID, pa.Name, pa.Group, pa.Start) == key {
					row.ID, reused[pa.ID] = pa.ID, true
					break
				}
			}
			if row.ID == "" {
				row.ID = fresh("ai", taken)
			}
			ver.Add = append(ver.Add, row)
		}
		for i, b := range base {
			if !used[i] {
				ver.Remove = append(ver.Remove, b.ID)
			}
		}
		out = append(out, ver)
	}
	return out
}

// aiEncounterSave builds the whole-encounter body; rows get fresh ids,
// since an AI block replaces the list rather than editing rows.
func aiEncounterSave(in records.EncounterInput) encounters.SaveInput {
	out := encounters.SaveInput{Name: in.Name, Ready: in.Ready, Heroes: in.HeroIDs, Creatures: []encounters.Creature{}}
	for i, c := range in.Creatures {
		out.Creatures = append(out.Creatures, encounters.Creature{
			ID: "ai" + strconv.Itoa(i+1), EntityID: c.EntityID, Name: c.Name, Count: c.Count, Group: c.Group, Start: c.Start,
		})
	}
	return out
}

// keepRowIDs gives each new row the id of an old row for the same page, in
// order, so stages that name the old row still find it. Other rows get an
// id no old row had.
func keepRowIDs(rows, old []encounters.Creature) {
	taken := map[string]bool{}
	for _, o := range old {
		taken[o.ID] = true
	}
	kept := map[string]bool{}
	matched := make([]bool, len(rows))
	for i := range rows {
		for _, o := range old {
			if !kept[o.ID] && o.EntityID != "" && o.EntityID == rows[i].EntityID {
				kept[o.ID], matched[i] = true, true
				rows[i].ID = o.ID
				break
			}
		}
	}
	n := 0
	for i := range rows {
		if matched[i] {
			continue
		}
		for {
			n++
			if id := "ai" + strconv.Itoa(n); !taken[id] {
				rows[i].ID, taken[id] = id, true
				break
			}
		}
	}
}

func (a aiEncountersAdapter) ListForPage(ctx context.Context, campaignID, pageID string, act records.Actor) ([]records.EncounterRef, error) {
	list, err := a.svc.ListForPage(ctx, campaignID, pageID, aiEncounterViewer(act))
	if err != nil {
		return nil, err
	}
	out := make([]records.EncounterRef, 0, len(list.Encounters))
	for _, e := range list.Encounters {
		out = append(out, aiEncounterRef(e))
	}
	return out, nil
}

func (a aiEncountersAdapter) Create(ctx context.Context, campaignID, pageID string, act records.Actor, in records.EncounterInput) error {
	body := aiEncounterSave(in)
	body.Versions = aiVersions(in.Versions, body.Creatures, nil, nil)
	_, err := a.svc.Create(ctx, campaignID, pageID, aiEncounterViewer(act), body)
	return err
}

func (a aiEncountersAdapter) Update(ctx context.Context, campaignID, id string, act records.Actor, in records.EncounterInput, version int) error {
	body := aiEncounterSave(in)
	body.Version = &version
	// An AI block knows nothing of stages or versions, so the ones the DM
	// planned are kept: a row for the same page keeps its old id, and what
	// the stages and versions still point at survives.
	cur, err := a.svc.Get(ctx, campaignID, id, aiEncounterViewer(act))
	if err != nil {
		return err
	}
	keepRowIDs(body.Creatures, cur.Creatures)
	if in.SetVersions {
		body.Versions = aiVersions(in.Versions, body.Creatures, cur.Versions, cur.Creatures)
	} else {
		body.Versions = encounters.CarryVersions(cur.Versions, body.Creatures)
	}
	rows := append([]encounters.Creature{}, body.Creatures...)
	for _, ver := range body.Versions {
		rows = append(rows, ver.Add...)
	}
	body.Stages = encounters.CarryStages(cur.Stages, rows)
	_, err = a.svc.Update(ctx, campaignID, id, aiEncounterViewer(act), body)
	return err
}

func (a aiEncountersAdapter) Delete(ctx context.Context, campaignID, id string, act records.Actor) error {
	return a.svc.Delete(ctx, campaignID, id, aiEncounterViewer(act))
}

// All reads the newest encounters, up to the search cap, one by one; the
// export is rare and an AI only needs the names to update by.
func (a aiEncountersAdapter) All(ctx context.Context, campaignID string, act records.Actor) ([]records.EncounterRef, error) {
	v := aiEncounterViewer(act)
	items, _, err := a.svc.Search(ctx, campaignID, "", encounters.MaxSearchLimit, v)
	if err != nil {
		return nil, err
	}
	out := make([]records.EncounterRef, 0, len(items))
	for _, it := range items {
		e, err := a.svc.Get(ctx, campaignID, it.ID, v)
		if err != nil {
			return nil, err
		}
		out = append(out, aiEncounterRef(*e))
	}
	return out, nil
}

// encountersSceneAdapter implements encounters.SceneDirectory: the
// campaign's players from its member list, a player's view of a page from
// the page's own rules, and un-hiding through the DM Screen's Reveal, so a
// scene can reveal exactly what the Reveal card can.
type encountersSceneAdapter struct {
	members campaignMemberLister
	svc     entities.EntityService
	cards   entities.PageCards
	reveal  *dmHiddenAdapter
	hub     dmBrowserHub
}

// campaignMemberLister is the one campaigns method the scene adapter needs.
type campaignMemberLister interface {
	ListMembers(ctx context.Context, campaignID string) ([]campaigns.CampaignMember, error)
	IsUserDmGranted(ctx context.Context, campaignID, userID string) (bool, error)
}

// PlayersHere counts open browser sockets only: a shown page goes out over
// them, and never into Foundry.
func (a *encountersSceneAdapter) PlayersHere(ctx context.Context, campaignID string) (int, error) {
	if a.hub == nil {
		return 0, nil
	}
	ms, err := a.members.ListMembers(ctx, campaignID)
	if err != nil {
		return 0, err
	}
	open := a.hub.BrowserUserIDs(campaignID)
	n := 0
	for _, m := range ms {
		if m.Role >= campaigns.RoleOwner || !slices.Contains(open, m.UserID) {
			continue
		}
		if granted, err := a.members.IsUserDmGranted(ctx, campaignID, m.UserID); err == nil && granted {
			continue
		}
		n++
	}
	return n, nil
}

func (a *encountersSceneAdapter) Players(ctx context.Context, campaignID string) ([]encounters.Player, error) {
	ms, err := a.members.ListMembers(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	out := []encounters.Player{}
	for _, m := range ms {
		if m.Role >= campaigns.RoleOwner {
			continue
		}
		name := m.DisplayName
		if m.CharacterName != nil && *m.CharacterName != "" {
			name = *m.CharacterName + " (" + m.DisplayName + ")"
		}
		out = append(out, encounters.Player{UserID: m.UserID, Name: name})
	}
	return out, nil
}

func (a *encountersSceneAdapter) PlayerCanView(ctx context.Context, campaignID, entityID, userID string) (bool, error) {
	cards, err := a.cards.InCampaign(ctx, campaignID, []string{entityID})
	if err != nil {
		return false, err
	}
	if _, ok := cards[entityID]; !ok {
		return false, nil
	}
	ep, err := a.svc.CheckEntityAccess(ctx, entityID, permissions.RolePlayer, userID)
	if err != nil {
		return false, err
	}
	return ep.CanView, nil
}

func (a *encountersSceneAdapter) Reveal(ctx context.Context, campaignID, entityID string) (string, error) {
	return a.reveal.Reveal(ctx, entityID, campaignID)
}

// encountersShowPublisher sends a shown item over the WebSocket hub: to
// everyone, or to its one player, whom the DM team joins by the hub's rule.
type encountersShowPublisher struct {
	bus ws.EventBus
}

func (p *encountersShowPublisher) Shown(campaignID string, item encounters.ShownItem) {
	msg := ws.NewMessage(ws.MsgTableShown, campaignID, item.ID, item)
	if item.To == "" {
		msg.Public = true
	} else {
		msg.AllowedUsers = []string{item.To}
	}
	// A page shown outside a scene is for Chronicle's own screens.
	if item.Scene == "" {
		msg.Sources = []string{ws.BrowserSource}
	}
	p.bus.Publish(msg)
}

// dmPageTeller lets the DM Screen's Reveal tell the players, through the same
// service the page's own tick uses.
type dmPageTeller struct {
	run encounters.RunService
}

func (a dmPageTeller) TellPlayers(ctx context.Context, campaignID, entityID string, v dmscreen.Viewer) error {
	return a.run.ShowPage(ctx, campaignID, encounters.Viewer{UserID: v.UserID, VisibilityRole: v.Role}, entityID)
}

func (a dmPageTeller) PlayersHere(ctx context.Context, campaignID string, v dmscreen.Viewer) (int, error) {
	return a.run.PlayersHere(ctx, campaignID, encounters.Viewer{UserID: v.UserID, VisibilityRole: v.Role})
}

// publishFightChanged tells the DMs' open screens to read the fight again, and
// everyone else's screen, an app's frame of it included, that the turn order
// they may see is stale. Neither carries anything or goes to Foundry's module.
func publishFightChanged(bus ws.EventBus, campaignID string) {
	msg := ws.NewMessage(ws.MsgFightChanged, campaignID, "", nil)
	msg.RequiresDM = true
	msg.Sources = []string{ws.BrowserSource}
	bus.Publish(msg)
	stale := ws.NewMessage(ws.MsgFightStale, campaignID, "", nil)
	stale.Public = true
	stale.Sources = []string{ws.BrowserSource, ws.NotesAppSource}
	bus.Publish(stale)
}

// encountersMonsterAdapter implements encounters.MonsterDirectory over the
// list the GM's Foundry client reported.
type encountersMonsterAdapter struct {
	repo syncapi.FoundryMonsterRepository
	// matcher says which creature pages are which monsters.
	matcher *syncapi.FoundryMatcher
}

var _ encounters.MonsterDirectory = encountersMonsterAdapter{}

func (a encountersMonsterAdapter) Monsters(ctx context.Context, campaignID string, names, pageIDs []string) (map[string]encounters.MonsterFigures, error) {
	out := map[string]encounters.MonsterFigures{}
	list, err := a.repo.Get(ctx, campaignID)
	if err != nil || list == nil {
		return out, err
	}
	want := make(map[string]bool, len(names))
	for _, n := range names {
		want[strings.ToLower(strings.TrimSpace(n))] = true
	}
	inWorld := map[string]bool{}
	for _, m := range list.Monsters {
		k := strings.ToLower(strings.TrimSpace(m.Name))
		// Foundry places a world actor before a compendium entry.
		if _, have := out[k]; !want[k] || inWorld[k] || (have && m.Pack != "") {
			continue
		}
		inWorld[k] = m.Pack == ""
		ev, _ := monsterEV(m)
		out[k] = encounters.MonsterFigures{Level: m.Level, Organization: m.Organization, EV: ev}
	}
	if len(pageIDs) == 0 || a.matcher == nil {
		return out, nil
	}
	all, err := a.matcher.All(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	for _, c := range all.Matches {
		if c.Monster != nil && c.State == syncapi.MatchMatched && slices.Contains(pageIDs, c.EntityID) {
			out[c.EntityID] = encounters.MonsterFigures{Level: c.Monster.Level, Organization: c.Monster.Organization, EV: c.Monster.EV}
		}
	}
	return out, nil
}
