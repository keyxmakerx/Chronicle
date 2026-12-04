package app

// decks_hero_sheet.go is the character sheet a card's effects read and change.
// Decks owns the narrow HeroSheet interface; this adapter implements it over the
// entities service, which owns the play blocks and their bounds, so decks never
// imports another plugin and never reimplements a bound.

import (
	"context"

	"github.com/keyxmakerx/chronicle/internal/plugins/decks"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// decksHeroSheet implements decks.HeroSheet over the entities service.
type decksHeroSheet struct {
	svc entities.EntityService
}

// PlayFields lists the fields of the campaign's character categories that a
// card may name: owner-editable play blocks of kind counter, resource or
// conditions, never a field kept to the GM.
func (a *decksHeroSheet) PlayFields(ctx context.Context, campaignID string) ([]decks.PlayField, error) {
	types, err := a.svc.GetEntityTypes(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	defs := entities.PlayEffectFields(types)
	out := make([]decks.PlayField, 0, len(defs))
	for _, f := range defs {
		pf := decks.PlayField{Key: f.Key, Label: entities.PlayFieldLabel(f), Kind: f.Play.Kind,
			Options: append([]string{}, f.Play.Options...), Min: f.Play.Min, Max: f.Play.Max}
		out = append(out, pf)
	}
	return out, nil
}

// Apply hands the effects to the entities service, which plans them against
// the hero's fields under the row lock and writes only the changed keys, so no
// other field is touched, a number another writer changes at the same moment is
// not overwritten, and the normal broadcast and Foundry sync fire. A page that
// is not a live character page of this campaign is refused there with a plain
// sentence.
func (a *decksHeroSheet) Apply(ctx context.Context, campaignID, heroID string, effects []decks.Effect) ([]decks.Applied, error) {
	plan := make([]entities.PlayEffect, 0, len(effects))
	for _, ef := range effects {
		plan = append(plan, entities.PlayEffect{Kind: ef.Kind, Field: ef.Field, By: ef.By, Value: ef.Value})
	}
	results, err := a.svc.ApplyPlayEffects(ctx, campaignID, heroID, plan)
	if err != nil {
		return nil, err
	}
	return appliedFrom(results), nil
}

// Undo takes an earlier Apply back from the sheet as it is now.
func (a *decksHeroSheet) Undo(ctx context.Context, campaignID, heroID string, applied []decks.Applied) ([]decks.Applied, error) {
	done := make([]entities.PlayEffectResult, 0, len(applied))
	for _, ap := range applied {
		done = append(done, entities.PlayEffectResult{Kind: ap.Kind, Field: ap.Field, Label: ap.Label,
			From: ap.From, To: ap.To, Condition: ap.Condition, Already: ap.Already})
	}
	results, err := a.svc.UndoPlayEffects(ctx, campaignID, heroID, done)
	if err != nil {
		return nil, err
	}
	return appliedFrom(results), nil
}

func appliedFrom(results []entities.PlayEffectResult) []decks.Applied {
	out := make([]decks.Applied, 0, len(results))
	for _, r := range results {
		out = append(out, decks.Applied{Kind: r.Kind, Field: r.Field, Label: r.Label, From: r.From, To: r.To,
			Condition: r.Condition, Already: r.Already})
	}
	return out
}
