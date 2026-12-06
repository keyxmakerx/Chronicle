package entities

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
)

// field_stance.go is how a character stands toward the party. Two fields: the
// stance players believe, and the truth only the GM sees. The truth is gm_only,
// so every read that strips restricted values (FilterRestrictedFields) keeps
// it from players, the sync API included; the Foundry module reads only
// "stance". The attributes widget draws the pair as one row.

// StanceKey and StanceTruthKey are the two field keys, shared with the widget.
const (
	StanceKey      = "stance"
	StanceTruthKey = "stance_truth"
)

// stanceOptions is one list for both fields so the truth is always a value the
// stance can take, which is what Reveal copies across.
var stanceOptions = []string{"Friendly", "Neutral", "Hostile", "Hidden"}

// stanceFieldDef is what the party believes; players see it.
var stanceFieldDef = FieldDefinition{Key: StanceKey, Label: "Stance", Type: "select", Section: "Basics", Options: stanceOptions}

// stanceTruthFieldDef is the real stance, GM only.
var stanceTruthFieldDef = FieldDefinition{Key: StanceTruthKey, Label: "True stance", Type: "select", Section: "Basics", Options: stanceOptions, GMOnly: true}

// isCharacterCategory is the rule the rest of the entities package uses for a
// character category: the character preset category or the default slug.
// Player characters and creatures have their own categories and are left out.
func isCharacterCategory(t EntityType) bool {
	return (t.PresetCategory != nil && *t.PresetCategory == "character") || t.Slug == "character"
}

// EnsureStanceFields gives every character category the stance and true
// stance fields it lacks. Additive and idempotent: a category that already has
// a field with either key keeps it exactly as it is (an owner's own "stance"
// with other options is not rewritten). It carries on past a category that
// fails and returns how many changed, with an error naming the failures so the
// once-per-site caller records the sweep only when every category got it.
// It cannot tell a category that never had the fields from one whose owner
// deleted them, so startup runs it once per site, not on every boot.
func (s *entityService) EnsureStanceFields(ctx context.Context) (int, error) {
	all, err := s.types.ListAll(ctx)
	if err != nil {
		return 0, fmt.Errorf("listing categories: %w", err)
	}
	changed := 0
	var failed []error
	for _, t := range all {
		if !isCharacterCategory(t) {
			continue
		}
		defs := []FieldDefinition{stanceFieldDef, stanceTruthFieldDef}
		// Sit beside the category's own first section rather than inventing one.
		if len(t.Fields) > 0 && t.Fields[0].Section != "" {
			for i := range defs {
				defs[i].Section = t.Fields[0].Section
			}
		}
		n, err := s.ReconcileEntityTypeFields(ctx, t.ID, defs)
		if err != nil {
			slog.Warn("entities: stance fields not added", slog.Int("entity_type_id", t.ID), slog.Any("error", err))
			failed = append(failed, fmt.Errorf("category %d: %w", t.ID, err))
			continue
		}
		if n > 0 {
			changed++
		}
	}
	if len(failed) > 0 {
		return changed, fmt.Errorf("stance fields not added to %d %s: %w", len(failed), plural(len(failed), "category", "categories"), errors.Join(failed...))
	}
	return changed, nil
}
