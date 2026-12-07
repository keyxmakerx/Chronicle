// map_share.go is the map page's "Share with players" list: who holds the
// map, and a tick to give it or take it back. It does no sharing of its own.
// A tick is the Give box's map give (the "Map: <name>" item lands on the
// character), and taking it back removes that line, so the map shows to a
// player exactly as it did before: while a character of theirs holds it.
package armory

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// MapShareView feeds the map page's share list.
type MapShareView struct {
	CampaignID string
	Map        NamedRef
	// Rows are the characters a player has claimed, by name. A character with
	// no player is left out: a map given to it shows to nobody.
	Rows []MapShareRow
	// Unclaimed counts the characters left out for having no player.
	Unclaimed int
	// Truncated is true when the character listing stopped at its safety
	// bound, so some characters may be missing.
	Truncated bool
	// Said is a one-line result of the last change, shown once.
	Said string
}

// MapShareRow is one character in the list.
type MapShareRow struct {
	CharacterID string
	Name        string
	Player      string
	Holds       bool
}

// HoldCount is how many of the listed characters hold the map.
func (v *MapShareView) HoldCount() int {
	n := 0
	for _, r := range v.Rows {
		if r.Holds {
			n++
		}
	}
	return n
}

// CanShareMaps reports whether the actor gets the map page's Share button:
// Owner visibility, with map giving wired.
func (s *stashService) CanShareMaps(a Actor) bool {
	return a.IsOwner() && s.Handouts != nil
}

// MapShare builds the list for one map.
func (s *stashService) MapShare(ctx context.Context, campaignID string, a Actor, mapID string) (*MapShareView, error) {
	mp, err := s.shareableMap(ctx, campaignID, a, mapID)
	if err != nil {
		return nil, err
	}
	chars, truncated, err := s.Directory.ListCharactersChecked(ctx, campaignID, a.Role, a.UserID)
	if err != nil {
		return nil, err
	}
	view := &MapShareView{CampaignID: campaignID, Map: *mp, Truncated: truncated}
	var owners []string
	for _, c := range chars {
		if c.OwnerUserID == "" {
			view.Unclaimed++
			continue
		}
		owners = append(owners, c.OwnerUserID)
	}
	names := s.playerNames(ctx, campaignID, owners)
	for _, c := range chars {
		if c.OwnerUserID == "" {
			continue
		}
		held, err := s.givenMaps(ctx, campaignID, c.ID)
		if err != nil {
			return nil, err
		}
		view.Rows = append(view.Rows, MapShareRow{CharacterID: c.ID, Name: c.Name, Player: names[c.OwnerUserID], Holds: held[mp.ID]})
	}
	sort.SliceStable(view.Rows, func(i, j int) bool { return strings.ToLower(view.Rows[i].Name) < strings.ToLower(view.Rows[j].Name) })
	return view, nil
}

// SetMapShare gives the map to the character or takes it back. Asking for
// what is already so changes nothing, so a repeated tick never gives twice.
// It returns the sentence the list shows.
func (s *stashService) SetMapShare(ctx context.Context, campaignID string, a Actor, mapID, characterID string, on bool) (string, error) {
	mp, err := s.shareableMap(ctx, campaignID, a, mapID)
	if err != nil {
		return "", err
	}
	char, err := s.loadCharacter(ctx, campaignID, strings.TrimSpace(characterID))
	if err != nil {
		return "", err
	}
	if on {
		gave, err := s.giveMapOnce(ctx, campaignID, a, char, mp)
		if err != nil {
			return "", err
		}
		if !gave {
			return char.Name + " already has it.", nil
		}
		return "Gave " + char.Name + " the map. It's in their items as “" + handoutName(mp.Name) + "”.", nil
	}
	took, err := s.takeBackMap(ctx, campaignID, a, char, mp.ID)
	if err != nil {
		return "", err
	}
	if !took {
		return char.Name + " doesn't have it.", nil
	}
	return "Took the map back from " + char.Name + ".", nil
}

// giveMapOnce gives the map unless the character already holds it through a
// give, deciding under the campaign lock so two quick ticks (a double click,
// two tabs) give it once.
func (s *stashService) giveMapOnce(ctx context.Context, campaignID string, a Actor, char *EntityRef, mp *NamedRef) (bool, error) {
	// Registered before the lock so the events go out after it is released.
	var ev eventBatch
	defer ev.flush(s.Events, campaignID)
	unlock := s.locks.lock(campaignID)
	held, err := s.givenMaps(ctx, campaignID, char.ID)
	if err != nil || held[mp.ID] {
		unlock()
		return false, err
	}
	out, err := s.give(ctx, campaignID, a, char, nil, mp, 1, &ev)
	unlock()
	if err != nil {
		return false, err
	}
	s.notifyGiven(ctx, campaignID, a, char, out, 1)
	return true, nil
}

// ShareMapWithAll gives the map to every listed character who lacks it.
func (s *stashService) ShareMapWithAll(ctx context.Context, campaignID string, a Actor, mapID string) (string, error) {
	view, err := s.MapShare(ctx, campaignID, a, mapID)
	if err != nil {
		return "", err
	}
	gave := 0
	for _, r := range view.Rows {
		if r.Holds {
			continue
		}
		char, err := s.loadCharacter(ctx, campaignID, r.CharacterID)
		if err != nil {
			return "", err
		}
		ok, err := s.giveMapOnce(ctx, campaignID, a, char, &view.Map)
		if err != nil {
			return "", err
		}
		if ok {
			gave++
		}
	}
	switch gave {
	case 0:
		return "Everyone listed already has it.", nil
	case 1:
		return "Gave the map to 1 more character.", nil
	}
	return fmt.Sprintf("Gave the map to %d more characters.", gave), nil
}

// shareableMap checks the actor may share maps and finds the map.
func (s *stashService) shareableMap(ctx context.Context, campaignID string, a Actor, mapID string) (*NamedRef, error) {
	if err := s.requireOwner(a); err != nil {
		return nil, err
	}
	if s.Handouts == nil {
		return nil, apperror.NewBadRequest("Maps can't be shared here.")
	}
	mp, err := s.Handouts.FindMap(ctx, campaignID, strings.TrimSpace(mapID))
	if err != nil {
		return nil, err
	}
	if mp == nil {
		return nil, notFound("map")
	}
	return mp, nil
}

// takeBackMap removes every line a give of this map put on the character,
// under the campaign lock. Then, unless another character of the same player
// still holds it, the player's view of the handout page goes too, so the item
// does not linger in their search.
func (s *stashService) takeBackMap(ctx context.Context, campaignID string, a Actor, char *EntityRef, mapID string) (bool, error) {
	unlock := s.locks.lock(campaignID)
	defer unlock()
	rels, err := s.Relations.ListByCharacter(ctx, campaignID, char.ID)
	if err != nil {
		return false, err
	}
	var lines []int
	byID := map[int]HasItemRelation{}
	for _, r := range rels {
		if q, _ := parseCarried(r.Metadata); q >= 1 {
			lines = append(lines, r.ID)
			byID[r.ID] = r
		}
	}
	given, err := s.Repo.MapGivesFor(ctx, campaignID, lines)
	if err != nil {
		return false, err
	}
	handouts := map[string]bool{}
	for id, m := range given {
		if m != mapID {
			continue
		}
		r := byID[id]
		q, _ := parseCarried(r.Metadata)
		if _, err := s.adjustCarried(ctx, campaignID, char.ID, r.ItemEntityID, a.UserID, -q, true, false); err != nil {
			return false, err
		}
		handouts[r.ItemEntityID] = true
	}
	if char.OwnerUserID == "" || len(handouts) == 0 {
		return len(handouts) > 0, nil
	}
	still, err := s.playerStillHolds(ctx, campaignID, char.OwnerUserID, mapID)
	if err != nil || still {
		return err == nil, err
	}
	for itemID := range handouts {
		if err := s.Handouts.RevokeViewers(ctx, campaignID, itemID, []string{char.OwnerUserID}); err != nil {
			// The map itself is already closed to them; only the page's
			// grant lingers, and a later give or take-back retries it.
			slog.Warn("map share: could not take back the handout page", slog.String("item_id", itemID), slog.Any("error", err))
		}
	}
	return true, nil
}

// playerStillHolds reports whether any character the player claimed holds
// the map through a give.
func (s *stashService) playerStillHolds(ctx context.Context, campaignID, userID, mapID string) (bool, error) {
	owned, err := s.Directory.OwnedCharacterIDs(ctx, campaignID, userID)
	if err != nil {
		return false, err
	}
	for id := range owned {
		held, err := s.givenMaps(ctx, campaignID, id)
		if err != nil {
			return false, err
		}
		if held[mapID] {
			return true, nil
		}
	}
	return false, nil
}
