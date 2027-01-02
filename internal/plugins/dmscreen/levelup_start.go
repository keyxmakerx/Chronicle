package dmscreen

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// maxStartLevel bounds how many rows a hero made above level 1 reads.
const maxStartLevel = 30

// StartOption is one thing a level 1 choice offers. Ability holds only the
// parts the level-up story shows a player.
type StartOption struct {
	Name        string
	Description string
	Ability     map[string]any
}

// StartAsk is a choice the class table asks at level 1, for the hero maker.
type StartAsk struct {
	ID      string
	Kind    string
	Verb    string
	Count   int
	Options []StartOption
}

// StartingAsks implements Service. A new hero never sees the level-up story,
// so the maker asks level 1's choices itself. The table is read as in
// StartingGives. An ask that cannot be answered in full (no options, or
// fewer than it wants) is left out rather than offered broken.
func (s *service) StartingAsks(ctx context.Context, campaignID, userID string, fields map[string]any) []StartAsk {
	if s.src.LevelTable == nil || len(fields) == 0 {
		return nil
	}
	row := s.tableRow(ctx, campaignID, &LevelUpHero{Fields: fields}, userID, 1)
	if row == nil {
		return nil
	}
	perk := s.perkOf(ctx, campaignID)
	var out []StartAsk
	for _, a := range row.Asks {
		ask := StartAsk{ID: a.ID, Kind: a.Kind, Verb: askVerbs[a.Kind], Count: a.Count}
		switch a.Kind {
		case "skill", "language", "perk":
			for _, w := range a.From {
				o := StartOption{Name: w}
				if a.Kind == "perk" && perk != nil {
					if _, desc, ok := perk(w); ok {
						o.Description = PlainRefs(desc)
					}
				}
				ask.Options = append(ask.Options, o)
			}
		default:
			for _, o := range a.Options {
				ask.Options = append(ask.Options, StartOption{Name: o.Name, Description: o.Description, Ability: shownAbility(o.Ability)})
			}
		}
		if a.ID == "" || a.Count < 1 || len(ask.Options) < a.Count {
			continue
		}
		out = append(out, ask)
	}
	return out
}

// shownAbility keeps the parts of an ability the story's lines are made from.
func shownAbility(a map[string]any) map[string]any {
	if len(a) == 0 {
		return nil
	}
	out := map[string]any{}
	for _, k := range abilityOrder {
		if v, ok := a[k]; ok {
			out[k] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// StartingGives implements Service. A hero is made at a level without the
// level-up story, so what the class table gives outright up to that level
// (features, abilities, increases) would never reach the sheet. picks are
// the maker's answers to level 1's choices, by ask id: an ask left out stays
// unanswered, and one answered must be answered in full from its own list.
//
// fields are the new hero's, read but not changed; the answer holds only the
// keys to set. The table is read as userID may see the class as a player,
// even when userID is a Director, so a class kept to Directors gives
// nothing here; and only a class a Director accepted counts. Without picks a
// failure gives nothing, so it never stops the hero being made; with picks
// it is an error, so a choice is never dropped in silence.
func (s *service) StartingGives(ctx context.Context, campaignID, userID string, fields map[string]any, level int, picks map[string][]string) (map[string]any, error) {
	if s.src.LevelTable == nil || len(fields) == 0 {
		return nil, noStartPicks(picks)
	}
	level = min(max(level, 1), maxStartLevel)
	hero := &LevelUpHero{Fields: map[string]any{}}
	for k, v := range fields {
		hero.Fields[k] = v
	}
	out := map[string]any{}
	skills, perk := s.skillIDs(ctx, campaignID), s.perkOf(ctx, campaignID)
	for lv := 1; lv <= level; lv++ {
		row := s.tableRow(ctx, campaignID, hero, userID, lv)
		use, chosen := &LevelRow{Level: lv}, &LevelUpPicks{}
		if row != nil {
			use.Gives = row.Gives
			use.Sums = row.Sums
		}
		if lv == 1 && len(picks) > 0 {
			if row != nil {
				for _, a := range row.Asks {
					if _, ok := picks[a.ID]; ok {
						use.Asks = append(use.Asks, a)
					}
				}
			}
			var err error
			if chosen, err = validatePicks(use, nil, LevelUpPicksInput{Asks: picks}); err != nil {
				return nil, err
			}
		}
		if len(use.Gives) == 0 && len(use.Asks) == 0 {
			continue
		}
		patch, err := buildPatch(lv, use, hero, chosen, skills, perk)
		if err != nil {
			if len(picks) > 0 {
				return nil, err
			}
			slog.Warn("a new hero's class table could not be applied", "campaign", campaignID, "level", lv, "error", err)
			return nil, nil
		}
		// The level is the maker's to set, not the table's.
		delete(patch, "level")
		for k, v := range patch {
			hero.Fields[k], out[k] = v, v
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// PastStart implements Service. The signs are any experience points, a listed
// feature or ability that carries a level above 1, and one the class table
// names only above level 1.
func (s *service) PastStart(ctx context.Context, campaignID, userID string, fields map[string]any) bool {
	if def := s.respiteDef(ctx, campaignID); def != nil && def.Bank != nil {
		if xp, ok := wholeField(fields, def.Bank.Into); ok && xp > 0 {
			return true
		}
	}
	type key struct{ kind, name string }
	held := map[key]bool{}
	for _, kind := range []string{"feature", "ability"} {
		raw, _ := fields[listFields[kind]].(string)
		var items []any
		if json.Unmarshal([]byte(raw), &items) != nil {
			continue
		}
		for _, it := range items {
			name, _ := it.(string)
			if m, ok := it.(map[string]any); ok {
				name, _ = m["name"].(string)
				if sheetLevel(m["level"]) > 1 {
					return true
				}
			}
			if name = strings.ToLower(strings.TrimSpace(name)); name != "" {
				held[key{kind, name}] = true
			}
		}
	}
	if len(held) == 0 {
		return false
	}
	names := func(level int) map[key]bool {
		out := map[key]bool{}
		row := s.tableRow(ctx, campaignID, &LevelUpHero{Fields: fields}, userID, level)
		if row == nil {
			return out
		}
		for _, g := range row.Gives {
			out[key{g.Kind, strings.ToLower(strings.TrimSpace(g.Name))}] = true
		}
		for _, a := range row.Asks {
			for _, o := range a.Options {
				out[key{a.Kind, strings.ToLower(strings.TrimSpace(o.Name))}] = true
			}
		}
		return out
	}
	first := names(1)
	for level := 2; level <= maxStartLevel; level++ {
		for k := range names(level) {
			if held[k] && !first[k] {
				return true
			}
		}
	}
	return false
}

// noStartPicks refuses answers when there is no table they could answer.
func noStartPicks(picks map[string][]string) error {
	if len(picks) > 0 {
		return apperror.NewBadRequest("that choice is not part of this level")
	}
	return nil
}
