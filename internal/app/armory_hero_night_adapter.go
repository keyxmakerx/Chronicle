// The armory's hero log and the sessions plugin's night log share their
// lines; this adapter is how the first reaches the second without importing
// it.

package app

import (
	"context"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/addons"
	"github.com/keyxmakerx/chronicle/internal/plugins/armory"
	"github.com/keyxmakerx/chronicle/internal/plugins/sessions"
)

// armoryHeroNightAdapter satisfies armory.HeroNightLog. With Game nights off
// a hero keeps the lines written about them, and nothing new goes on a night
// or is picked up from one.
type armoryHeroNightAdapter struct {
	lines  sessions.HeroLines
	addons addons.AddonService
}

var _ armory.HeroNightLog = (*armoryHeroNightAdapter)(nil)

func nightViewer(a armory.Actor) permissions.Viewer {
	return permissions.RequestViewer(a.Role, a.UserID)
}

func (h *armoryHeroNightAdapter) on(ctx context.Context, campaignID string) (bool, error) {
	return h.addons.IsEnabledForCampaign(ctx, campaignID, sessions.SessionsAddonSlug)
}

func (h *armoryHeroNightAdapter) WriteNight(ctx context.Context, campaignID string, a armory.Actor) (*armory.HeroNight, error) {
	if on, err := h.on(ctx, campaignID); err != nil || !on {
		return nil, err
	}
	n, err := h.lines.HeroNight(ctx, campaignID, nightViewer(a), time.Now())
	if err != nil || n == nil {
		return nil, err
	}
	return &armory.HeroNight{Name: n.Name, Date: n.Date, On: n.On}, nil
}

func (h *armoryHeroNightAdapter) AddLine(ctx context.Context, campaignID string, a armory.Actor, d armory.NightDraft) error {
	on, err := h.on(ctx, campaignID)
	if err != nil {
		return err
	}
	if !on {
		return apperror.NewBadRequest("Game nights are off. Reload the page and try again.")
	}
	return h.lines.AddHeroLine(ctx, campaignID, nightViewer(a), time.Now(),
		sessions.NightLineInput{Text: d.Body, Audience: d.Audience, CharacterID: d.CharacterID, ItemID: d.ItemID})
}

func (h *armoryHeroNightAdapter) Lines(ctx context.Context, campaignID string, a armory.Actor, characterID string, names []string, limit int) ([]armory.NightLine, error) {
	on, err := h.on(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	list, err := h.lines.ListHeroLines(ctx, campaignID, nightViewer(a),
		sessions.HeroQuery{CharacterID: characterID, Names: names, OwnOnly: !on, Limit: limit})
	if err != nil {
		return nil, err
	}
	out := make([]armory.NightLine, 0, len(list))
	for _, l := range list {
		at, _ := time.Parse(time.RFC3339, l.At)
		out = append(out, armory.NightLine{ID: l.ID, AuthorID: l.AuthorID, NightID: l.SessionID, Night: l.NightName, Date: l.Date,
			HTML: l.HTML, Audience: l.Audience, ItemID: l.ItemID, Own: l.Own, At: at})
	}
	return out, nil
}

func (h *armoryHeroNightAdapter) RemoveLine(ctx context.Context, campaignID string, a armory.Actor, characterID, lineID string) error {
	return h.lines.RemoveHeroLine(ctx, campaignID, characterID, lineID, nightViewer(a))
}
