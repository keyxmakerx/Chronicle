package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// stance_fields.go gives the character categories that existed before pages
// had a stance their Stance and True stance fields, once per site. Categories
// made later get them from the starting set and genre presets; after the sweep
// an owner who deletes a field keeps it deleted.

// stanceFieldsKey is the site setting that records the sweep ran.
const stanceFieldsKey = "reconcile.stance_fields_added"

// stanceFieldEnsurer is the slice of the entity service the sweep needs.
type stanceFieldEnsurer interface {
	EnsureStanceFields(ctx context.Context) (int, error)
}

// addStanceFieldsOnce runs EnsureStanceFields unless it already ran on this
// site. The setting is written only when the sweep reached every category, so
// a crash part-way or a failed category repeats it on the next start, which is
// harmless: a category that has the fields is left alone.
func addStanceFieldsOnce(ctx context.Context, st pageExtrasSettings, ents stanceFieldEnsurer) (int, error) {
	if v, err := st.Get(ctx, stanceFieldsKey); err == nil && v == "1" {
		return 0, nil
	} else if err != nil {
		var ae *apperror.AppError
		if !errors.As(err, &ae) || ae.Code != 404 {
			return 0, fmt.Errorf("reading %s: %w", stanceFieldsKey, err)
		}
	}
	n, err := ents.EnsureStanceFields(ctx)
	if err != nil {
		return n, err
	}
	if err := st.Set(ctx, stanceFieldsKey, "1"); err != nil {
		return n, fmt.Errorf("recording %s: %w", stanceFieldsKey, err)
	}
	return n, nil
}
