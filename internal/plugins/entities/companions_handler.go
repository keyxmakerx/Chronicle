package entities

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/plugins/audit"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/templates/layouts"
)

// SetCompanions wires the companion service. Without it no route answers, no
// page reads as a companion and the header offers no control.
func (h *Handler) SetCompanions(s CompanionService) { h.companions = s }

// companionsOn reports whether ties can be made on this campaign.
func (h *Handler) companionsOn(ctx context.Context, campaignID string) bool {
	return h.companions != nil && h.companions.CompanionsAvailable() &&
		h.isAddonEnabled(ctx, campaignID, AddonPlayerCharacterClaiming)
}

// companionOfRequest is the body of PUT .../companion-of. A null or empty
// hero_id unties; it takes a form value too, for the panel's htmx buttons.
// Show also shows a page players cannot see to everyone before tying it, the
// pet panel's "Show to everyone and give".
type companionOfRequest struct {
	HeroID *string `json:"hero_id" form:"hero_id"`
	Show   bool    `json:"show" form:"show"`
}

// SetCompanionOf ties a page to a hero, or unties it. Scribe and up, and the
// caller must be able to edit the companion page and see the hero.
//
// Route: PUT /campaigns/:id/entities/:eid/companion-of
func (h *Handler) SetCompanionOf(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	ctx := c.Request().Context()
	if !h.companionsOn(ctx, cc.Campaign.ID) {
		return apperror.NewNotFound("companions are not available")
	}
	companion, err := h.campaignEntity(c, cc, c.Param("eid"))
	if err != nil {
		return err
	}
	var req companionOfRequest
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request body")
	}
	if req.HeroID != nil && strings.TrimSpace(*req.HeroID) == "" {
		req.HeroID = nil
	}

	userID := auth.GetUserID(c)
	var hero *Entity
	if req.HeroID != nil {
		hero, err = h.campaignEntity(c, cc, *req.HeroID)
		if err != nil {
			return h.companionFailed(c, cc, companion, err)
		}
		// The hero must be a page the Director can see, so a hand-typed id
		// cannot reveal or tie to a page that is hidden from them.
		viewable, verr := h.service.FilterViewableEntityIDs(ctx, cc.Campaign.ID, []string{hero.ID}, int(cc.VisibilityRole()), userID)
		if verr != nil {
			return apperror.NewInternal(verr)
		}
		if !viewable[hero.ID] {
			return h.companionFailed(c, cc, companion, apperror.NewNotFound("entity not found"))
		}
	}

	previous, wasTied, err := h.companions.CompanionHero(ctx, companion.ID)
	if err != nil {
		return apperror.NewInternal(err)
	}
	shown := false
	if req.Show && hero != nil && companionHiddenFromPlayers(companion) {
		// Who sees a page is the Director's team's to change, as on the
		// page's own visibility control.
		if !cc.CanAuthorDmOnly() {
			return h.companionFailed(c, cc, companion, apperror.NewForbidden("only the "+layouts.GMTerm(ctx)+"’s team can show a page to everyone"))
		}
		if _, err := h.companions.ShowAndTieCompanion(ctx, cc.Campaign.ID, companion.ID, hero.ID, userID); err != nil {
			return h.companionFailed(c, cc, companion, err)
		}
		shown = true
	} else if _, err := h.companions.TieCompanion(ctx, cc.Campaign.ID, companion.ID, req.HeroID, userID); err != nil {
		return h.companionFailed(c, cc, companion, err)
	}

	details := map[string]any{}
	switch {
	case hero != nil:
		details["hero_id"] = hero.ID
		details["hero_name"] = hero.Name
		if shown {
			details["shown_to_everyone"] = true
		}
	case wasTied:
		details["untied"] = true
		details["hero_id"] = previous
	}
	if hero != nil || wasTied {
		h.logAuditWithDetails(c, cc.Campaign.ID, audit.ActionEntityCompanionChanged, companion.ID, companion.Name, details)
	}

	if middleware.IsHTMX(c) {
		return middleware.HTMXRedirect(c, fmt.Sprintf("/campaigns/%s/entities/%s", cc.Campaign.ID, companion.ID))
	}
	var heroID *string
	if hero != nil {
		heroID = &hero.ID
	}
	return c.JSON(http.StatusOK, map[string]any{"companionId": companion.ID, "heroId": heroID})
}

// companionFailed answers a refused tie. From the panel the refusal shows in
// place: an htmx error answer would retarget the whole page, losing the
// Director's page for a rule they only need to read.
func (h *Handler) companionFailed(c *echo.Context, cc *campaigns.CampaignContext, companion *Entity, err error) error {
	if !middleware.IsHTMX(c) {
		return err
	}
	var ae *apperror.AppError
	if !errors.As(err, &ae) || ae.Code >= http.StatusInternalServerError {
		return err
	}
	return h.renderCompanionPanel(c, cc, companion, ae.Message)
}

// CompanionPanel is the finder panel the title line's pet word opens.
//
// Route: GET /campaigns/:id/entities/:eid/companion
func (h *Handler) CompanionPanel(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	if !h.companionsOn(c.Request().Context(), cc.Campaign.ID) {
		return apperror.NewNotFound("companions are not available")
	}
	companion, err := h.campaignEntity(c, cc, c.Param("eid"))
	if err != nil {
		return err
	}
	return h.renderCompanionPanel(c, cc, companion, "")
}

func (h *Handler) renderCompanionPanel(c *echo.Context, cc *campaigns.CampaignContext, companion *Entity, notice string) error {
	ctx := c.Request().Context()
	heroName := ""
	if heroID, ok, err := h.companions.CompanionHero(ctx, companion.ID); err != nil {
		slog.Warn("companion panel: tie lookup failed", slog.String("entity_id", companion.ID), slog.Any("error", err))
	} else if ok {
		viewable, verr := h.service.FilterViewableEntityIDs(ctx, cc.Campaign.ID, []string{heroID}, int(cc.VisibilityRole()), auth.GetUserID(c))
		if verr == nil && viewable[heroID] {
			if hero, gerr := h.service.GetByID(ctx, heroID); gerr == nil {
				heroName = hero.Name
			}
		}
		if heroName == "" {
			// Tied to a page this Director cannot see: say so without naming it.
			heroName = "a hero you cannot see"
		}
	}
	// A refusal is a service message, set as a sentence here; the hidden-page
	// refusal gets the words that say how to fix it.
	hidden := companionHiddenFromPlayers(companion)
	if notice == companionHiddenRefusal {
		notice = companionHiddenNotice(ctx, baseVisibilityState(companion), cc.CanAuthorDmOnly())
	} else {
		notice = sentenceCase(notice)
	}
	hits, err := h.companionHeroHits(ctx, cc, companion, "", auth.GetUserID(c))
	if err != nil {
		slog.Warn("companion panel: hero list failed", slog.String("entity_id", companion.ID), slog.Any("error", err))
	}
	return middleware.Render(c, http.StatusOK, companionPanel(cc.Campaign.ID, middleware.GetCSRFToken(c), companion, heroName, notice, hits, hidden))
}

// CompanionSearch answers the panel's finder with hero rows. Players' own
// characters are the candidates; the page itself and pages that are already
// companions are left out (a companion cannot have companions).
//
// Route: GET /campaigns/:id/entities/:eid/companion/search?q=
func (h *Handler) CompanionSearch(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	ctx := c.Request().Context()
	campaignID := cc.Campaign.ID
	if h.charLists == nil || !h.companionsOn(ctx, campaignID) {
		return apperror.NewNotFound("companions are not available")
	}
	companion, err := h.campaignEntity(c, cc, c.Param("eid"))
	if err != nil {
		return err
	}
	q := strings.TrimSpace(c.QueryParam("q"))
	hits, err := h.companionHeroHits(ctx, cc, companion, q, auth.GetUserID(c))
	if err != nil {
		return err
	}
	return middleware.Render(c, http.StatusOK, companionFinderResults(campaignID, companion.ID, hits, q != "", companionHiddenFromPlayers(companion)))
}

// companionHeroHits finds the heroes a page may be tied to: characters the
// viewer can see, matching q, or the first few when q is empty so a small
// party needs no typing. The page itself, its current hero and pages that are
// already companions are left out (a companion cannot have companions).
func (h *Handler) companionHeroHits(ctx context.Context, cc *campaigns.CampaignContext, companion *Entity, q, userID string) ([]rosterHit, error) {
	if h.charLists == nil {
		return nil, nil
	}
	campaignID := cc.Campaign.ID
	typeIDs, err := h.charLists.CharacterTypeIDs(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	found, err := h.service.SearchRoster(ctx, campaignID, typeIDs, RosterSearch{Query: q, Limit: finderLimit + 4}, cc.VisibilityRole(), userID)
	if err != nil {
		return nil, err
	}
	links, err := h.companions.CompanionLinks(ctx, campaignID)
	if err != nil {
		return nil, apperror.NewInternal(err)
	}
	var ownerNames map[string]string
	if h.memberLister != nil {
		if members, merr := h.memberLister.ListMembers(ctx, campaignID); merr == nil {
			ownerNames = ownerDisplayNames(members)
		}
	}
	var keep []Entity
	for _, e := range found {
		// The page itself, and the hero it is already tied to.
		if e.ID == companion.ID || e.ID == links[companion.ID] {
			continue
		}
		if _, isCompanion := links[e.ID]; isCompanion {
			continue
		}
		keep = append(keep, e)
		if len(keep) == finderLimit {
			break
		}
	}
	return rosterHits(keep, ownerNames), nil
}

// CompanionAsk opens a hero's row in the pet panel to ask before a page
// players cannot see is shown to everyone and tied to that hero. A scribe,
// who cannot change who sees a page, is told to ask the Director's team.
//
// Route: GET /campaigns/:id/entities/:eid/companion/ask?hero_id=
func (h *Handler) CompanionAsk(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	ctx := c.Request().Context()
	if !h.companionsOn(ctx, cc.Campaign.ID) {
		return apperror.NewNotFound("companions are not available")
	}
	companion, err := h.campaignEntity(c, cc, c.Param("eid"))
	if err != nil {
		return err
	}
	hero, err := h.campaignEntity(c, cc, c.QueryParam("hero_id"))
	if err != nil {
		return err
	}
	viewable, err := h.service.FilterViewableEntityIDs(ctx, cc.Campaign.ID, []string{hero.ID}, int(cc.VisibilityRole()), auth.GetUserID(c))
	if err != nil {
		return apperror.NewInternal(err)
	}
	if !viewable[hero.ID] {
		return apperror.NewNotFound("entity not found")
	}
	var ownerNames map[string]string
	if h.memberLister != nil {
		if members, merr := h.memberLister.ListMembers(ctx, cc.Campaign.ID); merr == nil {
			ownerNames = ownerDisplayNames(members)
		}
	}
	hit := rosterHit{Entity: *hero, Tag: rosterHitTag(*hero, ownerNames)}
	return middleware.Render(c, http.StatusOK, companionAskRow(cc.Campaign.ID, companion, hit, cc.CanAuthorDmOnly()))
}

// pageCompanionFor works out what the page's header says about a tie for this
// viewer. A lookup that fails reads as "no companion": the header never fails
// a page over a lookup.
func (h *Handler) pageCompanionFor(ctx context.Context, cc *campaigns.CampaignContext, entity *Entity, et *EntityType, ownerName, userID string) pageCompanion {
	if !h.companionsOn(ctx, cc.Campaign.ID) {
		return pageCompanion{}
	}
	info := pageCompanion{Available: true, OwnerName: ownerName}
	heroID, ok, err := h.companions.CompanionHero(ctx, entity.ID)
	if err != nil {
		slog.Warn("page header: companion lookup failed", slog.String("entity_id", entity.ID), slog.Any("error", err))
		return pageCompanion{}
	}
	if ok {
		info.Tied = true
		info.HeroID = heroID
		// A player always reads their own companion's hero: it is their own
		// hero, even when that page is hidden from everyone else.
		seen := entity.IsOwnedBy(userID)
		if !seen {
			if v, verr := h.service.FilterViewableEntityIDs(ctx, cc.Campaign.ID, []string{heroID}, int(cc.VisibilityRole()), userID); verr == nil {
				seen = v[heroID]
			}
		}
		if seen {
			if hero, gerr := h.service.GetByID(ctx, heroID); gerr == nil {
				info.HeroName = hero.Name
			}
		}
	}
	info.CanTie = cc.MemberRole >= campaigns.RoleScribe && canOfferPet(entity, et, info.Tied)
	return info
}

// canOfferPet is the page's "give to a hero as a pet" rule. A page that is a
// companion already keeps the word so it can be changed or untied. Otherwise
// only a creature page qualifies, and only while nothing makes it a hero: not
// playable, nobody claims it, and not a Director-only page (an owner would see
// it). checkCompanionTie enforces the creature rule on the write too.
func canOfferPet(entity *Entity, et *EntityType, tied bool) bool {
	if tied {
		return true
	}
	return entity != nil && et != nil && isCreatureType(*et) &&
		!entity.Playable && entity.OwnerUserID == nil && !et.DMOnly()
}
