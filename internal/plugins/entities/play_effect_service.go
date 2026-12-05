package entities

import (
	"context"
	"errors"
	"reflect"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// playPlanFunc works out a patch and its results against a hero's fields.
type playPlanFunc func(e *Entity, defs []FieldDefinition) (map[string]any, []PlayEffectResult, error)

// ApplyPlayEffects puts a card's effects on a hero's sheet. The plan is made
// inside the row lock against the fields as stored at that moment, so two
// cards played together both land: a plan made from an earlier read would
// write an absolute number over the other's change.
func (s *entityService) ApplyPlayEffects(ctx context.Context, campaignID, entityID string, effects []PlayEffect) ([]PlayEffectResult, error) {
	return s.planAndWrite(ctx, campaignID, entityID, func(e *Entity, defs []FieldDefinition) (map[string]any, []PlayEffectResult, error) {
		return PlanPlayEffects(e, defs, effects)
	})
}

// UndoPlayEffects takes an earlier play back, planned the same way as the apply.
func (s *entityService) UndoPlayEffects(ctx context.Context, campaignID, entityID string, done []PlayEffectResult) ([]PlayEffectResult, error) {
	return s.planAndWrite(ctx, campaignID, entityID, func(e *Entity, defs []FieldDefinition) (map[string]any, []PlayEffectResult, error) {
		return PlanPlayUndo(e, defs, done)
	})
}

// heroGone is the one answer for a page a card can no longer reach: another
// campaign's, a trashed one, or one that is not a character. It is a 409
// because the card's move already happened and the sheet is what failed.
func heroGone(why string) error {
	return apperror.NewConflict("The hero's page " + why + ", so the card's effects can't be put on it.")
}

// planAndWrite checks the hero is a live character page of this campaign, then
// plans and writes under MergeFieldsData's lock and does the same after-write
// broadcast and notify that MergeFields does.
func (s *entityService) planAndWrite(ctx context.Context, campaignID, entityID string, plan playPlanFunc) ([]PlayEffectResult, error) {
	entity, err := s.entities.FindByID(ctx, entityID)
	if err != nil {
		var ae *apperror.AppError
		if errors.As(err, &ae) && ae.Code == 404 {
			return nil, heroGone("is gone or in the Trash")
		}
		return nil, err
	}
	if entity == nil || entity.CampaignID != campaignID {
		return nil, heroGone("is not in this campaign")
	}
	et, err := s.types.FindByID(ctx, entity.EntityTypeID)
	if err != nil {
		var ae *apperror.AppError
		if errors.As(err, &ae) && ae.Code == 404 {
			return nil, heroGone("has no category")
		}
		return nil, err
	}
	if et == nil || !IsCharacterType(et) {
		return nil, heroGone("is not a character page")
	}
	defs := PlayDefsFor(et, entity)

	var entryHTML string
	if entity.EntryHTML != nil {
		entryHTML = *entity.EntryHTML
	}
	var results []PlayEffectResult
	oldFields, newFields, err := s.entities.MergeFieldsData(ctx, entityID, func(current map[string]any) (map[string]any, string, error) {
		locked := *entity
		locked.FieldsData = current
		patch, res, perr := plan(&locked, defs)
		if perr != nil {
			return nil, "", perr
		}
		results = res
		merged := MergeFieldPatch(current, patch)
		var searchFields map[string]any
		if len(merged) > 0 {
			searchFields = searchableFields(merged, et.Fields, entity.FieldOverrides)
		}
		return merged, buildSearchText(entryHTML, searchFields), nil
	})
	if err != nil {
		var ae *apperror.AppError
		if errors.As(err, &ae) {
			return nil, err
		}
		return nil, apperror.NewInternal(err)
	}
	if !reflect.DeepEqual(oldFields, newFields) {
		s.afterFieldsWrite(ctx, entity, oldFields, newFields)
	}
	return results, nil
}
