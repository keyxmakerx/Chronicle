package app

import (
	"context"
	"math"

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
// service has checked the picks, as the player's own change.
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
	if e.OwnerUserID != nil {
		h.OwnerUserID = *e.OwnerUserID
	}
	return h, nil
}

// Apply merges one patch. The owner is read again here so a page whose claim
// moved between the check and the write is never changed for the old player.
func (a levelUpSheetAdapter) Apply(ctx context.Context, campaignID, entityID, userID string, patch map[string]any) error {
	e, err := a.entities.GetByID(ctx, entityID)
	if err != nil {
		return err
	}
	if e == nil || e.CampaignID != campaignID || !e.IsOwnedBy(userID) {
		return apperror.NewNotFound("that level-up is not open")
	}
	wctx := changesource.With(entities.WithActor(ctx, userID), changesource.Source{Kind: changesource.KindWeb, UserID: userID})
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

func (a levelTableAdapter) Row(ctx context.Context, campaignID string, hero dmscreen.LevelUpHero, userID string, level int) (*dmscreen.LevelRow, error) {
	key := a.classKey(ctx, campaignID)
	class, _ := hero.Fields[key].(string)
	if class == "" || a.entries == nil {
		return nil, nil
	}
	entry, err := a.entries.FindByName(ctx, campaignID, key, class, systems.EntryActor{UserID: userID})
	if err != nil || entry == nil {
		return nil, err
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
