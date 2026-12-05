package syncapi

import (
	"context"
	"errors"
	"net/http"
	"sort"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// A player's edit in Foundry reaches Chronicle under the GM's key, which
// carries Owner rights, so the key says nothing about what that player may
// change. The module names the member the player is matched to
// (actingUserId) and Chronicle judges the write as that member with the same
// hero-choice check the web door applies, so a pick the web would refuse is
// refused here too.

// SetHeroPlanner gives the API the hero builder plan a player is shown, which
// the pick check reads. Without one a player's write is judged on identity
// texts only.
func (h *APIHandler) SetHeroPlanner(p entities.HeroPlanner) {
	h.heroPlanner = p
}

// SetHeroChanges gives the API the Director's times for changing a hero's
// picks, so a player's Foundry edit is locked and rings the bell exactly as
// a web edit does. Without it picks are never locked here.
func (h *APIHandler) SetHeroChanges(s *entities.HeroChangeService) {
	h.heroChanges = s
}

// SheetReviewer files the numbers a player changed in Foundry that wait for
// a Director's yes (entities.SheetChangeService).
type SheetReviewer interface {
	ReviewKeys(entity *entities.Entity, patch map[string]any, typeFields []entities.FieldDefinition) map[string]any
	File(ctx context.Context, entity *entities.Entity, userID, playerName string, held map[string]any, typeFields []entities.FieldDefinition) []string
}

// SetSheetReviewer gives the API the Directors' review queue for numbers a
// game system keeps for the Director. Without one such a number is stored as
// any other key is.
func (h *APIHandler) SetSheetReviewer(r SheetReviewer) {
	h.sheetReview = r
}

// heldKey is one key a player's write did not store, and why in plain words.
type heldKey struct {
	Key    string `json:"key"`
	Reason string `json:"reason"`
	// ForReview says the change was filed for a Director's review rather than
	// refused, so the module puts the sheet back to the stored number.
	ForReview bool `json:"forReview,omitempty"`
}

// heldKeysList is held in key order, so the answer is stable.
func heldKeysList(held map[string]string) []heldKey {
	out := make([]heldKey, 0, len(held))
	for k, why := range held {
		out = append(out, heldKey{Key: k, Reason: why, ForReview: why == entities.SheetReasonForReview})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

// judgeActingPlayer returns the keys of patch that may not be stored for the
// acting member, with the reason for each. No acting member, or one with
// Scribe rights or above (or a Co-DM grant), is judged as the key's own user:
// nothing is held. A player who does not own the page, or cannot open it, is
// refused outright, since the GM's key must not be a way to write a page the
// player could not.
//
// The verdict's changes are what the write changes that rings the bell (a
// pick only while the hero's picks are open; a list, story or identity text
// always), and raised the level the player gives their own hero, both for the
// Directors' bell once the write is stored. Staff and the plain sync
// get neither, so their writes ring nothing.
func (h *APIHandler) judgeActingPlayer(ctx context.Context, entity *entities.Entity, actingUserID string, patch map[string]any) (actingVerdict, error) {
	var v actingVerdict
	if actingUserID == "" {
		return v, nil
	}
	member, err := h.campaignSvc.GetMember(ctx, entity.CampaignID, actingUserID)
	if err != nil {
		var ae *apperror.AppError
		if errors.As(err, &ae) && ae.Code == http.StatusNotFound {
			return v, apperror.NewForbidden("that player isn't a member of this campaign")
		}
		return v, err
	}
	if member == nil {
		return v, apperror.NewForbidden("that player isn't a member of this campaign")
	}
	if h.pageGate().visibilityRole(ctx, entity.CampaignID, actingUserID, int(member.Role)) >= int(campaigns.RoleScribe) {
		return v, nil
	}
	if !entities.IsClaimedOwnerPlayer(member.Role, entity, actingUserID) {
		return v, apperror.NewForbidden("you can only change a character you own")
	}
	access, err := h.entitySvc.CheckEntityAccess(ctx, entity.ID, int(campaigns.RolePlayer), actingUserID)
	if err != nil || access == nil || !access.CanView {
		return v, apperror.NewNotFound("entity not found")
	}
	if entities.PatchChangesNothing(entity, patch) {
		return v, nil
	}
	var plan *entities.HeroPlan
	if h.heroPlanner != nil {
		// A plan that can't be read must not turn into "no limits".
		if plan, err = h.heroPlanner.HeroPlan(ctx, entity.CampaignID, actingUserID, false); err != nil {
			return v, err
		}
	}
	// The bell names a field by its label and never one the type marks
	// GM-only; a type that can't be read must not turn into "nothing is".
	et, err := h.entitySvc.GetEntityTypeByID(ctx, entity.EntityTypeID)
	if err != nil {
		return v, err
	}
	if et == nil {
		return v, apperror.NewNotFound("entity type not found")
	}
	typeFields := append([]entities.FieldDefinition{}, et.Fields...)
	if entity.FieldOverrides != nil {
		typeFields = append(typeFields, entity.FieldOverrides.Added...)
	}
	held := entities.PlayerPicksHeld(entity, patch, plan)
	if held == nil {
		held = map[string]string{}
	}
	for k, why := range entities.PlayerGMOnlyHeld(entity, patch, typeFields) {
		held[k] = why
	}
	rest := make(map[string]any, len(patch))
	for k, val := range patch {
		if _, refused := held[k]; !refused {
			rest[k] = val
		}
	}
	locked, changes, err := h.heroChanges.HeldPicks(ctx, entity, rest, plan, typeFields)
	if err != nil {
		return v, err
	}
	for k, why := range locked {
		held[k] = why
	}
	v.held, v.changes = held, changes
	if h.sheetReview != nil {
		// What is left after the picks and GM-only fields were judged: a
		// number the system keeps for the Director, or money the player may
		// not change on the website, waits for review.
		for k := range held {
			delete(rest, k)
		}
		review := h.sheetReview.ReviewKeys(entity, rest, typeFields)
		for k, val := range review {
			if !entities.SheetReviewValueOK(typeFields, k, val) {
				// Not something a yes could store: refused, never filed.
				v.held[k] = "must be a number"
				delete(review, k)
			}
		}
		if len(review) > 0 {
			v.review, v.playerName, v.typeFields = review, member.DisplayName, typeFields
			for k := range review {
				v.held[k] = entities.SheetReasonForReview
			}
		}
	}
	if _, refused := held[entities.HeroLevelKey]; !refused {
		v.raised = entities.HeroLevelRaised(entity, patch)
	}
	return v, nil
}

// actingVisibilityRole is the visibility role (a Co-DM grant counts as Owner)
// of the member a write names. A name that is not a member of the campaign is
// refused, so the GM's key cannot be used to act as someone outside it.
func (h *APIHandler) actingVisibilityRole(ctx context.Context, campaignID, actingUserID string) (int, error) {
	member, err := h.campaignSvc.GetMember(ctx, campaignID, actingUserID)
	if err != nil {
		var ae *apperror.AppError
		if errors.As(err, &ae) && ae.Code == http.StatusNotFound {
			return 0, apperror.NewForbidden("that player isn't a member of this campaign")
		}
		return 0, err
	}
	if member == nil {
		return 0, apperror.NewForbidden("that player isn't a member of this campaign")
	}
	return h.pageGate().visibilityRole(ctx, campaignID, actingUserID, int(member.Role)), nil
}

// actingIsDirector reports whether the named member is the owner or a Co-DM.
// Anything unreadable counts as no, so a delete fails closed.
func (h *APIHandler) actingIsDirector(ctx context.Context, campaignID, actingUserID string) bool {
	role, err := h.actingVisibilityRole(ctx, campaignID, actingUserID)
	return err == nil && role >= int(campaigns.RoleOwner)
}

// judgeActingUpdate applies the acting-member rules to a whole page update:
// the member must own the page, may not hide or show it unless they are a
// Director, and their field patch is cut to the keys that pass the pick check.
// It returns the patch to store and the verdict (held keys, bell). With no
// acting member it returns the patch untouched, so the plain sync is unchanged.
func (h *APIHandler) judgeActingUpdate(ctx context.Context, entity *entities.Entity, actingUserID string, isPrivate patch.Field[bool], fields map[string]any) (map[string]any, actingVerdict, error) {
	if actingUserID == "" {
		return fields, actingVerdict{}, nil
	}
	verdict, err := h.judgeActingPlayer(ctx, entity, actingUserID, fields)
	if err != nil {
		return nil, verdict, err
	}
	if v, ok := isPrivate.Get(); ok && v != entity.IsPrivate {
		role, err := h.actingVisibilityRole(ctx, entity.CampaignID, actingUserID)
		if err != nil {
			return nil, verdict, err
		}
		if role < int(campaigns.RoleOwner) {
			return nil, verdict, apperror.NewForbidden("only the owner or a Co-DM can hide or show pages")
		}
	}
	h.fileReview(ctx, entity, actingUserID, &verdict)
	if len(verdict.held) == 0 || fields == nil {
		return fields, verdict, nil
	}
	kept := make(map[string]any, len(fields))
	for k, v := range fields {
		if _, refused := verdict.held[k]; !refused {
			kept[k] = v
		}
	}
	return kept, verdict, nil
}

// gateActingCreate is the create check for a write that names a member: the
// web lets only a Scribe or above add pages, and below Director refuses a
// Director-only category, a hidden page and an owner, so a player's name on
// the GM's key gets no more than that member would.
func (h *APIHandler) gateActingCreate(ctx context.Context, campaignID, actingUserID string, typeID int, isPrivate patch.Field[bool], owner *string) error {
	role, err := h.actingVisibilityRole(ctx, campaignID, actingUserID)
	if err != nil {
		return err
	}
	if role < int(campaigns.RoleScribe) {
		return apperror.NewForbidden("only a Scribe or above can add pages")
	}
	if role >= int(campaigns.RoleOwner) {
		return nil
	}
	if et, err := h.entitySvc.GetEntityTypeByID(ctx, typeID); err == nil && et != nil && et.DMOnly() {
		return apperror.NewForbidden("only the owner or a Co-DM can add pages to this category")
	}
	if v, ok := isPrivate.Get(); ok && v {
		return apperror.NewForbidden("only the owner or a Co-DM can hide pages")
	}
	if owner != nil && *owner != "" {
		return apperror.NewForbidden("only the owner or a Co-DM can set a page's owner")
	}
	return nil
}

// actingVerdict is how a player's write through the sync was judged: the
// keys held back with why, and what the Directors' bell says once the rest
// is stored.
type actingVerdict struct {
	held    map[string]string
	changes []entities.HeroPickChange
	raised  int
	// review holds the held keys that wait for a Director's yes, with the
	// player's value, for fileReview.
	review     map[string]any
	playerName string
	typeFields []entities.FieldDefinition
}

// fileReview puts each key of verdict.review in the Directors' review queue,
// as the acting player's change. A key that could not be filed stays held but
// says so, so the player is never told a change is waiting when it is not.
func (h *APIHandler) fileReview(ctx context.Context, entity *entities.Entity, actingUserID string, v *actingVerdict) {
	if len(v.review) == 0 || h.sheetReview == nil {
		return
	}
	filed := map[string]bool{}
	for _, k := range h.sheetReview.File(ctx, entity, actingUserID, v.playerName, v.review, v.typeFields) {
		filed[k] = true
	}
	for k := range v.review {
		if !filed[k] {
			v.held[k] = "couldn't be sent to your GM; try again"
		}
	}
}
