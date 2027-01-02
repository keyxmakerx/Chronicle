package entities

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// --- Mock Repositories ---

// mockEntityTypeRepo implements EntityTypeRepository for testing.
type mockEntityTypeRepo struct {
	findByIDFn              func(ctx context.Context, id int) (*EntityType, error)
	findBySlugFn            func(ctx context.Context, campaignID, slug string) (*EntityType, error)
	listByCampaignFn        func(ctx context.Context, campaignID string) ([]EntityType, error)
	listAllFn               func(ctx context.Context) ([]EntityType, error)
	updateLayoutFn          func(ctx context.Context, id int, layoutJSON string) error
	updateDashboardFn       func(ctx context.Context, id int, description *string, pinnedIDs []string) error
	updateDashboardLayoutFn func(ctx context.Context, id int, layoutJSON *string) error
	updateFieldsSchemaFn    func(ctx context.Context, id int, fieldsJSON string) error
	seedDefaultsFn          func(ctx context.Context, campaignID string) error
	createFn                func(ctx context.Context, et *EntityType) error
	updateFn                func(ctx context.Context, et *EntityType) error
	deleteFn                func(ctx context.Context, id int) error
	slugExistsFn            func(ctx context.Context, campaignID, slug string) (bool, error)
	maxSortOrderFn          func(ctx context.Context, campaignID string) (int, error)
	listChildTypesFn        func(ctx context.Context, parentID int) ([]EntityType, error)
	resequenceChildTypesFn  func(ctx context.Context, campaignID string, orderedIDs []int) error
	updatePlacementFn       func(ctx context.Context, id, sortOrder int, isDefault, enabled bool) error

	listByPresetCategoryFn func(ctx context.Context, campaignID, category string) ([]EntityType, error)

	adoptPresetCategoryFn func(ctx context.Context, toID int, category string, retireID *int) error
	movePagesAndAdoptFn   func(ctx context.Context, campaignID string, fromID, toID int, category string) (int64, error)

	moveEntitiesAndDeleteTypeFn func(ctx context.Context, campaignID string, fromTypeID, toTypeID int) (int64, error)
}

func (m *mockEntityTypeRepo) Create(ctx context.Context, et *EntityType) error {
	if m.createFn != nil {
		return m.createFn(ctx, et)
	}
	return nil
}

func (m *mockEntityTypeRepo) FindByID(ctx context.Context, id int) (*EntityType, error) {
	if m.findByIDFn != nil {
		return m.findByIDFn(ctx, id)
	}
	return nil, apperror.NewNotFound("entity type not found")
}

// plainTypes finds every category, each with a layout that hides nothing.
func plainTypes() *mockEntityTypeRepo {
	return &mockEntityTypeRepo{findByIDFn: func(_ context.Context, id int) (*EntityType, error) {
		return &EntityType{ID: id}, nil
	}}
}

func (m *mockEntityTypeRepo) FindBySlug(ctx context.Context, campaignID, slug string) (*EntityType, error) {
	if m.findBySlugFn != nil {
		return m.findBySlugFn(ctx, campaignID, slug)
	}
	return nil, apperror.NewNotFound("entity type not found")
}

func (m *mockEntityTypeRepo) ListByCampaign(ctx context.Context, campaignID string) ([]EntityType, error) {
	if m.listByCampaignFn != nil {
		return m.listByCampaignFn(ctx, campaignID)
	}
	return nil, nil
}

func (m *mockEntityTypeRepo) ListChildTypes(ctx context.Context, parentID int) ([]EntityType, error) {
	if m.listChildTypesFn != nil {
		return m.listChildTypesFn(ctx, parentID)
	}
	return nil, nil
}

func (m *mockEntityTypeRepo) ResequenceChildTypes(ctx context.Context, campaignID string, orderedIDs []int) error {
	if m.resequenceChildTypesFn != nil {
		return m.resequenceChildTypesFn(ctx, campaignID, orderedIDs)
	}
	return nil
}

func (m *mockEntityTypeRepo) UpdatePlacement(ctx context.Context, id, sortOrder int, isDefault, enabled bool) error {
	if m.updatePlacementFn != nil {
		return m.updatePlacementFn(ctx, id, sortOrder, isDefault, enabled)
	}
	return nil
}

func (m *mockEntityTypeRepo) ListAll(ctx context.Context) ([]EntityType, error) {
	if m.listAllFn != nil {
		return m.listAllFn(ctx)
	}
	return nil, nil
}

func (m *mockEntityTypeRepo) ListByPresetCategory(ctx context.Context, campaignID, category string) ([]EntityType, error) {
	if m.listByPresetCategoryFn != nil {
		return m.listByPresetCategoryFn(ctx, campaignID, category)
	}
	return nil, nil
}

func (m *mockEntityTypeRepo) UpdateLayout(ctx context.Context, id int, layoutJSON string) error {
	if m.updateLayoutFn != nil {
		return m.updateLayoutFn(ctx, id, layoutJSON)
	}
	return nil
}

func (m *mockEntityTypeRepo) UpdateFieldsSchema(ctx context.Context, id int, fieldsJSON string) error {
	if m.updateFieldsSchemaFn != nil {
		return m.updateFieldsSchemaFn(ctx, id, fieldsJSON)
	}
	return nil
}

func (m *mockEntityTypeRepo) UpdateColor(ctx context.Context, id int, color string) error {
	return nil
}

func (m *mockEntityTypeRepo) AdoptPresetCategory(ctx context.Context, toID int, category string, retireID *int) error {
	if m.adoptPresetCategoryFn != nil {
		return m.adoptPresetCategoryFn(ctx, toID, category, retireID)
	}
	return nil
}

func (m *mockEntityTypeRepo) MovePagesAndAdoptPresetCategory(ctx context.Context, campaignID string, fromID, toID int, category string) (int64, error) {
	if m.movePagesAndAdoptFn != nil {
		return m.movePagesAndAdoptFn(ctx, campaignID, fromID, toID, category)
	}
	return 0, nil
}

func (m *mockEntityTypeRepo) UpdateDashboard(ctx context.Context, id int, description *string, pinnedIDs []string) error {
	if m.updateDashboardFn != nil {
		return m.updateDashboardFn(ctx, id, description, pinnedIDs)
	}
	return nil
}

func (m *mockEntityTypeRepo) UpdateDashboardLayout(ctx context.Context, id int, layoutJSON *string) error {
	if m.updateDashboardLayoutFn != nil {
		return m.updateDashboardLayoutFn(ctx, id, layoutJSON)
	}
	return nil
}

func (m *mockEntityTypeRepo) SeedDefaults(ctx context.Context, campaignID string) error {
	if m.seedDefaultsFn != nil {
		return m.seedDefaultsFn(ctx, campaignID)
	}
	return nil
}

func (m *mockEntityTypeRepo) SeedFromTypes(ctx context.Context, campaignID string, types []EntityType) error {
	return nil
}

func (m *mockEntityTypeRepo) Update(ctx context.Context, et *EntityType) error {
	if m.updateFn != nil {
		return m.updateFn(ctx, et)
	}
	return nil
}

func (m *mockEntityTypeRepo) Delete(ctx context.Context, id int) error {
	if m.deleteFn != nil {
		return m.deleteFn(ctx, id)
	}
	return nil
}

func (m *mockEntityTypeRepo) MoveEntitiesAndDeleteType(ctx context.Context, campaignID string, fromTypeID, toTypeID int) (int64, error) {
	if m.moveEntitiesAndDeleteTypeFn != nil {
		return m.moveEntitiesAndDeleteTypeFn(ctx, campaignID, fromTypeID, toTypeID)
	}
	return 0, nil
}

func (m *mockEntityTypeRepo) SlugExists(ctx context.Context, campaignID, slug string) (bool, error) {
	if m.slugExistsFn != nil {
		return m.slugExistsFn(ctx, campaignID, slug)
	}
	return false, nil
}

func (m *mockEntityTypeRepo) MaxSortOrder(ctx context.Context, campaignID string) (int, error) {
	if m.maxSortOrderFn != nil {
		return m.maxSortOrderFn(ctx, campaignID)
	}
	return 0, nil
}

// mockEntityRepo implements EntityRepository for testing.
type mockEntityRepo struct {
	findMentionSourcesFn func(ctx context.Context, campaignID string, role int, userID string) ([]MentionSource, error)
	findMentionPagesFn   func(ctx context.Context, campaignID string, ids []string, role int, userID string) (map[string]MentionPage, error)

	createFn           func(ctx context.Context, entity *Entity) error
	findShopGoodFn     func(ctx context.Context, campaignID, name string) (*Entity, error)
	setShopGoodFn      func(ctx context.Context, campaignID, entityID string, shopGood bool) error
	findByIDFn         func(ctx context.Context, id string) (*Entity, error)
	findBySlugFn       func(ctx context.Context, campaignID, slug string) (*Entity, error)
	updateFn           func(ctx context.Context, entity *Entity) error
	updateEntryFn      func(ctx context.Context, id, entryJSON, entryHTML string) error
	updateImageFn      func(ctx context.Context, id, imagePath string) error
	updateCoverImageFn func(ctx context.Context, id, coverImagePath string) error
	updateFieldsFn     func(ctx context.Context, id string, fieldsData map[string]any, searchText string) error
	deleteFn           func(ctx context.Context, id string) error
	slugExistsFn       func(ctx context.Context, campaignID, slug string) (bool, error)
	listSuffixedFn     func(ctx context.Context, campaignID, base string) ([]Entity, error)
	listByCampaignFn   func(ctx context.Context, campaignID string, typeIDs []int, role int, userID string, opts ListOptions) ([]Entity, int, error)
	searchFn           func(ctx context.Context, campaignID, query string, typeIDs []int, role int, userID string, opts ListOptions) ([]Entity, int, error)
	countByTypeFn      func(ctx context.Context, campaignID string, role int, userID string) (map[int]int, error)
	listRecentFn       func(ctx context.Context, campaignID string, role int, userID string, limit int) ([]Entity, error)
	findChildrenFn     func(ctx context.Context, parentID string, role int, userID string) ([]Entity, error)
	findAncestorsFn    func(ctx context.Context, entityID string, role int, userID string) ([]Entity, error)
	updateParentFn     func(ctx context.Context, entityID string, parentID *string) error
	findBacklinksFn    func(ctx context.Context, campaignID, entityID string, role int, userID string) ([]Entity, error)
	pagesLinkingHrefFn func(ctx context.Context, campaignID string, hrefs []string, role int, userID string, limit int) ([]Entity, error)
	pagesLinkingNoteFn func(ctx context.Context, campaignID, noteID string, role int, userID string) ([]Entity, error)
	setAliasesFn       func(ctx context.Context, entityID string, aliases []string) error
	updatePrivateFn    func(ctx context.Context, entityID string, isPrivate bool) error
	listByOwnerFn      func(ctx context.Context, campaignID, ownerUserID string) ([]Entity, error)
	listClaimedFn      func(ctx context.Context, campaignID string, role int, userID string) ([]Entity, error)
	updateOwnerFn      func(ctx context.Context, entityID string, ownerUserID *string) error
	claimOwnerFn       func(ctx context.Context, entityID, userID string) (bool, error)
	setPlayableFn      func(ctx context.Context, entityID string, playable bool) error
	listOnRosterFn     func(ctx context.Context, campaignID string, typeIDs []int, role int, userID string) ([]Entity, error)
	searchRosterFn     func(ctx context.Context, campaignID string, typeIDs []int, f RosterSearch, role int, userID string) ([]Entity, error)
	updateMapIDFn      func(ctx context.Context, entityID string, mapID *string) error
	listSiblingIDsFn   func(ctx context.Context, campaignID string, entityTypeID int, parentID, parentNodeID *string) ([]string, error)
	resequenceFn       func(ctx context.Context, campaignID string, orderedIDs []string) error
	filterViewableFn   func(entityIDs []string) (map[string]bool, error)
}

func (m *mockEntityRepo) Create(ctx context.Context, entity *Entity) error {
	if m.createFn != nil {
		return m.createFn(ctx, entity)
	}
	return nil
}

func (m *mockEntityRepo) FindByID(ctx context.Context, id string) (*Entity, error) {
	if m.findByIDFn != nil {
		return m.findByIDFn(ctx, id)
	}
	return nil, apperror.NewNotFound("entity not found")
}

func (m *mockEntityRepo) FilterViewableEntityIDs(_ context.Context, _ string, entityIDs []string, _ int, _ string) (map[string]bool, error) {
	if m.filterViewableFn != nil {
		return m.filterViewableFn(entityIDs)
	}
	// Default: every id is viewable (tests that care override filterViewableFn).
	out := make(map[string]bool, len(entityIDs))
	for _, id := range entityIDs {
		out[id] = true
	}
	return out, nil
}

func (m *mockEntityRepo) FindBySlug(ctx context.Context, campaignID, slug string) (*Entity, error) {
	if m.findBySlugFn != nil {
		return m.findBySlugFn(ctx, campaignID, slug)
	}
	return nil, apperror.NewNotFound("entity not found")
}

func (m *mockEntityRepo) Update(ctx context.Context, entity *Entity) error {
	if m.updateFn != nil {
		return m.updateFn(ctx, entity)
	}
	return nil
}

func (m *mockEntityRepo) UpdateEntry(ctx context.Context, id, entryJSON, entryHTML, searchText string) error {
	if m.updateEntryFn != nil {
		return m.updateEntryFn(ctx, id, entryJSON, entryHTML)
	}
	return nil
}

func (m *mockEntityRepo) UpdatePlayerNotes(ctx context.Context, id, notesJSON, notesHTML string) error {
	return nil
}

func (m *mockEntityRepo) UpdateFields(ctx context.Context, id string, fieldsData map[string]any, searchText string) error {
	if m.updateFieldsFn != nil {
		return m.updateFieldsFn(ctx, id, fieldsData, searchText)
	}
	return nil
}

func (m *mockEntityRepo) MergeFieldsData(ctx context.Context, id string, merge FieldsMergeFunc) (map[string]any, map[string]any, error) {
	e, err := m.FindByID(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	next, searchText, err := merge(e.FieldsData)
	if err != nil {
		return nil, nil, err
	}
	if m.updateFieldsFn != nil {
		if err := m.updateFieldsFn(ctx, id, next, searchText); err != nil {
			return nil, nil, err
		}
	}
	return e.FieldsData, next, nil
}

func (m *mockEntityRepo) UpdateFieldOverrides(ctx context.Context, id string, overrides *FieldOverrides) error {
	return nil
}

func (m *mockEntityRepo) UpdateImage(ctx context.Context, id, imagePath string) error {
	if m.updateImageFn != nil {
		return m.updateImageFn(ctx, id, imagePath)
	}
	return nil
}

func (m *mockEntityRepo) Delete(ctx context.Context, id string) error {
	if m.deleteFn != nil {
		return m.deleteFn(ctx, id)
	}
	return nil
}

func (m *mockEntityRepo) ListSuffixedSlugs(ctx context.Context, campaignID, base string) ([]Entity, error) {
	if m.listSuffixedFn != nil {
		return m.listSuffixedFn(ctx, campaignID, base)
	}
	return nil, nil
}

func (m *mockEntityRepo) SlugExists(ctx context.Context, campaignID, slug string) (bool, error) {
	if m.slugExistsFn != nil {
		return m.slugExistsFn(ctx, campaignID, slug)
	}
	return false, nil
}

func (m *mockEntityRepo) ListByCampaign(ctx context.Context, campaignID string, typeIDs []int, role int, userID string, opts ListOptions) ([]Entity, int, error) {
	if m.listByCampaignFn != nil {
		return m.listByCampaignFn(ctx, campaignID, typeIDs, role, userID, opts)
	}
	return nil, 0, nil
}

func (m *mockEntityRepo) Search(ctx context.Context, campaignID, query string, typeIDs []int, role int, userID string, opts ListOptions) ([]Entity, int, error) {
	if m.searchFn != nil {
		return m.searchFn(ctx, campaignID, query, typeIDs, role, userID, opts)
	}
	return nil, 0, nil
}

func (m *mockEntityRepo) CountByType(ctx context.Context, campaignID string, role int, userID string) (map[int]int, error) {
	if m.countByTypeFn != nil {
		return m.countByTypeFn(ctx, campaignID, role, userID)
	}
	return nil, nil
}

func (m *mockEntityRepo) ListRecent(ctx context.Context, campaignID string, role int, userID string, limit int) ([]Entity, error) {
	if m.listRecentFn != nil {
		return m.listRecentFn(ctx, campaignID, role, userID, limit)
	}
	return nil, nil
}

func (m *mockEntityRepo) FindChildren(ctx context.Context, parentID string, role int, userID string) ([]Entity, error) {
	if m.findChildrenFn != nil {
		return m.findChildrenFn(ctx, parentID, role, userID)
	}
	return nil, nil
}

func (m *mockEntityRepo) FindAncestors(ctx context.Context, entityID string, role int, userID string) ([]Entity, error) {
	if m.findAncestorsFn != nil {
		return m.findAncestorsFn(ctx, entityID, role, userID)
	}
	return nil, nil
}

func (m *mockEntityRepo) UpdateParent(ctx context.Context, entityID, campaignID string, parentID *string) error {
	if m.updateParentFn != nil {
		return m.updateParentFn(ctx, entityID, parentID)
	}
	return nil
}

func (m *mockEntityRepo) UpdateParentNode(ctx context.Context, entityID, campaignID string, parentNodeID *string) error {
	return nil
}

func (m *mockEntityRepo) ListSiblingIDsOrdered(ctx context.Context, campaignID string, entityTypeID int, parentID, parentNodeID *string) ([]string, error) {
	if m.listSiblingIDsFn != nil {
		return m.listSiblingIDsFn(ctx, campaignID, entityTypeID, parentID, parentNodeID)
	}
	return nil, nil
}

func (m *mockEntityRepo) ResequenceSiblings(ctx context.Context, campaignID string, orderedIDs []string) error {
	if m.resequenceFn != nil {
		return m.resequenceFn(ctx, campaignID, orderedIDs)
	}
	return nil
}

func (m *mockEntityRepo) FindPagesLinkingNote(ctx context.Context, campaignID, noteID string, role int, userID string) ([]Entity, error) {
	if m.pagesLinkingNoteFn != nil {
		return m.pagesLinkingNoteFn(ctx, campaignID, noteID, role, userID)
	}
	return nil, nil
}

func (m *mockEntityRepo) FindPagesLinkingHref(ctx context.Context, campaignID string, hrefs []string, role int, userID string, limit int) ([]Entity, error) {
	if m.pagesLinkingHrefFn != nil {
		return m.pagesLinkingHrefFn(ctx, campaignID, hrefs, role, userID, limit)
	}
	return nil, nil
}

func (m *mockEntityRepo) FindBacklinks(ctx context.Context, campaignID, entityID string, role int, userID string) ([]Entity, error) {
	if m.findBacklinksFn != nil {
		return m.findBacklinksFn(ctx, campaignID, entityID, role, userID)
	}
	return nil, nil
}

func (m *mockEntityRepo) UpdatePopupConfig(ctx context.Context, entityID string, config *PopupConfig) error {
	return nil
}

func (m *mockEntityRepo) CopyEntityTags(ctx context.Context, sourceEntityID, targetEntityID string) error {
	return nil
}

func (m *mockEntityRepo) ListNames(_ context.Context, _ string, _ int, _ string) ([]EntityNameEntry, error) {
	return nil, nil
}

func (m *mockEntityRepo) ListAliases(_ context.Context, _ string) ([]EntityAlias, error) {
	return nil, nil
}

func (m *mockEntityRepo) SetAliases(ctx context.Context, entityID string, aliases []string) error {
	if m.setAliasesFn != nil {
		return m.setAliasesFn(ctx, entityID, aliases)
	}
	return nil
}

func (m *mockEntityRepo) FindMentionSources(ctx context.Context, campaignID string, role int, userID string) ([]MentionSource, error) {
	if m.findMentionSourcesFn != nil {
		return m.findMentionSourcesFn(ctx, campaignID, role, userID)
	}
	return nil, nil
}

func (m *mockEntityRepo) FindMentionPages(ctx context.Context, campaignID string, ids []string, role int, userID string) (map[string]MentionPage, error) {
	if m.findMentionPagesFn != nil {
		return m.findMentionPagesFn(ctx, campaignID, ids, role, userID)
	}
	return map[string]MentionPage{}, nil
}

func (m *mockEntityRepo) UpdateCoverImage(ctx context.Context, id, coverImagePath string) error {
	if m.updateCoverImageFn != nil {
		return m.updateCoverImageFn(ctx, id, coverImagePath)
	}
	return nil
}

func (m *mockEntityRepo) FindShopGoodByName(ctx context.Context, campaignID, name string) (*Entity, error) {
	if m.findShopGoodFn != nil {
		return m.findShopGoodFn(ctx, campaignID, name)
	}
	return nil, nil
}

func (m *mockEntityRepo) SetShopGood(ctx context.Context, campaignID, entityID string, shopGood bool) error {
	if m.setShopGoodFn != nil {
		return m.setShopGoodFn(ctx, campaignID, entityID, shopGood)
	}
	return nil
}

func (m *mockEntityRepo) UpdatePrivate(ctx context.Context, entityID string, isPrivate bool) error {
	if m.updatePrivateFn != nil {
		return m.updatePrivateFn(ctx, entityID, isPrivate)
	}
	return nil
}

func (m *mockEntityRepo) UpdateEntityType(_ context.Context, _ string, _ int) error {
	return nil
}

func (m *mockEntityRepo) ListByOwner(ctx context.Context, campaignID, ownerUserID string) ([]Entity, error) {
	if m.listByOwnerFn != nil {
		return m.listByOwnerFn(ctx, campaignID, ownerUserID)
	}
	return nil, nil
}

func (m *mockEntityRepo) ListClaimed(ctx context.Context, campaignID string, role int, userID string) ([]Entity, error) {
	if m.listClaimedFn != nil {
		return m.listClaimedFn(ctx, campaignID, role, userID)
	}
	return nil, nil
}

func (m *mockEntityRepo) UpdateOwner(ctx context.Context, entityID string, ownerUserID *string) error {
	if m.updateOwnerFn != nil {
		return m.updateOwnerFn(ctx, entityID, ownerUserID)
	}
	return nil
}

func (m *mockEntityRepo) ClaimOwner(ctx context.Context, entityID, userID string) (bool, error) {
	if m.claimOwnerFn != nil {
		return m.claimOwnerFn(ctx, entityID, userID)
	}
	return true, nil
}

func (m *mockEntityRepo) SetPlayable(ctx context.Context, entityID string, playable bool) error {
	if m.setPlayableFn != nil {
		return m.setPlayableFn(ctx, entityID, playable)
	}
	return nil
}

func (m *mockEntityRepo) ListOnRoster(ctx context.Context, campaignID string, typeIDs []int, role int, userID string) ([]Entity, error) {
	if m.listOnRosterFn != nil {
		return m.listOnRosterFn(ctx, campaignID, typeIDs, role, userID)
	}
	return nil, nil
}

func (m *mockEntityRepo) SearchRoster(ctx context.Context, campaignID string, typeIDs []int, f RosterSearch, role int, userID string) ([]Entity, error) {
	if m.searchRosterFn != nil {
		return m.searchRosterFn(ctx, campaignID, typeIDs, f, role, userID)
	}
	return nil, nil
}

func (m *mockEntityRepo) UpdateMapID(ctx context.Context, entityID string, mapID *string) error {
	if m.updateMapIDFn != nil {
		return m.updateMapIDFn(ctx, entityID, mapID)
	}
	return nil
}

// --- Test Helpers ---

// mockPermissionRepo implements EntityPermissionRepository for testing.
type mockPermissionRepo struct {
	listByEntityFn     func(ctx context.Context, entityID string) ([]EntityPermission, error)
	setPermissionsFn   func(ctx context.Context, entityID string, grants []PermissionGrant) error
	deleteByEntityFn   func(ctx context.Context, entityID string) error
	getEffectivePermFn func(ctx context.Context, entityID string, role int, userID string) (*EffectivePermission, error)
	updateVisibilityFn func(ctx context.Context, entityID string, visibility VisibilityMode) error
	hideSharedFn       func(ctx context.Context, entityID string) error
	showSharedFn       func(ctx context.Context, entityID string) (bool, error)
}

func (m *mockPermissionRepo) DropUserGrants(context.Context, string, []string) error { return nil }

func (m *mockPermissionRepo) HideShared(ctx context.Context, entityID string) error {
	if m.hideSharedFn != nil {
		return m.hideSharedFn(ctx, entityID)
	}
	return nil
}

func (m *mockPermissionRepo) ShowShared(ctx context.Context, entityID string) (bool, error) {
	if m.showSharedFn != nil {
		return m.showSharedFn(ctx, entityID)
	}
	return false, nil
}

func (m *mockPermissionRepo) ListByEntity(ctx context.Context, entityID string) ([]EntityPermission, error) {
	if m.listByEntityFn != nil {
		return m.listByEntityFn(ctx, entityID)
	}
	return nil, nil
}

func (m *mockPermissionRepo) SetPermissions(ctx context.Context, entityID string, grants []PermissionGrant) error {
	if m.setPermissionsFn != nil {
		return m.setPermissionsFn(ctx, entityID, grants)
	}
	return nil
}

func (m *mockPermissionRepo) DeleteByEntity(ctx context.Context, entityID string) error {
	if m.deleteByEntityFn != nil {
		return m.deleteByEntityFn(ctx, entityID)
	}
	return nil
}

func (m *mockPermissionRepo) GetEffectivePermission(ctx context.Context, entityID string, role int, userID string) (*EffectivePermission, error) {
	if m.getEffectivePermFn != nil {
		return m.getEffectivePermFn(ctx, entityID, role, userID)
	}
	return &EffectivePermission{CanView: true, CanEdit: true}, nil
}

func (m *mockPermissionRepo) UpdateVisibility(ctx context.Context, entityID string, visibility VisibilityMode) error {
	if m.updateVisibilityFn != nil {
		return m.updateVisibilityFn(ctx, entityID, visibility)
	}
	return nil
}

func newTestService(entityRepo *mockEntityRepo, typeRepo *mockEntityTypeRepo) EntityService {
	return NewEntityService(entityRepo, typeRepo, &mockPermissionRepo{})
}

// assertAppError checks that an error is an AppError with the expected code.
func assertAppError(t *testing.T, err error, expectedCode int) {
	t.Helper()
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	var appErr *apperror.AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("expected AppError, got %T: %v", err, err)
	}
	if appErr.Code != expectedCode {
		t.Errorf("expected status code %d, got %d (message: %s)", expectedCode, appErr.Code, appErr.Message)
	}
}

// --- Create Tests ---

func TestCreate_Success(t *testing.T) {
	typeRepo := &mockEntityTypeRepo{
		findByIDFn: func(_ context.Context, id int) (*EntityType, error) {
			return &EntityType{ID: 1, CampaignID: "camp-1", Slug: "character"}, nil
		},
	}
	entityRepo := &mockEntityRepo{
		slugExistsFn: func(_ context.Context, _, _ string) (bool, error) {
			return false, nil
		},
	}

	svc := newTestService(entityRepo, typeRepo)
	entity, err := svc.Create(context.Background(), "camp-1", "user-1", CreateEntityInput{
		Name:         "Gandalf",
		EntityTypeID: 1,
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if entity == nil {
		t.Fatal("expected entity, got nil")
	}
	if entity.Name != "Gandalf" {
		t.Errorf("expected name 'Gandalf', got %q", entity.Name)
	}
	if entity.Slug != "gandalf" {
		t.Errorf("expected slug 'gandalf', got %q", entity.Slug)
	}
	if entity.CampaignID != "camp-1" {
		t.Errorf("expected campaign_id 'camp-1', got %q", entity.CampaignID)
	}
	if entity.CreatedBy != "user-1" {
		t.Errorf("expected created_by 'user-1', got %q", entity.CreatedBy)
	}
	if entity.ID == "" {
		t.Error("expected a generated UUID, got empty string")
	}
}

// TestCreate_OwnerUserID guards that when the API passes through an
// owner_user_id, the service forwards it onto the persisted Entity row so
// the player landing query ("characters owned by current user") finds the
// new entity.
//
// Cross-campaign membership validation deliberately lives at the call site
// (sync API handler) rather than the service — the test for that lives
// where the validation lives.
func TestCreate_OwnerUserID(t *testing.T) {
	typeRepo := &mockEntityTypeRepo{
		findByIDFn: func(_ context.Context, id int) (*EntityType, error) {
			return &EntityType{ID: 1, CampaignID: "camp-1", Slug: "character"}, nil
		},
	}
	var captured *Entity
	entityRepo := &mockEntityRepo{
		slugExistsFn: func(_ context.Context, _, _ string) (bool, error) { return false, nil },
		createFn: func(_ context.Context, e *Entity) error {
			captured = e
			return nil
		},
	}
	svc := newTestService(entityRepo, typeRepo)

	for _, tc := range []struct {
		name        string
		input       *string
		wantOwner   *string
		description string
	}{
		{
			name:        "claimed at create",
			input:       strPtr("user-claim"),
			wantOwner:   strPtr("user-claim"),
			description: "owner_user_id flows through to the persisted row",
		},
		{
			name:        "nil leaves unclaimed",
			input:       nil,
			wantOwner:   nil,
			description: "omitted owner_user_id results in nil OwnerUserID",
		},
		{
			name:        "empty string normalised to unclaimed",
			input:       strPtr(""),
			wantOwner:   nil,
			description: "empty-string owner_user_id is treated as unclaimed (defensive)",
		},
		{
			name:        "whitespace normalised to unclaimed",
			input:       strPtr("   "),
			wantOwner:   nil,
			description: "whitespace-only owner_user_id is treated as unclaimed (defensive)",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			captured = nil
			_, err := svc.Create(context.Background(), "camp-1", "user-1", CreateEntityInput{
				Name:         "Gandalf",
				EntityTypeID: 1,
				OwnerUserID:  tc.input,
			})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if captured == nil {
				t.Fatal("expected CreatePackage to be called; nothing captured")
			}
			switch {
			case tc.wantOwner == nil && captured.OwnerUserID != nil:
				t.Errorf("%s: expected nil OwnerUserID, got %q", tc.description, *captured.OwnerUserID)
			case tc.wantOwner != nil && captured.OwnerUserID == nil:
				t.Errorf("%s: expected OwnerUserID %q, got nil", tc.description, *tc.wantOwner)
			case tc.wantOwner != nil && *captured.OwnerUserID != *tc.wantOwner:
				t.Errorf("%s: expected OwnerUserID %q, got %q", tc.description, *tc.wantOwner, *captured.OwnerUserID)
			}
		})
	}
}

// TestCreate_Playable guards that a page made playable at create (the hero
// creator's heroes) is stored that way, so it keeps the hero sheet before
// anyone claims it.
func TestCreate_Playable(t *testing.T) {
	typeRepo := &mockEntityTypeRepo{
		findByIDFn: func(_ context.Context, id int) (*EntityType, error) {
			return &EntityType{ID: 1, CampaignID: "camp-1", Slug: "character"}, nil
		},
	}
	for _, want := range []bool{true, false} {
		var captured *Entity
		entityRepo := &mockEntityRepo{
			slugExistsFn: func(_ context.Context, _, _ string) (bool, error) { return false, nil },
			createFn:     func(_ context.Context, e *Entity) error { captured = e; return nil },
		}
		svc := newTestService(entityRepo, typeRepo)
		if _, err := svc.Create(context.Background(), "camp-1", "user-1", CreateEntityInput{
			Name: "Vex", EntityTypeID: 1, Playable: want,
		}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if captured == nil || captured.Playable != want {
			t.Errorf("Playable = %v, want %v", captured != nil && captured.Playable, want)
		}
	}
}

func TestCreate_EmptyName(t *testing.T) {
	svc := newTestService(&mockEntityRepo{}, &mockEntityTypeRepo{})
	_, err := svc.Create(context.Background(), "camp-1", "user-1", CreateEntityInput{
		Name:         "",
		EntityTypeID: 1,
	})
	assertAppError(t, err, 400)
}

func TestCreate_WhitespaceOnlyName(t *testing.T) {
	svc := newTestService(&mockEntityRepo{}, &mockEntityTypeRepo{})
	_, err := svc.Create(context.Background(), "camp-1", "user-1", CreateEntityInput{
		Name:         "   ",
		EntityTypeID: 1,
	})
	assertAppError(t, err, 400)
}

func TestCreate_NameTooLong(t *testing.T) {
	svc := newTestService(&mockEntityRepo{}, &mockEntityTypeRepo{})
	longName := make([]byte, 201)
	for i := range longName {
		longName[i] = 'a'
	}
	_, err := svc.Create(context.Background(), "camp-1", "user-1", CreateEntityInput{
		Name:         string(longName),
		EntityTypeID: 1,
	})
	assertAppError(t, err, 400)
}

func TestCreate_InvalidEntityType(t *testing.T) {
	typeRepo := &mockEntityTypeRepo{
		findByIDFn: func(_ context.Context, _ int) (*EntityType, error) {
			return nil, apperror.NewNotFound("not found")
		},
	}
	svc := newTestService(&mockEntityRepo{}, typeRepo)
	_, err := svc.Create(context.Background(), "camp-1", "user-1", CreateEntityInput{
		Name:         "Test",
		EntityTypeID: 999,
	})
	assertAppError(t, err, 400)
}

func TestCreate_EntityTypeWrongCampaign(t *testing.T) {
	typeRepo := &mockEntityTypeRepo{
		findByIDFn: func(_ context.Context, _ int) (*EntityType, error) {
			return &EntityType{ID: 1, CampaignID: "camp-OTHER"}, nil
		},
	}
	svc := newTestService(&mockEntityRepo{}, typeRepo)
	_, err := svc.Create(context.Background(), "camp-1", "user-1", CreateEntityInput{
		Name:         "Test",
		EntityTypeID: 1,
	})
	assertAppError(t, err, 400)
}

func TestCreate_SlugDedup(t *testing.T) {
	calls := 0
	typeRepo := &mockEntityTypeRepo{
		findByIDFn: func(_ context.Context, _ int) (*EntityType, error) {
			return &EntityType{ID: 1, CampaignID: "camp-1", Slug: "character"}, nil
		},
	}
	entityRepo := &mockEntityRepo{
		slugExistsFn: func(_ context.Context, _, slug string) (bool, error) {
			calls++
			// First two slugs already taken, third available.
			if slug == "gandalf" || slug == "gandalf-2" {
				return true, nil
			}
			return false, nil
		},
	}

	svc := newTestService(entityRepo, typeRepo)
	entity, err := svc.Create(context.Background(), "camp-1", "user-1", CreateEntityInput{
		Name:         "Gandalf",
		EntityTypeID: 1,
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if entity.Slug != "gandalf-3" {
		t.Errorf("expected slug 'gandalf-3', got %q", entity.Slug)
	}
	if calls != 3 {
		t.Errorf("expected 3 slug checks, got %d", calls)
	}
}

func TestCreate_TrimsName(t *testing.T) {
	typeRepo := &mockEntityTypeRepo{
		findByIDFn: func(_ context.Context, _ int) (*EntityType, error) {
			return &EntityType{ID: 1, CampaignID: "camp-1"}, nil
		},
	}
	entityRepo := &mockEntityRepo{}

	svc := newTestService(entityRepo, typeRepo)
	entity, err := svc.Create(context.Background(), "camp-1", "user-1", CreateEntityInput{
		Name:         "  Gandalf the Grey  ",
		EntityTypeID: 1,
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if entity.Name != "Gandalf the Grey" {
		t.Errorf("expected trimmed name 'Gandalf the Grey', got %q", entity.Name)
	}
}

func TestCreate_SetsFieldsDataToEmptyMap(t *testing.T) {
	typeRepo := &mockEntityTypeRepo{
		findByIDFn: func(_ context.Context, _ int) (*EntityType, error) {
			return &EntityType{ID: 1, CampaignID: "camp-1"}, nil
		},
	}
	entityRepo := &mockEntityRepo{}

	svc := newTestService(entityRepo, typeRepo)
	entity, err := svc.Create(context.Background(), "camp-1", "user-1", CreateEntityInput{
		Name:         "Test",
		EntityTypeID: 1,
		FieldsData:   nil,
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if entity.FieldsData == nil {
		t.Error("expected non-nil FieldsData map")
	}
}

// --- Update Tests ---

func TestUpdate_Success(t *testing.T) {
	entityRepo := &mockEntityRepo{
		findByIDFn: func(_ context.Context, _ string) (*Entity, error) {
			return &Entity{
				ID:         "ent-1",
				CampaignID: "camp-1",
				Name:       "Gandalf",
				Slug:       "gandalf",
			}, nil
		},
	}

	svc := newTestService(entityRepo, &mockEntityTypeRepo{})
	entity, err := svc.Update(context.Background(), "ent-1", UpdateEntityInput{
		Name: patch.Of("Gandalf the White"),
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if entity.Name != "Gandalf the White" {
		t.Errorf("expected name 'Gandalf the White', got %q", entity.Name)
	}
}

func TestUpdate_EmptyName(t *testing.T) {
	entityRepo := &mockEntityRepo{
		findByIDFn: func(_ context.Context, _ string) (*Entity, error) {
			return &Entity{ID: "ent-1", CampaignID: "camp-1", Name: "Test"}, nil
		},
	}

	svc := newTestService(entityRepo, &mockEntityTypeRepo{})
	_, err := svc.Update(context.Background(), "ent-1", UpdateEntityInput{Name: patch.Of("")})
	assertAppError(t, err, 400)
}

func TestUpdate_RegeneratesSlugOnNameChange(t *testing.T) {
	entityRepo := &mockEntityRepo{
		findByIDFn: func(_ context.Context, _ string) (*Entity, error) {
			return &Entity{
				ID:         "ent-1",
				CampaignID: "camp-1",
				Name:       "Gandalf",
				Slug:       "gandalf",
			}, nil
		},
		slugExistsFn: func(_ context.Context, _, _ string) (bool, error) {
			return false, nil
		},
	}

	svc := newTestService(entityRepo, &mockEntityTypeRepo{})
	entity, err := svc.Update(context.Background(), "ent-1", UpdateEntityInput{
		Name: patch.Of("Saruman"),
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if entity.Slug != "saruman" {
		t.Errorf("expected slug 'saruman', got %q", entity.Slug)
	}
}

func TestUpdate_KeepsSlugWhenNameUnchanged(t *testing.T) {
	entityRepo := &mockEntityRepo{
		findByIDFn: func(_ context.Context, _ string) (*Entity, error) {
			return &Entity{
				ID:         "ent-1",
				CampaignID: "camp-1",
				Name:       "Gandalf",
				Slug:       "gandalf",
			}, nil
		},
	}

	svc := newTestService(entityRepo, &mockEntityTypeRepo{})
	entity, err := svc.Update(context.Background(), "ent-1", UpdateEntityInput{
		Name: patch.Of("Gandalf"),
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if entity.Slug != "gandalf" {
		t.Errorf("expected slug to remain 'gandalf', got %q", entity.Slug)
	}
}

func TestUpdate_SetsTypeLabel(t *testing.T) {
	entityRepo := &mockEntityRepo{
		findByIDFn: func(_ context.Context, _ string) (*Entity, error) {
			return &Entity{ID: "ent-1", CampaignID: "camp-1", Name: "Rivendell"}, nil
		},
	}

	svc := newTestService(entityRepo, &mockEntityTypeRepo{})
	entity, err := svc.Update(context.Background(), "ent-1", UpdateEntityInput{
		Name:      patch.Of("Rivendell"),
		TypeLabel: patch.Of("Elven City"),
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if entity.TypeLabel == nil || *entity.TypeLabel != "Elven City" {
		t.Errorf("expected type_label 'Elven City', got %v", entity.TypeLabel)
	}
}

func TestUpdate_ClearsTypeLabelWhenEmpty(t *testing.T) {
	label := "Old Label"
	entityRepo := &mockEntityRepo{
		findByIDFn: func(_ context.Context, _ string) (*Entity, error) {
			return &Entity{
				ID:         "ent-1",
				CampaignID: "camp-1",
				Name:       "Test",
				TypeLabel:  &label,
			}, nil
		},
	}

	svc := newTestService(entityRepo, &mockEntityTypeRepo{})
	entity, err := svc.Update(context.Background(), "ent-1", UpdateEntityInput{
		Name:      patch.Of("Test"),
		TypeLabel: patch.Of(""),
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if entity.TypeLabel != nil {
		t.Errorf("expected nil type_label, got %q", *entity.TypeLabel)
	}
}

// --- UpdateEntry Tests ---

func TestUpdateEntry_Success(t *testing.T) {
	entityRepo := &mockEntityRepo{}

	svc := newTestService(entityRepo, &mockEntityTypeRepo{})
	err := svc.UpdateEntry(context.Background(), "ent-1", `{"type":"doc"}`, "<p>Hello</p>")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestUpdateEntry_EmptyContent(t *testing.T) {
	svc := newTestService(&mockEntityRepo{}, &mockEntityTypeRepo{})
	err := svc.UpdateEntry(context.Background(), "ent-1", "", "<p></p>")
	assertAppError(t, err, 400)
}

func TestUpdateEntry_WhitespaceOnlyContent(t *testing.T) {
	svc := newTestService(&mockEntityRepo{}, &mockEntityTypeRepo{})
	err := svc.UpdateEntry(context.Background(), "ent-1", "   ", "<p></p>")
	assertAppError(t, err, 400)
}

func TestUpdateEntry_RepoError(t *testing.T) {
	entityRepo := &mockEntityRepo{
		updateEntryFn: func(_ context.Context, _, _, _ string) error {
			return apperror.NewNotFound("entity not found")
		},
	}
	svc := newTestService(entityRepo, &mockEntityTypeRepo{})
	err := svc.UpdateEntry(context.Background(), "ent-1", `{"type":"doc"}`, "<p>Hello</p>")
	assertAppError(t, err, 404)
}

// --- Delete Tests ---

func TestDelete_Success(t *testing.T) {
	entityRepo := &mockEntityRepo{}

	svc := newTestService(entityRepo, &mockEntityTypeRepo{})
	err := svc.Delete(context.Background(), "ent-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDelete_RepoError(t *testing.T) {
	entityRepo := &mockEntityRepo{
		deleteFn: func(_ context.Context, _ string) error {
			return apperror.NewNotFound("entity not found")
		},
	}

	svc := newTestService(entityRepo, &mockEntityTypeRepo{})
	err := svc.Delete(context.Background(), "ent-1")
	assertAppError(t, err, 404)
}

// --- List Tests ---

func TestList_DefaultPagination(t *testing.T) {
	called := false
	entityRepo := &mockEntityRepo{
		listByCampaignFn: func(_ context.Context, _ string, _ []int, _ int, _ string, opts ListOptions) ([]Entity, int, error) {
			called = true
			if opts.PerPage != 24 {
				t.Errorf("expected default per_page 24, got %d", opts.PerPage)
			}
			if opts.Page != 1 {
				t.Errorf("expected default page 1, got %d", opts.Page)
			}
			return nil, 0, nil
		},
	}

	svc := newTestService(entityRepo, &mockEntityTypeRepo{})
	_, _, err := svc.List(context.Background(), "camp-1", 0, 1, "", ListOptions{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !called {
		t.Error("expected repository to be called")
	}
}

func TestList_ClampsPerPage(t *testing.T) {
	entityRepo := &mockEntityRepo{
		listByCampaignFn: func(_ context.Context, _ string, _ []int, _ int, _ string, opts ListOptions) ([]Entity, int, error) {
			if opts.PerPage != 24 {
				t.Errorf("expected clamped per_page 24, got %d", opts.PerPage)
			}
			return nil, 0, nil
		},
	}

	svc := newTestService(entityRepo, &mockEntityTypeRepo{})
	_, _, _ = svc.List(context.Background(), "camp-1", 0, 1, "", ListOptions{PerPage: 500})
}

// --- Search Tests ---

func TestSearch_MinQueryLength(t *testing.T) {
	svc := newTestService(&mockEntityRepo{}, &mockEntityTypeRepo{})
	_, _, err := svc.Search(context.Background(), "camp-1", "a", 0, 1, "", DefaultListOptions())
	assertAppError(t, err, 400)
}

func TestSearch_TrimsQuery(t *testing.T) {
	svc := newTestService(&mockEntityRepo{}, &mockEntityTypeRepo{})
	_, _, err := svc.Search(context.Background(), "camp-1", "  a  ", 0, 1, "", DefaultListOptions())
	assertAppError(t, err, 400) // "a" is only 1 char after trim
}

func TestSearch_ValidQuery(t *testing.T) {
	entityRepo := &mockEntityRepo{
		searchFn: func(_ context.Context, _ string, query string, _ []int, _ int, _ string, _ ListOptions) ([]Entity, int, error) {
			if query != "gandalf" {
				t.Errorf("expected trimmed query 'gandalf', got %q", query)
			}
			return []Entity{{Name: "Gandalf"}}, 1, nil
		},
	}

	svc := newTestService(entityRepo, &mockEntityTypeRepo{})
	results, total, err := svc.Search(context.Background(), "camp-1", "  gandalf  ", 0, 1, "", DefaultListOptions())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total != 1 {
		t.Errorf("expected 1 result, got %d", total)
	}
	if len(results) != 1 {
		t.Errorf("expected 1 entity, got %d", len(results))
	}
}

// --- Entity Type Tests ---

func TestGetEntityTypes_DelegatesToRepo(t *testing.T) {
	typeRepo := &mockEntityTypeRepo{
		listByCampaignFn: func(_ context.Context, campaignID string) ([]EntityType, error) {
			if campaignID != "camp-1" {
				t.Errorf("expected campaign_id 'camp-1', got %q", campaignID)
			}
			return []EntityType{{Name: "Character"}, {Name: "Location"}}, nil
		},
	}

	svc := newTestService(&mockEntityRepo{}, typeRepo)
	types, err := svc.GetEntityTypes(context.Background(), "camp-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(types) != 2 {
		t.Errorf("expected 2 entity types, got %d", len(types))
	}
}

func TestSeedDefaults_DelegatesToRepo(t *testing.T) {
	called := false
	typeRepo := &mockEntityTypeRepo{
		seedDefaultsFn: func(_ context.Context, campaignID string) error {
			called = true
			if campaignID != "camp-1" {
				t.Errorf("expected campaign_id 'camp-1', got %q", campaignID)
			}
			return nil
		},
	}

	svc := newTestService(&mockEntityRepo{}, typeRepo)
	err := svc.SeedDefaults(context.Background(), "camp-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !called {
		t.Error("expected SeedDefaults to be called on repo")
	}
}

// --- Slugify Tests ---

func TestSlugify(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{"simple name", "Gandalf", "gandalf"},
		{"spaces to hyphens", "Gandalf the Grey", "gandalf-the-grey"},
		{"special chars", "Elf-Lord (Rivendell)", "elf-lord-rivendell"},
		{"leading trailing spaces", "  Gandalf  ", "gandalf"},
		{"multiple spaces", "Minas  Tirith", "minas-tirith"},
		{"numbers preserved", "District 9", "district-9"},
		{"all special chars", "!@#$%", "entity"},
		{"empty string", "", "entity"},
		{"unicode simplified", "Théoden", "th-oden"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Slugify(tt.input)
			if got != tt.expected {
				t.Errorf("Slugify(%q) = %q, want %q", tt.input, got, tt.expected)
			}
		})
	}
}

// --- ListOptions Tests ---

func TestListOptions_Offset(t *testing.T) {
	tests := []struct {
		name     string
		opts     ListOptions
		expected int
	}{
		{"page 1", ListOptions{Page: 1, PerPage: 24}, 0},
		{"page 2", ListOptions{Page: 2, PerPage: 24}, 24},
		{"page 3 with 10 per page", ListOptions{Page: 3, PerPage: 10}, 20},
		{"page 0 treated as 1", ListOptions{Page: 0, PerPage: 24}, 0},
		{"negative page treated as 1", ListOptions{Page: -1, PerPage: 24}, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.opts.Offset()
			if got != tt.expected {
				t.Errorf("Offset() = %d, want %d", got, tt.expected)
			}
		})
	}
}

func TestDefaultListOptions(t *testing.T) {
	opts := DefaultListOptions()
	if opts.Page != 1 {
		t.Errorf("expected default page 1, got %d", opts.Page)
	}
	if opts.PerPage != 24 {
		t.Errorf("expected default per_page 24, got %d", opts.PerPage)
	}
}

// --- Hierarchy Tests ---

func TestCreate_WithParent(t *testing.T) {
	parentID := "parent-123"
	var capturedEntity *Entity
	entityRepo := &mockEntityRepo{
		findByIDFn: func(ctx context.Context, id string) (*Entity, error) {
			if id == parentID {
				return &Entity{ID: parentID, CampaignID: "camp-1", Name: "Parent"}, nil
			}
			return nil, apperror.NewNotFound("not found")
		},
		createFn: func(ctx context.Context, entity *Entity) error {
			capturedEntity = entity
			return nil
		},
	}
	typeRepo := &mockEntityTypeRepo{
		findByIDFn: func(ctx context.Context, id int) (*EntityType, error) {
			return &EntityType{ID: 1, CampaignID: "camp-1", Slug: "character"}, nil
		},
	}

	svc := newTestService(entityRepo, typeRepo)
	_, err := svc.Create(context.Background(), "camp-1", "user-1", CreateEntityInput{
		Name:         "Child Entity",
		EntityTypeID: 1,
		ParentID:     parentID,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if capturedEntity.ParentID == nil || *capturedEntity.ParentID != parentID {
		t.Errorf("expected parent_id %s, got %v", parentID, capturedEntity.ParentID)
	}
}

func TestCreate_WithParentNotFound(t *testing.T) {
	entityRepo := &mockEntityRepo{
		findByIDFn: func(ctx context.Context, id string) (*Entity, error) {
			return nil, apperror.NewNotFound("not found")
		},
	}
	typeRepo := &mockEntityTypeRepo{
		findByIDFn: func(ctx context.Context, id int) (*EntityType, error) {
			return &EntityType{ID: 1, CampaignID: "camp-1", Slug: "character"}, nil
		},
	}

	svc := newTestService(entityRepo, typeRepo)
	_, err := svc.Create(context.Background(), "camp-1", "user-1", CreateEntityInput{
		Name:         "Child",
		EntityTypeID: 1,
		ParentID:     "nonexistent",
	})
	assertAppError(t, err, 400)
}

func TestCreate_WithParentWrongCampaign(t *testing.T) {
	entityRepo := &mockEntityRepo{
		findByIDFn: func(ctx context.Context, id string) (*Entity, error) {
			return &Entity{ID: id, CampaignID: "other-campaign", Name: "Parent"}, nil
		},
	}
	typeRepo := &mockEntityTypeRepo{
		findByIDFn: func(ctx context.Context, id int) (*EntityType, error) {
			return &EntityType{ID: 1, CampaignID: "camp-1", Slug: "character"}, nil
		},
	}

	svc := newTestService(entityRepo, typeRepo)
	_, err := svc.Create(context.Background(), "camp-1", "user-1", CreateEntityInput{
		Name:         "Child",
		EntityTypeID: 1,
		ParentID:     "parent-in-other-campaign",
	})
	assertAppError(t, err, 400)
}

func TestCreate_NoParent(t *testing.T) {
	var capturedEntity *Entity
	entityRepo := &mockEntityRepo{
		createFn: func(ctx context.Context, entity *Entity) error {
			capturedEntity = entity
			return nil
		},
	}
	typeRepo := &mockEntityTypeRepo{
		findByIDFn: func(ctx context.Context, id int) (*EntityType, error) {
			return &EntityType{ID: 1, CampaignID: "camp-1", Slug: "character"}, nil
		},
	}

	svc := newTestService(entityRepo, typeRepo)
	_, err := svc.Create(context.Background(), "camp-1", "user-1", CreateEntityInput{
		Name:         "Standalone",
		EntityTypeID: 1,
		ParentID:     "", // Empty = no parent.
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if capturedEntity.ParentID != nil {
		t.Errorf("expected nil parent_id, got %v", capturedEntity.ParentID)
	}
}

func TestUpdate_SelfParent(t *testing.T) {
	entityRepo := &mockEntityRepo{
		findByIDFn: func(ctx context.Context, id string) (*Entity, error) {
			return &Entity{ID: "ent-1", CampaignID: "camp-1", Name: "Old Name"}, nil
		},
	}

	svc := newTestService(entityRepo, &mockEntityTypeRepo{})
	_, err := svc.Update(context.Background(), "ent-1", UpdateEntityInput{
		Name:     patch.Of("Updated"),
		ParentID: patch.Of("ent-1"), // Self-reference.
	})
	assertAppError(t, err, 400)
}

func TestUpdate_CircularParent(t *testing.T) {
	// Entity A -> set parent to B, but B is a child of A (B's ancestor is A).
	entityRepo := &mockEntityRepo{
		findByIDFn: func(ctx context.Context, id string) (*Entity, error) {
			switch id {
			case "ent-A":
				return &Entity{ID: "ent-A", CampaignID: "camp-1", Name: "A"}, nil
			case "ent-B":
				return &Entity{ID: "ent-B", CampaignID: "camp-1", Name: "B", ParentID: strPtr("ent-A")}, nil
			default:
				return nil, apperror.NewNotFound("not found")
			}
		},
		findAncestorsFn: func(ctx context.Context, entityID string, role int, userID string) ([]Entity, error) {
			// B's ancestor chain: [A] (B -> A).
			if entityID == "ent-B" {
				return []Entity{{ID: "ent-A", Name: "A"}}, nil
			}
			return nil, nil
		},
	}

	svc := newTestService(entityRepo, &mockEntityTypeRepo{})
	_, err := svc.Update(context.Background(), "ent-A", UpdateEntityInput{
		Name:     patch.Of("A"),
		ParentID: patch.Of("ent-B"), // Would create A -> B -> A cycle.
	})
	assertAppError(t, err, 400)
}

func TestGetChildren_DelegatesToRepo(t *testing.T) {
	entityRepo := &mockEntityRepo{
		findChildrenFn: func(ctx context.Context, parentID string, role int, userID string) ([]Entity, error) {
			return []Entity{
				{ID: "child-1", Name: "Child 1"},
				{ID: "child-2", Name: "Child 2"},
			}, nil
		},
	}

	svc := newTestService(entityRepo, &mockEntityTypeRepo{})
	children, err := svc.GetChildren(context.Background(), "parent-1", 3, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(children) != 2 {
		t.Errorf("expected 2 children, got %d", len(children))
	}
}

func TestGetAncestors_DelegatesToRepo(t *testing.T) {
	// This mock test proves DELEGATION and ARGUMENT PASS-THROUGH only. It
	// cannot prove the leak is closed -- the filtering happens in SQL, and a
	// mock that returns whatever it likes would assert nothing about it. The
	// security proof is ancestor_visibility_reachability_test.go, which runs
	// the real recursive CTE against a real database. What this DOES pin is
	// that the viewer's role and id actually reach the repository rather than
	// being dropped on the floor by the service, which is the mistake that
	// would silently restore the leak.
	var gotRole int
	var gotUserID string
	entityRepo := &mockEntityRepo{
		findAncestorsFn: func(ctx context.Context, entityID string, role int, userID string) ([]Entity, error) {
			gotRole, gotUserID = role, userID
			return []Entity{
				{ID: "parent", Name: "Parent"},
				{ID: "grandparent", Name: "Grandparent"},
			}, nil
		},
	}

	svc := newTestService(entityRepo, &mockEntityTypeRepo{})
	ancestors, err := svc.GetAncestors(context.Background(), "child-1", permissions.RolePlayer, "user-7")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(ancestors) != 2 {
		t.Errorf("expected 2 ancestors, got %d", len(ancestors))
	}
	if gotRole != permissions.RolePlayer || gotUserID != "user-7" {
		t.Errorf("viewer identity must reach the repository: got role=%d user=%q, want role=%d user=%q",
			gotRole, gotUserID, permissions.RolePlayer, "user-7")
	}
}

func TestGetBacklinks_DelegatesToRepo(t *testing.T) {
	entityRepo := &mockEntityRepo{
		findBacklinksFn: func(ctx context.Context, campaignID, entityID string, role int, userID string) ([]Entity, error) {
			return []Entity{
				{ID: "ref-1", Name: "Referrer One"},
				{ID: "ref-2", Name: "Referrer Two"},
				{ID: "ref-3", Name: "Referrer Three"},
			}, nil
		},
	}

	svc := newTestService(entityRepo, plainTypes())
	backlinks, err := svc.GetBacklinks(context.Background(), "camp-1", "target-entity", 2, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(backlinks) != 3 {
		t.Errorf("expected 3 backlinks, got %d", len(backlinks))
	}
}

// --- Alias Validation Tests ---

func TestSetAliases_ValidationLimits(t *testing.T) {
	tests := []struct {
		name    string
		aliases []string
		wantErr bool
	}{
		{"empty is ok", []string{}, false},
		{"single alias", []string{"Mithrandir"}, false},
		{"max aliases", []string{"a1", "a2", "a3", "a4", "a5", "a6", "a7", "a8", "a9", "a10"}, false},
		{"too many aliases", []string{"a1", "a2", "a3", "a4", "a5", "a6", "a7", "a8", "a9", "a10", "a11"}, true},
		{"too short alias", []string{"x"}, true},
		{"dedup case-insensitive", []string{"Gandalf", "gandalf"}, false},
		{"trims whitespace", []string{"  Gandalf  "}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entityRepo := &mockEntityRepo{}
			svc := newTestService(entityRepo, &mockEntityTypeRepo{})
			err := svc.SetAliases(context.Background(), "entity-1", tt.aliases)
			if tt.wantErr && err == nil {
				t.Error("expected error, got nil")
			}
			if !tt.wantErr && err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}

func TestSetAliases_Dedup(t *testing.T) {
	var savedAliases []string
	entityRepo := &mockEntityRepo{
		setAliasesFn: func(_ context.Context, _ string, aliases []string) error {
			savedAliases = aliases
			return nil
		},
	}

	svc := newTestService(entityRepo, &mockEntityTypeRepo{})
	err := svc.SetAliases(context.Background(), "entity-1", []string{"Gandalf", "gandalf", "GANDALF", "Mithrandir"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(savedAliases) != 2 {
		t.Errorf("expected 2 deduped aliases, got %d: %v", len(savedAliases), savedAliases)
	}
}

func TestExtractMentionSnippet(t *testing.T) {
	html := `<p>The wizard <a data-mention-id="entity-123" href="/entities/entity-123">@Gandalf</a> arrived at the village of Bree.</p>`
	snippet := extractMentionSnippet(&html, "entity-123")
	if snippet == "" {
		t.Fatal("expected non-empty snippet")
	}
	if len(snippet) > 130 {
		t.Errorf("snippet too long: %d chars", len(snippet))
	}
}

// TestExtractMentionSnippet_PlainText pins that the snippet never shows
// markup or entities: cutting a long mention anchor mid-tag would leave an
// unterminated tag that the tag stripper does not remove.
func TestExtractMentionSnippet_PlainText(t *testing.T) {
	long := `<a data-mention-id="shop-1" data-mention-name="Hessa Ord&#39;s Workshop" class="mention mention-link" href="/campaigns/c-1/entities/shop-1" data-mention-type="shop" data-mention-color="#f59e0b" data-mention-icon="fa-store">Hessa Ord&#39;s Workshop</a>`
	cases := []struct {
		name, html, want string
	}{
		{"long anchor", `<h2>Hessa Ord</h2><p>The alchemist who runs ` + long + ` in Saltreach &amp; the docks.</p>`,
			"Hessa Ord The alchemist who runs Hessa Ord's Workshop in Saltreach & the docks."},
		{"long lead is clipped at a word", `<p>` + strings.Repeat("word ", 30) + `then ` + long + `.</p>`,
			"…word word word word word word word word word word word then Hessa Ord's Workshop."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := tc.html
			got := extractMentionSnippet(&h, "shop-1")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
			if strings.ContainsAny(got, "<>") || strings.Contains(got, "&#") {
				t.Errorf("snippet carries markup: %q", got)
			}
		})
	}
}

func TestExtractMentionSnippet_Nil(t *testing.T) {
	snippet := extractMentionSnippet(nil, "entity-123")
	if snippet != "" {
		t.Error("expected empty snippet for nil HTML")
	}
}

// TestBuildSearchText_ExcludesSecrets pins that search_text — one column
// matched for every viewer regardless of role — never indexes GM secret
// text: a player's search could otherwise match a word that appears only
// inside a GM secret on an otherwise-visible page. Non-secret content must
// still be indexed.
func TestBuildSearchText_ExcludesSecrets(t *testing.T) {
	const secretWord = "moonshadowkey"
	const visibleWord = "lighthouse"
	html := `<p>The ` + visibleWord + ` stands tall. ` +
		`<span data-secret="true">The password is ` + secretWord + `.</span></p>`

	got := buildSearchText(html, nil)

	if strings.Contains(got, secretWord) {
		t.Errorf("buildSearchText indexed GM secret text: %q", got)
	}
	if !strings.Contains(got, visibleWord) {
		t.Errorf("buildSearchText dropped non-secret text: %q", got)
	}
}

// A line ends where its block ends, and a dropped link leaves a mark: neither
// may run two words together in the index or in a quoted line.
func TestBuildSearchText_KeepsWordsApart(t *testing.T) {
	html := `<h2>What people say</h2><p>Since the lamps went out, ships from ` +
		`<a data-mention-id="p1" href="/x">Saltreach</a> have come in.<br>Empty.</p><ul><li><p>One</p></li><li><p>Two</p></li></ul>`
	got := strings.Join(strings.Fields(buildSearchText(html, nil)), " ")
	want := "What people say Since the lamps went out, ships from … have come in. Empty. One Two"
	if got != want {
		t.Errorf("buildSearchText = %q, want %q", got, want)
	}
}

func TestGetBacklinksWithSnippets(t *testing.T) {
	html := `<p>See <a data-mention-id="target-1" href="/e/target-1">@Target</a> for details.</p>`
	entityRepo := &mockEntityRepo{
		findBacklinksFn: func(_ context.Context, _, _ string, _ int, _ string) ([]Entity, error) {
			return []Entity{
				{ID: "ref-1", Name: "Source", EntryHTML: &html},
			}, nil
		},
	}

	svc := newTestService(entityRepo, &mockEntityTypeRepo{})
	entries, err := svc.GetBacklinksWithSnippets(context.Background(), "camp-1", "target-1", 2, "", true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected 1 backlink entry, got %d", len(entries))
	}
	if entries[0].Snippet == "" {
		t.Error("expected non-empty snippet")
	}
	if entries[0].Entity.ID != "ref-1" {
		t.Errorf("expected entity ID ref-1, got %s", entries[0].Entity.ID)
	}
}

// TestGetBacklinksWithSnippets_SecretRedaction pins at the service layer that
// a linking page's GM secret must never reach a viewer who may not see it through
// the backlinks snippet, and that the JSON response never carries the
// linking entity's raw fields (entry/entry_html/fields_data) for any
// viewer — only the safe BacklinkEntity summary.
func TestGetBacklinksWithSnippets_SecretRedaction(t *testing.T) {
	const secretText = "the crown is hidden beneath the chapel"
	html := `<p>See <span data-secret="true">` + secretText + `</span> and ` +
		`<a data-mention-id="target-1" href="/e/target-1">@Target</a> for details.</p>`

	tests := []struct {
		name       string
		role       int
		canSeeGM   bool
		wantSecret bool
	}{
		{"owner sees secret text in snippet", permissions.RoleOwner, true, true},
		{"scribe sees secret text in snippet", permissions.RoleScribe, true, true},
		{"player never sees secret text", permissions.RolePlayer, false, false},
		{"anonymous visitor never sees secret text", permissions.RoleNone, false, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entityRepo := &mockEntityRepo{
				findBacklinksFn: func(_ context.Context, _, _ string, _ int, _ string) ([]Entity, error) {
					return []Entity{{
						ID: "ref-1", Name: "Source", TypeName: "Note",
						TypeIcon: "fa-note", TypeColor: "#abcdef", EntryHTML: &html,
					}}, nil
				},
			}
			svc := newTestService(entityRepo, plainTypes())
			entries, err := svc.GetBacklinksWithSnippets(
				context.Background(), "camp-1", "target-1", tt.role, "user-1", tt.canSeeGM)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(entries) != 1 {
				t.Fatalf("expected 1 backlink entry, got %d", len(entries))
			}

			gotSecret := strings.Contains(entries[0].Snippet, secretText)
			if gotSecret != tt.wantSecret {
				t.Errorf("snippet contains secret text = %v, want %v (snippet=%q)",
					gotSecret, tt.wantSecret, entries[0].Snippet)
			}

			data, err := json.Marshal(entries)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			body := string(data)
			if !tt.wantSecret && strings.Contains(body, secretText) {
				t.Errorf("secret text leaked into JSON response: %s", body)
			}
			for _, forbidden := range []string{`"entry"`, `"entry_html"`, `"fields_data"`, `"player_notes"`} {
				if strings.Contains(body, forbidden) {
					t.Errorf("backlinks JSON must not carry raw entity field %s: %s", forbidden, body)
				}
			}
		})
	}
}

// TestGetBacklinksWithSnippets_MentionOnlyInSecret pins that when the ONLY
// mention of the target lives inside a GM secret span, a viewer who may not see
// it gets no entry for that linking page at all — not an entry with an empty
// snippet, which would still announce that the page references the target.
// FindBacklinks matches on the page's raw (unstripped) entry_html, so the
// service layer is what must drop it once the secret is stripped away.
func TestGetBacklinksWithSnippets_MentionOnlyInSecret(t *testing.T) {
	html := `<p>Something to see here, but the actual link is ` +
		`<span data-secret="true">only known via ` +
		`<a data-mention-id="target-1" href="/e/target-1">@Target</a></span>.</p>`

	entityRepo := &mockEntityRepo{
		findBacklinksFn: func(_ context.Context, _, _ string, _ int, _ string) ([]Entity, error) {
			return []Entity{{ID: "ref-1", Name: "Source", EntryHTML: &html}}, nil
		},
	}
	svc := newTestService(entityRepo, &mockEntityTypeRepo{})

	t.Run("Scribe+ still sees the entry (secret-only mention, but they may see secrets)", func(t *testing.T) {
		entries, err := svc.GetBacklinksWithSnippets(context.Background(), "camp-1", "target-1", permissions.RoleScribe, "user-1", true)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(entries) != 1 {
			t.Fatalf("expected 1 backlink entry for a Scribe, got %d", len(entries))
		}
	})

	t.Run("player gets no entry, not an empty-snippet placeholder", func(t *testing.T) {
		entries, err := svc.GetBacklinksWithSnippets(context.Background(), "camp-1", "target-1", permissions.RolePlayer, "user-1", false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(entries) != 0 {
			t.Fatalf("expected the secret-only mention to be omitted for a player, got %d entries: %+v", len(entries), entries)
		}
	})
}

// --- Permission Model Validation Tests ---

func TestValidSubjectType(t *testing.T) {
	tests := []struct {
		input SubjectType
		valid bool
	}{
		{SubjectRole, true},
		{SubjectUser, true},
		{SubjectGroup, true},
		{"invalid", false},
		{"", false},
	}
	for _, tt := range tests {
		if got := ValidSubjectType(tt.input); got != tt.valid {
			t.Errorf("ValidSubjectType(%q) = %v, want %v", tt.input, got, tt.valid)
		}
	}
}

func TestValidPermission(t *testing.T) {
	tests := []struct {
		input Permission
		valid bool
	}{
		{PermView, true},
		{PermEdit, true},
		{"delete", false},
		{"", false},
	}
	for _, tt := range tests {
		if got := ValidPermission(tt.input); got != tt.valid {
			t.Errorf("ValidPermission(%q) = %v, want %v", tt.input, got, tt.valid)
		}
	}
}

// --- CheckEntityAccess Tests ---

func TestCheckEntityAccess_OwnerAlwaysFullAccess(t *testing.T) {
	svc := newTestService(&mockEntityRepo{}, &mockEntityTypeRepo{})
	perm, err := svc.CheckEntityAccess(context.Background(), "ent-1", 3, "user-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !perm.CanView || !perm.CanEdit {
		t.Errorf("owner should have full access, got view=%v edit=%v", perm.CanView, perm.CanEdit)
	}
}

// plainTypeRepo answers every type lookup with an ordinary category, for tests
// of access rules that need a page's type to be readable but not special.
func plainTypeRepo() *mockEntityTypeRepo {
	return &mockEntityTypeRepo{
		findByIDFn: func(_ context.Context, id int) (*EntityType, error) {
			return &EntityType{ID: id, CampaignID: "camp-1", Slug: "note"}, nil
		},
	}
}

func TestCheckEntityAccess_DefaultVisibility_PublicEntity(t *testing.T) {
	entityRepo := &mockEntityRepo{
		findByIDFn: func(_ context.Context, _ string) (*Entity, error) {
			return &Entity{
				ID:         "ent-1",
				IsPrivate:  false,
				Visibility: VisibilityDefault,
			}, nil
		},
	}

	svc := newTestService(entityRepo, plainTypeRepo())

	// Player (role 1) can view but not edit public entities.
	perm, err := svc.CheckEntityAccess(context.Background(), "ent-1", 1, "player-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !perm.CanView {
		t.Error("player should be able to view public entity")
	}
	if perm.CanEdit {
		t.Error("player should NOT be able to edit public entity")
	}

	// Scribe (role 2) can view and edit.
	perm, err = svc.CheckEntityAccess(context.Background(), "ent-1", 2, "scribe-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !perm.CanView || !perm.CanEdit {
		t.Errorf("scribe should have full access to public entity, got view=%v edit=%v", perm.CanView, perm.CanEdit)
	}
}

func TestCheckEntityAccess_DefaultVisibility_PrivateEntity(t *testing.T) {
	entityRepo := &mockEntityRepo{
		findByIDFn: func(_ context.Context, _ string) (*Entity, error) {
			return &Entity{
				ID:         "ent-1",
				IsPrivate:  true,
				Visibility: VisibilityDefault,
			}, nil
		},
	}

	svc := newTestService(entityRepo, &mockEntityTypeRepo{})

	// Player (role 1) cannot see private entities.
	perm, err := svc.CheckEntityAccess(context.Background(), "ent-1", 1, "player-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if perm.CanView || perm.CanEdit {
		t.Error("player should NOT have access to private entity")
	}

	// A Scribe (role 2) sees what players see: a private page is the owner's
	// and Co-DMs'.
	perm, err = svc.CheckEntityAccess(context.Background(), "ent-1", 2, "scribe-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if perm.CanView || perm.CanEdit {
		t.Errorf("scribe should NOT have access to private entity, got view=%v edit=%v", perm.CanView, perm.CanEdit)
	}

	// The owner and a Co-DM (promoted to role 3) have full access.
	perm, err = svc.CheckEntityAccess(context.Background(), "ent-1", 3, "codm-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !perm.CanView || !perm.CanEdit {
		t.Errorf("owner or Co-DM should have full access to private entity, got view=%v edit=%v", perm.CanView, perm.CanEdit)
	}
}

func TestCheckEntityAccess_CustomVisibility_DelegatesToRepo(t *testing.T) {
	entityRepo := &mockEntityRepo{
		findByIDFn: func(_ context.Context, _ string) (*Entity, error) {
			return &Entity{
				ID:         "ent-1",
				Visibility: VisibilityCustom,
			}, nil
		},
	}
	permRepo := &mockPermissionRepo{
		getEffectivePermFn: func(_ context.Context, entityID string, role int, userID string) (*EffectivePermission, error) {
			if entityID != "ent-1" {
				t.Errorf("expected entity_id 'ent-1', got %q", entityID)
			}
			if userID != "user-42" {
				t.Errorf("expected user_id 'user-42', got %q", userID)
			}
			return &EffectivePermission{CanView: true, CanEdit: false}, nil
		},
	}

	svc := NewEntityService(entityRepo, plainTypeRepo(), permRepo)
	perm, err := svc.CheckEntityAccess(context.Background(), "ent-1", 1, "user-42")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !perm.CanView {
		t.Error("expected CanView=true from permission repo")
	}
	if perm.CanEdit {
		t.Error("expected CanEdit=false from permission repo")
	}
}

// --- SetEntityPermissions Tests ---

func TestSetEntityPermissions_DefaultMode_ClearsCustom(t *testing.T) {
	deleteCalled := false
	visibilityCalled := false
	entityRepo := &mockEntityRepo{
		findByIDFn: func(_ context.Context, _ string) (*Entity, error) {
			return &Entity{ID: "ent-1", CampaignID: "camp-1", Name: "Test"}, nil
		},
	}
	permRepo := &mockPermissionRepo{
		deleteByEntityFn: func(_ context.Context, entityID string) error {
			deleteCalled = true
			return nil
		},
		updateVisibilityFn: func(_ context.Context, entityID string, vis VisibilityMode) error {
			visibilityCalled = true
			if vis != VisibilityDefault {
				t.Errorf("expected visibility 'default', got %q", vis)
			}
			return nil
		},
	}

	svc := NewEntityService(entityRepo, &mockEntityTypeRepo{}, permRepo)
	err := svc.SetEntityPermissions(context.Background(), "ent-1", SetPermissionsInput{
		Visibility: VisibilityDefault,
		IsPrivate:  true,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !deleteCalled {
		t.Error("expected DeleteByEntity to be called")
	}
	if !visibilityCalled {
		t.Error("expected UpdateVisibility to be called")
	}
}

func TestSetEntityPermissions_CustomMode_ValidatesGrants(t *testing.T) {
	entityRepo := &mockEntityRepo{
		findByIDFn: func(_ context.Context, _ string) (*Entity, error) {
			return &Entity{ID: "ent-1", CampaignID: "camp-1", Name: "Test"}, nil
		},
	}

	svc := NewEntityService(entityRepo, &mockEntityTypeRepo{}, &mockPermissionRepo{})

	// Invalid subject type.
	err := svc.SetEntityPermissions(context.Background(), "ent-1", SetPermissionsInput{
		Visibility: VisibilityCustom,
		Permissions: []PermissionGrant{
			{SubjectType: "invalid", SubjectID: "1", Permission: PermView},
		},
	})
	assertAppError(t, err, 400)

	// Empty subject ID.
	err = svc.SetEntityPermissions(context.Background(), "ent-1", SetPermissionsInput{
		Visibility: VisibilityCustom,
		Permissions: []PermissionGrant{
			{SubjectType: SubjectRole, SubjectID: "", Permission: PermView},
		},
	})
	assertAppError(t, err, 400)

	// Invalid permission.
	err = svc.SetEntityPermissions(context.Background(), "ent-1", SetPermissionsInput{
		Visibility: VisibilityCustom,
		Permissions: []PermissionGrant{
			{SubjectType: SubjectUser, SubjectID: "user-1", Permission: "delete"},
		},
	})
	assertAppError(t, err, 400)
}

func TestSetEntityPermissions_CustomMode_Success(t *testing.T) {
	setCalled := false
	entityRepo := &mockEntityRepo{
		findByIDFn: func(_ context.Context, _ string) (*Entity, error) {
			return &Entity{ID: "ent-1", CampaignID: "camp-1", Name: "Test"}, nil
		},
	}
	permRepo := &mockPermissionRepo{
		setPermissionsFn: func(_ context.Context, entityID string, grants []PermissionGrant) error {
			setCalled = true
			if len(grants) != 2 {
				t.Errorf("expected 2 grants, got %d", len(grants))
			}
			return nil
		},
		updateVisibilityFn: func(_ context.Context, _ string, vis VisibilityMode) error {
			if vis != VisibilityCustom {
				t.Errorf("expected visibility 'custom', got %q", vis)
			}
			return nil
		},
	}

	svc := NewEntityService(entityRepo, &mockEntityTypeRepo{}, permRepo)
	err := svc.SetEntityPermissions(context.Background(), "ent-1", SetPermissionsInput{
		Visibility: VisibilityCustom,
		Permissions: []PermissionGrant{
			{SubjectType: SubjectRole, SubjectID: "1", Permission: PermView},
			{SubjectType: SubjectUser, SubjectID: "user-42", Permission: PermEdit},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !setCalled {
		t.Error("expected SetPermissions to be called")
	}
}

func TestSetEntityPermissions_InvalidVisibility(t *testing.T) {
	entityRepo := &mockEntityRepo{
		findByIDFn: func(_ context.Context, _ string) (*Entity, error) {
			return &Entity{ID: "ent-1", CampaignID: "camp-1"}, nil
		},
	}

	svc := NewEntityService(entityRepo, &mockEntityTypeRepo{}, &mockPermissionRepo{})
	err := svc.SetEntityPermissions(context.Background(), "ent-1", SetPermissionsInput{
		Visibility: "invalid",
	})
	assertAppError(t, err, 400)
}

// --- SetEntityPermissions event-broadcast tests ---

// capturingEntityEventPublisher records every PublishEntityEvent call so tests
// can assert that the correct event was emitted with the right entity state.
type capturingEntityEventPublisher struct {
	events []capturedEntityEvent
}

// capturedEntityEvent holds one recorded PublishEntityEvent call.
type capturedEntityEvent struct {
	eventType  string
	campaignID string
	entityID   string
	entity     *Entity
}

func (p *capturingEntityEventPublisher) PublishEntityEvent(eventType, campaignID, entityID string, entity *Entity) {
	// Store a shallow copy of the entity struct so mutations after the call
	// don't silently change our assertion data.
	entityCopy := *entity
	p.events = append(p.events, capturedEntityEvent{
		eventType:  eventType,
		campaignID: campaignID,
		entityID:   entityID,
		entity:     &entityCopy,
	})
}

func (p *capturingEntityEventPublisher) PublishEntityTypeEvent(string, string, *EntityType) {}

// TestSetEntityPermissions_BroadcastsStoredUpdatedAt pins that the broadcast
// carries the timestamp the save stamped, not the one read before it.
func TestSetEntityPermissions_BroadcastsStoredUpdatedAt(t *testing.T) {
	before := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	stored := before.Add(time.Hour)
	reads := 0
	entityRepo := &mockEntityRepo{
		findByIDFn: func(_ context.Context, _ string) (*Entity, error) {
			reads++
			// The first read precedes the save; later ones see its stamp.
			if reads == 1 {
				return &Entity{ID: "ent-1", CampaignID: "camp-1", UpdatedAt: before}, nil
			}
			return &Entity{ID: "ent-1", CampaignID: "camp-1", UpdatedAt: stored}, nil
		},
	}
	pub := &capturingEntityEventPublisher{}
	svc := NewEntityService(entityRepo, &mockEntityTypeRepo{}, &mockPermissionRepo{})
	svc.SetEventPublisher(pub)

	if err := svc.SetEntityPermissions(context.Background(), "ent-1", SetPermissionsInput{Visibility: VisibilityDefault}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(pub.events) != 1 || !pub.events[0].entity.UpdatedAt.Equal(stored) {
		t.Fatalf("broadcast = %+v, want one event stamped %v", pub.events, stored)
	}
}

// TestSetEntityPermissions_PublishesUpdatedEvent verifies that SetEntityPermissions
// emits an "updated" entity event for both visibility modes and that the
// published entity carries the NEW visibility so downstream consumers
// (e.g. the Foundry module's _buildOwnership) observe the right state.
func TestSetEntityPermissions_PublishesUpdatedEvent(t *testing.T) {
	cases := []struct {
		description string
		input       SetPermissionsInput
		wantVis     VisibilityMode
	}{
		{
			description: "default mode publishes updated event with default visibility",
			input: SetPermissionsInput{
				Visibility: VisibilityDefault,
				IsPrivate:  true,
			},
			wantVis: VisibilityDefault,
		},
		{
			description: "custom mode publishes updated event with custom visibility",
			input: SetPermissionsInput{
				Visibility: VisibilityCustom,
				Permissions: []PermissionGrant{
					{SubjectType: SubjectUser, SubjectID: "user-1", Permission: PermView},
				},
			},
			wantVis: VisibilityCustom,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			entityRepo := &mockEntityRepo{
				findByIDFn: func(_ context.Context, _ string) (*Entity, error) {
					// Return entity with the OLD (opposite) visibility to confirm
					// the event carries the NEW one, not the stale DB value.
					return &Entity{
						ID:         "ent-1",
						CampaignID: "camp-1",
						Name:       "Test",
						Visibility: VisibilityDefault, // always start with default
					}, nil
				},
			}

			pub := &capturingEntityEventPublisher{}
			svc := NewEntityService(entityRepo, &mockEntityTypeRepo{}, &mockPermissionRepo{})
			svc.SetEventPublisher(pub)

			err := svc.SetEntityPermissions(context.Background(), "ent-1", tc.input)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if len(pub.events) != 1 {
				t.Fatalf("expected 1 published event, got %d", len(pub.events))
			}
			ev := pub.events[0]
			if ev.eventType != "updated" {
				t.Errorf("expected eventType %q, got %q", "updated", ev.eventType)
			}
			if ev.campaignID != "camp-1" {
				t.Errorf("expected campaignID %q, got %q", "camp-1", ev.campaignID)
			}
			if ev.entityID != "ent-1" {
				t.Errorf("expected entityID %q, got %q", "ent-1", ev.entityID)
			}
			if ev.entity.Visibility != tc.wantVis {
				t.Errorf("published entity.Visibility = %q, want %q", ev.entity.Visibility, tc.wantVis)
			}
		})
	}
}

// TestUpdateFields_PublishesUpdatedEvent verifies that UpdateFields broadcasts
// an "updated" event carrying the NEW fields, so live consumers (the web
// dynamic surface, other open clients, the Foundry sync) observe field
// changes immediately rather than only after a manual refresh. It also
// confirms the broadcast is best-effort: when the entity can't be loaded, no
// event fires and no panic occurs.
func TestUpdateFields_PublishesUpdatedEvent(t *testing.T) {
	newFields := map[string]any{"stamina_current": 21, "combat_status": []any{"bleeding"}}

	t.Run("publishes updated carrying the new fields", func(t *testing.T) {
		repo := &mockEntityRepo{
			findByIDFn: func(_ context.Context, _ string) (*Entity, error) {
				// Stale snapshot — the broadcast must carry the NEW fields, not this.
				return &Entity{ID: "ent-1", CampaignID: "camp-1", Name: "Tyne",
					FieldsData: map[string]any{"stamina_current": 30}}, nil
			},
		}
		pub := &capturingEntityEventPublisher{}
		svc := NewEntityService(repo, &mockEntityTypeRepo{}, &mockPermissionRepo{})
		svc.SetEventPublisher(pub)

		if err := svc.UpdateFields(context.Background(), "ent-1", newFields); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(pub.events) != 1 {
			t.Fatalf("expected 1 published event, got %d", len(pub.events))
		}
		ev := pub.events[0]
		if ev.eventType != "updated" || ev.campaignID != "camp-1" || ev.entityID != "ent-1" {
			t.Errorf("unexpected event: type=%q campaign=%q entity=%q", ev.eventType, ev.campaignID, ev.entityID)
		}
		if ev.entity.FieldsData["stamina_current"] != 21 {
			t.Errorf("published FieldsData[stamina_current] = %v, want 21 (the new value)", ev.entity.FieldsData["stamina_current"])
		}
	})

	t.Run("best-effort: entity not loadable -> no event, no panic", func(t *testing.T) {
		repo := &mockEntityRepo{
			findByIDFn: func(_ context.Context, _ string) (*Entity, error) {
				return nil, errors.New("not found")
			},
		}
		pub := &capturingEntityEventPublisher{}
		svc := NewEntityService(repo, &mockEntityTypeRepo{}, &mockPermissionRepo{})
		svc.SetEventPublisher(pub)

		if err := svc.UpdateFields(context.Background(), "ent-1", newFields); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(pub.events) != 0 {
			t.Errorf("expected no event when the entity can't be loaded, got %d", len(pub.events))
		}
	})
}

// TestUpdateFields_BroadcastCarriesNewUpdatedAt pins that the payload's
// updated_at is the post-write value, not the pre-write row's.
func TestUpdateFields_BroadcastCarriesNewUpdatedAt(t *testing.T) {
	oldAt := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	newAt := oldAt.Add(time.Hour)
	written := false
	repo := &mockEntityRepo{
		findByIDFn: func(_ context.Context, _ string) (*Entity, error) {
			at := oldAt
			if written {
				at = newAt
			}
			return &Entity{ID: "ent-1", CampaignID: "camp-1", UpdatedAt: at}, nil
		},
		updateFieldsFn: func(_ context.Context, _ string, _ map[string]any, _ string) error {
			written = true
			return nil
		},
	}
	pub := &capturingEntityEventPublisher{}
	svc := NewEntityService(repo, &mockEntityTypeRepo{}, &mockPermissionRepo{})
	svc.SetEventPublisher(pub)

	if err := svc.UpdateFields(context.Background(), "ent-1", map[string]any{"hp": 1}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(pub.events) != 1 || !pub.events[0].entity.UpdatedAt.Equal(newAt) {
		t.Fatalf("published updated_at = %v, want %v", pub.events, newAt)
	}
}

// TestUpdateImages_PublishUpdatedEvent pins that a picture change reaches
// sync clients as entity.updated carrying the reloaded entity.
func TestUpdateImages_PublishUpdatedEvent(t *testing.T) {
	cases := []struct {
		name string
		call func(svc EntityService) error
	}{
		{"image", func(svc EntityService) error { return svc.UpdateImage(context.Background(), "e1", "") }},
		{"cover image", func(svc EntityService) error { return svc.UpdateCoverImage(context.Background(), "e1", "") }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockEntityRepo{
				findByIDFn:         func(_ context.Context, _ string) (*Entity, error) { return &Entity{ID: "e1", CampaignID: "campA"}, nil },
				updateImageFn:      func(_ context.Context, _, _ string) error { return nil },
				updateCoverImageFn: func(_ context.Context, _, _ string) error { return nil },
			}
			pub := &capturingEntityEventPublisher{}
			svc := newTestService(repo, &mockEntityTypeRepo{})
			svc.SetEventPublisher(pub)
			if err := tc.call(svc); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(pub.events) != 1 || pub.events[0].eventType != "updated" || pub.events[0].campaignID != "campA" {
				t.Fatalf("events = %+v, want one updated for campA", pub.events)
			}
		})
	}
}

// strPtr returns a pointer to the given string.
func strPtr(s string) *string {
	return &s
}

// --- Player character tests ---

// TestListByOwner_Forwards confirms the service is a thin wrapper over
// the repository call. The interesting policy choice (no visibility
// filter, ordered by updated_at DESC) lives in the repo SQL — the
// service just delegates and validates the user ID is non-empty.
func TestListByOwner_Forwards(t *testing.T) {
	want := []Entity{{ID: "e1"}, {ID: "e2"}}
	repo := &mockEntityRepo{
		listByOwnerFn: func(_ context.Context, campaignID, ownerUserID string) ([]Entity, error) {
			if campaignID != "camp-1" || ownerUserID != "user-x" {
				t.Errorf("unexpected args: campaign=%s owner=%s", campaignID, ownerUserID)
			}
			return want, nil
		},
	}
	svc := newTestService(repo, &mockEntityTypeRepo{})
	got, err := svc.ListByOwner(context.Background(), "camp-1", "user-x")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != len(want) {
		t.Errorf("expected %d entities, got %d", len(want), len(got))
	}
}

// TestListByOwner_RejectsEmptyUser guards against a bug-shape where a
// caller passes an empty owner_user_id and the repo returns "all
// entities with NULL owner_user_id" — which would surface unowned
// entities on someone's My Characters page.
func TestListByOwner_RejectsEmptyUser(t *testing.T) {
	svc := newTestService(&mockEntityRepo{}, &mockEntityTypeRepo{})
	_, err := svc.ListByOwner(context.Background(), "camp-1", "")
	assertAppError(t, err, 400)
}

// TestClaimEntity_Success exercises the happy path: an unclaimed
// character entity gets owner_user_id set and the persisted update
// is captured.
func TestClaimEntity_Success(t *testing.T) {
	entity := &Entity{
		ID:           "e-char",
		CampaignID:   "camp-1",
		EntityTypeID: 7,
		OwnerUserID:  nil,
	}
	character := &EntityType{ID: 7, Slug: "drawsteel-character", PresetCategory: strPtr("character")}
	var capturedOwner *string
	repo := &mockEntityRepo{
		findByIDFn: func(_ context.Context, id string) (*Entity, error) { return entity, nil },
		claimOwnerFn: func(_ context.Context, _ string, owner string) (bool, error) {
			capturedOwner = &owner
			return true, nil
		},
	}
	typeRepo := &mockEntityTypeRepo{
		findByIDFn: func(_ context.Context, _ int) (*EntityType, error) { return character, nil },
	}
	svc := newTestService(repo, typeRepo)
	updated, err := svc.ClaimEntity(context.Background(), "e-char", "player-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if capturedOwner == nil || *capturedOwner != "player-1" {
		t.Errorf("expected owner_user_id update to player-1, got %v", capturedOwner)
	}
	if updated.OwnerUserID == nil || *updated.OwnerUserID != "player-1" {
		t.Errorf("expected returned entity to reflect new owner, got %v", updated.OwnerUserID)
	}
}

// TestClaimEntity_Idempotent confirms re-claiming an already-owned
// entity returns success without touching the DB. Players who hit
// the claim button twice in quick succession (or HTMX double-submits)
// should not see a 409.
func TestClaimEntity_Idempotent(t *testing.T) {
	entity := &Entity{ID: "e1", CampaignID: "c1", EntityTypeID: 1, OwnerUserID: strPtr("player-1")}
	called := false
	repo := &mockEntityRepo{
		findByIDFn: func(_ context.Context, _ string) (*Entity, error) { return entity, nil },
		claimOwnerFn: func(_ context.Context, _ string, _ string) (bool, error) {
			called = true
			return true, nil
		},
	}
	svc := newTestService(repo, &mockEntityTypeRepo{})
	_, err := svc.ClaimEntity(context.Background(), "e1", "player-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if called {
		t.Error("expected no ClaimOwner call on idempotent claim; got one")
	}
}

// TestClaimEntity_RejectsAlreadyClaimed: when entity is owned by a
// different player, the service returns 409 Conflict so the caller
// knows to ask the GM rather than silently steal ownership.
func TestClaimEntity_RejectsAlreadyClaimed(t *testing.T) {
	entity := &Entity{ID: "e1", CampaignID: "c1", EntityTypeID: 1, OwnerUserID: strPtr("player-other")}
	repo := &mockEntityRepo{
		findByIDFn: func(_ context.Context, _ string) (*Entity, error) { return entity, nil },
	}
	svc := newTestService(repo, &mockEntityTypeRepo{})
	_, err := svc.ClaimEntity(context.Background(), "e1", "player-mine")
	assertAppError(t, err, 409)
}

// TestClaimEntity_LosesRace: the entity read as unowned, but another player's
// claim landed before the write, so the guarded write changes nothing. The
// caller gets 409 rather than a success that silently took the character.
func TestClaimEntity_LosesRace(t *testing.T) {
	entity := &Entity{ID: "e1", CampaignID: "c1", EntityTypeID: 7, OwnerUserID: nil}
	repo := &mockEntityRepo{
		findByIDFn:   func(_ context.Context, _ string) (*Entity, error) { return entity, nil },
		claimOwnerFn: func(_ context.Context, _ string, _ string) (bool, error) { return false, nil },
	}
	typeRepo := &mockEntityTypeRepo{
		findByIDFn: func(_ context.Context, _ int) (*EntityType, error) {
			return &EntityType{ID: 7, Slug: "character"}, nil
		},
	}
	svc := newTestService(repo, typeRepo)
	_, err := svc.ClaimEntity(context.Background(), "e1", "player-1")
	assertAppError(t, err, 409)
}

// TestClaimEntity_RejectsWhenAddonDisabled guards the API-side feature gate:
// even though the route is Player+, an unclaimed claimable character must not
// be claimable when the Player Character Claiming addon is off for the
// campaign. The UI hides the button; this proves a hand-rolled POST is also
// refused (403) and never reaches the DB.
func TestClaimEntity_RejectsWhenAddonDisabled(t *testing.T) {
	entity := &Entity{ID: "e1", CampaignID: "camp-1", EntityTypeID: 7, OwnerUserID: nil}
	repo := &mockEntityRepo{
		findByIDFn: func(_ context.Context, _ string) (*Entity, error) { return entity, nil },
		claimOwnerFn: func(_ context.Context, _ string, _ string) (bool, error) {
			t.Fatal("ClaimOwner must not be called when the addon is disabled")
			return false, nil
		},
	}
	typeRepo := &mockEntityTypeRepo{
		findByIDFn: func(_ context.Context, _ int) (*EntityType, error) {
			return &EntityType{ID: 7, Slug: "character"}, nil
		},
	}
	svc := newTestService(repo, typeRepo)
	svc.SetAddonChecker(&mockAddonChecker{enabled: map[string]bool{}}) // addon OFF
	_, err := svc.ClaimEntity(context.Background(), "e1", "player-1")
	assertAppError(t, err, 403)
}

// TestClaimEntity_AllowedWhenAddonEnabled is the positive control: with the
// addon explicitly enabled, the same claim succeeds — proving the gate keys
// on the right slug rather than blanket-blocking.
func TestClaimEntity_AllowedWhenAddonEnabled(t *testing.T) {
	entity := &Entity{ID: "e1", CampaignID: "camp-1", EntityTypeID: 7, OwnerUserID: nil}
	var capturedOwner *string
	repo := &mockEntityRepo{
		findByIDFn: func(_ context.Context, _ string) (*Entity, error) { return entity, nil },
		claimOwnerFn: func(_ context.Context, _ string, owner string) (bool, error) {
			capturedOwner = &owner
			return true, nil
		},
	}
	typeRepo := &mockEntityTypeRepo{
		findByIDFn: func(_ context.Context, _ int) (*EntityType, error) {
			return &EntityType{ID: 7, Slug: "character"}, nil
		},
	}
	svc := newTestService(repo, typeRepo)
	svc.SetAddonChecker(&mockAddonChecker{enabled: map[string]bool{AddonPlayerCharacterClaiming: true}})
	if _, err := svc.ClaimEntity(context.Background(), "e1", "player-1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if capturedOwner == nil || *capturedOwner != "player-1" {
		t.Errorf("expected owner_user_id update to player-1, got %v", capturedOwner)
	}
}

// TestClaimEntity_RejectsNonCharacter prevents claiming a Location or
// Faction by entity_type slug. The handler-level route is Player+ for
// flexibility; the type-shape gate is what stops misuse.
func TestClaimEntity_RejectsNonCharacter(t *testing.T) {
	entity := &Entity{ID: "e1", CampaignID: "c1", EntityTypeID: 99, OwnerUserID: nil}
	location := &EntityType{ID: 99, Slug: "location"}
	repo := &mockEntityRepo{
		findByIDFn: func(_ context.Context, _ string) (*Entity, error) { return entity, nil },
	}
	typeRepo := &mockEntityTypeRepo{
		findByIDFn: func(_ context.Context, _ int) (*EntityType, error) { return location, nil },
	}
	svc := newTestService(repo, typeRepo)
	_, err := svc.ClaimEntity(context.Background(), "e1", "player-1")
	assertAppError(t, err, 400)
}

// TestIsClaimableType pins the resolution order: an explicit
// claimable flag (TRUE/FALSE) always wins; only an unset (nil) claimable falls
// back to the legacy heuristic — preset_category=="character", or a slug that
// ends in "-character" / equals "character". Anything else is not claimable.
func TestIsClaimableType(t *testing.T) {
	cases := []struct {
		name string
		et   *EntityType
		want bool
	}{
		{"nil", nil, false},
		{"location is not", &EntityType{Slug: "location"}, false},
		{"preset character", &EntityType{Slug: "anything", PresetCategory: strPtr("character")}, true},
		{"slug character", &EntityType{Slug: "character"}, true},
		{"slug suffix dnd5e-character", &EntityType{Slug: "dnd5e-character"}, true},
		{"slug suffix drawsteel-character", &EntityType{Slug: "drawsteel-character"}, true},
		{"random suffix", &EntityType{Slug: "shopkeeper"}, false},
		// Explicit flag overrides the heuristic in both directions.
		{"flag true overrides non-character slug", &EntityType{Slug: "location", Claimable: boolPtr(true)}, true},
		{"flag false overrides character preset", &EntityType{PresetCategory: strPtr("character"), Claimable: boolPtr(false)}, false},
		{"flag false overrides -character slug", &EntityType{Slug: "dnd5e-character", Claimable: boolPtr(false)}, false},
		// An unset player_character preset is claimable via the flag default at
		// create time, not via this heuristic — so heuristic-only resolves false.
		{"unset player_character preset uses flag not heuristic", &EntityType{PresetCategory: strPtr(PresetCategoryPlayerCharacter)}, false},
		// A DM-only category is never claimable, whatever its flag says.
		{"adventures with flag true", &EntityType{Slug: "adventures", PresetCategory: strPtr(PresetCategoryAdventures), Claimable: boolPtr(true)}, false},
	}
	for _, tc := range cases {
		if got := isClaimableType(tc.et); got != tc.want {
			t.Errorf("%s: isClaimableType=%v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestAssignOwner_SetAndClear: Owner/Scribe can both set a new owner
// and unassign by passing nil. Idempotent if the value matches current.
func TestAssignOwner_SetAndClear(t *testing.T) {
	for _, tc := range []struct {
		name        string
		current     *string
		newOwner    *string
		wantUpdated bool
	}{
		{"unowned -> owned", nil, strPtr("p1"), true},
		{"owned -> different owner", strPtr("p1"), strPtr("p2"), true},
		{"owned -> unowned", strPtr("p1"), nil, true},
		{"unowned -> unowned (no-op)", nil, nil, false},
		{"same owner (no-op)", strPtr("p1"), strPtr("p1"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ent := &Entity{ID: "e1", CampaignID: "c1", EntityTypeID: 7, OwnerUserID: tc.current}
			called := false
			repo := &mockEntityRepo{
				findByIDFn: func(_ context.Context, _ string) (*Entity, error) { return ent, nil },
				updateOwnerFn: func(_ context.Context, _ string, _ *string) error {
					called = true
					return nil
				},
			}
			// Assign now loads the type to enforce the claimable guard; return
			// a character-shaped type so transitions exercise the write path.
			typeRepo := &mockEntityTypeRepo{
				findByIDFn: func(_ context.Context, _ int) (*EntityType, error) {
					return &EntityType{ID: 7, Slug: "character"}, nil
				},
			}
			svc := newTestService(repo, typeRepo)
			_, err := svc.AssignOwner(context.Background(), "e1", tc.newOwner)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if called != tc.wantUpdated {
				t.Errorf("UpdateOwner called=%v, want %v", called, tc.wantUpdated)
			}
		})
	}
}

// TestAssignOwner_AddonAndTypeGates pins the two guards AssignOwner gained
// alongside ClaimEntity: the endpoint is dead when the addon is off (403), and
// even with the addon on an owner may only be *assigned* to a claimable type
// (400 for a Location) while *clearing* a stale owner is always permitted.
func TestAssignOwner_AddonAndTypeGates(t *testing.T) {
	character := &EntityType{ID: 7, Slug: "character"} // claimable
	location := &EntityType{ID: 5, Slug: "location"}   // not claimable
	typeOf := func(et *EntityType) *mockEntityTypeRepo {
		return &mockEntityTypeRepo{
			findByIDFn: func(_ context.Context, _ int) (*EntityType, error) { return et, nil },
		}
	}

	t.Run("addon off blocks assignment", func(t *testing.T) {
		ent := &Entity{ID: "e1", CampaignID: "c1", EntityTypeID: 7, OwnerUserID: nil}
		repo := &mockEntityRepo{
			findByIDFn: func(_ context.Context, _ string) (*Entity, error) { return ent, nil },
			updateOwnerFn: func(_ context.Context, _ string, _ *string) error {
				t.Fatal("UpdateOwner must not run with the addon off")
				return nil
			},
		}
		svc := newTestService(repo, typeOf(character))
		svc.SetAddonChecker(&mockAddonChecker{enabled: map[string]bool{}})
		_, err := svc.AssignOwner(context.Background(), "e1", strPtr("p1"))
		assertAppError(t, err, 403)
	})

	t.Run("non-claimable type rejects assignment", func(t *testing.T) {
		ent := &Entity{ID: "e1", CampaignID: "c1", EntityTypeID: 5, OwnerUserID: nil}
		repo := &mockEntityRepo{
			findByIDFn: func(_ context.Context, _ string) (*Entity, error) { return ent, nil },
			updateOwnerFn: func(_ context.Context, _ string, _ *string) error {
				t.Fatal("UpdateOwner must not run for a non-claimable type")
				return nil
			},
		}
		svc := newTestService(repo, typeOf(location))
		svc.SetAddonChecker(&mockAddonChecker{enabled: map[string]bool{AddonPlayerCharacterClaiming: true}})
		_, err := svc.AssignOwner(context.Background(), "e1", strPtr("p1"))
		assertAppError(t, err, 400)
	})

	t.Run("clearing a non-claimable type is allowed", func(t *testing.T) {
		ent := &Entity{ID: "e1", CampaignID: "c1", EntityTypeID: 5, OwnerUserID: strPtr("p1")}
		cleared := false
		repo := &mockEntityRepo{
			findByIDFn: func(_ context.Context, _ string) (*Entity, error) { return ent, nil },
			updateOwnerFn: func(_ context.Context, _ string, owner *string) error {
				cleared = owner == nil
				return nil
			},
		}
		svc := newTestService(repo, typeOf(location))
		svc.SetAddonChecker(&mockAddonChecker{enabled: map[string]bool{AddonPlayerCharacterClaiming: true}})
		if _, err := svc.AssignOwner(context.Background(), "e1", nil); err != nil {
			t.Fatalf("unexpected error clearing owner: %v", err)
		}
		if !cleared {
			t.Error("expected UpdateOwner(nil) to clear the stale owner")
		}
	})
}

// stubMapVerifier is a one-line MapCampaignVerifier for tests. Returning
// (false, nil) is the "default reject" behavior; tests that exercise the
// allow path replace .ok with true.
type stubMapVerifier struct {
	ok      bool
	err     error
	gotMap  string
	gotCamp string
}

func (s *stubMapVerifier) MapExistsInCampaign(_ context.Context, mapID, campaignID string) (bool, error) {
	s.gotMap = mapID
	s.gotCamp = campaignID
	return s.ok, s.err
}

// TestAssignMap_SetClearAndNoOp pins the same shape AssignOwner has —
// transitions write, no-op transitions don't, and the return reflects
// the new state.
func TestAssignMap_SetClearAndNoOp(t *testing.T) {
	for _, tc := range []struct {
		name        string
		current     *string
		newMap      *string
		wantUpdated bool
	}{
		{"unassigned -> assigned", nil, strPtr("m1"), true},
		{"assigned -> different map", strPtr("m1"), strPtr("m2"), true},
		{"assigned -> unassigned", strPtr("m1"), nil, true},
		{"unassigned -> unassigned (no-op)", nil, nil, false},
		{"same map (no-op)", strPtr("m1"), strPtr("m1"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ent := &Entity{ID: "e1", CampaignID: "c1", MapID: tc.current}
			called := false
			repo := &mockEntityRepo{
				findByIDFn: func(_ context.Context, _ string) (*Entity, error) { return ent, nil },
				updateMapIDFn: func(_ context.Context, _ string, _ *string) error {
					called = true
					return nil
				},
			}
			svc := newTestService(repo, &mockEntityTypeRepo{})
			svc.SetMapVerifier(&stubMapVerifier{ok: true})

			updated, err := svc.AssignMap(context.Background(), "e1", tc.newMap)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if called != tc.wantUpdated {
				t.Errorf("UpdateMapID called=%v, want %v", called, tc.wantUpdated)
			}
			// On a real assignment, the returned entity should reflect the new value.
			if tc.wantUpdated && tc.newMap != nil {
				if updated.MapID == nil || *updated.MapID != *tc.newMap {
					t.Errorf("returned MapID = %v, want %v", updated.MapID, *tc.newMap)
				}
			}
		})
	}
}

// TestAssignMap_RejectsCrossCampaign is the IDOR test: a map from
// another campaign must not be assignable, even if the FK alone would
// succeed (FK enforces existence, not campaign scoping).
func TestAssignMap_RejectsCrossCampaign(t *testing.T) {
	ent := &Entity{ID: "e1", CampaignID: "campA"}
	updateCalled := false
	repo := &mockEntityRepo{
		findByIDFn: func(_ context.Context, _ string) (*Entity, error) { return ent, nil },
		updateMapIDFn: func(_ context.Context, _ string, _ *string) error {
			updateCalled = true
			return nil
		},
	}
	svc := newTestService(repo, &mockEntityTypeRepo{})
	verifier := &stubMapVerifier{ok: false} // map doesn't exist in this campaign
	svc.SetMapVerifier(verifier)

	_, err := svc.AssignMap(context.Background(), "e1", strPtr("m-from-campB"))
	if err == nil {
		t.Fatal("expected NotFound error for cross-campaign map")
	}
	if updateCalled {
		t.Error("UpdateMapID was called despite verifier rejecting the assignment")
	}
	if verifier.gotMap != "m-from-campB" || verifier.gotCamp != "campA" {
		t.Errorf("verifier called with wrong args: gotMap=%q gotCamp=%q", verifier.gotMap, verifier.gotCamp)
	}
}

// TestAssignMap_VerifierErrorBubbles pins that real DB errors from the
// verifier propagate as 500-shape errors instead of being swallowed
// into "not found" — operators need to see the underlying failure.
func TestAssignMap_VerifierErrorBubbles(t *testing.T) {
	ent := &Entity{ID: "e1", CampaignID: "c1"}
	repo := &mockEntityRepo{
		findByIDFn: func(_ context.Context, _ string) (*Entity, error) { return ent, nil },
	}
	svc := newTestService(repo, &mockEntityTypeRepo{})
	svc.SetMapVerifier(&stubMapVerifier{err: errors.New("db down")})

	_, err := svc.AssignMap(context.Background(), "e1", strPtr("m1"))
	if err == nil {
		t.Fatal("expected verifier error to bubble up")
	}
}

// TestAssignMap_NoVerifierWiredRejectsAll pins the safe default: the
// noopMapVerifier returns false for everything, so unwired callers
// can't sneak past the IDOR check.
func TestAssignMap_NoVerifierWiredRejectsAll(t *testing.T) {
	ent := &Entity{ID: "e1", CampaignID: "c1"}
	repo := &mockEntityRepo{
		findByIDFn: func(_ context.Context, _ string) (*Entity, error) { return ent, nil },
	}
	svc := newTestService(repo, &mockEntityTypeRepo{})
	// Intentionally do NOT call SetMapVerifier — the constructor seeds noopMapVerifier.

	_, err := svc.AssignMap(context.Background(), "e1", strPtr("m1"))
	if err == nil {
		t.Fatal("expected default verifier to reject all map IDs")
	}
}

// stubMediaVerifier is a one-line MediaCampaignVerifier for tests, mirroring
// stubMapVerifier's shape.
type stubMediaVerifier struct {
	ok       bool
	err      error
	gotMedia string
	gotCamp  string
}

func (s *stubMediaVerifier) MediaExistsInCampaign(_ context.Context, mediaID, campaignID string) (bool, error) {
	s.gotMedia = mediaID
	s.gotCamp = campaignID
	return s.ok, s.err
}

// TestUpdateImage_RejectsCrossCampaign: an entity's image_path must not
// accept a media ID from another campaign just because it's a
// well-formed, non-traversal path.
func TestUpdateImage_RejectsCrossCampaign(t *testing.T) {
	ent := &Entity{ID: "e1", CampaignID: "campA"}
	updateCalled := false
	repo := &mockEntityRepo{
		findByIDFn: func(_ context.Context, _ string) (*Entity, error) { return ent, nil },
		updateImageFn: func(_ context.Context, _, _ string) error {
			updateCalled = true
			return nil
		},
	}
	svc := newTestService(repo, &mockEntityTypeRepo{})
	verifier := &stubMediaVerifier{ok: false} // media doesn't belong to campA
	svc.SetMediaVerifier(verifier)

	err := svc.UpdateImage(context.Background(), "e1", "media-from-campB")
	if err == nil {
		t.Fatal("expected an error for cross-campaign media id")
	}
	if updateCalled {
		t.Error("repo.UpdateImage was called despite verifier rejecting the media id")
	}
	if verifier.gotMedia != "media-from-campB" || verifier.gotCamp != "campA" {
		t.Errorf("verifier called with wrong args: gotMedia=%q gotCamp=%q", verifier.gotMedia, verifier.gotCamp)
	}
}

// TestUpdateImage_SameCampaignSucceeds is the paired positive case: a
// media id the verifier confirms belongs to the entity's own campaign
// is written through as before.
func TestUpdateImage_SameCampaignSucceeds(t *testing.T) {
	ent := &Entity{ID: "e1", CampaignID: "campA"}
	updateCalled := false
	repo := &mockEntityRepo{
		findByIDFn: func(_ context.Context, _ string) (*Entity, error) { return ent, nil },
		updateImageFn: func(_ context.Context, _, _ string) error {
			updateCalled = true
			return nil
		},
	}
	svc := newTestService(repo, &mockEntityTypeRepo{})
	svc.SetMediaVerifier(&stubMediaVerifier{ok: true})

	if err := svc.UpdateImage(context.Background(), "e1", "media-in-campA"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !updateCalled {
		t.Error("expected repo.UpdateImage to be called for a same-campaign media id")
	}
}

// TestUpdateImage_ClearingSkipsVerifier pins that clearing the image
// (empty string) never consults the verifier — there's no cross-campaign
// reference to check when the field is being emptied.
func TestUpdateImage_ClearingSkipsVerifier(t *testing.T) {
	ent := &Entity{ID: "e1", CampaignID: "campA"}
	repo := &mockEntityRepo{
		findByIDFn:    func(_ context.Context, _ string) (*Entity, error) { return ent, nil },
		updateImageFn: func(_ context.Context, _, _ string) error { return nil },
	}
	svc := newTestService(repo, &mockEntityTypeRepo{})
	verifier := &stubMediaVerifier{ok: false}
	svc.SetMediaVerifier(verifier)

	if err := svc.UpdateImage(context.Background(), "e1", ""); err != nil {
		t.Fatalf("unexpected error clearing image: %v", err)
	}
	if verifier.gotMedia != "" {
		t.Error("verifier should not have been consulted when clearing the image path")
	}
}

// TestUpdateImage_NoVerifierWiredRejectsAll pins the fail-closed default:
// an unwired verifier must reject every non-empty image path rather than
// silently allowing it, matching AssignMap's noopMapVerifier precedent.
func TestUpdateImage_NoVerifierWiredRejectsAll(t *testing.T) {
	ent := &Entity{ID: "e1", CampaignID: "c1"}
	repo := &mockEntityRepo{
		findByIDFn: func(_ context.Context, _ string) (*Entity, error) { return ent, nil },
	}
	svc := newTestService(repo, &mockEntityTypeRepo{})
	// Intentionally do NOT call SetMediaVerifier.

	err := svc.UpdateImage(context.Background(), "e1", "m1")
	if err == nil {
		t.Fatal("expected default verifier to reject all media ids")
	}
}

// TestUpdateCoverImage_RejectsCrossCampaign mirrors the UpdateImage case
// for the cover image field — the same IDOR exists there.
func TestUpdateCoverImage_RejectsCrossCampaign(t *testing.T) {
	ent := &Entity{ID: "e1", CampaignID: "campA"}
	updateCalled := false
	repo := &mockEntityRepo{
		findByIDFn: func(_ context.Context, _ string) (*Entity, error) { return ent, nil },
		updateCoverImageFn: func(_ context.Context, _, _ string) error {
			updateCalled = true
			return nil
		},
	}
	svc := newTestService(repo, &mockEntityTypeRepo{})
	verifier := &stubMediaVerifier{ok: false}
	svc.SetMediaVerifier(verifier)

	err := svc.UpdateCoverImage(context.Background(), "e1", "media-from-campB")
	if err == nil {
		t.Fatal("expected an error for cross-campaign media id")
	}
	if updateCalled {
		t.Error("repo.UpdateCoverImage was called despite verifier rejecting the media id")
	}
}

// boolPtr returns a pointer to b — for setting *bool fields like Claimable in
// table-driven tests. Shared with repository_integration_test.go.
func boolPtr(b bool) *bool { return &b }

// mockAddonChecker implements AddonChecker for entity-type gate tests.
type mockAddonChecker struct {
	enabled map[string]bool // slug → enabled
	err     error
}

func (m *mockAddonChecker) IsEnabledForCampaign(_ context.Context, _ string, slug string) (bool, error) {
	if m.err != nil {
		return false, m.err
	}
	return m.enabled[slug], nil
}

// TestCreateEntityType_PlayerCharacterGate verifies the addon gate on
// player-character sub-type creation: rejected when the Player Character
// Claiming addon is off, and created with claimable defaulted to true when on.
func TestCreateEntityType_PlayerCharacterGate(t *testing.T) {
	pcInput := CreateEntityTypeInput{Name: "Player Character"} // slug → "player-character"

	t.Run("rejected when addon disabled", func(t *testing.T) {
		svc := newTestService(&mockEntityRepo{}, &mockEntityTypeRepo{})
		svc.SetAddonChecker(&mockAddonChecker{enabled: map[string]bool{}})

		_, err := svc.CreateEntityType(context.Background(), "camp-1", pcInput)
		assertAppError(t, err, 400)
	})

	t.Run("created with claimable=true when addon enabled", func(t *testing.T) {
		var captured *EntityType
		typeRepo := &mockEntityTypeRepo{
			createFn: func(_ context.Context, et *EntityType) error {
				captured = et
				et.ID = 7
				return nil
			},
		}
		svc := newTestService(&mockEntityRepo{}, typeRepo)
		svc.SetAddonChecker(&mockAddonChecker{enabled: map[string]bool{AddonPlayerCharacterClaiming: true}})

		et, err := svc.CreateEntityType(context.Background(), "camp-1", pcInput)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if captured == nil {
			t.Fatal("expected Create to be called")
		}
		if et.Claimable == nil || !*et.Claimable {
			t.Errorf("PC sub-type claimable: want true, got %v", et.Claimable)
		}
	})

	t.Run("non-PC type is never gated", func(t *testing.T) {
		svc := newTestService(&mockEntityRepo{}, &mockEntityTypeRepo{})
		svc.SetAddonChecker(&mockAddonChecker{enabled: map[string]bool{}}) // addon OFF

		et, err := svc.CreateEntityType(context.Background(), "camp-1", CreateEntityTypeInput{Name: "Location"})
		if err != nil {
			t.Fatalf("unexpected error creating non-PC type: %v", err)
		}
		if et.Claimable != nil {
			t.Errorf("non-PC type claimable: want nil, got %v", *et.Claimable)
		}
	})
}

// A new page picture drops the framed copy of the old one, which hover art
// would otherwise keep preferring; the same picture saved again keeps it.
func TestUpdateImage_DropsStaleFramedCopy(t *testing.T) {
	for _, tc := range []struct {
		name      string
		path      string
		wantClear bool
	}{
		{"new picture", "", true},
		{"same picture", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			old := "old.png"
			if !tc.wantClear {
				old = ""
			}
			ent := &Entity{ID: "e1", CampaignID: "campA", ImagePath: &old, FieldsData: map[string]any{FramedImageFieldKey: "f1"}}
			var written map[string]any
			repo := &mockEntityRepo{
				findByIDFn:    func(_ context.Context, _ string) (*Entity, error) { return ent, nil },
				updateImageFn: func(_ context.Context, _, _ string) error { return nil },
				updateFieldsFn: func(_ context.Context, _ string, fd map[string]any, _ string) error {
					written = fd
					return nil
				},
			}
			svc := newTestService(repo, &mockEntityTypeRepo{})
			if err := svc.UpdateImage(context.Background(), "e1", tc.path); err != nil {
				t.Fatal(err)
			}
			_, kept := written[FramedImageFieldKey]
			if tc.wantClear && (written == nil || kept) {
				t.Errorf("framed copy should be dropped, fields written = %v", written)
			}
			if !tc.wantClear && written != nil {
				t.Errorf("same picture should leave fields alone, wrote %v", written)
			}
		})
	}
}
