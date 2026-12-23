// service.go contains business logic for the Armory gallery. Resolves the
// campaign's item-category entity types and delegates listing to the repository.
package armory

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// ItemTypeFinder resolves item-category entity types for a campaign.
// Implemented by the entities.EntityService — injected to avoid circular imports.
type ItemTypeFinder interface {
	FindItemTypeIDs(ctx context.Context, campaignID string) ([]int, error)
	FindItemTypes(ctx context.Context, campaignID string) ([]ItemTypeInfo, error)
}

// EntityVisibilityFilter resolves which of a set of entity IDs a viewer
// (role + userID) may see, applying the entities plugin's own canonical
// visibility policy (default is_private, custom per-subject grants, tag
// grants). Wraps entities.EntityService.FilterViewableEntityIDs, the same
// method sessions and the relations widget use. Never write a second copy of
// that predicate here: is_private alone misses visibility='custom' items and
// would list them to Players and anonymous visitors.
type EntityVisibilityFilter interface {
	FilterViewableEntityIDs(ctx context.Context, campaignID string, entityIDs []string, role int, userID string) (map[string]bool, error)
}

// TagLister fetches tags for a set of entity IDs in batch.
// Implemented by tags.TagService — injected to decorate item cards with tags.
// includeDmOnly is true only at Owner visibility (the Owner or a DM-granted
// co-DM via VisibilityRole), the same rule the tags widget applies: Players
// and Scribes never see GM-only tags.
type TagLister interface {
	ListTagsForEntities(ctx context.Context, entityIDs []string, includeDmOnly bool) (map[string][]TagInfo, error)
}

// TagInfo holds tag display data returned by TagLister.
type TagInfo struct {
	ID    int
	Name  string
	Slug  string
	Color string
}

// ArmoryService handles business logic for the Armory gallery.
type ArmoryService interface {
	// ListItems returns item entities for the Armory gallery.
	ListItems(ctx context.Context, campaignID string, role int, userID string, opts ItemListOptions) ([]ItemCard, int, error)

	// CountItems returns the number of visible items for badge/nav display.
	CountItems(ctx context.Context, campaignID string, role int, userID string) (int, error)

	// GetItemTypes returns all item-category entity types for filter dropdowns.
	GetItemTypes(ctx context.Context, campaignID string) ([]ItemTypeInfo, error)

	// ListTagOptions returns the distinct tags on the items the viewer may
	// see, for the gallery's tag filter. GM-only tags are excluded below
	// Owner visibility, so the filter can never reveal a hidden tag's existence.
	ListTagOptions(ctx context.Context, campaignID string, role int, userID string) ([]ItemTagInfo, error)

	// SetTagLister injects the tag batch fetcher that decorates item cards.
	SetTagLister(tl TagLister)

	// SetFieldHider injects the rule for which field values a reader may see.
	// Without one, readers below the owner get none.
	SetFieldHider(h FieldHider)
}

// FieldHider takes out of cards every field value the reader could not see
// on the item's own page. Implemented in internal/app over the entities
// plugin, which owns that rule.
type FieldHider interface {
	HideFields(ctx context.Context, campaignID string, cards []ItemCard, userID string) error
}

// armoryService implements ArmoryService.
type armoryService struct {
	repo             ArmoryRepository
	typeFinder       ItemTypeFinder
	tagLister        TagLister
	entityVisibility EntityVisibilityFilter
	fieldHider       FieldHider
}

// NewArmoryService creates a new Armory service. entityVisibility is the
// canonical visibility gate (see EntityVisibilityFilter), required so a
// Player/anonymous viewer's list can never fall back to "everything
// visible" — see visibleItemIDs's fail-closed branch.
func NewArmoryService(repo ArmoryRepository, typeFinder ItemTypeFinder, entityVisibility EntityVisibilityFilter) ArmoryService {
	return &armoryService{repo: repo, typeFinder: typeFinder, entityVisibility: entityVisibility}
}

// SetTagLister injects the tag batch fetcher for card decoration.
func (s *armoryService) SetTagLister(tl TagLister) {
	s.tagLister = tl
}

// SetFieldHider injects the field rule.
func (s *armoryService) SetFieldHider(h FieldHider) {
	s.fieldHider = h
}

// hideFields leaves each card only the values its reader may see, and none at
// all when that can't be told.
func (s *armoryService) hideFields(ctx context.Context, campaignID string, cards []ItemCard, role int, userID string) {
	if role >= permissions.RoleOwner || len(cards) == 0 {
		return
	}
	if s.fieldHider != nil {
		err := s.fieldHider.HideFields(ctx, campaignID, cards, userID)
		if err == nil {
			return
		}
		slog.Error("armory: item cards lose their fields; the rule for hidden ones could not be read",
			slog.String("campaign_id", campaignID), slog.Any("error", err))
	}
	for i := range cards {
		cards[i].Fields = nil
	}
}

// ListItems resolves item types, narrows the campaign's matching items to
// what the viewer may see, and returns one page of cards. The total is the
// size of that SAME narrowed set (see visibleItemIDs), so a filtered list
// and its count can never disagree — an inflated count is itself a leak.
func (s *armoryService) ListItems(ctx context.Context, campaignID string, role int, userID string, opts ItemListOptions) ([]ItemCard, int, error) {
	typeIDs, err := s.typeFinder.FindItemTypeIDs(ctx, campaignID)
	if err != nil {
		return nil, 0, fmt.Errorf("resolving item types: %w", err)
	}

	// No item types configured — return empty rather than error.
	if len(typeIDs) == 0 {
		return nil, 0, nil
	}

	// Below Owner visibility a tag slug is honoured only if the viewer is
	// offered it, so a GM-only or nonexistent slug yields the same empty result
	// and cannot be used to probe for hidden tags.
	if opts.Tag != "" && role < permissions.RoleOwner {
		offered, err := s.ListTagOptions(ctx, campaignID, role, userID)
		if err != nil {
			return nil, 0, err
		}
		found := false
		for _, t := range offered {
			if t.Slug == opts.Tag {
				found = true
				break
			}
		}
		if !found {
			return nil, 0, nil
		}
	}

	visibleIDs, err := s.visibleItemIDs(ctx, campaignID, typeIDs, role, userID, opts)
	if err != nil {
		return nil, 0, err
	}
	total := len(visibleIDs)
	if total == 0 {
		return nil, 0, nil
	}

	pageIDs := paginateIDs(visibleIDs, opts.Offset(), opts.PerPage)
	cards, err := s.repo.GetItemCardsByIDs(ctx, campaignID, pageIDs)
	if err != nil {
		return nil, 0, err
	}

	s.hideFields(ctx, campaignID, cards, role, userID)

	// Decorate with tags if available.
	if s.tagLister != nil && len(cards) > 0 {
		ids := make([]string, len(cards))
		for i := range cards {
			ids[i] = cards[i].ID
		}
		tagMap, err := s.tagLister.ListTagsForEntities(ctx, ids, role >= permissions.RoleOwner)
		if err == nil {
			for i := range cards {
				if infos, ok := tagMap[cards[i].ID]; ok {
					for _, t := range infos {
						cards[i].Tags = append(cards[i].Tags, ItemTagInfo(t))
					}
				}
			}
		}
	}

	return cards, total, nil
}

// ListTagOptions collects tags from the viewer's visible items (not just the
// current page) so the filter offers every reachable tag. It reuses the
// visibility path and the card tag fetcher, which already applies the
// dm_only rule, instead of adding a second tag source to keep in sync.
func (s *armoryService) ListTagOptions(ctx context.Context, campaignID string, role int, userID string) ([]ItemTagInfo, error) {
	if s.tagLister == nil {
		return nil, nil
	}
	typeIDs, err := s.typeFinder.FindItemTypeIDs(ctx, campaignID)
	if err != nil {
		return nil, fmt.Errorf("resolving item types: %w", err)
	}
	if len(typeIDs) == 0 {
		return nil, nil
	}
	ids, err := s.visibleItemIDs(ctx, campaignID, typeIDs, role, userID, ItemListOptions{})
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	tagMap, err := s.tagLister.ListTagsForEntities(ctx, ids, role >= permissions.RoleOwner)
	if err != nil {
		return nil, fmt.Errorf("listing tags for filter: %w", err)
	}
	seen := make(map[string]bool)
	var out []ItemTagInfo
	for _, infos := range tagMap {
		for _, t := range infos {
			if t.Slug == "" || seen[t.Slug] {
				continue
			}
			seen[t.Slug] = true
			out = append(out, ItemTagInfo(t))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if a != b {
			return a < b
		}
		return out[i].Slug < out[j].Slug
	})
	return out, nil
}

// CountItems resolves item types and returns the visible count, computed
// from the exact same visibleItemIDs path ListItems uses — never a separate
// SQL COUNT that could drift from what the list actually shows.
func (s *armoryService) CountItems(ctx context.Context, campaignID string, role int, userID string) (int, error) {
	typeIDs, err := s.typeFinder.FindItemTypeIDs(ctx, campaignID)
	if err != nil {
		return 0, fmt.Errorf("resolving item types: %w", err)
	}
	if len(typeIDs) == 0 {
		return 0, nil
	}
	visibleIDs, err := s.visibleItemIDs(ctx, campaignID, typeIDs, role, userID, ItemListOptions{})
	if err != nil {
		return 0, err
	}
	return len(visibleIDs), nil
}

// visibleItemIDs returns the item entity IDs matching opts' type/search/tag/
// instance filters, narrowed to the viewer's visibility. Callers pass a
// co-DM in as a promoted RoleOwner via cc.VisibilityRole() upstream, so
// only a true OWNER is unrestricted here.
//
// Everyone below Owner, Scribes included, is narrowed through the SAME
// canonical visibility policy the entities plugin itself applies
// (EntityVisibilityFilter), so this gallery can't disagree with the
// entity page about what is hidden.
func (s *armoryService) visibleItemIDs(ctx context.Context, campaignID string, typeIDs []int, role int, userID string, opts ItemListOptions) ([]string, error) {
	allIDs, err := s.repo.ListItemIDs(ctx, campaignID, typeIDs, opts)
	if err != nil {
		return nil, err
	}
	// Bypass at OWNER, not Scribe: the canonical policy (entities/
	// repository.go's visibilityFilter) returns an empty predicate only
	// for role >= RoleOwner. For a Scribe it still evaluates, and a
	// visibility='custom' entity is NOT automatically visible without an
	// actual matching grant.
	if role >= permissions.RoleOwner || len(allIDs) == 0 {
		return allIDs, nil
	}

	if s.entityVisibility == nil {
		// Fail CLOSED: with no way to check visibility, a Player/anonymous
		// viewer must see nothing rather than everything.
		return nil, nil
	}
	viewable, err := s.entityVisibility.FilterViewableEntityIDs(ctx, campaignID, allIDs, role, userID)
	if err != nil {
		return nil, fmt.Errorf("filtering item visibility: %w", err)
	}
	filtered := make([]string, 0, len(allIDs))
	for _, id := range allIDs {
		if viewable[id] {
			filtered = append(filtered, id)
		}
	}
	return filtered, nil
}

// paginateIDs slices a sorted id list to the [offset, offset+perPage) window,
// clamped to the slice bounds. perPage <= 0 returns the whole remainder.
func paginateIDs(ids []string, offset, perPage int) []string {
	if offset < 0 {
		offset = 0
	}
	if offset >= len(ids) {
		return nil
	}
	end := len(ids)
	if perPage > 0 && offset+perPage < end {
		end = offset + perPage
	}
	return ids[offset:end]
}

// GetItemTypes returns item-category entity types for the type filter dropdown.
func (s *armoryService) GetItemTypes(ctx context.Context, campaignID string) ([]ItemTypeInfo, error) {
	return s.typeFinder.FindItemTypes(ctx, campaignID)
}
