package dmscreen

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// The Director's side of a checked level-up. A player's picks wait in a
// `waiting` row and nothing has touched the hero's sheet; Allow writes them
// through the same patch an unchecked night uses, and Change sends them back
// to the player with a note. Both are for the people running the campaign,
// checked here as well as at the route, because a wiring mistake must not let
// a player allow their own picks.

func (s *service) waitingLevelUp(ctx context.Context, campaignID string, v Viewer, id string) (*LevelUpRecord, *LevelUpHero, error) {
	if !v.IsOwner() {
		return nil, nil, apperror.NewForbidden("the DM Screen is for the people running this campaign")
	}
	if s.src.LevelUps == nil || s.src.LevelUpSheet == nil {
		return nil, nil, apperror.NewInternalMessage("level-ups are not available right now", errLevelUpsUnavailable)
	}
	notWaiting := apperror.NewNotFound("that level-up is not waiting on you")
	rec, err := s.src.LevelUps.Get(ctx, campaignID, id)
	if err != nil {
		return nil, nil, err
	}
	// The row's own campaign is compared as well as the query's, so a lookup
	// that ignored the campaign could still not cross one.
	if rec == nil || rec.CampaignID != campaignID || rec.Status != LevelUpWaiting {
		return nil, nil, notWaiting
	}
	hero, err := s.src.LevelUpSheet.Hero(ctx, campaignID, rec.EntityID)
	if err != nil {
		return nil, nil, err
	}
	if hero == nil {
		return nil, nil, notWaiting
	}
	return rec, hero, nil
}

// directorHeldMessage names Foundry only when the hold says so.
func directorHeldMessage(side string) string {
	if side == "foundry" {
		return "This hero is being levelled in Foundry right now."
	}
	return "This hero is being levelled by someone else right now."
}

// AllowLevelUp implements Service. The Director's hold is taken before
// anything about the hero is read for the write, so the sheet cannot move
// under the patch: the hero is read again once held, and the picks must still
// fit the table and the patch build against that copy. Everything that can be
// refused is checked before the row moves. The row then leaves `waiting`
// first, so a double click writes once, and goes back with the picks kept when
// the write fails.
func (s *service) AllowLevelUp(ctx context.Context, campaignID string, v Viewer, id string) error {
	rec, hero, err := s.waitingLevelUp(ctx, campaignID, v, id)
	if err != nil {
		return err
	}
	if rec.Picks == nil {
		return apperror.NewConflict("There are no picks to apply. Use Change to ask the player to choose.")
	}

	if h := s.src.LevelUpDirectorHold; h != nil {
		side, got, err := h.Hold(ctx, campaignID, rec.EntityID, v.UserID)
		if err != nil {
			return err
		}
		if got == HoldDenied {
			return apperror.NewConflict(directorHeldMessage(side))
		}
		// Only a hold this call took is this call's to give back: renewing
		// one means another request of the Director's still depends on it.
		if got == HoldGranted {
			defer func() {
				if err := h.Release(ctx, campaignID, rec.EntityID, v.UserID); err != nil {
					slog.Warn("level-up hold not released", "campaign", campaignID, "hero", rec.EntityID, "error", err)
				}
			}()
		}
		hero, err = s.src.LevelUpSheet.Hero(ctx, campaignID, rec.EntityID)
		if err != nil {
			return err
		}
		if hero == nil {
			return apperror.NewNotFound("that level-up is not waiting on you")
		}
	}

	if cur, done := s.supersede(ctx, campaignID, rec, hero); done {
		return apperror.NewConflict(fmt.Sprintf("%s is already at level %d, so this level-up was set aside.", hero.Name, cur))
	}
	// The patch is written as the hero's own player, which is who the sheet
	// adapter checks the claim against; with no player there is no one to
	// write as.
	player := hero.OwnerUserID
	if player == "" {
		return apperror.NewConflict(hero.Name + " has no player now, so the picks cannot be applied.")
	}
	// The table is read as that player: they chose from the row they were
	// shown, and a Director-only entry must not widen it.
	row := s.tableRow(ctx, campaignID, hero, player, rec.To)
	picks, err := validatePicks(row, s.offeredExtras(ctx, campaignID, rec.Extras, player), LevelUpPicksInput{Asks: rec.Picks.Asks, Extras: rec.Picks.Extras})
	if err != nil {
		return apperror.NewConflict("These picks no longer fit the class table. Use Change to ask the player to choose again.")
	}
	patch, err := buildPatch(rec.To, row, hero, picks, s.skillIDs(ctx, campaignID), s.perkOf(ctx, campaignID))
	if err != nil {
		return apperror.NewConflict("A list on this hero's sheet can't be read, so nothing was saved. Open the hero's page to look at it.")
	}

	ok, err := s.src.LevelUps.Settle(ctx, campaignID, rec.ID, LevelUpWaiting, LevelUpDone, picks)
	if err != nil {
		return err
	}
	if !ok {
		return apperror.NewConflict("that level-up already changed")
	}
	// The claim is checked against the player, the change is recorded as the
	// Director's own.
	if err := s.src.LevelUpSheet.Apply(ctx, campaignID, hero.ID, player, v.UserID, patch); err != nil {
		if _, rerr := s.src.LevelUps.Settle(ctx, campaignID, rec.ID, LevelUpDone, LevelUpWaiting, picks); rerr != nil {
			slog.Error("level-up not put back after a failed write", "level_up", rec.ID, "error", rerr)
		}
		return err
	}
	return nil
}

// ChangeLevelUp implements Service. A note is required: it is how the player
// learns this was the Director's doing rather than a failure, and an open row
// that has a note is what their card reads as "asked for a change".
func (s *service) ChangeLevelUp(ctx context.Context, campaignID string, v Viewer, id, note string) error {
	rec, hero, err := s.waitingLevelUp(ctx, campaignID, v, id)
	if err != nil {
		return err
	}
	note = strings.TrimSpace(note)
	if note == "" {
		return apperror.NewValidation("Say what you would like changed.")
	}
	if utf8.RuneCountInString(note) > maxReviewNote {
		return apperror.NewValidation(fmt.Sprintf("A note can be at most %d characters.", maxReviewNote))
	}
	ok, err := s.src.LevelUps.Reopen(ctx, campaignID, rec.ID, note)
	if err != nil {
		return err
	}
	if !ok {
		return apperror.NewConflict("that level-up already changed")
	}
	// The story is open again, so its player is told the way a new one is.
	s.publishReady(campaignID, hero.OwnerUserID, hero.ID, rec.ID, rec.To)
	return nil
}

// waitingLevelUps builds the Waiting block's rows. A failed read leaves the
// block as if nothing waited, like the party card's other level-up reads.
func (s *service) waitingLevelUps(ctx context.Context, campaignID string, party []HeroView, warn func(string, error)) []LevelUpWaitingView {
	if s.src.LevelUps == nil {
		return nil
	}
	recs, err := s.src.LevelUps.Waiting(ctx, campaignID)
	if err != nil {
		warn("waiting level-ups", err)
		return nil
	}
	names := map[string]string{}
	for _, h := range party {
		names[h.ID] = h.Name
	}
	var out []LevelUpWaitingView
	for _, rec := range recs {
		name := names[rec.EntityID]
		if name == "" && s.src.LevelUpSheet != nil {
			if h, err := s.src.LevelUpSheet.Hero(ctx, campaignID, rec.EntityID); err == nil && h != nil {
				name = h.Name
			}
		}
		if name == "" {
			name = "A hero"
		}
		w := LevelUpWaitingView{ID: rec.ID, HeroID: rec.EntityID, HeroName: name, To: rec.To}
		if rec.Picks != nil {
			// Ask ids sort so the line reads the same on every redraw.
			ids := make([]string, 0, len(rec.Picks.Asks))
			for id := range rec.Picks.Asks {
				ids = append(ids, id)
			}
			sort.Strings(ids)
			for _, id := range ids {
				w.Chose = append(w.Chose, rec.Picks.Asks[id]...)
			}
			w.Extras = rec.Picks.Extras
		}
		out = append(out, w)
	}
	return out
}

// markTook sets Took on the heroes whose level-up on the latest night is done
// and took extras, which the sheet has no field for.
func (s *service) markTook(ctx context.Context, campaignID string, party []HeroView, warn func(string, error)) {
	if s.src.LevelUps == nil || len(party) == 0 {
		return
	}
	recs, err := s.src.LevelUps.DoneOnLatestNight(ctx, campaignID)
	if err != nil {
		warn("finished level-ups", err)
		return
	}
	took := map[string][]string{}
	for _, rec := range recs {
		if rec.Picks != nil && len(rec.Picks.Extras) > 0 {
			took[rec.EntityID] = rec.Picks.Extras
		}
	}
	for i := range party {
		party[i].Took = took[party[i].ID]
	}
}
