package app

// player_screen_cards.go feeds the players' screen's Turn order and Trackers
// cards. The encounters and trackers services do the filtering; these adapters
// only translate, so dmscreen imports neither plugin. Their services are set
// once they exist, later in wiring.

import (
	"context"
	"fmt"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/dmscreen"
	"github.com/keyxmakerx/chronicle/internal/plugins/encounters"
	"github.com/keyxmakerx/chronicle/internal/plugins/trackers"
)

type playerFightAdapter struct{ run encounters.RunService }

var _ dmscreen.PlayerFightSource = (*playerFightAdapter)(nil)

func (a *playerFightAdapter) PlayerFight(ctx context.Context, campaignID string, v dmscreen.Viewer) (*dmscreen.FightView, error) {
	if a.run == nil {
		return nil, apperror.NewNotFound("encounters are not available")
	}
	f, err := a.run.PlayerFight(ctx, campaignID, encounters.Viewer{UserID: v.UserID, VisibilityRole: v.Role})
	if err != nil || f == nil {
		return nil, err
	}
	out := &dmscreen.FightView{Round: f.Round, Sides: f.Sides, Side: f.Side, AllActed: f.AllActed, PoolLabel: f.PoolLabel, Pool: f.Pool}
	for _, l := range f.Lines {
		out.Lines = append(out.Lines, dmscreen.FightLine{Name: l.Name, Hero: l.Hero, EntityID: l.EntityID, Now: l.Now, Done: l.Done})
	}
	return out, nil
}

type playerTrackersAdapter struct{ svc trackers.Service }

var _ dmscreen.PlayerTrackersSource = (*playerTrackersAdapter)(nil)

func (a *playerTrackersAdapter) PlayerTrackers(ctx context.Context, campaignID string, v dmscreen.Viewer) ([]dmscreen.TrackerLine, error) {
	if a.svc == nil {
		return nil, apperror.NewNotFound("trackers are not available")
	}
	// The screen's viewer is already lowered to a player; cap it anyway, so
	// this card can never read as anyone above one.
	role := min(v.Role, permissions.RolePlayer)
	list, err := a.svc.ForPlayer(ctx, campaignID, trackers.Viewer{UserID: v.UserID, MemberRole: role, VisibilityRole: role})
	if err != nil {
		return nil, err
	}
	out := []dmscreen.TrackerLine{}
	for _, t := range list {
		if !t.LayoutKeeps {
			out = append(out, playerTrackerLine(t))
		}
	}
	return out, nil
}

// playerTrackerLine words a tracker as the home's clocks block does: steps
// count from 1, and a two-ended pull says its lead without a sign.
func playerTrackerLine(t trackers.SharedTracker) dmscreen.TrackerLine {
	l := dmscreen.TrackerLine{EntityID: t.EntityID, Name: t.Name, Now: t.Now, Value: fmt.Sprint(t.Value)}
	switch {
	case t.Shape == trackers.ShapeSteps && t.Count > 0:
		l.Bounded, l.Percent = true, (t.Value+1)*100/t.Count
		l.Value = fmt.Sprintf("%d of %d", t.Value+1, t.Count)
	case t.Bounded && t.Max > t.Min:
		l.Bounded, l.Percent = true, (t.Value-t.Min)*100/(t.Max-t.Min)
		if t.Shape == trackers.ShapePull {
			l.Value = fmt.Sprint(max(t.Value, -t.Value))
		} else {
			l.Value = fmt.Sprintf("%d of %d", t.Value, t.Max)
		}
	}
	l.Percent = min(max(l.Percent, 0), 100)
	return l
}
