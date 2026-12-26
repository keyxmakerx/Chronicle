package worldturn

import (
	"context"
	"fmt"
	"strings"
)

// ScreenView is the DM Screen's card, already worded. It holds the Director's
// plans, so it is built for a Director only.
type ScreenView struct {
	CampaignID string
	Turn       *TurnView
	// UndoID is the last turn when it was kept and can be taken back.
	UndoID   int64
	Factions []FactionView
	News     []News
	// Older is how many posted lines are not in News.
	Older int
}

// TurnView is the waiting turn.
type TurnView struct {
	ID    int64
	When  string
	Steps []StepView
}

// StepView is one faction's part of the waiting turn.
type StepView struct {
	Step
	Name string
	Href string
	Ring Ring
	// Clock is what keeping the step does to the clock, in words.
	Clock string
	// Told warns that players can see the clock tick.
	Told bool
}

// Ring is a clock drawn small: Now is how full it is, To how full keeping the
// step makes it, both in percent. Label is the value as it stands.
type Ring struct {
	None    bool
	Label   string
	Now, To int
}

// FactionView is one row of the Factions list with its plan.
type FactionView struct {
	Faction
	Name   string
	Href   string
	Ring   Ring
	Next   string
	Moves  []Move
	Clocks []Clock
	// Lost is true when the faction's clock is no longer on its page.
	Lost bool
}

func ringOf(c *Clock, ticks bool) Ring {
	if c == nil {
		return Ring{None: true}
	}
	r := Ring{Label: fmt.Sprint(c.Value)}
	if c.Bounded && c.Max > c.Min {
		pct := func(v int) int { return min(100, max(0, (v-c.Min)*100/(c.Max-c.Min))) }
		r.Label = fmt.Sprintf("%d/%d", c.Value, c.Max)
		r.Now = pct(c.Value)
		r.To = r.Now
		if ticks {
			r.To = pct(c.Value + 1)
		}
	}
	return r
}

// clockLine words what keeping a step does to the clock.
func clockLine(f Faction, c *Clock) string {
	switch {
	case f.TrackerRef == "":
		return ""
	case c == nil:
		return "Its clock is no longer on its page, so nothing ticks."
	case c.Full():
		return fmt.Sprintf("Its clock is full at %d of %d, so nothing ticks.", c.Value, c.Max)
	}
	line := fmt.Sprintf("Clock %d → %d", c.Value, c.Value+1)
	if c.Bounded {
		line += fmt.Sprintf(" of %d", c.Max)
	}
	line += "."
	if c.NextText != "" {
		if c.NextAt == c.Value+1 {
			line += " This brings: " + c.NextText
		} else {
			line += fmt.Sprintf(" At %d: %s", c.NextAt, c.NextText)
		}
	}
	return line
}

// whenLine says what brought the turn. The date is the one it was offered on,
// which stays true when the Director moves time on before settling it.
func whenLine(t *Turn) string {
	line := "A day passed"
	if t.Cause == CauseNight {
		line = "A game night was played"
	}
	if t.GameLabel != "" {
		line += ", on " + t.GameLabel
	}
	return line + "."
}

// nextLine is a faction row's one line.
func nextLine(f Faction, ms []Move) string {
	if f.Pace == PaceWait {
		return "Waiting"
	}
	line := "No moves planned"
	if len(ms) > 0 {
		line = "Next: " + ms[0].Body
	}
	if f.Pace == PaceRoll {
		line = strings.TrimRight(line, ".") + ". Rolls first"
	}
	return line
}

func (s *service) Screen(ctx context.Context, campaignID string, v Viewer) (*ScreenView, bool, error) {
	if err := director(v); err != nil {
		return nil, false, err
	}
	on, err := s.on.On(ctx, campaignID)
	if err != nil || !on {
		return nil, false, err
	}
	fs, err := s.repo.Factions(ctx, campaignID)
	if err != nil {
		return nil, false, internal(err)
	}
	names, err := s.names(ctx, campaignID, fs)
	if err != nil {
		return nil, false, internal(err)
	}
	ms, err := s.repo.Moves(ctx, campaignID)
	if err != nil {
		return nil, false, internal(err)
	}
	sortByName(fs, names)
	ahead := byFaction(ms)
	view := &ScreenView{CampaignID: campaignID}
	rows := map[string]FactionView{}
	for _, f := range fs {
		name, live := names[f.EntityID]
		if !live {
			continue
		}
		fv := FactionView{Faction: f, Name: name, Href: "/campaigns/" + campaignID + "/entities/" + f.EntityID, Moves: ahead[f.EntityID], Next: nextLine(f, ahead[f.EntityID])}
		if s.clocks != nil {
			if fv.Clocks, err = s.clocks.On(ctx, campaignID, f.EntityID, v); err != nil {
				return nil, false, internal(err)
			}
		}
		c := pick(fv.Clocks, f.TrackerRef)
		fv.Ring, fv.Lost = ringOf(c, false), f.TrackerRef != "" && c == nil
		if c != nil {
			fv.TrackerRef = c.Ref
		}
		rows[f.EntityID] = fv
		view.Factions = append(view.Factions, fv)
	}
	last, err := s.repo.Latest(ctx, campaignID)
	if err != nil {
		return nil, false, internal(err)
	}
	if last != nil && last.Status == statusKept {
		view.UndoID = last.ID
	}
	if last != nil && last.Status == statusOpen {
		tv := &TurnView{ID: last.ID, When: whenLine(last)}
		for _, st := range last.Steps {
			fv, ok := rows[st.EntityID]
			if !ok {
				continue
			}
			c := pick(fv.Clocks, fv.TrackerRef)
			ticks := c != nil && !c.Full()
			tv.Steps = append(tv.Steps, StepView{Step: st, Name: fv.Name, Href: fv.Href,
				Ring: ringOf(c, st.Moves && ticks), Clock: clockLine(fv.Faction, c), Told: ticks && c.Shown})
		}
		if len(tv.Steps) > 0 {
			view.Turn = tv
		}
	}
	if view.News, view.Older, err = s.news(ctx, campaignID); err != nil {
		return nil, false, err
	}
	return view, true, nil
}

// Waiting is 1 while a turn waits on the Director, for the rail's badge.
func (v *ScreenView) Waiting() int {
	if v.Turn != nil {
		return 1
	}
	return 0
}

// Summary is the card's one line when folded.
func (v *ScreenView) Summary() string {
	switch {
	case v.Turn != nil:
		return "The world has moved"
	case len(v.Factions) == 0:
		return "No factions yet"
	case len(v.Factions) == 1:
		return "1 faction"
	}
	return fmt.Sprintf("%d factions", len(v.Factions))
}

// keepLabel says what the press does: how many steps stand and how many lines
// players get. The card's script (world_turn.js, keepLabel) words it the same
// way as choices change; change both together.
func keepLabel(steps []StepView) string {
	kept, told := 0, 0
	for _, s := range steps {
		if s.Moves && s.Keep {
			kept++
			if s.News != "" {
				told++
			}
		}
	}
	switch {
	case kept == 0:
		return "Done, nothing kept"
	case told == 0:
		return fmt.Sprintf("Keep %d", kept)
	case told == 1:
		return fmt.Sprintf("Keep %d, tell players 1 thing", kept)
	}
	return fmt.Sprintf("Keep %d, tell players %d things", kept, told)
}
