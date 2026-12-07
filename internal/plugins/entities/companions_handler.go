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
type companionOfRequest struct {
	HeroID *string `json:"hero_id" form:"hero_id"`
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
	if _, err := h.companions.TieCompanion(ctx, cc.Campaign.ID, companion.ID, req.HeroID, userID); err != nil {
		return h.companionFailed(c, cc, companion, err)
	}

	details := map[string]any{}
	switch {
	case hero != nil:
		details["hero_id"] = hero.ID
		details["hero_name"] = hero.Name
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
	// A page players cannot see can never be tied, so the panel says so the
	// moment it opens, with the way to fix it, instead of after a hero is
	// picked. Other refusals are service messages, set as a sentence here.
	if companionHiddenFromPlayers(companion) {
		notice = companionHiddenNotice(ctx, baseVisibilityState(companion), cc.CanAuthorDmOnly())
	} else {
		notice = sentenceCase(notice)
	}
	return middleware.Render(c, http.StatusOK, companionPanel(cc.Campaign.ID, middleware.GetCSRFToken(c), companion, heroName, notice))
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
	var hits []rosterHit
	if q != "" {
		typeIDs, err := h.charLists.CharacterTypeIDs(ctx, campaignID)
		if err != nil {
			return err
		}
		found, err := h.service.SearchRoster(ctx, campaignID, typeIDs, RosterSearch{Query: q, Limit: finderLimit + 4}, cc.VisibilityRole(), auth.GetUserID(c))
		if err != nil {
			return err
		}
		links, err := h.companions.CompanionLinks(ctx, campaignID)
		if err != nil {
			return apperror.NewInternal(err)
		}
		var ownerNames map[string]string
		if h.memberLister != nil {
			if members, merr := h.memberLister.ListMembers(ctx, campaignID); merr == nil {
				ownerNames = ownerDisplayNames(members)
			}
		}
		var keep []Entity
		for _, e := range found {
			if e.ID == companion.ID {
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
		hits = rosterHits(keep, ownerNames)
	}
	return middleware.Render(c, http.StatusOK, companionFinderResults(campaignID, companion.ID, hits, q != ""))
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
	// A page offers the Director's word when it is a companion already, or when
	// nothing about it makes it a hero: not playable, nobody claims it, and it
	// is not a Director-only page (an owner would see it).
	info.CanTie = cc.MemberRole >= campaigns.RoleScribe &&
		(info.Tied || (!entity.Playable && entity.OwnerUserID == nil && et != nil && !et.DMOnly()))
	return info
}
