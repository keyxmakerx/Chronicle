package dmscreen

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// player_cards.go is the players' two cards that change while they watch: the
// running fight's turn order and the trackers shown to them. Each body can be
// read on its own, so a redraw never touches the rest of the screen.

// The cards' ids, which are also their names in the card route.
const (
	fightCard    = "fight"
	trackersCard = "trackers"
)

// FightView is the running fight as a player may see it.
type FightView struct {
	Round int
	// Sides is a fight whose sides take turns; Side is then "heroes",
	// "enemies" or empty before the first pick.
	Sides     bool
	Side      string
	AllActed  bool
	Lines     []FightLine
	PoolLabel string
	Pool      *int
}

// FightLine is one line of the turn order.
type FightLine struct {
	Name     string
	Hero     bool
	EntityID string
	Now      bool
	Done     bool
}

// Line is the words over the order: the round, and whose pick it is.
func (f *FightView) Line() string {
	line := fmt.Sprintf("Round %d", f.Round)
	switch {
	case !f.Sides:
		return line
	case f.Side == "":
		return line + " · waiting to see who goes first"
	case f.AllActed:
		return line + " · everyone has acted"
	case f.Side == "heroes":
		return line + " · the heroes pick"
	}
	return line + " · the enemies pick"
}

// PoolValue is the heroes' pool as text, empty when the game has none.
func (f *FightView) PoolValue() string {
	if f == nil || f.Pool == nil {
		return ""
	}
	return strconv.Itoa(*f.Pool)
}

func (f *FightView) round() string {
	if f == nil {
		return ""
	}
	return strconv.Itoa(f.Round)
}

func (f *FightView) poolLabel() string {
	if f == nil || f.Pool == nil {
		return ""
	}
	return f.PoolLabel
}

// TrackerLine is one tracker on the players' card.
type TrackerLine struct {
	EntityID string
	Name     string
	// Value is the number against its top, worded; Now is what it means.
	Value   string
	Now     string
	Bounded bool
	Percent int
}

func (v *PlayerView) fightSummary() string {
	switch {
	case v.FightFailed:
		return "Can't be read right now"
	case v.Fight == nil:
		return "No fight right now"
	}
	return fmt.Sprintf("Round %d", v.Fight.Round)
}

func (v *PlayerView) trackersSummary() string {
	switch {
	case v.TrackersFailed:
		return "Can't be read right now"
	case len(v.Trackers) == 0:
		return "None shown to you yet"
	}
	return plural(len(v.Trackers), "tracker", "trackers")
}

func (v *PlayerView) fightSection() SectionView {
	return SectionView{ID: fightCard, Title: "Turn order", Icon: "khanda", Summary: v.fightSummary()}
}

// fillFight reads the turn order into view.
func (s *service) fillFight(ctx context.Context, view *PlayerView, v Viewer) error {
	view.HasFight = true
	f, err := s.src.PlayerFight.PlayerFight(ctx, view.CampaignID, v)
	if err != nil {
		view.FightFailed = true
		return err
	}
	view.Fight = f
	return nil
}

// fillTrackers reads the trackers into view.
func (s *service) fillTrackers(ctx context.Context, view *PlayerView, v Viewer) error {
	view.HasTrackers = true
	list, err := s.src.PlayerTrackers.PlayerTrackers(ctx, view.CampaignID, v)
	if err != nil {
		view.TrackersFailed = true
		return err
	}
	view.Trackers = list
	return nil
}

// fillCards reads both cards for the whole screen. A failed read keeps its
// card, which says so.
func (s *service) fillCards(ctx context.Context, view *PlayerView, v Viewer) {
	warn := func(card string, err error) {
		if err != nil {
			slog.Warn("players' screen: section unavailable", slog.String("section", card), slog.String("campaign_id", view.CampaignID), slog.Any("error", err))
		}
	}
	if s.src.PlayerFight != nil {
		warn(fightCard, s.fillFight(ctx, view, v))
	}
	if s.src.PlayerTrackers != nil {
		warn(trackersCard, s.fillTrackers(ctx, view, v))
	}
}

// BuildPlayerCard reads one card alone, for its redraw. A failed read is an
// error, so the browser keeps what it already shows.
func (s *service) BuildPlayerCard(ctx context.Context, campaignID string, v Viewer, card string) (*PlayerView, error) {
	if !v.CanOpenPlayerScreen() {
		return nil, errNotPlayer
	}
	view := &PlayerView{CampaignID: campaignID}
	var err error
	switch {
	case card == fightCard && s.src.PlayerFight != nil:
		err = s.fillFight(ctx, view, v)
	case card == trackersCard && s.src.PlayerTrackers != nil:
		err = s.fillTrackers(ctx, view, v)
	default:
		return nil, apperror.NewNotFound("no such card")
	}
	if err != nil {
		return nil, err
	}
	return view, nil
}
