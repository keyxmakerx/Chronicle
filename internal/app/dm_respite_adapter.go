package app

import (
	"context"
	"log/slog"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/changesource"
	"github.com/keyxmakerx/chronicle/internal/plugins/crafting"
	"github.com/keyxmakerx/chronicle/internal/plugins/dmscreen"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/homebrew"
)

// dmRespiteAdapter carries out the DM Screen's respite. The DM Screen is
// wired before Crafting and Homebrew, so those are filled in once they exist
// and stay nil while their plugins are degraded.
type dmRespiteAdapter struct {
	entities   levelUpEntities
	crafting   crafting.Service
	craftingOn func(ctx context.Context, campaignID string) bool
	homebrew   homebrew.Service
}

var _ dmscreen.RespiteSource = (*dmRespiteAdapter)(nil)

// WriteHero merges the respite's numbers into a hero's sheet as the
// Director's own web edit, so Foundry gets them on the next sync like a
// change typed on the sheet.
func (a *dmRespiteAdapter) WriteHero(ctx context.Context, campaignID, heroID string, v dmscreen.Viewer, patch map[string]any) error {
	e, err := a.entities.GetByID(ctx, heroID)
	if err != nil {
		return err
	}
	if e == nil || e.CampaignID != campaignID {
		return apperror.NewNotFound("hero not found")
	}
	wctx := changesource.With(entities.WithActor(ctx, v.UserID), changesource.Source{Kind: changesource.KindWeb, UserID: v.UserID})
	return a.entities.MergeFields(wctx, heroID, patch)
}

func (a *dmRespiteAdapter) on(ctx context.Context, campaignID string) bool {
	return a.crafting != nil && a.craftingOn != nil && a.craftingOn(ctx, campaignID)
}

func craftingDirector(v dmscreen.Viewer) crafting.Viewer {
	return crafting.Viewer{UserID: v.UserID, MemberRole: v.Role, VisibilityRole: v.Role, Director: v.IsOwner()}
}

// Projects counts each hero's projects in progress, which are the ones a
// respite gives a roll.
func (a *dmRespiteAdapter) Projects(ctx context.Context, campaignID string, v dmscreen.Viewer) (map[string]int, bool, error) {
	if !a.on(ctx, campaignID) {
		return nil, false, nil
	}
	page, err := a.crafting.Projects(ctx, campaignID, craftingDirector(v))
	if err != nil {
		return nil, false, err
	}
	out := map[string]int{}
	for _, p := range page.Active {
		out[p.CharacterID]++
	}
	return out, true, nil
}

// LogRespite logs it in Crafting, which also runs the Homebrew rules a
// respite sets off; with crafting off only those rules run, as the Homebrew
// drawer's button does.
func (a *dmRespiteAdapter) LogRespite(ctx context.Context, campaignID string, v dmscreen.Viewer, leave []string) ([]string, error) {
	if a.on(ctx, campaignID) {
		res, err := a.crafting.LogRespite(ctx, campaignID, craftingDirector(v), leave...)
		if err != nil {
			return nil, err
		}
		return res.Warnings, nil
	}
	if a.homebrew == nil {
		return nil, nil
	}
	err := a.homebrew.Fire(ctx, campaignID, homebrew.Viewer{UserID: v.UserID, Director: v.IsOwner(), VisibilityRole: v.Role},
		homebrew.Fired{Event: respiteEvent})
	if err != nil {
		slog.Warn("dm screen: the respite's Homebrew rules did not run", slog.String("campaign_id", campaignID), slog.Any("error", err))
		return []string{"The Homebrew rules a respite sets off didn’t run."}, nil
	}
	return nil, nil
}
