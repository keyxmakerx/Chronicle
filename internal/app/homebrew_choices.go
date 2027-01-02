package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/calendar"
	"github.com/keyxmakerx/chronicle/internal/plugins/crafting"
	"github.com/keyxmakerx/chronicle/internal/plugins/decks"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/fieldrules"
	"github.com/keyxmakerx/chronicle/internal/plugins/homebrew"
	"github.com/keyxmakerx/chronicle/internal/plugins/trackers"
	"github.com/keyxmakerx/chronicle/internal/systems"
)

func init() {
	addWorkshopSource("the pick lists", registerWorkshopChoices)
}

// The lists of a campaign's own things the Workshop's forms offer. Each holds
// the value its part, event or action stores: a name where the recipe has to
// survive being shared, an id or key where the owner stores one.
const (
	pickFromAncestries      = "ancestries"
	pickFromCategories      = "categories"
	pickFromPages           = "pages"
	pickFromCreatures       = "creatures"
	pickFromVariantRecipes  = "variant-recipes"
	pickFromVariantAddons   = "variant-addons"
	pickFromDecks           = "decks"
	pickFromDeckNames       = "deck-names"
	pickFromCardNames       = "card-names"
	pickFromPlayFields      = "play-fields"
	pickFromConditions      = "conditions"
	pickFromHeroFields      = "hero-fields"
	pickFromRuleFollows     = "rule-follows"
	pickFromTrackers        = "trackers"
	pickFromItems           = "items"
	pickFromCraftRecipes    = "crafting-recipes"
	pickFromCharacteristics = "characteristics"
	pickFromEras            = "eras"
	pickFromMoons           = "moons"
	pickFromCalendarRolls   = "calendar-rolls"
	pickFromRollResults     = "calendar-roll-results"
)

// workshopMaxPages bounds the pages one list reads, 100 at a time. The
// campaign's other pages can still be reached by naming the place elsewhere.
const workshopMaxPages = 1000

// workshopChoices reads the lists. Only a Director is ever given one
// (homebrew.Service.Choices), so each is read as the campaign's owner.
type workshopChoices struct{ d workshopDeps }

// registerWorkshopChoices plugs every list in. One whose plugin is off is
// empty rather than missing, so a form can say there is nothing to pick.
func registerWorkshopChoices(reg *homebrew.Registry, d workshopDeps) error {
	w := workshopChoices{d: d}
	for name, list := range map[string]homebrew.ChoicesFunc{
		pickFromAncestries:      w.ancestries,
		pickFromCategories:      w.categories,
		pickFromPages:           w.pages,
		pickFromCreatures:       w.creatures,
		pickFromVariantRecipes:  w.variantRecipes("base"),
		pickFromVariantAddons:   w.variantRecipes("addon"),
		pickFromDecks:           w.decks,
		pickFromDeckNames:       w.deckNames,
		pickFromCardNames:       w.cardNames,
		pickFromPlayFields:      w.playFields,
		pickFromConditions:      w.conditions,
		pickFromHeroFields:      w.heroFields,
		pickFromRuleFollows:     w.ruleFollows,
		pickFromTrackers:        w.trackers,
		pickFromItems:           w.items,
		pickFromCraftRecipes:    w.craftingRecipes,
		pickFromCharacteristics: w.characteristics,
		pickFromEras:            w.calendarList(eraNames),
		pickFromMoons:           w.calendarList(moonNames),
		pickFromCalendarRolls:   w.calendarRolls,
		pickFromRollResults:     w.calendarRollResults,
	} {
		if err := reg.RegisterChoices(name, list); err != nil {
			return err
		}
	}
	return nil
}

// named is choices whose value is the name itself, without repeats.
func named(names []string) []homebrew.Choice {
	out := make([]homebrew.Choice, 0, len(names))
	seen := map[string]bool{}
	for _, n := range names {
		if n = strings.TrimSpace(n); n == "" || seen[strings.ToLower(n)] {
			continue
		}
		seen[strings.ToLower(n)] = true
		out = append(out, homebrew.Choice{Value: n, Label: n})
	}
	return out
}

func (w workshopChoices) ancestries(ctx context.Context, campaignID string) ([]homebrew.Choice, error) {
	if w.d.SystemEntries == nil {
		return nil, nil
	}
	list, err := w.d.SystemEntries.List(ctx, campaignID, "ancestry", systems.EntryActor{IsDirector: true})
	if err != nil {
		return nil, err
	}
	out := make([]homebrew.Choice, 0, len(list))
	for _, e := range list {
		out = append(out, homebrew.Choice{Value: e.Slug, Label: e.Name})
	}
	return out, nil
}

func (w workshopChoices) categories(ctx context.Context, campaignID string) ([]homebrew.Choice, error) {
	types, err := w.d.Entities.GetEntityTypes(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(types))
	for _, t := range types {
		names = append(names, t.Name)
	}
	return named(names), nil
}

func (w workshopChoices) pages(ctx context.Context, campaignID string) ([]homebrew.Choice, error) {
	return w.pagesOf(ctx, campaignID, 0)
}

// pagesOf lists a category's pages by name; 0 is every category.
func (w workshopChoices) pagesOf(ctx context.Context, campaignID string, typeID int) ([]homebrew.Choice, error) {
	var out []homebrew.Choice
	opts := entities.ListOptions{PerPage: 100}
	for opts.Page = 1; len(out) < workshopMaxPages; opts.Page++ {
		list, total, err := w.d.Entities.List(ctx, campaignID, typeID, permissions.RoleOwner, "", opts)
		if err != nil {
			return nil, err
		}
		for i := range list {
			out = append(out, homebrew.Choice{Value: list[i].ID, Label: list[i].Name})
		}
		if len(list) == 0 || len(out) >= total {
			break
		}
	}
	return out, nil
}

func (w workshopChoices) creatures(ctx context.Context, campaignID string) ([]homebrew.Choice, error) {
	types, err := w.d.Entities.GetEntityTypes(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	var out []homebrew.Choice
	seen := map[string]bool{}
	for _, t := range types {
		if t.PresetCategory == nil || *t.PresetCategory != entities.PresetCreature {
			continue
		}
		list, err := w.pagesOf(ctx, campaignID, t.ID)
		if err != nil {
			return nil, err
		}
		// A category lists its sub-categories' pages too.
		for _, c := range list {
			if !seen[c.Value] {
				seen[c.Value] = true
				out = append(out, c)
			}
		}
	}
	return out, nil
}

// variantRecipes lists the pages holding one part of a variant recipe: "base"
// for a whole recipe, "addon" for one that adds to another.
func (w workshopChoices) variantRecipes(part string) homebrew.ChoicesFunc {
	return func(ctx context.Context, campaignID string) ([]homebrew.Choice, error) {
		if w.d.SystemState == nil || w.d.Systems == nil {
			return nil, nil
		}
		sys := enabledSystemID(ctx, w.d.Systems, campaignID)
		if sys == "" {
			return nil, nil
		}
		list, _, err := w.d.SystemState.ListByKey(ctx, campaignID, sys, variantKey)
		if err != nil {
			return nil, err
		}
		var out []homebrew.Choice
		for _, it := range list {
			var doc struct {
				Recipe *struct {
					Part string `json:"part"`
				} `json:"recipe"`
			}
			if json.Unmarshal(it.GM, &doc) != nil || doc.Recipe == nil || (doc.Recipe.Part == "addon") != (part == "addon") {
				continue
			}
			out = append(out, homebrew.Choice{Value: it.EntityID, Label: it.EntityName})
		}
		return out, nil
	}
}

// deckList is the campaign's decks, as its Director sees them.
func (w workshopChoices) deckList(ctx context.Context, campaignID string) (decks.Service, []decks.DirectorDeck, error) {
	if w.d.Decks == nil {
		return nil, nil, nil
	}
	svc, _ := w.d.Decks.services()
	if svc == nil {
		return nil, nil, nil
	}
	got, err := svc.List(ctx, campaignID, deckChoiceViewer)
	if err != nil {
		return nil, nil, err
	}
	l, _ := got.(decks.DirectorList)
	return svc, l.Decks, nil
}

var deckChoiceViewer = decks.Viewer{Director: true, VisibilityRole: permissions.RoleOwner}

func (w workshopChoices) decks(ctx context.Context, campaignID string) ([]homebrew.Choice, error) {
	_, list, err := w.deckList(ctx, campaignID)
	out := make([]homebrew.Choice, 0, len(list))
	for _, d := range list {
		out = append(out, homebrew.Choice{Value: d.ID, Label: d.Name})
	}
	return out, err
}

func (w workshopChoices) deckNames(ctx context.Context, campaignID string) ([]homebrew.Choice, error) {
	_, list, err := w.deckList(ctx, campaignID)
	names := make([]string, 0, len(list))
	for _, d := range list {
		names = append(names, d.Name)
	}
	return named(names), err
}

// maxDecksWithCards bounds how many decks the card list opens, since each is
// a read of its own.
const maxDecksWithCards = 20

func (w workshopChoices) cardNames(ctx context.Context, campaignID string) ([]homebrew.Choice, error) {
	svc, list, err := w.deckList(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	var out []homebrew.Choice
	for i, d := range list {
		if i >= maxDecksWithCards {
			break
		}
		got, err := svc.Get(ctx, campaignID, d.ID, deckChoiceViewer)
		if err != nil {
			return nil, err
		}
		full, _ := got.(decks.DirectorDeck)
		for _, c := range full.Cards {
			out = append(out, homebrew.Choice{Value: c.Name, Label: c.Name, Of: d.Name})
		}
	}
	return out, nil
}

func (w workshopChoices) playFields(ctx context.Context, campaignID string) ([]homebrew.Choice, error) {
	fields, err := sheetPlayFields(ctx, w.d.Entities, campaignID)
	out := make([]homebrew.Choice, 0, len(fields))
	for _, f := range fields {
		out = append(out, homebrew.Choice{Value: f.Key, Label: f.Label})
	}
	return out, err
}

func (w workshopChoices) conditions(ctx context.Context, campaignID string) ([]homebrew.Choice, error) {
	fields, err := sheetPlayFields(ctx, w.d.Entities, campaignID)
	var out []homebrew.Choice
	for _, f := range fields {
		for _, c := range f.Options {
			out = append(out, homebrew.Choice{Value: c, Label: c, Of: f.Key})
		}
	}
	return out, err
}

// heroFields are the fields of the campaign's character categories.
func (w workshopChoices) heroFields(ctx context.Context, campaignID string) ([]homebrew.Choice, error) {
	return w.fieldsOf(ctx, campaignID, func(t entities.EntityType) bool {
		return t.PresetCategory != nil && *t.PresetCategory == "character"
	})
}

func (w workshopChoices) fieldsOf(ctx context.Context, campaignID string, want func(entities.EntityType) bool) ([]homebrew.Choice, error) {
	types, err := w.d.Entities.GetEntityTypes(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	var out []homebrew.Choice
	seen := map[string]bool{}
	for _, t := range types {
		if !want(t) {
			continue
		}
		for _, f := range t.Fields {
			if f.Key == "" || seen[f.Key] {
				continue
			}
			seen[f.Key] = true
			label := f.Label
			if label == "" {
				label = f.Key
			}
			out = append(out, homebrew.Choice{Value: f.Key, Label: label})
		}
	}
	return out, nil
}

// ruleFollows is what a worked-out field can follow: a field of the same page,
// a moon, a tracker on the page, or the time of day.
func (w workshopChoices) ruleFollows(ctx context.Context, campaignID string) ([]homebrew.Choice, error) {
	out := []homebrew.Choice{{Value: fieldrules.FollowTimeOfDay, Label: "The time of day"}}
	moons, err := w.calendarList(moonNames)(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	for _, m := range moons {
		out = append(out, homebrew.Choice{Value: fieldrules.FollowMoonPrefix + m.Value, Label: "The moon " + m.Label})
	}
	kinds, err := w.trackers(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	for _, k := range kinds {
		out = append(out, homebrew.Choice{Value: fieldrules.FollowTrackerPrefix + k.Value, Label: "The tracker " + k.Label})
	}
	fields, err := w.fieldsOf(ctx, campaignID, func(entities.EntityType) bool { return true })
	return append(out, fields...), err
}

func (w workshopChoices) trackers(ctx context.Context, campaignID string) ([]homebrew.Choice, error) {
	if w.d.Trackers == nil {
		return nil, nil
	}
	kinds, _, err := w.d.Trackers.Kinds(ctx, campaignID, trackers.Viewer{MemberRole: permissions.RoleOwner, VisibilityRole: permissions.RoleOwner, Director: true})
	names := make([]string, 0, len(kinds))
	for _, k := range kinds {
		names = append(names, k.Name)
	}
	return named(names), err
}

func (w workshopChoices) items(ctx context.Context, campaignID string) ([]homebrew.Choice, error) {
	if w.d.Crafting == nil {
		return nil, nil
	}
	c, err := w.d.Crafting.Catalog(ctx, campaignID, craftingChoiceViewer)
	if err != nil || c == nil {
		return nil, err
	}
	names := make([]string, 0, len(c.Items))
	for _, it := range c.Items {
		names = append(names, it.Name)
	}
	return named(names), nil
}

var craftingChoiceViewer = crafting.Viewer{Director: true, MemberRole: permissions.RoleOwner, VisibilityRole: permissions.RoleOwner}

func (w workshopChoices) craftingRecipes(ctx context.Context, campaignID string) ([]homebrew.Choice, error) {
	if w.d.Crafting == nil {
		return nil, nil
	}
	list, err := w.d.Crafting.ListRecipes(ctx, campaignID, craftingChoiceViewer)
	names := make([]string, 0, len(list))
	for _, r := range list {
		names = append(names, r.Name)
	}
	return named(names), err
}

func (w workshopChoices) characteristics(ctx context.Context, campaignID string) ([]homebrew.Choice, error) {
	if w.d.PowerRolls == nil {
		return nil, nil
	}
	line, err := w.d.PowerRolls.PowerRollOn(ctx, campaignID, "", "", false)
	if err != nil || !line.Declared {
		return nil, err
	}
	names := make([]string, 0, len(line.Characteristics))
	for _, c := range line.Characteristics {
		names = append(names, c.Label)
	}
	return named(names), nil
}

// calendarList reads names off the campaign's main calendar.
func (w workshopChoices) calendarList(names func(*calendar.Calendar) []string) homebrew.ChoicesFunc {
	return func(ctx context.Context, campaignID string) ([]homebrew.Choice, error) {
		c, err := w.mainCalendar(ctx, campaignID)
		if err != nil || c == nil {
			return nil, err
		}
		return named(names(c)), nil
	}
}

func (w workshopChoices) mainCalendar(ctx context.Context, campaignID string) (*calendar.Calendar, error) {
	if w.d.FieldRules == nil || w.d.FieldRules.calendars == nil || !w.d.Health.IsHealthy(calendar.PluginSlug) {
		return nil, nil
	}
	cal, err := w.d.FieldRules.calendars.GetDefaultCalendarForViewer(ctx, campaignID, permissions.SystemViewer(permissions.RoleOwner))
	var ae *apperror.AppError
	if errors.As(err, &ae) && ae.Code == http.StatusNotFound {
		// A campaign without a calendar has nothing to pick, which is no fault.
		return nil, nil
	}
	return cal, err
}

func eraNames(c *calendar.Calendar) []string {
	out := make([]string, 0, len(c.Eras))
	for _, e := range c.Eras {
		out = append(out, e.Name)
	}
	return out
}

func moonNames(c *calendar.Calendar) []string {
	out := make([]string, 0, len(c.Moons))
	for _, m := range c.Moons {
		out = append(out, m.Name)
	}
	return out
}

// rollingEvents are the main calendar's events with a roll.
func (w workshopChoices) rollingEvents(ctx context.Context, campaignID string) ([]calendar.RollingEvent, error) {
	c, err := w.mainCalendar(ctx, campaignID)
	if err != nil || c == nil {
		return nil, err
	}
	t, ok := w.d.FieldRules.calendars.(calendar.DayStoryTeller)
	if !ok {
		return nil, nil
	}
	return t.RollingEvents(ctx, c.ID, campaignID)
}

func (w workshopChoices) calendarRolls(ctx context.Context, campaignID string) ([]homebrew.Choice, error) {
	list, err := w.rollingEvents(ctx, campaignID)
	names := make([]string, 0, len(list))
	for _, e := range list {
		names = append(names, e.Event)
	}
	return named(names), err
}

func (w workshopChoices) calendarRollResults(ctx context.Context, campaignID string) ([]homebrew.Choice, error) {
	list, err := w.rollingEvents(ctx, campaignID)
	var out []homebrew.Choice
	for _, e := range list {
		for _, c := range named(e.Results) {
			c.Of = e.Event
			out = append(out, c)
		}
	}
	return out, err
}
