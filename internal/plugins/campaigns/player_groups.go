package campaigns

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/patch"
)

// Player groups are a campaign's named lists of players, such as "The Salt
// Crew". They say only who something is offered to; they grant no access to
// anything. Page permissions live in campaign_groups (GroupService), which is
// a different thing with different stakes: editing a permission group changes
// who can read what, so the two are kept apart.

const (
	// maxPlayerGroups keeps the picker a short list and a runaway form from
	// filling the table.
	maxPlayerGroups = 30
	// maxPlayerGroupName matches the name column.
	maxPlayerGroupName = 60
)

// PlayerGroup is one named group. UserIDs may name someone who has since left
// the campaign: the list is stored as written and filtered against the
// current members only when the group is resolved.
type PlayerGroup struct {
	ID         string    `json:"id"`
	CampaignID string    `json:"campaignId"`
	Name       string    `json:"name"`
	UserIDs    []string  `json:"userIds"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

// CreatePlayerGroupInput is the body of a create: both fields are required to
// be meaningful, and an empty member list is a valid, empty group.
type CreatePlayerGroupInput struct {
	Name    string   `json:"name"`
	UserIDs []string `json:"userIds"`
}

// UpdatePlayerGroupInput is the body of a partial update: an absent key
// keeps what is stored, a present value replaces it, and an explicit null
// empties the members. A name cannot be cleared, so a null name keeps it.
type UpdatePlayerGroupInput struct {
	Name    patch.Field[string]   `json:"name"`
	UserIDs patch.Field[[]string] `json:"userIds"`
}

// PlayerGroupRepository stores player groups. Every method is scoped to the
// campaign, so another campaign's group id is simply not found.
type PlayerGroupRepository interface {
	List(ctx context.Context, campaignID string) ([]PlayerGroup, error)
	// Get is NotFound for an unknown group or one in another campaign.
	Get(ctx context.Context, campaignID, id string) (*PlayerGroup, error)
	// Create stores the group unless the campaign already holds limit groups
	// (BadRequest) or has one of that name, ignoring case (Conflict). The count
	// and the insert are one statement, so two requests cannot both pass it.
	Create(ctx context.Context, g *PlayerGroup, limit int) error
	// Update changes only the parts that are non-nil, in one statement.
	Update(ctx context.Context, campaignID, id string, name *string, userIDs *[]string) error
	Delete(ctx context.Context, campaignID, id string) error
}

// playerGroupMembers is the slice of membership the service needs to refuse a
// stranger and to ignore a member who left.
type playerGroupMembers interface {
	ListMembers(ctx context.Context, campaignID string) ([]CampaignMember, error)
}

// PlayerGroupService manages a campaign's player groups. The Director team
// alone may read or change them; other plugins resolve a group to its current
// members through ResolveMembers.
type PlayerGroupService interface {
	List(ctx context.Context, campaignID string, director bool) ([]PlayerGroup, error)
	Create(ctx context.Context, campaignID string, director bool, in CreatePlayerGroupInput) (*PlayerGroup, error)
	Update(ctx context.Context, campaignID string, director bool, id string, in UpdatePlayerGroupInput) (*PlayerGroup, error)
	Rename(ctx context.Context, campaignID string, director bool, id, name string) (*PlayerGroup, error)
	SetMembers(ctx context.Context, campaignID string, director bool, id string, userIDs []string) (*PlayerGroup, error)
	Delete(ctx context.Context, campaignID string, director bool, id string) error

	// ResolveMembers is the group's members who are still in the campaign, in
	// stored order. found is false for a group that does not exist (deleted,
	// or another campaign's), which callers treat as nobody. It checks no
	// role: the caller has already decided who may ask.
	ResolveMembers(ctx context.Context, campaignID, groupID string) (userIDs []string, found bool, err error)

	// ListResolved is every group with its members still in the campaign, for
	// another plugin's picker. Like ResolveMembers it checks no role.
	ListResolved(ctx context.Context, campaignID string) ([]PlayerGroup, error)
}

type playerGroupService struct {
	repo    PlayerGroupRepository
	members playerGroupMembers
}

// NewPlayerGroupService builds the service over its store and the campaign's
// member list.
func NewPlayerGroupService(repo PlayerGroupRepository, members playerGroupMembers) PlayerGroupService {
	return &playerGroupService{repo: repo, members: members}
}

// requireDirector is checked here as well as at the route, so a wiring
// mistake cannot open the list to a player.
func requireDirector(director bool) error {
	if !director {
		return apperror.NewForbidden("only the campaign owner or a member with DM access may manage player groups")
	}
	return nil
}

func cleanGroupName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", apperror.NewBadRequest("give the group a name")
	}
	if utf8.RuneCountInString(name) > maxPlayerGroupName {
		return "", apperror.NewBadRequest(fmt.Sprintf("a group's name can be at most %d characters", maxPlayerGroupName))
	}
	return name, nil
}

// cleanMembers drops repeats and refuses anyone who is not a member of this
// campaign, so a group can never name a stranger.
func (s *playerGroupService) cleanMembers(ctx context.Context, campaignID string, ids []string) ([]string, error) {
	current, err := s.currentMembers(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(ids))
	seen := map[string]bool{}
	for _, id := range ids {
		if !current[id] {
			return nil, apperror.NewBadRequest("a group can only hold members of this campaign")
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out, nil
}

func (s *playerGroupService) currentMembers(ctx context.Context, campaignID string) (map[string]bool, error) {
	list, err := s.members.ListMembers(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	set := make(map[string]bool, len(list))
	for _, m := range list {
		set[m.UserID] = true
	}
	return set, nil
}

// List implements PlayerGroupService: the Director's groups with their current members.
func (s *playerGroupService) List(ctx context.Context, campaignID string, director bool) ([]PlayerGroup, error) {
	if err := requireDirector(director); err != nil {
		return nil, err
	}
	// Resolved, not as stored: the form this feeds sends its ticked members
	// back whole, and a member who has left would make every save a 400. The
	// stored list is untouched by a read.
	out, err := s.ListResolved(ctx, campaignID)
	if out == nil {
		out = []PlayerGroup{}
	}
	return out, err
}

// Create implements PlayerGroupService.
func (s *playerGroupService) Create(ctx context.Context, campaignID string, director bool, in CreatePlayerGroupInput) (*PlayerGroup, error) {
	if err := requireDirector(director); err != nil {
		return nil, err
	}
	name, err := cleanGroupName(in.Name)
	if err != nil {
		return nil, err
	}
	ids, err := s.cleanMembers(ctx, campaignID, in.UserIDs)
	if err != nil {
		return nil, err
	}
	g := &PlayerGroup{ID: uuid.NewString(), CampaignID: campaignID, Name: name, UserIDs: ids}
	if err := s.repo.Create(ctx, g, maxPlayerGroups); err != nil {
		return nil, err
	}
	return s.repo.Get(ctx, campaignID, g.ID)
}

// Update implements PlayerGroupService. Everything is validated before the
// one write, so a refused change leaves the group as it was.
func (s *playerGroupService) Update(ctx context.Context, campaignID string, director bool, id string, in UpdatePlayerGroupInput) (*PlayerGroup, error) {
	if err := requireDirector(director); err != nil {
		return nil, err
	}
	var name *string
	if v, ok := in.Name.Get(); ok {
		n, err := cleanGroupName(v)
		if err != nil {
			return nil, err
		}
		name = &n
	}
	var members *[]string
	if in.UserIDs.Present() {
		raw, _ := in.UserIDs.Get()
		ids, err := s.cleanMembers(ctx, campaignID, raw)
		if err != nil {
			return nil, err
		}
		members = &ids
	}
	if name != nil || members != nil {
		if err := s.repo.Update(ctx, campaignID, id, name, members); err != nil {
			return nil, err
		}
	}
	return s.repo.Get(ctx, campaignID, id)
}

// Rename implements PlayerGroupService.
func (s *playerGroupService) Rename(ctx context.Context, campaignID string, director bool, id, name string) (*PlayerGroup, error) {
	return s.Update(ctx, campaignID, director, id, UpdatePlayerGroupInput{Name: patch.Of(name)})
}

// SetMembers implements PlayerGroupService. A nil list empties the group.
func (s *playerGroupService) SetMembers(ctx context.Context, campaignID string, director bool, id string, userIDs []string) (*PlayerGroup, error) {
	if userIDs == nil {
		userIDs = []string{}
	}
	return s.Update(ctx, campaignID, director, id, UpdatePlayerGroupInput{UserIDs: patch.Of(userIDs)})
}

// Delete implements PlayerGroupService.
func (s *playerGroupService) Delete(ctx context.Context, campaignID string, director bool, id string) error {
	if err := requireDirector(director); err != nil {
		return err
	}
	return s.repo.Delete(ctx, campaignID, id)
}

// ResolveMembers implements PlayerGroupService.
func (s *playerGroupService) ResolveMembers(ctx context.Context, campaignID, groupID string) ([]string, bool, error) {
	g, err := s.repo.Get(ctx, campaignID, groupID)
	if err != nil {
		if ae, ok := err.(*apperror.AppError); ok && ae.Code == 404 {
			return nil, false, nil
		}
		return nil, false, err
	}
	current, err := s.currentMembers(ctx, campaignID)
	if err != nil {
		return nil, true, err
	}
	out := make([]string, 0, len(g.UserIDs))
	for _, id := range g.UserIDs {
		if current[id] {
			out = append(out, id)
		}
	}
	return out, true, nil
}

// ListResolved implements PlayerGroupService.
func (s *playerGroupService) ListResolved(ctx context.Context, campaignID string) ([]PlayerGroup, error) {
	groups, err := s.repo.List(ctx, campaignID)
	if err != nil || len(groups) == 0 {
		return groups, err
	}
	current, err := s.currentMembers(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	for i := range groups {
		kept := make([]string, 0, len(groups[i].UserIDs))
		for _, id := range groups[i].UserIDs {
			if current[id] {
				kept = append(kept, id)
			}
		}
		groups[i].UserIDs = kept
	}
	return groups, nil
}
