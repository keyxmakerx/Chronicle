package relations

import "context"

// The pair of types that link a page to what it carries, as the inventory
// widget, the armory and the Foundry module write them.
const (
	HasItem       = "Has Item"
	InInventoryOf = "In Inventory Of"
)

// ItemKeeper says which pages keep the list of what they carry from a reader
// below the Director's team, because the page's layout does.
type ItemKeeper interface {
	KeptItemHolders(ctx context.Context, campaignID, userID string, holderIDs []string) (map[string]bool, error)
}

// ItemHolder is the page that carries the item a link is about, or "" when the
// link is not about one. Each link is stored from both ends.
func ItemHolder(r Relation) string {
	switch {
	case r.RelationType == HasItem:
		return r.SourceEntityID
	case r.RelationType == InInventoryOf || r.ReverseRelationType == HasItem:
		return r.TargetEntityID
	}
	return ""
}

// WithoutKeptItems drops the links that say what a page carries when its
// layout keeps that from the reader. Every list of links a player, a visitor
// or the AI's player view is given goes through it. gate is asked only when
// there is such a link, and one that can't answer hides them all.
func WithoutKeptItems(ctx context.Context, gate any, campaignID, userID string, rels []Relation) ([]Relation, error) {
	return withoutKept(ctx, gate, campaignID, userID, rels, ItemHolder)
}

func withoutKept[T any](ctx context.Context, gate any, campaignID, userID string, rels []T, holder func(T) string) ([]T, error) {
	var ids []string
	seen := map[string]bool{}
	for _, r := range rels {
		if id := holder(r); id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return rels, nil
	}
	kept := seen
	if k, ok := gate.(ItemKeeper); ok {
		var err error
		if kept, err = k.KeptItemHolders(ctx, campaignID, userID, ids); err != nil {
			return nil, err
		}
	}
	out := make([]T, 0, len(rels))
	for _, r := range rels {
		if !kept[holder(r)] {
			out = append(out, r)
		}
	}
	return out, nil
}

// graphItemHolder is ItemHolder for a row of the relations graph.
func graphItemHolder(r GraphRelation) string {
	return ItemHolder(Relation{SourceEntityID: r.SourceEntityID, TargetEntityID: r.TargetEntityID, RelationType: r.RelationType})
}
