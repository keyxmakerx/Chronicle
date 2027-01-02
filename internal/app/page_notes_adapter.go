package app

import (
	"context"

	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/widgets/entity_notes"
	"github.com/keyxmakerx/chronicle/internal/widgets/notes"
)

// pageNotesAdapter gives the notes widget the Player Notes a person wrote, so
// the Journal can list them beside their jots.
type pageNotesAdapter struct {
	players entity_notes.Service
	addons  aiAddonChecker
}

// On reports whether the campaign has Player Notes switched on.
func (a *pageNotesAdapter) On(ctx context.Context, campaignID string) (bool, error) {
	return a.addons.IsEnabledForCampaign(ctx, campaignID, entity_notes.AddonSlug)
}

// Own returns the Player Notes v wrote, none while they are switched off.
func (a *pageNotesAdapter) Own(ctx context.Context, campaignID string, v permissions.Viewer) ([]notes.PageNote, error) {
	if on, err := a.On(ctx, campaignID); err != nil || !on {
		return nil, err
	}
	own, err := a.players.ListOwn(ctx, entity_notes.ViewerFor(campaignID, v))
	if err != nil {
		return nil, err
	}
	out := make([]notes.PageNote, 0, len(own))
	for i := range own {
		n := &own[i]
		out = append(out, notes.PageNote{
			ID: n.ID, Kind: notes.PageNotePlayer, EntityID: n.EntityID, UserID: n.AuthorUserID, Title: n.Title,
			Visibility: pageNoteVisibility(n.Audience), Pinned: n.Pinned,
			CreatedAt: n.CreatedAt, UpdatedAt: n.UpdatedAt,
			Text: notes.PlainText(n.BodyHTML, func(string) string { return "a note" }),
		})
	}
	return out, nil
}

// pageNoteVisibility says a Player Note's audience in the Journal's words. It
// only labels a note; who reads it is still decided by the audience itself.
func pageNoteVisibility(a entity_notes.Audience) notes.Visibility {
	switch a {
	case entity_notes.AudienceEveryone:
		return notes.VisibilityParty
	case entity_notes.AudienceDMOnly:
		return notes.VisibilityGM
	case entity_notes.AudienceDMScribe:
		return notes.VisibilityGMScribe
	case entity_notes.AudienceCustom:
		return notes.VisibilityCustom
	default:
		return notes.VisibilityPrivate
	}
}
