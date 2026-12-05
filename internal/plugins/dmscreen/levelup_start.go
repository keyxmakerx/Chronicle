package dmscreen

import (
	"context"
	"log/slog"
)

// maxStartLevel bounds how many rows a hero made above level 1 reads.
const maxStartLevel = 30

// StartingGives implements Service. A hero is made at a level without the
// level-up story, so what the class table gives outright up to that level
// (features, abilities, increases) would never reach the sheet. The choices
// those levels ask for are not answered here: nobody was asked.
//
// fields are the new hero's, read but not changed; the answer holds only the
// keys to set. The table is read as userID may see the class as a player,
// even when userID is a Director, so a class kept to Directors gives
// nothing here; and only a class a Director accepted counts. A failure gives nothing, so it never
// stops the hero being made.
func (s *service) StartingGives(ctx context.Context, campaignID, userID string, fields map[string]any, level int) map[string]any {
	if s.src.LevelTable == nil || len(fields) == 0 {
		return nil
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
		if row == nil || len(row.Gives) == 0 {
			continue
		}
		patch, err := buildPatch(lv, &LevelRow{Level: lv, Gives: row.Gives}, hero, &LevelUpPicks{}, skills, perk)
		if err != nil {
			slog.Warn("a new hero's class table could not be applied", "campaign", campaignID, "level", lv, "error", err)
			return nil
		}
		// The level is the maker's to set, not the table's.
		delete(patch, "level")
		for k, v := range patch {
			hero.Fields[k], out[k] = v, v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
