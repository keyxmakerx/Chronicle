package decks

import (
	"context"
	"fmt"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// chosenPlayers is a deck block's `players`: the whole list of players who
// draw for themselves, as SetPlayers takes it, and their names for the review.
type chosenPlayers struct {
	list  []PlayerInput
	names []string
}

// words is the review's line for the new list.
func (c chosenPlayers) words() string {
	if len(c.list) == 0 {
		return "chooses no players to draw"
	}
	parts := make([]string, len(c.list))
	for i, p := range c.list {
		parts[i] = c.names[i]
		if p.DrawsLeft != nil {
			parts[i] += fmt.Sprintf(" (%d %s)", *p.DrawsLeft, plural(*p.DrawsLeft, "draw", "draws"))
		} else {
			parts[i] += " (no limit)"
		}
	}
	return "chooses players to draw: " + strings.Join(parts, ", ")
}

// warnings say what the owner should know before saying yes: a chosen list
// does nothing while only Directors draw.
func (c chosenPlayers) warnings(draws string) []string {
	if len(c.list) > 0 && draws != "players" {
		return []string{"Only Directors draw from this deck, so the chosen players cannot draw until `draws` is players."}
	}
	return nil
}

// readPlayers reads `players`. Each entry names a member by their own name
// or by the hero page they play; the checks are SetPlayers' own, run here
// so the review shows the refusal instead of the commit.
func (k *deckKind) readPlayers(ctx context.Context, campaignID string, v Viewer, raw any) (chosenPlayers, error) {
	var out chosenPlayers
	var entries []any
	switch v := raw.(type) {
	case nil:
	case []any:
		entries = v
	case string:
		if s := strings.TrimSpace(v); s != "" && !strings.EqualFold(s, "none") {
			entries = []any{s}
		}
	default:
		return out, aiplug.BadRequestf("players must be a list of players")
	}
	if len(entries) > MaxPlayersChosen {
		return out, aiplug.BadRequestf("players: at most %d players can be chosen", MaxPlayersChosen)
	}
	if len(entries) == 0 {
		return out, nil
	}
	ro, err := k.svc.Roster(ctx, campaignID, v)
	if err != nil {
		return out, err
	}
	seen := map[string]bool{}
	for i, e := range entries {
		name, left, err := playerEntry(e, i+1)
		if err != nil {
			return out, err
		}
		m, err := memberNamed(ro, name)
		if err != nil {
			return out, err
		}
		if seen[m.UserID] {
			return out, aiplug.BadRequestf("players: %s is chosen twice", aiplug.Quote(name))
		}
		seen[m.UserID] = true
		out.list = append(out.list, PlayerInput{UserID: m.UserID, DrawsLeft: left})
		out.names = append(out.names, name)
	}
	return out, nil
}

// playerEntry reads one entry: a name, or {player, draws_left}.
func playerEntry(e any, n int) (string, *int, error) {
	if s, ok := e.(string); ok {
		if strings.TrimSpace(s) == "" {
			return "", nil, aiplug.BadRequestf("players: entry %d has no name", n)
		}
		return strings.TrimSpace(s), nil, nil
	}
	m, ok := jsonable(e).(map[string]any)
	if !ok {
		return "", nil, aiplug.BadRequestf("players: entry %d must be a name or {player, draws_left}", n)
	}
	var name string
	var left *int
	for key, v := range m {
		switch aiKey(key) {
		case "player", "name":
			s, ok := v.(string)
			if !ok || strings.TrimSpace(s) == "" {
				return "", nil, aiplug.BadRequestf("players: entry %d needs `player`, a name", n)
			}
			name = strings.TrimSpace(s)
		case "drawsleft", "draws":
			if v == nil {
				continue
			}
			d, ok := v.(int)
			if !ok {
				if f, isF := v.(float64); isF && f == float64(int(f)) {
					d, ok = int(f), true
				}
			}
			if !ok || d < 0 || d > MaxDraws {
				return "", nil, aiplug.BadRequestf("players: entry %d: draws_left must be a whole number from 0 to %d, or left out for no limit", n, MaxDraws)
			}
			left = &d
		default:
			return "", nil, aiplug.BadRequestf("players: entry %d has no key %q; an entry has player and draws_left", n, key)
		}
	}
	if name == "" {
		return "", nil, aiplug.BadRequestf("players: entry %d needs `player`, a name", n)
	}
	return name, left, nil
}

// memberNamed is the member a name means: their own name, else the claimed
// owner of a hero page of that name. Two matches are refused, so a grant
// never lands on the wrong person.
func memberNamed(ro Roster, name string) (Member, error) {
	byID := map[string]Member{}
	for _, m := range ro.Members {
		byID[m.UserID] = m
	}
	hits := map[string]bool{}
	for _, m := range ro.Members {
		if m.Name != "" && aiplug.SameName(m.Name, name) {
			hits[m.UserID] = true
		}
	}
	if len(hits) == 0 {
		for _, h := range ro.Heroes {
			if h.OwnerUserID != "" && aiplug.SameName(h.Name, name) {
				hits[h.OwnerUserID] = true
			}
		}
	}
	if len(hits) > 1 {
		return Member{}, aiplug.BadRequestf("players: more than one member is called %s", aiplug.Quote(name))
	}
	for id := range hits {
		m, ok := byID[id]
		switch {
		case !ok || m.Role < permissions.RolePlayer:
			break
		case m.Director:
			return Member{}, aiplug.BadRequestf("players: %s is a Director and already draws from every deck", aiplug.Quote(name))
		default:
			return m, nil
		}
	}
	return Member{}, aiplug.BadRequestf("players: no player called %s, and no hero page of that name that a player plays", aiplug.Quote(name))
}
