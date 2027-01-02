package app

// homebrew_world.go sets the Homebrew Workshop's rules off from the world: the
// calendar's day moving on, and a fight coming to its end.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/calendar"
	"github.com/keyxmakerx/chronicle/internal/plugins/encounters"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/homebrew"
)

// homebrewWorldBudget bounds the work one day move or fight end may cause.
const homebrewWorldBudget = 20 * time.Second

// homebrewWorld hears the calendar and the fights and fires what happened into
// the Workshop. Nothing it does can slow or fail the move or the fight that
// caused it: each runs on its own, in order, and only logs what goes wrong.
type homebrewWorld struct {
	// owner finds who the rules run as: they are the campaign owner's, and
	// neither a day passing nor a fight ending names anyone.
	owner func(ctx context.Context, campaignID string) (string, error)
	story calendar.DayStoryTeller
	// spawn runs the work off the request; tests run it inline.
	spawn func(func())

	homebrew homebrew.Service

	// jobs wait their turn, so what happened first is done first: two quick
	// presses on the calendar must not overlap or swap.
	mu   sync.Mutex
	jobs []func()
	busy bool
}

var (
	_ calendar.DayMoveListener = (*homebrewWorld)(nil)
	_ encounters.OverListener  = (*homebrewWorld)(nil)
)

func (w *homebrewWorld) DayMoved(campaignID, calendarID string, from, to calendar.DayDate) {
	w.later(campaignID, "the day moving on", func(ctx context.Context, v homebrew.Viewer) error {
		if w.story == nil {
			return nil
		}
		story, err := w.story.Story(ctx, campaignID, calendarID, from, to)
		if err != nil {
			return err
		}
		return w.fireStory(ctx, campaignID, v, story)
	})
}

func (w *homebrewWorld) DayChanged(campaignID string, story calendar.DayStory) {
	w.later(campaignID, "a change to today", func(ctx context.Context, v homebrew.Viewer) error {
		return w.fireStory(ctx, campaignID, v, story)
	})
}

func (w *homebrewWorld) fireStory(ctx context.Context, campaignID string, v homebrew.Viewer, story calendar.DayStory) error {
	day := func(n int) string { return fmt.Sprintf("day:%s:%d", story.CalendarID, n) }
	var moons, rolls []homebrew.Occasion
	for _, m := range story.Moons {
		o, err := occasion(day(m.Day), moonChangedPayload{Moon: m.Moon, State: m.State})
		if err != nil {
			return err
		}
		moons = append(moons, o)
	}
	for _, r := range story.Rolls {
		o, err := occasion(day(r.Day), calendarRollPayload{Event: r.Event, Result: r.Result})
		if err != nil {
			return err
		}
		rolls = append(rolls, o)
	}
	if err := w.fire(ctx, campaignID, v, homebrew.Fired{Event: moonChangedEvent, Occasions: moons}); err != nil {
		return err
	}
	return w.fire(ctx, campaignID, v, homebrew.Fired{Event: calendarRollEvent, Occasions: rolls})
}

// fightOccasion names an ended fight, and one creature page in it when page is
// not empty, by every name it was reported under.
func fightOccasion(f encounters.EndedFight, page string) homebrew.Occasion {
	name := func(key string) string {
		if page == "" {
			return "fight:" + key
		}
		return "fight:" + key + ":" + page
	}
	o := homebrew.Occasion{Key: name(f.Key), Payload: json.RawMessage("{}")}
	for _, k := range f.Also {
		o.Also = append(o.Also, name(k))
	}
	return o
}

// FightOver says each marked creature that was down has died, then lets go of
// every rule that waited for the encounter to end, the deaths' own among them.
func (w *homebrewWorld) FightOver(campaignID string, f encounters.EndedFight) {
	w.later(campaignID, "a fight ending", func(ctx context.Context, v homebrew.Viewer) error {
		down := map[string]bool{}
		for _, c := range f.Creatures {
			if c.EntityID != "" && c.Down > 0 {
				down[c.EntityID] = true
			}
		}
		var deaths error
		if len(down) > 0 {
			deaths = w.fireDeaths(ctx, campaignID, v, f, down)
		}
		return errors.Join(deaths, w.homebrew.EncounterEnded(ctx, campaignID, fightOccasion(f, ""), v))
	})
}

// fireDeaths fires creature.dies from every mark part that marks one of the
// pages, on that page: once per creature page and fight.
func (w *homebrewWorld) fireDeaths(ctx context.Context, campaignID string, v homebrew.Viewer, f encounters.EndedFight, down map[string]bool) error {
	marks, err := w.homebrew.PartsOfKind(ctx, campaignID, v, "", "creature-mark")
	if err != nil {
		return err
	}
	for _, m := range marks {
		var d creatureMark
		if json.Unmarshal(m.Part.Data, &d) != nil {
			continue
		}
		for _, page := range d.Marked {
			// One that has already risen is not raised twice.
			if !down[page] || d.Variants[page] != "" {
				continue
			}
			if err := w.fire(ctx, campaignID, v, homebrew.Fired{Event: creatureDiesEvent, RecipeID: m.RecipeID, Part: m.Part.Key, Scope: page, Once: true,
				Occasions: []homebrew.Occasion{fightOccasion(f, page)}}); err != nil {
				return err
			}
		}
	}
	return nil
}

func occasion(key string, payload any) (homebrew.Occasion, error) {
	raw, err := json.Marshal(payload)
	return homebrew.Occasion{Key: key, Payload: raw}, err
}

func (w *homebrewWorld) fire(ctx context.Context, campaignID string, v homebrew.Viewer, f homebrew.Fired) error {
	if len(f.Occasions) == 0 {
		return nil
	}
	return w.homebrew.Fire(ctx, campaignID, v, f)
}

func (w *homebrewWorld) later(campaignID, what string, work func(context.Context, homebrew.Viewer) error) {
	if w.homebrew == nil || campaignID == "" {
		return
	}
	w.queue(func() {
		defer func() {
			if r := recover(); r != nil {
				slog.Error("homebrew: a rule panicked after "+what, slog.Any("panic", r), slog.String("campaign_id", campaignID))
			}
		}()
		ctx, cancel := context.WithTimeout(context.Background(), homebrewWorldBudget)
		defer cancel()
		owner, err := w.owner(ctx, campaignID)
		if err == nil {
			// One budget for everything this brings up, so rules that set
			// each other off stop together.
			ctx = w.homebrew.ShareBudget(ctx)
			err = work(ctx, homebrew.Viewer{UserID: owner, Director: true, VisibilityRole: permissions.RoleOwner})
		}
		if err != nil {
			slog.Warn("homebrew: rules were not all started after "+what, slog.String("campaign_id", campaignID), slog.Any("error", err))
		}
	})
}

// queue runs job after every job queued before it, off the caller's goroutine.
func (w *homebrewWorld) queue(job func()) {
	w.mu.Lock()
	w.jobs = append(w.jobs, job)
	start := !w.busy
	w.busy = true
	w.mu.Unlock()
	if !start {
		return
	}
	w.spawn(func() {
		for {
			w.mu.Lock()
			if len(w.jobs) == 0 {
				w.busy = false
				w.mu.Unlock()
				return
			}
			next := w.jobs[0]
			w.jobs = w.jobs[1:]
			w.mu.Unlock()
			next()
		}
	})
}

// homebrewPartyTeller tells the players of the campaign's claimed heroes,
// through the notification service and so by each person's own choices.
type homebrewPartyTeller struct {
	heroes interface {
		ListClaimed(ctx context.Context, campaignID string, role int, userID string) ([]entities.Entity, error)
		List(ctx context.Context, campaignID string, typeID int, role int, userID string, opts entities.ListOptions) ([]entities.Entity, int, error)
	}
	notify interface {
		NotifyUsersWithDetail(ctx context.Context, userIDs []string, campaignID, ntype, message, detail, link string) error
	}
}

// bellPartyEffect is the notice's kind in the bell.
const bellPartyEffect = "homebrew_effect"

func (t *homebrewPartyTeller) TellParty(ctx context.Context, campaignID, tag, message, detail string) (int, error) {
	heroes, err := t.heroes.ListClaimed(ctx, campaignID, permissions.RoleOwner, "")
	if err != nil {
		return 0, err
	}
	var tagged map[string]bool
	if tag != "" {
		tagged = map[string]bool{}
		opts := entities.ListOptions{PerPage: 100, TagSlugs: []string{entities.Slugify(tag)}}
		for opts.Page = 1; ; opts.Page++ {
			list, total, err := t.heroes.List(ctx, campaignID, 0, permissions.RoleOwner, "", opts)
			if err != nil {
				return 0, err
			}
			for i := range list {
				tagged[list[i].ID] = true
			}
			if len(list) == 0 || opts.Page*opts.PerPage >= total {
				break
			}
		}
	}
	var users []string
	seen := map[string]bool{}
	for i := range heroes {
		h := &heroes[i]
		if h.OwnerUserID == nil || seen[*h.OwnerUserID] || (tagged != nil && !tagged[h.ID]) {
			continue
		}
		seen[*h.OwnerUserID] = true
		users = append(users, *h.OwnerUserID)
	}
	if len(users) == 0 {
		return 0, nil
	}
	return len(users), t.notify.NotifyUsersWithDetail(ctx, users, campaignID, bellPartyEffect, message, detail, "/campaigns/"+campaignID)
}
