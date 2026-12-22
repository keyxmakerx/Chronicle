package relations

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/keyxmakerx/chronicle/internal/relmeta"
)

// TextMetadataStore is what ReconcileTextMetadata needs. Satisfied by the
// repository returned from NewRelationRepository.
type TextMetadataStore interface {
	// ListTextMetadata returns, by relation id, the metadata of every row
	// whose stored value is a JSON string.
	ListTextMetadata(ctx context.Context) (map[int]json.RawMessage, error)
	UpdateMetadataIf(ctx context.Context, id int, expected, metadata json.RawMessage) (bool, error)
}

// ReconcileTextMetadata rewrites metadata stored as a string holding an object
// into that object, so counts and notes are read again. A row changed since it
// was listed is left for the next boot, and a second run finds nothing. The
// count is rows repaired.
func ReconcileTextMetadata(ctx context.Context, store TextMetadataStore) (int, error) {
	rows, err := store.ListTextMetadata(ctx)
	if err != nil {
		return 0, fmt.Errorf("relations.ReconcileTextMetadata: %w", err)
	}
	fixed := 0
	for id, raw := range rows {
		obj := relmeta.Unwrap(raw)
		if relmeta.IsText(obj) {
			continue
		}
		ok, err := store.UpdateMetadataIf(ctx, id, raw, obj)
		if err != nil {
			return fixed, fmt.Errorf("relations.ReconcileTextMetadata: relation %d: %w", id, err)
		}
		if ok {
			fixed++
		}
	}
	return fixed, nil
}
