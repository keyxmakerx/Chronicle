package encounters

// player_fight.go is the running fight as the players' screen draws it. It is
// built up field by field in types of its own, never by blanking a Run, so a
// field added to Run stays with the Director until someone adds it here.

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"slices"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// Names a player is given in place of one they may not read.
const (
	unnamedHero = "A hero"
	unnamedFoe  = "A foe"
	unseenName  = "Someone unseen"
)

// PlayerFight is a running fight as a player may see it: the turn order and
// the heroes' own pool. No hit points, conditions, counts, initiative, groups
// or anything of the Director's.
type PlayerFight struct {
	Round int `json:"round"`
	// Sides is a fight whose sides take turns; Side is then whose pick it
	// is, empty until the Director has said who goes first.
	Sides bool   `json:"sides"`
	Side  string `json:"side,omitempty"`
	// AllActed is a sides round with no one left to act.
	AllActed  bool         `json:"allActed,omitempty"`
	Lines     []PlayerLine `json:"lines"`
	PoolLabel string       `json:"poolLabel,omitempty"`
	Pool      *int         `json:"pool,omitempty"`
}

// PlayerLine is one line of the turn order.
type PlayerLine struct {
	Name string `json:"name"`
	Hero bool   `json:"hero"`
	// EntityID is set only for a page the viewer may open.
	EntityID string `json:"entityId,omitempty"`
	Now      bool   `json:"now"`
	Done     bool   `json:"done"`
}

// PlayerFight implements RunService.
func (s *runService) PlayerFight(ctx context.Context, campaignID string, v Viewer) (*PlayerFight, error) {
	if v.UserID == "" || v.VisibilityRole < permissions.RolePlayer {
		return nil, apperror.NewForbidden("the turn order is for the campaign's members")
	}
	row, found, err := s.repo.GetRun(ctx, campaignID)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	if !found {
		return nil, nil
	}
	run, err := decodeRun(row)
	if err != nil {
		return nil, err
	}
	if run.Kind != "" {
		return nil, nil
	}
	return playerFight(run, s.playerPages(ctx, campaignID, v.UserID, run)), nil
}

// visible reports whether a line is one a player may know of at all.
func visible(run *Run, l RunLine) bool {
	if l.Waiting || l.Hidden {
		return false
	}
	return l.Kind == LineHero || run.HiddenMarked
}

// playerPages is the names of the pages in the fight that this viewer may open
// as a player, by id. Anything that can't be checked is left out. A page's own
// title is used rather than the line's name, which the Director may have
// worded for their own eyes.
func (s *runService) playerPages(ctx context.Context, campaignID, userID string, run *Run) map[string]string {
	out := map[string]string{}
	if s.scenes == nil {
		return out
	}
	var ids []string
	asked := map[string]bool{}
	for _, l := range run.Lines {
		if !visible(run, l) || l.EntityID == "" || asked[l.EntityID] {
			continue
		}
		asked[l.EntityID] = true
		can, err := s.scenes.PlayerCanView(ctx, campaignID, l.EntityID, userID)
		if err != nil {
			slog.Warn("encounters: a page's access couldn't be checked for the turn order", slog.String("campaign_id", campaignID), slog.Any("error", err))
			continue
		}
		if can {
			ids = append(ids, l.EntityID)
		}
	}
	if len(ids) == 0 {
		return out
	}
	names, err := s.pages.Names(ctx, campaignID, ids, Viewer{UserID: userID, VisibilityRole: permissions.RolePlayer})
	if err != nil {
		slog.Warn("encounters: page names unavailable for the turn order", slog.String("campaign_id", campaignID), slog.Any("error", err))
		return out
	}
	for _, id := range ids {
		if n := names[id]; n != "" {
			out[id] = n
		}
	}
	return out
}

// turnOrder is the lines as the Fight tab draws them (EncounterRunHelpers
// shown, and drawSides): by side when sides take turns, otherwise by
// initiative once the first turn is taken and as listed before it. Waiting
// lines are left out; hidden ones are kept, so a hidden line's turn has a
// place.
func turnOrder(run *Run) []RunLine {
	var out []RunLine
	for _, l := range run.Lines {
		if !l.Waiting {
			out = append(out, l)
		}
	}
	switch {
	case run.Turns == TurnsSides:
		slices.SortStableFunc(out, func(a, b RunLine) int { return cmp.Compare(sideRank(a), sideRank(b)) })
	case run.Turn != "":
		slices.SortStableFunc(out, func(a, b RunLine) int {
			switch {
			case a.Init == nil && b.Init == nil:
				return 0
			case a.Init == nil:
				return 1
			case b.Init == nil:
				return -1
			}
			return cmp.Compare(*b.Init, *a.Init)
		})
	}
	return out
}

func sideRank(l RunLine) int {
	if l.Kind == LineHero {
		return 0
	}
	return 1
}

// playerFight narrows a run to what a player sees. names holds the pages the
// viewer may open.
func playerFight(run *Run, names map[string]string) *PlayerFight {
	out := &PlayerFight{Round: run.Round, Sides: run.Turns == TurnsSides, Lines: []PlayerLine{}}
	if run.Party != nil {
		n := *run.Party
		out.Pool, out.PoolLabel = &n, run.PartyLabel
	}
	// A foe's number comes from its place among the foes a player knows of,
	// so it never says that there are others.
	number, foes := map[string]int{}, 0
	for _, l := range run.Lines {
		if l.Kind == LineCreature && visible(run, l) {
			foes++
			number[l.ID] = foes
		}
	}
	ordered := turnOrder(run)
	at := -1
	if !out.Sides {
		at = slices.IndexFunc(ordered, func(l RunLine) bool { return run.Turn != "" && l.ID == run.Turn })
	}
	for i, l := range ordered {
		now := i == at
		if !visible(run, l) {
			if now {
				out.Lines = append(out.Lines, PlayerLine{Name: unseenName, Now: true})
			}
			continue
		}
		line := PlayerLine{Hero: l.Kind == LineHero, Now: now, Done: i < at}
		if out.Sides {
			line.Done = l.Acted
		}
		if name, ok := names[l.EntityID]; ok && l.EntityID != "" {
			line.Name, line.EntityID = name, l.EntityID
		} else if line.Hero {
			line.Name = unnamedHero
		} else if foes > 1 {
			line.Name = fmt.Sprintf("Foe %d", number[l.ID])
		} else {
			line.Name = unnamedFoe
		}
		out.Lines = append(out.Lines, line)
	}
	if out.Sides {
		sidesPick(run, ordered, out)
	}
	return out
}

// sidesPick fills in whose pick it is. When the side picking has only unseen
// creatures left to act, one unseen line stands for them.
func sidesPick(run *Run, ordered []RunLine, out *PlayerFight) {
	out.Side = run.Side
	if run.Side == "" {
		return
	}
	left, seen, unseen := 0, false, false
	for _, l := range ordered {
		if l.Acted {
			continue
		}
		left++
		if (l.Kind == LineHero) == (run.Side == SideHeroes) {
			if visible(run, l) {
				seen = true
			} else {
				unseen = true
			}
		}
	}
	out.AllActed = left == 0
	if unseen && !seen {
		out.Lines = append(out.Lines, PlayerLine{Name: unseenName, Now: true})
	}
}
