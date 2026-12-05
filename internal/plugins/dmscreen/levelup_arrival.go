package dmscreen

import (
	"context"
	"fmt"
)

// A level-up arrives on its player's screen without the player asking: the
// Director's Start (and a Change that sends a story back) publishes one small
// message to the hero's claimed player, and a page that opens later asks for
// the same thing through MyLevelUps. Neither ever opens the story; the player
// does, by tapping what arrives.

// LevelUpReady is the whole of what is published: which level-up, whose hero,
// the level, and where the story lives. Nothing else goes on the wire, so no
// extra, hero name or Director text can reach a screen this way.
type LevelUpReady struct {
	LevelUpID string `json:"levelUpId"`
	HeroID    string `json:"heroId"`
	To        int    `json:"to"`
	URL       string `json:"url"`
}

// LevelUpPublisher tells one player a level-up is ready for them. It is the
// live channel's side of the plugin, wired in the app so this package never
// touches the websocket hub. Delivery is best effort: a player who misses it
// still finds the card on the hero's page and the catch-up list.
type LevelUpPublisher interface {
	Ready(campaignID, userID string, p LevelUpReady)
}

// LevelUpMineRow is one of the viewer's own open level-ups, as the catch-up
// list gives it: the id and the level, nothing more.
type LevelUpMineRow struct {
	ID string `json:"id"`
	To int    `json:"to"`
}

// publishReady tells a hero's player their level-up is ready. An unclaimed
// hero has nobody to tell, and a missing publisher stores only.
func (s *service) publishReady(campaignID, userID, heroID, levelUpID string, to int) {
	if s.src.LevelUpPublisher == nil || userID == "" {
		return
	}
	s.src.LevelUpPublisher.Ready(campaignID, userID, LevelUpReady{
		LevelUpID: levelUpID, HeroID: heroID, To: to,
		URL: fmt.Sprintf("/campaigns/%s/level-ups/%s", campaignID, levelUpID),
	})
}

// MyLevelUps implements Service. It lists the viewer's own level-ups that are
// open and still worth opening: not waiting on the Director, not put away
// with Later, and not for a level the hero already has. Anyone who owns no
// hero with one gets an empty list, never an error, so a Director or a
// stranger's page learns nothing from asking.
func (s *service) MyLevelUps(ctx context.Context, campaignID string, v Viewer) ([]LevelUpMineRow, error) {
	out := []LevelUpMineRow{}
	if s.src.LevelUps == nil || s.src.LevelUpSheet == nil || v.UserID == "" {
		return out, nil
	}
	live, err := s.src.LevelUps.Live(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	for _, it := range live {
		if it.Status != LevelUpOpen {
			continue
		}
		hero, err := s.src.LevelUpSheet.Hero(ctx, campaignID, it.EntityID)
		if err != nil {
			return nil, err
		}
		if hero == nil || hero.OwnerUserID != v.UserID {
			continue
		}
		rec, err := s.src.LevelUps.Get(ctx, campaignID, it.ID)
		if err != nil {
			return nil, err
		}
		if rec == nil || rec.Status != LevelUpOpen || rec.LaterAt != nil {
			continue
		}
		if cur := sheetLevel(hero.Fields["level"]); cur > 0 && cur >= rec.To {
			continue
		}
		out = append(out, LevelUpMineRow{ID: rec.ID, To: rec.To})
	}
	return out, nil
}
