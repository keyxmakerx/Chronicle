package tags

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// hexColorPattern validates 7-character hex color strings (#RRGGBB).
var hexColorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// tagNameMax matches the tags.name and tags.slug columns.
const tagNameMax = 100

// slugPattern matches one or more non-alphanumeric characters for slug generation.
var slugPattern = regexp.MustCompile(`[^a-z0-9]+`)

// TagService defines the business logic contract for tag operations.
// Handlers call these methods -- they never touch the repository directly.
//
// The includeDmOnly parameter controls visibility filtering. Pass true only
// for callers who may see dm_only tags (the Owner, a site admin, members with
// DM access) and false for everyone else, Scribes included.
type TagService interface {
	// Create validates input and creates a new tag in the campaign.
	Create(ctx context.Context, campaignID string, name, color string, dmOnly bool) (*Tag, error)

	// GetByID retrieves a single tag by ID.
	GetByID(ctx context.Context, id int) (*Tag, error)

	// ListByCampaign returns all tags for a campaign. When includeDmOnly is
	// false, dm_only tags are excluded (player view).
	ListByCampaign(ctx context.Context, campaignID string, includeDmOnly bool) ([]Tag, error)

	// Update validates input and updates an existing tag. PARTIAL update:
	// Color/DmOnly nil preserves the stored value, non-nil replaces it —
	// see UpdateTagInput's doc comment.
	Update(ctx context.Context, id int, input UpdateTagInput) (*Tag, error)

	// Delete removes a tag and all its entity associations.
	Delete(ctx context.Context, id int) error

	// SetEntityTags replaces all tags on an entity with the given set of tag IDs.
	// Performs a diff: removes tags not in the new set, adds tags not currently present.
	SetEntityTags(ctx context.Context, entityID string, campaignID string, tagIDs []int) error

	// SetEntityTagsVisible is SetEntityTags for a caller who may not see
	// dm_only tags: existing dm_only tags are left untouched and a request
	// naming one is rejected as if it did not exist.
	SetEntityTagsVisible(ctx context.Context, entityID string, campaignID string, tagIDs []int, includeDmOnly bool) error

	// GetEntityTags returns all tags associated with an entity. When
	// includeDmOnly is false, dm_only tags are excluded.
	GetEntityTags(ctx context.Context, entityID string, includeDmOnly bool) ([]Tag, error)

	// GetEntityTagsBatch returns tags for multiple entities in a single query.
	// When includeDmOnly is false, dm_only tags are excluded.
	GetEntityTagsBatch(ctx context.Context, entityIDs []string, includeDmOnly bool) (map[string][]Tag, error)

	// SetHookDispatcher wires the extension hook dispatcher. Optional.
	SetHookDispatcher(d TagHookDispatcher)

	// SetCampaignColours wires where a following tag's colour comes from.
	// Unset, following tags wear DefaultTagColour.
	SetCampaignColours(c CampaignColours)

	// SetEntityTagsOrdered is SetEntityTagsVisible that also keeps the order
	// the ids are given in, for callers that show the tags as a list a person
	// (or the AI) arranged: the tag picker and the AI's `tags:` line.
	SetEntityTagsOrdered(ctx context.Context, entityID string, campaignID string, tagIDs []int, includeDmOnly bool) error

	// SetMediaChecker wires the check that a tag's picture is a picture in
	// the tag's own campaign. Unset, no tag can be given a picture.
	SetMediaChecker(m MediaChecker)
}

// MediaChecker says whether a media id is a picture in the given campaign.
type MediaChecker interface {
	MediaExistsInCampaign(ctx context.Context, mediaID, campaignID string) (bool, error)
}

// TagHookDispatcher tells extension (WASM) plugins that a tag was put on or
// taken off a page. The context carries the write's origin so the dispatcher
// can skip a plugin's own writes.
type TagHookDispatcher interface {
	TagAdded(ctx context.Context, campaignID, entityID string, tag Tag)
	TagRemoved(ctx context.Context, campaignID, entityID string, tag Tag)
}

// tagService implements TagService with validation and slug generation.
type tagService struct {
	repo    TagRepository
	hooks   TagHookDispatcher // nil: extension plugins are not told
	colours CampaignColours   // nil: following tags wear DefaultTagColour
	media   MediaChecker      // nil: tag pictures are refused
}

// NewTagService creates a new TagService backed by the given repository.
func NewTagService(repo TagRepository) TagService {
	return &tagService{repo: repo}
}

// SetHookDispatcher wires the extension hook dispatcher.
func (s *tagService) SetHookDispatcher(d TagHookDispatcher) {
	s.hooks = d
}

// SetCampaignColours wires the campaign colour lookup.
func (s *tagService) SetCampaignColours(c CampaignColours) {
	s.colours = c
}

// SetMediaChecker wires the tag-picture check.
func (s *tagService) SetMediaChecker(m MediaChecker) {
	s.media = m
}

// painter is a fresh per-call painter, so each read path asks each campaign
// for its colour once.
func (s *tagService) painter() *tagPainter {
	return newTagPainter(s.colours)
}

// Create validates the tag name and color, generates a URL-safe slug, and
// persists the new tag. The slug is derived from the name (lowercase, hyphens
// replace non-alphanumeric characters). With no colour the tag stores "" and
// follows the campaign's colour.
func (s *tagService) Create(ctx context.Context, campaignID string, name, color string, dmOnly bool) (*Tag, error) {
	name = strings.TrimSpace(name)
	if err := validateTagName(name); err != nil {
		return nil, err
	}

	color = strings.TrimSpace(color)
	if color != "" && !hexColorPattern.MatchString(color) {
		return nil, apperror.NewBadRequest("color must be a valid hex color (e.g. #ff5733)")
	}

	slug, err := s.freeSlug(ctx, campaignID, name, 0)
	if err != nil {
		return nil, err
	}

	tag := &Tag{
		CampaignID: campaignID,
		Name:       name,
		Slug:       slug,
		Color:      color,
		DmOnly:     dmOnly,
	}

	if err := s.repo.Create(ctx, tag); err != nil {
		return nil, err
	}

	s.painter().paint(ctx, tag)
	return tag, nil
}

// GetByID retrieves a single tag by its primary key.
func (s *tagService) GetByID(ctx context.Context, id int) (*Tag, error) {
	tag, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	s.painter().paint(ctx, tag)
	return tag, nil
}

// ListByCampaign returns all tags for the given campaign. When includeDmOnly
// is false, dm_only tags are excluded (player view).
func (s *tagService) ListByCampaign(ctx context.Context, campaignID string, includeDmOnly bool) ([]Tag, error) {
	ts, err := s.repo.ListByCampaign(ctx, campaignID, includeDmOnly)
	if err != nil {
		return nil, err
	}
	s.painter().paintAll(ctx, ts)
	return ts, nil
}

// Update validates the new name, regenerates the slug, and persists the
// changes to the tag. Color and DmOnly are PARTIAL: a nil pointer means the
// caller did not send that key, so the stored value is left alone.
func (s *tagService) Update(ctx context.Context, id int, input UpdateTagInput) (*Tag, error) {
	// Verify the tag exists before updating.
	tag, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}

	name := strings.TrimSpace(input.Name)
	if err := validateTagName(name); err != nil {
		return nil, err
	}
	slug, err := s.freeSlug(ctx, tag.CampaignID, name, tag.ID)
	if err != nil {
		return nil, err
	}

	// Load-merge-write (ADR-056): `tag` is the row as stored, so Color/DmOnly
	// default to the stored value ("" for a following tag); only a key the
	// caller actually sent changes. A colour sent as "" means follow.
	color := tag.Color
	if input.Color != nil {
		color = strings.TrimSpace(*input.Color)
		if color != "" && !hexColorPattern.MatchString(color) {
			return nil, apperror.NewBadRequest("color must be a valid hex color (e.g. #ff5733)")
		}
	}

	dmOnly := tag.DmOnly
	if input.DmOnly != nil {
		dmOnly = *input.DmOnly
	}

	imagePath := tag.ImagePath
	if input.ImagePath != nil {
		imagePath = strings.TrimSpace(*input.ImagePath)
		if err := s.checkPicture(ctx, tag.CampaignID, imagePath); err != nil {
			return nil, err
		}
	}

	tag.Name = name
	tag.Slug = slug
	tag.Color = color
	tag.DmOnly = dmOnly
	tag.ImagePath = imagePath

	if err := s.repo.Update(ctx, tag); err != nil {
		return nil, err
	}

	s.painter().paint(ctx, tag)
	return tag, nil
}

// checkPicture refuses a tag picture that isn't a picture in the tag's own
// campaign, with one answer for missing and foreign so another campaign's
// media can't be probed. "" (no picture) always passes.
func (s *tagService) checkPicture(ctx context.Context, campaignID, mediaID string) error {
	if mediaID == "" {
		return nil
	}
	if s.media == nil || strings.ContainsAny(mediaID, "/\\") || strings.Contains(mediaID, "..") {
		return apperror.NewBadRequest("invalid image path")
	}
	ok, err := s.media.MediaExistsInCampaign(ctx, mediaID, campaignID)
	if err != nil {
		return apperror.NewInternal(fmt.Errorf("checking tag picture: %w", err))
	}
	if !ok {
		return apperror.NewBadRequest("invalid image path")
	}
	return nil
}

// Delete removes a tag by ID. The database cascade deletes entity_tags rows.
func (s *tagService) Delete(ctx context.Context, id int) error {
	return s.repo.Delete(ctx, id)
}

// SetEntityTags replaces all tags on an entity with the provided tag IDs.
// It performs a diff against the current tags to minimize database operations:
// only tags that need to be added or removed result in queries.
//
// All provided tag IDs are validated to belong to the same campaign as the
// entity to prevent cross-campaign tag assignment.
func (s *tagService) SetEntityTags(ctx context.Context, entityID string, campaignID string, tagIDs []int) error {
	return s.SetEntityTagsVisible(ctx, entityID, campaignID, tagIDs, true)
}

// SetEntityTagsVisible is SetEntityTags limited to the tags the caller may
// see. A caller who cannot see dm_only tags works on a filtered view of both
// the campaign's tags and the entity's, so the diff can neither remove a
// dm_only tag it never saw nor add one it should not know about.
func (s *tagService) SetEntityTagsVisible(ctx context.Context, entityID string, campaignID string, tagIDs []int, includeDmOnly bool) error {
	// Validate that all provided tag IDs belong to the correct campaign.
	// This prevents users from assigning tags from other campaigns.
	validIDs := make(map[int]Tag)
	if len(tagIDs) > 0 {
		campaignTags, err := s.repo.ListByCampaign(ctx, campaignID, includeDmOnly)
		if err != nil {
			return fmt.Errorf("listing campaign tags for validation: %w", err)
		}

		for _, t := range campaignTags {
			validIDs[t.ID] = t
		}

		for _, id := range tagIDs {
			if _, ok := validIDs[id]; !ok {
				return apperror.NewBadRequest(fmt.Sprintf("tag ID %d does not belong to this campaign", id))
			}
		}
	}

	// Diff only against what the caller can see; hidden dm_only tags stay.
	currentTags, err := s.repo.GetEntityTags(ctx, entityID, includeDmOnly)
	if err != nil {
		return fmt.Errorf("getting current entity tags: %w", err)
	}

	// Build sets for efficient diff computation.
	currentSet := make(map[int]bool, len(currentTags))
	for _, t := range currentTags {
		currentSet[t.ID] = true
	}

	desiredSet := make(map[int]bool, len(tagIDs))
	for _, id := range tagIDs {
		desiredSet[id] = true
	}

	// Hooks are told about tags as every other reader sees them.
	if s.hooks != nil {
		p := s.painter()
		p.paintAll(ctx, currentTags)
		for id, t := range validIDs {
			p.paint(ctx, &t)
			validIDs[id] = t
		}
	}

	// Remove tags that are in current but not in desired.
	for _, t := range currentTags {
		if !desiredSet[t.ID] {
			if err := s.repo.RemoveTagFromEntity(ctx, entityID, t.ID); err != nil {
				return fmt.Errorf("removing tag %d from entity: %w", t.ID, err)
			}
			if s.hooks != nil {
				s.hooks.TagRemoved(ctx, campaignID, entityID, t)
			}
		}
	}

	// Add tags that are in desired but not in current.
	for _, id := range tagIDs {
		if !currentSet[id] {
			if err := s.repo.AddTagToEntity(ctx, entityID, id); err != nil {
				return fmt.Errorf("adding tag %d to entity: %w", id, err)
			}
			if s.hooks != nil {
				s.hooks.TagAdded(ctx, campaignID, entityID, validIDs[id])
			}
		}
	}

	return nil
}

// SetEntityTagsOrdered sets the page's tags, then numbers the ones given in
// the order given. A caller who can't see dm_only tags leaves theirs where
// they were.
func (s *tagService) SetEntityTagsOrdered(ctx context.Context, entityID string, campaignID string, tagIDs []int, includeDmOnly bool) error {
	if err := s.SetEntityTagsVisible(ctx, entityID, campaignID, tagIDs, includeDmOnly); err != nil {
		return err
	}
	return s.repo.SetEntityTagOrder(ctx, entityID, tagIDs)
}

// GetEntityTags returns all tags associated with the given entity.
// When includeDmOnly is false, dm_only tags are excluded.
func (s *tagService) GetEntityTags(ctx context.Context, entityID string, includeDmOnly bool) ([]Tag, error) {
	ts, err := s.repo.GetEntityTags(ctx, entityID, includeDmOnly)
	if err != nil {
		return nil, err
	}
	s.painter().paintAll(ctx, ts)
	return ts, nil
}

// GetEntityTagsBatch returns tags for multiple entities in one query.
// When includeDmOnly is false, dm_only tags are excluded.
func (s *tagService) GetEntityTagsBatch(ctx context.Context, entityIDs []string, includeDmOnly bool) (map[string][]Tag, error) {
	by, err := s.repo.GetEntityTagsBatch(ctx, entityIDs, includeDmOnly)
	if err != nil {
		return nil, err
	}
	p := s.painter()
	for _, ts := range by {
		p.paintAll(ctx, ts)
	}
	return by, nil
}

func validateTagName(name string) error {
	if name == "" {
		return apperror.NewBadRequest("tag name is required")
	}
	if utf8.RuneCountInString(name) > tagNameMax {
		return apperror.NewBadRequest(fmt.Sprintf("tag name must be at most %d characters", tagNameMax))
	}
	return nil
}

// freeSlug picks the slug for a tag called name. Two tags with the same name
// (ignoring case) conflict. Different names whose slugs collide, such as
// "Hero!" and "Hero?", or names with no Latin letters, which all reduce to
// "tag", get a numbered slug instead of a false "already exists". selfID is
// the tag being renamed, 0 for a new one.
func (s *tagService) freeSlug(ctx context.Context, campaignID, name string, selfID int) (string, error) {
	existing, err := s.repo.ListByCampaign(ctx, campaignID, true)
	if err != nil {
		return "", fmt.Errorf("listing campaign tags: %w", err)
	}
	used := make(map[string]bool, len(existing))
	for _, t := range existing {
		if t.ID == selfID {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(t.Name), name) {
			return "", apperror.NewConflict("a tag with this name already exists in the campaign")
		}
		used[t.Slug] = true
	}
	base := generateSlug(name)
	slug := base
	for n := 2; used[slug]; n++ {
		suffix := "-" + strconv.Itoa(n)
		b := base
		if len(b)+len(suffix) > tagNameMax {
			b = b[:tagNameMax-len(suffix)]
		}
		slug = b + suffix
	}
	return slug, nil
}

// generateSlug creates a URL-safe slug from a tag name. Converts to lowercase,
// replaces sequences of non-alphanumeric characters with a single hyphen, and
// trims leading/trailing hyphens.
func generateSlug(name string) string {
	slug := strings.ToLower(strings.TrimSpace(name))
	slug = slugPattern.ReplaceAllString(slug, "-")
	slug = strings.Trim(slug, "-")
	if slug == "" {
		slug = "tag"
	}
	return slug
}
