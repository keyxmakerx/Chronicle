package campaigns

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/patch"
)

// CampaignRepository defines the data access contract for campaign operations.
// All SQL lives in the concrete implementation -- no SQL leaks out.
type CampaignRepository interface {
	// Campaign CRUD
	Create(ctx context.Context, campaign *Campaign) error
	FindByID(ctx context.Context, id string) (*Campaign, error)
	FindBySlug(ctx context.Context, slug string) (*Campaign, error)
	ListByUser(ctx context.Context, userID string, opts ListOptions) ([]Campaign, int, error)
	ListAll(ctx context.Context, opts ListOptions) ([]Campaign, int, error)
	SearchAll(ctx context.Context, opts AdminSearchOptions) ([]Campaign, error)
	CountBySystem(ctx context.Context, query string) ([]SystemCount, error)
	ListPublic(ctx context.Context, limit int) ([]Campaign, error)
	Update(ctx context.Context, campaign *Campaign) error
	// UpdateDetails writes only the columns it is given (nil leaves a column
	// alone), so a rename or a public/private flip cannot overwrite a
	// description saved a moment earlier somewhere else. The description is a
	// patch.Field because it has three states: absent keeps the column, null
	// clears it, a value replaces it.
	UpdateDetails(ctx context.Context, id string, name, slug *string, isPublic *bool, description patch.Field[string]) error
	// MoveToTrash marks a campaign deleted without removing anything; Undo is
	// RestoreFromTrash. See trash_repository.go.
	MoveToTrash(ctx context.Context, id, byUserID, byName string, at time.Time) error
	RestoreFromTrash(ctx context.Context, id string) error
	ListTrashed(ctx context.Context) ([]TrashedCampaign, error)
	ListPurgeDue(ctx context.Context, cutoff time.Time, all bool) ([]string, error)
	ClaimForPurge(ctx context.Context, id string, at, olderThan time.Time) (bool, error)
	// PurgeTrashed is the only hard delete of a campaign: it removes a row
	// that was trashed and claimed, and nothing else.
	PurgeTrashed(ctx context.Context, id string) error
	SlugExists(ctx context.Context, slug string) (bool, error)
	CountAll(ctx context.Context) (int, error)

	// Membership
	AddMember(ctx context.Context, member *CampaignMember) error
	RemoveMember(ctx context.Context, campaignID, userID string) error
	FindMember(ctx context.Context, campaignID, userID string) (*CampaignMember, error)
	ListMembers(ctx context.Context, campaignID string) ([]CampaignMember, error)
	// ListFirstMembers returns up to limit members of each of the given
	// campaigns that the viewer belongs to, in ListMembers' order.
	ListFirstMembers(ctx context.Context, viewerID string, campaignIDs []string, limit int) ([]CampaignMember, error)
	UpdateMemberRole(ctx context.Context, campaignID, userID string, role Role) error
	UpdateMemberCharacter(ctx context.Context, campaignID, userID string, characterEntityID *string) error
	FindOwnerMember(ctx context.Context, campaignID string) (*CampaignMember, error)

	// GetMemberNavPins returns a member's own pinned sidebar row keys, in the
	// order pinned; nil when they have none or are not a member.
	GetMemberNavPins(ctx context.Context, campaignID, userID string) ([]string, error)
	// SetMemberNavPins replaces a member's own pinned sidebar row keys; an
	// empty list clears them. It never touches another member's row.
	SetMemberNavPins(ctx context.Context, campaignID, userID string, pins []string) error

	// GetMemberLookPicks returns a member's own look picks in one campaign,
	// keyed by part. Whether a pick still counts is decided by the caller.
	GetMemberLookPicks(ctx context.Context, campaignID, userID string) (map[string]string, error)
	// SetMemberLookPick stores one pick; an empty value clears it. It only
	// ever touches the row of the campaign and user given.
	SetMemberLookPick(ctx context.Context, campaignID, userID, part, value string) error

	// Ownership transfer
	CreateTransfer(ctx context.Context, transfer *OwnershipTransfer) error
	FindTransferByToken(ctx context.Context, token string) (*OwnershipTransfer, error)
	FindTransferByCampaign(ctx context.Context, campaignID string) (*OwnershipTransfer, error)
	DeleteTransfer(ctx context.Context, id string) error
	// DeleteTransfersInvolving cancels every pending hand-over to or from the user.
	DeleteTransfersInvolving(ctx context.Context, userID string) error
	// DeleteTransfersInvolvingInCampaign cancels the pending hand-over in one
	// campaign if the user is on either side of it.
	DeleteTransfersInvolvingInCampaign(ctx context.Context, campaignID, userID string) error
	// DeletePendingInvites drops the campaign's unaccepted invites sent to the
	// user's email address.
	DeletePendingInvites(ctx context.Context, campaignID, userID string) error

	// ListOwnedByUser lists campaigns the user created or holds the owner
	// role in, archived ones included.
	ListOwnedByUser(ctx context.Context, userID string) ([]OwnedCampaign, error)
	// ListMemberCampaignIDs lists every campaign the user is a member of,
	// archived ones included.
	ListMemberCampaignIDs(ctx context.Context, userID string) ([]string, error)
	// ListOwnedMembershipIDs lists the campaigns where the user holds the
	// owner role now. Unlike ListOwnedByUser it ignores who created the
	// campaign, so someone who handed one over is not still its owner.
	ListOwnedMembershipIDs(ctx context.Context, userID string) ([]string, error)

	// UpdateBackdropPath updates only the backdrop_path column.
	UpdateBackdropPath(ctx context.Context, campaignID string, path *string) error

	// UpdateSettings updates only the settings JSON column.
	UpdateSettings(ctx context.Context, campaignID, settingsJSON string) error
	// UpdateSettingsKeys sets top-level settings keys to the given JSON
	// values (nil removes the key) and leaves every other key as stored.
	UpdateSettingsKeys(ctx context.Context, campaignID string, keys map[string]json.RawMessage) error

	// UpdateSidebarConfig updates only the sidebar_config JSON column.
	UpdateSidebarConfig(ctx context.Context, campaignID, configJSON string) error

	// UpdateDashboardLayout updates only the dashboard_layout JSON column.
	// Pass nil to revert to the hardcoded default dashboard.
	UpdateDashboardLayout(ctx context.Context, campaignID string, layoutJSON *string) error

	// UpdateOwnerDashboardLayout updates only the owner_dashboard_layout JSON column.
	// Pass nil to revert to the hardcoded default owner dashboard.
	UpdateOwnerDashboardLayout(ctx context.Context, campaignID string, layoutJSON *string) error

	// TransferOwnership atomically transfers campaign ownership from one user
	// to another within a database transaction.
	TransferOwnership(ctx context.Context, campaignID, fromUserID, toUserID string) error

	// OwnerPresence returns each listed campaign's owner and when they last
	// used the site.
	OwnerPresence(ctx context.Context, campaignIDs []string) (map[string]OwnerPresence, error)

	// ForceTransferOwnership is used by admins to take ownership. Atomically
	// demotes current owner to Scribe and sets the new owner.
	ForceTransferOwnership(ctx context.Context, campaignID, newOwnerID string) error

	// ArchiveCampaign sets the archived_at timestamp, making the campaign read-only.
	ArchiveCampaign(ctx context.Context, campaignID string) error

	// UnarchiveCampaign clears the archived_at timestamp, restoring write access.
	UnarchiveCampaign(ctx context.Context, campaignID string) error

	// SetJoinCode stores a shareable invite code for the campaign.
	SetJoinCode(ctx context.Context, campaignID, code string) error

	// ClearJoinCode removes the shareable invite code.
	ClearJoinCode(ctx context.Context, campaignID string) error

	// FindByJoinCode looks up a campaign by its shareable invite code.
	FindByJoinCode(ctx context.Context, code string) (*Campaign, error)
}

// campaignRepository implements CampaignRepository with MariaDB queries.
type campaignRepository struct {
	db *sql.DB
}

// NewCampaignRepository creates a new repository backed by the given DB pool.
func NewCampaignRepository(db *sql.DB) CampaignRepository {
	return &campaignRepository{db: db}
}

// --- Campaign CRUD ---

// Create inserts a new campaign row.
func (r *campaignRepository) Create(ctx context.Context, campaign *Campaign) error {
	query := `INSERT INTO campaigns (id, name, slug, description, is_public, settings, backdrop_path, sidebar_config, dashboard_layout, owner_dashboard_layout, created_by, created_at, updated_at)
	          VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

	_, err := r.db.ExecContext(ctx, query,
		campaign.ID, campaign.Name, campaign.Slug, campaign.Description, campaign.IsPublic,
		campaign.Settings, campaign.BackdropPath, campaign.SidebarConfig, campaign.DashboardLayout, campaign.OwnerDashboardLayout,
		campaign.CreatedBy, campaign.CreatedAt, campaign.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("inserting campaign: %w", err)
	}
	return nil
}

// FindByID retrieves a campaign by its UUID.
func (r *campaignRepository) FindByID(ctx context.Context, id string) (*Campaign, error) {
	query := `SELECT id, name, slug, description, is_public, settings, backdrop_path, sidebar_config, dashboard_layout, owner_dashboard_layout, created_by, created_at, updated_at, archived_at, join_code
	          FROM campaigns WHERE id = ? AND deleted_at IS NULL`

	c := &Campaign{}
	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&c.ID, &c.Name, &c.Slug, &c.Description, &c.IsPublic,
		&c.Settings, &c.BackdropPath, &c.SidebarConfig, &c.DashboardLayout, &c.OwnerDashboardLayout,
		&c.CreatedBy, &c.CreatedAt, &c.UpdatedAt, &c.ArchivedAt, &c.JoinCode,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperror.NewNotFound("campaign not found")
	}
	if err != nil {
		return nil, fmt.Errorf("querying campaign by id: %w", err)
	}
	return c, nil
}

// FindBySlug retrieves a campaign by its URL slug.
func (r *campaignRepository) FindBySlug(ctx context.Context, slug string) (*Campaign, error) {
	query := `SELECT id, name, slug, description, is_public, settings, backdrop_path, sidebar_config, dashboard_layout, owner_dashboard_layout, created_by, created_at, updated_at, archived_at, join_code
	          FROM campaigns WHERE slug = ? AND deleted_at IS NULL`

	c := &Campaign{}
	err := r.db.QueryRowContext(ctx, query, slug).Scan(
		&c.ID, &c.Name, &c.Slug, &c.Description, &c.IsPublic,
		&c.Settings, &c.BackdropPath, &c.SidebarConfig, &c.DashboardLayout, &c.OwnerDashboardLayout,
		&c.CreatedBy, &c.CreatedAt, &c.UpdatedAt, &c.ArchivedAt, &c.JoinCode,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperror.NewNotFound("campaign not found")
	}
	if err != nil {
		return nil, fmt.Errorf("querying campaign by slug: %w", err)
	}
	return c, nil
}

// ListByUser returns campaigns the user is a member of, ordered by most
// recently updated. Returns the campaigns and total count for pagination.
func (r *campaignRepository) ListByUser(ctx context.Context, userID string, opts ListOptions) ([]Campaign, int, error) {
	// Count total for pagination.
	countQuery := `SELECT COUNT(*) FROM campaigns c
	               INNER JOIN campaign_members cm ON cm.campaign_id = c.id
	               WHERE cm.user_id = ? AND c.archived_at IS NULL AND c.deleted_at IS NULL`
	var total int
	if err := r.db.QueryRowContext(ctx, countQuery, userID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("counting user campaigns: %w", err)
	}

	query := `SELECT c.id, c.name, c.slug, c.description, c.is_public,
	                 c.settings, c.backdrop_path, c.sidebar_config, c.dashboard_layout,
	                 c.owner_dashboard_layout, c.created_by, c.created_at, c.updated_at,
	                 c.archived_at, c.join_code
	          FROM campaigns c
	          INNER JOIN campaign_members cm ON cm.campaign_id = c.id
	          WHERE cm.user_id = ? AND c.archived_at IS NULL AND c.deleted_at IS NULL
	          ORDER BY c.updated_at DESC
	          LIMIT ? OFFSET ?`

	rows, err := r.db.QueryContext(ctx, query, userID, opts.PerPage, opts.Offset())
	if err != nil {
		return nil, 0, fmt.Errorf("listing user campaigns: %w", err)
	}
	defer rows.Close()

	var campaigns []Campaign
	for rows.Next() {
		var c Campaign
		if err := rows.Scan(
			&c.ID, &c.Name, &c.Slug, &c.Description, &c.IsPublic,
			&c.Settings, &c.BackdropPath, &c.SidebarConfig, &c.DashboardLayout, &c.OwnerDashboardLayout,
			&c.CreatedBy, &c.CreatedAt, &c.UpdatedAt, &c.ArchivedAt, &c.JoinCode,
		); err != nil {
			return nil, 0, fmt.Errorf("scanning campaign row: %w", err)
		}
		campaigns = append(campaigns, c)
	}
	return campaigns, total, rows.Err()
}

// ListAll returns all campaigns ordered by most recently updated. Admin only.
func (r *campaignRepository) ListAll(ctx context.Context, opts ListOptions) ([]Campaign, int, error) {
	countQuery := `SELECT COUNT(*) FROM campaigns WHERE deleted_at IS NULL`
	var total int
	if err := r.db.QueryRowContext(ctx, countQuery).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("counting all campaigns: %w", err)
	}

	query := `SELECT id, name, slug, description, is_public, settings, backdrop_path, sidebar_config, dashboard_layout, owner_dashboard_layout, created_by, created_at, updated_at, archived_at, join_code
	          FROM campaigns WHERE deleted_at IS NULL ORDER BY updated_at DESC LIMIT ? OFFSET ?`

	rows, err := r.db.QueryContext(ctx, query, opts.PerPage, opts.Offset())
	if err != nil {
		return nil, 0, fmt.Errorf("listing all campaigns: %w", err)
	}
	defer rows.Close()

	var campaigns []Campaign
	for rows.Next() {
		var c Campaign
		if err := rows.Scan(
			&c.ID, &c.Name, &c.Slug, &c.Description, &c.IsPublic,
			&c.Settings, &c.BackdropPath, &c.SidebarConfig, &c.DashboardLayout, &c.OwnerDashboardLayout,
			&c.CreatedBy, &c.CreatedAt, &c.UpdatedAt, &c.ArchivedAt, &c.JoinCode,
		); err != nil {
			return nil, 0, fmt.Errorf("scanning campaign row: %w", err)
		}
		campaigns = append(campaigns, c)
	}
	return campaigns, total, rows.Err()
}

// ListPublic returns public campaigns ordered by most recently updated.
// Used for the public landing page to showcase discoverable campaigns.
func (r *campaignRepository) ListPublic(ctx context.Context, limit int) ([]Campaign, error) {
	query := `SELECT id, name, slug, description, is_public, settings, backdrop_path, sidebar_config, dashboard_layout, owner_dashboard_layout, created_by, created_at, updated_at, archived_at, join_code
	          FROM campaigns WHERE is_public = 1 AND archived_at IS NULL AND deleted_at IS NULL
	          ORDER BY updated_at DESC LIMIT ?`

	rows, err := r.db.QueryContext(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("listing public campaigns: %w", err)
	}
	defer rows.Close()

	var campaigns []Campaign
	for rows.Next() {
		var c Campaign
		if err := rows.Scan(
			&c.ID, &c.Name, &c.Slug, &c.Description, &c.IsPublic,
			&c.Settings, &c.BackdropPath, &c.SidebarConfig, &c.DashboardLayout, &c.OwnerDashboardLayout,
			&c.CreatedBy, &c.CreatedAt, &c.UpdatedAt, &c.ArchivedAt, &c.JoinCode,
		); err != nil {
			return nil, fmt.Errorf("scanning public campaign row: %w", err)
		}
		campaigns = append(campaigns, c)
	}
	return campaigns, rows.Err()
}

// Update modifies an existing campaign's name, slug, description and public
// flag. Settings and sidebar config have writers of their own that change
// only what they mean to, so this one never writes back a copy it read.
func (r *campaignRepository) Update(ctx context.Context, campaign *Campaign) error {
	query := `UPDATE campaigns SET name = ?, slug = ?, description = ?, is_public = ?,
	          updated_at = NOW()
	          WHERE id = ?`

	result, err := r.db.ExecContext(ctx, query,
		campaign.Name, campaign.Slug, campaign.Description, campaign.IsPublic,
		campaign.ID,
	)
	if err != nil {
		return fmt.Errorf("updating campaign: %w", err)
	}

	rows, _ := result.RowsAffected()
	if rows == 0 {
		return apperror.NewNotFound("campaign not found")
	}
	return nil
}

// UpdateDetails sets just the named columns of one campaign.
func (r *campaignRepository) UpdateDetails(ctx context.Context, id string, name, slug *string, isPublic *bool, description patch.Field[string]) error {
	sets := []string{"updated_at = NOW()"}
	var args []any
	if name != nil {
		sets = append(sets, "name = ?")
		args = append(args, *name)
	}
	if slug != nil {
		sets = append(sets, "slug = ?")
		args = append(args, *slug)
	}
	if isPublic != nil {
		sets = append(sets, "is_public = ?")
		args = append(args, *isPublic)
	}
	if description.Present() {
		sets = append(sets, "description = ?")
		if v, ok := description.Get(); ok {
			args = append(args, v)
		} else {
			args = append(args, nil)
		}
	}
	args = append(args, id)
	result, err := r.db.ExecContext(ctx, `UPDATE campaigns SET `+strings.Join(sets, ", ")+` WHERE id = ?`, args...)
	if err != nil {
		return fmt.Errorf("updating campaign details: %w", err)
	}
	if rows, _ := result.RowsAffected(); rows == 0 {
		return apperror.NewNotFound("campaign not found")
	}
	return nil
}

// SlugExists returns true if a campaign with the given slug already exists.
func (r *campaignRepository) SlugExists(ctx context.Context, slug string) (bool, error) {
	var exists bool
	err := r.db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM campaigns WHERE slug = ?)`, slug,
	).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("checking slug existence: %w", err)
	}
	return exists, nil
}

// CountAll returns the total number of campaigns. Used for admin dashboard.
func (r *campaignRepository) CountAll(ctx context.Context) (int, error) {
	var count int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM campaigns WHERE deleted_at IS NULL`).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("counting campaigns: %w", err)
	}
	return count, nil
}

// UpdateBackdropPath updates only the backdrop_path for a campaign.
func (r *campaignRepository) UpdateBackdropPath(ctx context.Context, campaignID string, path *string) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE campaigns SET backdrop_path = ?, updated_at = NOW() WHERE id = ?`,
		path, campaignID,
	)
	if err != nil {
		return fmt.Errorf("updating backdrop path: %w", err)
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return apperror.NewNotFound("campaign not found")
	}
	return nil
}

// UpdateSettings updates only the settings JSON for a campaign.
func (r *campaignRepository) UpdateSettings(ctx context.Context, campaignID, settingsJSON string) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE campaigns SET settings = ?, updated_at = NOW() WHERE id = ?`,
		settingsJSON, campaignID,
	)
	if err != nil {
		return fmt.Errorf("updating settings: %w", err)
	}
	return r.changedOrExists(ctx, result, campaignID)
}

// settingsKeyPattern is the shape of a settings key; keys are spliced into
// JSON paths, so anything else is refused.
var settingsKeyPattern = regexp.MustCompile(`^[a-z0-9_]+$`)

// UpdateSettingsKeys changes the named keys in one statement on the stored
// JSON, so two writers changing different settings can't undo each other the
// way a read, edit and write of the whole object does. Stored settings that
// aren't valid JSON are treated as empty, as ParseSettings treats them.
func (r *campaignRepository) UpdateSettingsKeys(ctx context.Context, campaignID string, keys map[string]json.RawMessage) error {
	if len(keys) == 0 {
		return nil
	}
	names := make([]string, 0, len(keys))
	for k := range keys {
		if !settingsKeyPattern.MatchString(k) {
			return fmt.Errorf("invalid settings key %q", k)
		}
		names = append(names, k)
	}
	sort.Strings(names)
	expr := "CASE WHEN JSON_VALID(settings) THEN settings ELSE '{}' END"
	var args []any
	for _, k := range names {
		if keys[k] == nil {
			expr = "JSON_REMOVE(" + expr + ", '$." + k + "')"
		}
	}
	for _, k := range names {
		if v := keys[k]; v != nil {
			expr = "JSON_SET(" + expr + ", '$." + k + "', JSON_EXTRACT(?, '$'))"
			args = append(args, string(v))
		}
	}
	args = append(args, campaignID)
	result, err := r.db.ExecContext(ctx,
		`UPDATE campaigns SET settings = `+expr+`, updated_at = NOW() WHERE id = ?`, args...)
	if err != nil {
		return fmt.Errorf("updating settings: %w", err)
	}
	return r.changedOrExists(ctx, result, campaignID)
}

// changedOrExists turns an UPDATE that touched no row into "campaign not
// found" only when the campaign really is missing. MariaDB counts only rows
// it changed, so writing the value already stored within the same second
// affects nothing; that is a no-op, not a missing campaign.
func (r *campaignRepository) changedOrExists(ctx context.Context, result sql.Result, campaignID string) error {
	if rows, _ := result.RowsAffected(); rows > 0 {
		return nil
	}
	var one int
	err := r.db.QueryRowContext(ctx, `SELECT 1 FROM campaigns WHERE id = ?`, campaignID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return apperror.NewNotFound("campaign not found")
	}
	if err != nil {
		return fmt.Errorf("checking campaign: %w", err)
	}
	return nil
}

// UpdateSidebarConfig updates only the sidebar_config JSON for a campaign.
func (r *campaignRepository) UpdateSidebarConfig(ctx context.Context, campaignID, configJSON string) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE campaigns SET sidebar_config = ?, updated_at = NOW() WHERE id = ?`,
		configJSON, campaignID,
	)
	if err != nil {
		return fmt.Errorf("updating sidebar config: %w", err)
	}
	return r.changedOrExists(ctx, result, campaignID)
}

// UpdateDashboardLayout updates only the dashboard_layout JSON for a campaign.
// Pass nil to revert to the hardcoded default dashboard.
func (r *campaignRepository) UpdateDashboardLayout(ctx context.Context, campaignID string, layoutJSON *string) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE campaigns SET dashboard_layout = ?, updated_at = NOW() WHERE id = ?`,
		layoutJSON, campaignID,
	)
	if err != nil {
		return fmt.Errorf("updating dashboard layout: %w", err)
	}
	return r.changedOrExists(ctx, result, campaignID)
}

// UpdateOwnerDashboardLayout updates only the owner_dashboard_layout JSON for a campaign.
// Pass nil to revert to the hardcoded default owner dashboard.
func (r *campaignRepository) UpdateOwnerDashboardLayout(ctx context.Context, campaignID string, layoutJSON *string) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE campaigns SET owner_dashboard_layout = ?, updated_at = NOW() WHERE id = ?`,
		layoutJSON, campaignID,
	)
	if err != nil {
		return fmt.Errorf("updating owner dashboard layout: %w", err)
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return apperror.NewNotFound("campaign not found")
	}
	return nil
}

// --- Archive & Join Code ---

// ArchiveCampaign sets the archived_at timestamp, making the campaign read-only.
func (r *campaignRepository) ArchiveCampaign(ctx context.Context, campaignID string) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE campaigns SET archived_at = NOW(), updated_at = NOW() WHERE id = ? AND archived_at IS NULL`,
		campaignID,
	)
	if err != nil {
		return fmt.Errorf("archiving campaign: %w", err)
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return apperror.NewNotFound("campaign not found or already archived")
	}
	return nil
}

// UnarchiveCampaign clears the archived_at timestamp, restoring write access.
func (r *campaignRepository) UnarchiveCampaign(ctx context.Context, campaignID string) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE campaigns SET archived_at = NULL, updated_at = NOW() WHERE id = ? AND archived_at IS NOT NULL`,
		campaignID,
	)
	if err != nil {
		return fmt.Errorf("unarchiving campaign: %w", err)
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return apperror.NewNotFound("campaign not found or not archived")
	}
	return nil
}

// SetJoinCode stores a shareable invite code for the campaign.
func (r *campaignRepository) SetJoinCode(ctx context.Context, campaignID, code string) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE campaigns SET join_code = ?, updated_at = NOW() WHERE id = ?`,
		code, campaignID,
	)
	if err != nil {
		return fmt.Errorf("setting join code: %w", err)
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return apperror.NewNotFound("campaign not found")
	}
	return nil
}

// ClearJoinCode removes the shareable invite code.
func (r *campaignRepository) ClearJoinCode(ctx context.Context, campaignID string) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE campaigns SET join_code = NULL, updated_at = NOW() WHERE id = ?`,
		campaignID,
	)
	if err != nil {
		return fmt.Errorf("clearing join code: %w", err)
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return apperror.NewNotFound("campaign not found")
	}
	return nil
}

// FindByJoinCode looks up a campaign by its shareable invite code.
func (r *campaignRepository) FindByJoinCode(ctx context.Context, code string) (*Campaign, error) {
	query := `SELECT id, name, slug, description, is_public, settings, backdrop_path, sidebar_config, dashboard_layout, owner_dashboard_layout, created_by, created_at, updated_at, archived_at, join_code
	          FROM campaigns WHERE join_code = ? AND deleted_at IS NULL`

	c := &Campaign{}
	err := r.db.QueryRowContext(ctx, query, code).Scan(
		&c.ID, &c.Name, &c.Slug, &c.Description, &c.IsPublic,
		&c.Settings, &c.BackdropPath, &c.SidebarConfig, &c.DashboardLayout, &c.OwnerDashboardLayout,
		&c.CreatedBy, &c.CreatedAt, &c.UpdatedAt, &c.ArchivedAt, &c.JoinCode,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperror.NewNotFound("invalid or expired invite code")
	}
	if err != nil {
		return nil, fmt.Errorf("querying campaign by join code: %w", err)
	}
	return c, nil
}

// --- Membership ---

// AddMember inserts a new campaign membership row.
func (r *campaignRepository) AddMember(ctx context.Context, member *CampaignMember) error {
	query := `INSERT INTO campaign_members (campaign_id, user_id, role, joined_at)
	          VALUES (?, ?, ?, ?)`

	_, err := r.db.ExecContext(ctx, query,
		member.CampaignID, member.UserID, member.Role.String(), member.JoinedAt,
	)
	if err != nil {
		return fmt.Errorf("adding campaign member: %w", err)
	}
	return nil
}

// RemoveMember deletes a campaign membership row.
func (r *campaignRepository) RemoveMember(ctx context.Context, campaignID, userID string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("removing campaign member: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	result, err := tx.ExecContext(ctx,
		`DELETE FROM campaign_members WHERE campaign_id = ? AND user_id = ?`,
		campaignID, userID,
	)
	if err != nil {
		return fmt.Errorf("removing campaign member: %w", err)
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return apperror.NewNotFound("member not found")
	}

	// Page and tag sharing trusts a group row without asking whether its user
	// still belongs to the campaign, so a removed member's group rows go with
	// them: left behind, they kept every page shared with the group open to
	// the user as a visitor of a public campaign.
	if _, err := tx.ExecContext(ctx,
		`DELETE cgm FROM campaign_group_members cgm
		 JOIN campaign_groups cg ON cg.id = cgm.group_id
		 WHERE cg.campaign_id = ? AND cgm.user_id = ?`,
		campaignID, userID,
	); err != nil {
		return fmt.Errorf("removing member's group places: %w", err)
	}
	return tx.Commit()
}

// FindMember retrieves a user's membership with their display info.
func (r *campaignRepository) FindMember(ctx context.Context, campaignID, userID string) (*CampaignMember, error) {
	query := `SELECT cm.campaign_id, cm.user_id, cm.role, cm.character_entity_id, cm.joined_at,
	                 u.display_name, u.email, u.avatar_path, u.guest_campaign_id IS NOT NULL
	          FROM campaign_members cm
	          INNER JOIN users u ON u.id = cm.user_id
	          INNER JOIN campaigns c ON c.id = cm.campaign_id AND c.deleted_at IS NULL
	          WHERE cm.campaign_id = ? AND cm.user_id = ?`

	m := &CampaignMember{}
	var roleStr string
	err := r.db.QueryRowContext(ctx, query, campaignID, userID).Scan(
		&m.CampaignID, &m.UserID, &roleStr, &m.CharacterEntityID, &m.JoinedAt,
		&m.DisplayName, &m.Email, &m.AvatarPath, &m.IsGuest,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperror.NewNotFound("member not found")
	}
	if err != nil {
		return nil, fmt.Errorf("finding campaign member: %w", err)
	}
	m.Role = RoleFromString(roleStr)
	return m, nil
}

// memberCharacterID picks the character a member plays, for the member list.
// Heroes are given to players by setting the page's owner (claiming, and the
// Characters page's "Who plays whom"), so the page a member owns is the
// answer; of several, a playable one wins, then the most recently edited.
// The older per-member link is only a fallback for a member who owns none,
// and only while it points at a live page nobody else owns. Templates and
// adventures are never a character. Ordering by edit time means a member
// with two playable heroes can show the other after editing it.
// TODO(#2757): pick by a stable key.
const memberCharacterID = `COALESCE(
	(SELECT oe.id FROM entities oe
	  INNER JOIN entity_types oet ON oet.id = oe.entity_type_id
	  WHERE oe.campaign_id = cm.campaign_id AND oe.owner_user_id = cm.user_id
	    AND oe.deleted_at IS NULL AND oe.is_template = 0
	    AND (oet.preset_category IS NULL OR oet.preset_category <> 'adventures')
	  ORDER BY oe.playable DESC, oe.updated_at DESC, oe.id
	  LIMIT 1),
	(SELECT le.id FROM entities le
	  INNER JOIN entity_types lt ON lt.id = le.entity_type_id
	  WHERE le.id = cm.character_entity_id AND le.campaign_id = cm.campaign_id
	    AND le.deleted_at IS NULL AND le.is_template = 0
	    AND (lt.preset_category IS NULL OR lt.preset_category <> 'adventures')
	    AND (le.owner_user_id IS NULL OR le.owner_user_id = cm.user_id)))`

// ListFirstMembers returns up to limit members of each campaign the viewer
// belongs to, in ListMembers' order, in one query for the whole list. It reads
// no address and no character: other members may see neither.
func (r *campaignRepository) ListFirstMembers(ctx context.Context, viewerID string, campaignIDs []string, limit int) ([]CampaignMember, error) {
	if len(campaignIDs) == 0 {
		return nil, nil
	}
	args := []any{viewerID}
	for _, id := range campaignIDs {
		args = append(args, id)
	}
	args = append(args, limit)
	rows, err := r.db.QueryContext(ctx, `
		SELECT campaign_id, user_id, display_name, avatar_path FROM (
			SELECT cm.campaign_id, cm.user_id, u.display_name, u.avatar_path,
			       ROW_NUMBER() OVER (
			           PARTITION BY cm.campaign_id
			           ORDER BY FIELD(cm.role, 'owner', 'scribe', 'player'), u.display_name, u.id
			       ) AS place
			FROM campaign_members cm
			INNER JOIN campaign_members me ON me.campaign_id = cm.campaign_id AND me.user_id = ?
			INNER JOIN users u ON u.id = cm.user_id
			WHERE cm.campaign_id IN (?`+strings.Repeat(",?", len(campaignIDs)-1)+`)
		) ranked
		WHERE place <= ?
		ORDER BY campaign_id, place`, args...)
	if err != nil {
		return nil, fmt.Errorf("listing first members: %w", err)
	}
	defer rows.Close()
	var out []CampaignMember
	for rows.Next() {
		var m CampaignMember
		if err := rows.Scan(&m.CampaignID, &m.UserID, &m.DisplayName, &m.AvatarPath); err != nil {
			return nil, fmt.Errorf("scanning first member: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ListMembers returns all members of a campaign with their display info and
// the character each one plays (see memberCharacterID). The character is the
// owner's view; RedactMemberCharacters trims it for anyone else.
func (r *campaignRepository) ListMembers(ctx context.Context, campaignID string) ([]CampaignMember, error) {
	query := `SELECT cm.campaign_id, cm.user_id, cm.role, e.id, cm.joined_at,
	                 u.display_name, u.email, u.avatar_path, u.guest_campaign_id IS NOT NULL,
	                 e.name, COALESCE(e.visibility = 'default' AND e.is_private = 0, 0)
	          FROM campaign_members cm
	          INNER JOIN users u ON u.id = cm.user_id
	          INNER JOIN campaigns c ON c.id = cm.campaign_id AND c.deleted_at IS NULL
	          LEFT JOIN entities e ON e.id = ` + memberCharacterID + `
	          WHERE cm.campaign_id = ?
	          ORDER BY FIELD(cm.role, 'owner', 'scribe', 'player'), u.display_name`

	rows, err := r.db.QueryContext(ctx, query, campaignID)
	if err != nil {
		return nil, fmt.Errorf("listing campaign members: %w", err)
	}
	defer rows.Close()

	var members []CampaignMember
	for rows.Next() {
		var m CampaignMember
		var roleStr string
		if err := rows.Scan(
			&m.CampaignID, &m.UserID, &roleStr, &m.CharacterEntityID, &m.JoinedAt,
			&m.DisplayName, &m.Email, &m.AvatarPath, &m.IsGuest,
			&m.CharacterName, &m.CharacterShared,
		); err != nil {
			return nil, fmt.Errorf("scanning member row: %w", err)
		}
		if m.IsGuest {
			m.Email = ""
		}
		m.Role = RoleFromString(roleStr)
		members = append(members, m)
	}
	return members, rows.Err()
}

// UpdateMemberRole changes a member's role within a campaign.
func (r *campaignRepository) UpdateMemberRole(ctx context.Context, campaignID, userID string, role Role) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE campaign_members SET role = ? WHERE campaign_id = ? AND user_id = ?`,
		role.String(), campaignID, userID,
	)
	if err != nil {
		return fmt.Errorf("updating member role: %w", err)
	}

	rows, _ := result.RowsAffected()
	if rows == 0 {
		return apperror.NewNotFound("member not found")
	}
	return nil
}

// GetMemberNavPins returns a member's own pinned sidebar row keys.
func (r *campaignRepository) GetMemberNavPins(ctx context.Context, campaignID, userID string) ([]string, error) {
	var raw sql.NullString
	err := r.db.QueryRowContext(ctx,
		`SELECT nav_pins FROM campaign_members WHERE campaign_id = ? AND user_id = ?`,
		campaignID, userID,
	).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading member nav pins: %w", err)
	}
	if !raw.Valid || raw.String == "" {
		return nil, nil
	}
	var pins []string
	if err := json.Unmarshal([]byte(raw.String), &pins); err != nil {
		return nil, fmt.Errorf("decoding member nav pins: %w", err)
	}
	return pins, nil
}

// SetMemberNavPins replaces a member's own pinned sidebar row keys. The row
// is addressed by campaign and user together, so it can only ever be the
// caller's own. An unchanged value updates no rows, which is not an error.
func (r *campaignRepository) SetMemberNavPins(ctx context.Context, campaignID, userID string, pins []string) error {
	var value any
	if len(pins) > 0 {
		b, err := json.Marshal(pins)
		if err != nil {
			return fmt.Errorf("encoding member nav pins: %w", err)
		}
		value = string(b)
	}
	if _, err := r.db.ExecContext(ctx,
		`UPDATE campaign_members SET nav_pins = ? WHERE campaign_id = ? AND user_id = ?`,
		value, campaignID, userID,
	); err != nil {
		return fmt.Errorf("updating member nav pins: %w", err)
	}
	return nil
}

// GetMemberLookPicks returns a member's own look picks, keyed by part.
func (r *campaignRepository) GetMemberLookPicks(ctx context.Context, campaignID, userID string) (map[string]string, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT part, value FROM campaign_member_look_picks WHERE campaign_id = ? AND user_id = ?`,
		campaignID, userID)
	if err != nil {
		return nil, fmt.Errorf("reading member look picks: %w", err)
	}
	defer rows.Close()
	var out map[string]string
	for rows.Next() {
		var part, value string
		if err := rows.Scan(&part, &value); err != nil {
			return nil, fmt.Errorf("scanning member look pick: %w", err)
		}
		if out == nil {
			out = map[string]string{}
		}
		out[part] = value
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading member look picks: %w", err)
	}
	return out, nil
}

// SetMemberLookPick stores or clears one of a member's look picks. The key is
// campaign, user and part together, so the write can only be the caller's own.
func (r *campaignRepository) SetMemberLookPick(ctx context.Context, campaignID, userID, part, value string) error {
	if value == "" {
		if _, err := r.db.ExecContext(ctx,
			`DELETE FROM campaign_member_look_picks WHERE campaign_id = ? AND user_id = ? AND part = ?`,
			campaignID, userID, part); err != nil {
			return fmt.Errorf("clearing member look pick: %w", err)
		}
		return nil
	}
	if _, err := r.db.ExecContext(ctx,
		`INSERT INTO campaign_member_look_picks (campaign_id, user_id, part, value)
		 VALUES (?, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE value = VALUES(value)`,
		campaignID, userID, part, value); err != nil {
		return fmt.Errorf("storing member look pick: %w", err)
	}
	return nil
}

// UpdateMemberCharacter sets or clears the character entity assignment for a member.
func (r *campaignRepository) UpdateMemberCharacter(ctx context.Context, campaignID, userID string, characterEntityID *string) error {
	// The character must be a page of this campaign: the members list joins
	// it by id and shows its name to every member.
	if characterEntityID != nil && *characterEntityID != "" {
		var inCampaign bool
		if err := r.db.QueryRowContext(ctx,
			`SELECT EXISTS(SELECT 1 FROM entities WHERE id = ? AND campaign_id = ? AND deleted_at IS NULL)`,
			*characterEntityID, campaignID).Scan(&inCampaign); err != nil {
			return fmt.Errorf("checking member character: %w", err)
		}
		if !inCampaign {
			return apperror.NewNotFound("character not found")
		}
	}
	result, err := r.db.ExecContext(ctx,
		`UPDATE campaign_members SET character_entity_id = ? WHERE campaign_id = ? AND user_id = ?`,
		characterEntityID, campaignID, userID,
	)
	if err != nil {
		return fmt.Errorf("updating member character: %w", err)
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return apperror.NewNotFound("member not found")
	}
	return nil
}

// FindOwnerMember returns the member with role='owner' for a campaign.
func (r *campaignRepository) FindOwnerMember(ctx context.Context, campaignID string) (*CampaignMember, error) {
	query := `SELECT cm.campaign_id, cm.user_id, cm.role, cm.character_entity_id, cm.joined_at,
	                 u.display_name, u.email, u.avatar_path
	          FROM campaign_members cm
	          INNER JOIN users u ON u.id = cm.user_id
	          WHERE cm.campaign_id = ? AND cm.role = 'owner'`

	m := &CampaignMember{}
	var roleStr string
	err := r.db.QueryRowContext(ctx, query, campaignID).Scan(
		&m.CampaignID, &m.UserID, &roleStr, &m.CharacterEntityID, &m.JoinedAt,
		&m.DisplayName, &m.Email, &m.AvatarPath,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperror.NewNotFound("owner not found")
	}
	if err != nil {
		return nil, fmt.Errorf("finding campaign owner: %w", err)
	}
	m.Role = RoleFromString(roleStr)
	return m, nil
}

// --- Ownership Transfer ---

// CreateTransfer inserts a new pending ownership transfer.
func (r *campaignRepository) CreateTransfer(ctx context.Context, transfer *OwnershipTransfer) error {
	query := `INSERT INTO ownership_transfers (id, campaign_id, from_user_id, to_user_id, token, expires_at, created_at)
	          VALUES (?, ?, ?, ?, ?, ?, ?)`

	_, err := r.db.ExecContext(ctx, query,
		transfer.ID, transfer.CampaignID, transfer.FromUserID,
		transfer.ToUserID, transfer.Token, transfer.ExpiresAt, transfer.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("creating ownership transfer: %w", err)
	}
	return nil
}

// FindTransferByToken retrieves a pending transfer by its verification token.
func (r *campaignRepository) FindTransferByToken(ctx context.Context, token string) (*OwnershipTransfer, error) {
	query := `SELECT id, campaign_id, from_user_id, to_user_id, token, expires_at, created_at
	          FROM ownership_transfers WHERE token = ?`

	t := &OwnershipTransfer{}
	err := r.db.QueryRowContext(ctx, query, token).Scan(
		&t.ID, &t.CampaignID, &t.FromUserID, &t.ToUserID,
		&t.Token, &t.ExpiresAt, &t.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperror.NewNotFound("transfer not found")
	}
	if err != nil {
		return nil, fmt.Errorf("finding transfer by token: %w", err)
	}
	return t, nil
}

// FindTransferByCampaign retrieves the pending transfer for a campaign (if any).
func (r *campaignRepository) FindTransferByCampaign(ctx context.Context, campaignID string) (*OwnershipTransfer, error) {
	query := `SELECT id, campaign_id, from_user_id, to_user_id, token, expires_at, created_at
	          FROM ownership_transfers WHERE campaign_id = ?`

	t := &OwnershipTransfer{}
	err := r.db.QueryRowContext(ctx, query, campaignID).Scan(
		&t.ID, &t.CampaignID, &t.FromUserID, &t.ToUserID,
		&t.Token, &t.ExpiresAt, &t.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil // No pending transfer is not an error.
	}
	if err != nil {
		return nil, fmt.Errorf("finding transfer by campaign: %w", err)
	}
	return t, nil
}

// DeleteTransfer removes a pending transfer.
func (r *campaignRepository) DeleteTransfer(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM ownership_transfers WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("deleting transfer: %w", err)
	}
	return nil
}

// TransferOwnership atomically transfers campaign ownership from one user to
// another. Updates campaigns.created_by, swaps member roles, and removes the
// pending transfer row -- all within a single transaction.
func (r *campaignRepository) TransferOwnership(ctx context.Context, campaignID, fromUserID, toUserID string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning transfer tx: %w", err)
	}
	defer tx.Rollback()

	// Update campaign ownership.
	if _, err := tx.ExecContext(ctx,
		`UPDATE campaigns SET created_by = ? WHERE id = ?`,
		toUserID, campaignID,
	); err != nil {
		return fmt.Errorf("updating campaign owner: %w", err)
	}

	// Demote old owner to Scribe.
	if _, err := tx.ExecContext(ctx,
		`UPDATE campaign_members SET role = 'scribe' WHERE campaign_id = ? AND user_id = ?`,
		campaignID, fromUserID,
	); err != nil {
		return fmt.Errorf("demoting old owner: %w", err)
	}

	// Promote new owner. If they're already a member, update their role.
	// If not, insert a new membership row.
	res, err := tx.ExecContext(ctx,
		`UPDATE campaign_members SET role = 'owner' WHERE campaign_id = ? AND user_id = ?`,
		campaignID, toUserID,
	)
	if err != nil {
		return fmt.Errorf("promoting new owner: %w", err)
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		// New owner wasn't a member -- add them.
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO campaign_members (campaign_id, user_id, role, joined_at) VALUES (?, ?, 'owner', NOW())`,
			campaignID, toUserID,
		); err != nil {
			return fmt.Errorf("inserting new owner as member: %w", err)
		}
	}

	// Remove the pending transfer row.
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM ownership_transfers WHERE campaign_id = ?`,
		campaignID,
	); err != nil {
		return fmt.Errorf("cleaning up transfer: %w", err)
	}

	return tx.Commit()
}

// ForceTransferOwnership is used by admins to take ownership of a campaign.
// Atomically demotes the current owner to Scribe and sets the admin as the
// new owner. If the admin is already a member, their role is updated; if not,
// a new membership row is created.
func (r *campaignRepository) ForceTransferOwnership(ctx context.Context, campaignID, newOwnerID string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning force transfer tx: %w", err)
	}
	defer tx.Rollback()

	// Demote current owner to Scribe.
	if _, err := tx.ExecContext(ctx,
		`UPDATE campaign_members SET role = 'scribe' WHERE campaign_id = ? AND role = 'owner'`,
		campaignID,
	); err != nil {
		return fmt.Errorf("demoting current owner: %w", err)
	}

	// Set new owner on campaign.
	if _, err := tx.ExecContext(ctx,
		`UPDATE campaigns SET created_by = ? WHERE id = ?`,
		newOwnerID, campaignID,
	); err != nil {
		return fmt.Errorf("updating campaign created_by: %w", err)
	}

	// Upsert the new owner's membership.
	res, err := tx.ExecContext(ctx,
		`UPDATE campaign_members SET role = 'owner' WHERE campaign_id = ? AND user_id = ?`,
		campaignID, newOwnerID,
	)
	if err != nil {
		return fmt.Errorf("setting new owner role: %w", err)
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO campaign_members (campaign_id, user_id, role, joined_at) VALUES (?, ?, 'owner', NOW())`,
			campaignID, newOwnerID,
		); err != nil {
			return fmt.Errorf("inserting new owner member: %w", err)
		}
	}

	// Clean up any pending transfers since ownership was forcefully changed.
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM ownership_transfers WHERE campaign_id = ?`,
		campaignID,
	); err != nil {
		return fmt.Errorf("cleaning up transfers: %w", err)
	}

	return tx.Commit()
}

// --- Campaign Group Repository ---

// GroupRepository manages campaign groups and their memberships.
type GroupRepository interface {
	// CreateGroup creates a new campaign group. Returns the created group with its ID.
	CreateGroup(ctx context.Context, campaignID, name string, description *string) (*CampaignGroup, error)
	// ListGroups returns all groups for a campaign, ordered by name.
	ListGroups(ctx context.Context, campaignID string) ([]CampaignGroup, error)
	// GetGroup returns a single group by ID.
	GetGroup(ctx context.Context, groupID int) (*CampaignGroup, error)
	// UpdateGroup updates a group's name and description.
	UpdateGroup(ctx context.Context, groupID int, name string, description *string) error
	// DeleteGroup deletes a group and its memberships (cascade).
	DeleteGroup(ctx context.Context, groupID int) error
	// AddGroupMember adds a user to a group.
	AddGroupMember(ctx context.Context, groupID int, userID string) error
	// RemoveGroupMember removes a user from a group.
	RemoveGroupMember(ctx context.Context, groupID int, userID string) error
	// PruneNonMemberGroupRows deletes group rows of users no longer in the
	// group's campaign.
	PruneNonMemberGroupRows(ctx context.Context) (int64, error)
	// ListGroupMembers returns all members of a group with display info.
	ListGroupMembers(ctx context.Context, groupID int) ([]GroupMemberInfo, error)
}

// groupRepository implements GroupRepository with MariaDB queries.
type groupRepository struct {
	db *sql.DB
}

// NewGroupRepository creates a new group repository backed by the given DB pool.
func NewGroupRepository(db *sql.DB) GroupRepository {
	return &groupRepository{db: db}
}

// CreateGroup inserts a new group and returns it with the auto-generated ID.
func (r *groupRepository) CreateGroup(ctx context.Context, campaignID, name string, description *string) (*CampaignGroup, error) {
	result, err := r.db.ExecContext(ctx,
		`INSERT INTO campaign_groups (campaign_id, name, description) VALUES (?, ?, ?)`,
		campaignID, name, description,
	)
	if err != nil {
		return nil, fmt.Errorf("inserting campaign group: %w", err)
	}

	id, _ := result.LastInsertId()
	return &CampaignGroup{
		ID:          int(id),
		CampaignID:  campaignID,
		Name:        name,
		Description: description,
	}, nil
}

// ListGroups returns all groups for a campaign, ordered by name.
func (r *groupRepository) ListGroups(ctx context.Context, campaignID string) ([]CampaignGroup, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, campaign_id, name, description, created_at, updated_at
		 FROM campaign_groups WHERE campaign_id = ? ORDER BY name`,
		campaignID,
	)
	if err != nil {
		return nil, fmt.Errorf("listing campaign groups: %w", err)
	}
	defer rows.Close()

	var groups []CampaignGroup
	for rows.Next() {
		var g CampaignGroup
		if err := rows.Scan(&g.ID, &g.CampaignID, &g.Name, &g.Description, &g.CreatedAt, &g.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scanning campaign group: %w", err)
		}
		groups = append(groups, g)
	}
	return groups, rows.Err()
}

// GetGroup returns a single group by ID.
func (r *groupRepository) GetGroup(ctx context.Context, groupID int) (*CampaignGroup, error) {
	var g CampaignGroup
	err := r.db.QueryRowContext(ctx,
		`SELECT id, campaign_id, name, description, created_at, updated_at
		 FROM campaign_groups WHERE id = ?`, groupID,
	).Scan(&g.ID, &g.CampaignID, &g.Name, &g.Description, &g.CreatedAt, &g.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("finding campaign group: %w", err)
	}
	return &g, nil
}

// UpdateGroup updates a group's name and description.
func (r *groupRepository) UpdateGroup(ctx context.Context, groupID int, name string, description *string) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE campaign_groups SET name = ?, description = ? WHERE id = ?`,
		name, description, groupID,
	)
	if err != nil {
		return fmt.Errorf("updating campaign group: %w", err)
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		return fmt.Errorf("group not found")
	}
	return nil
}

// DeleteGroup deletes a group. Memberships cascade via FK.
func (r *groupRepository) DeleteGroup(ctx context.Context, groupID int) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM campaign_groups WHERE id = ?`, groupID)
	if err != nil {
		return fmt.Errorf("deleting campaign group: %w", err)
	}
	return nil
}

// AddGroupMember adds a user to a group. Ignores duplicates. Only a member of
// the group's campaign can be added: the row is written from the membership
// itself, so no check-then-write gap lets a non-member in.
func (r *groupRepository) AddGroupMember(ctx context.Context, groupID int, userID string) error {
	result, err := r.db.ExecContext(ctx,
		`INSERT IGNORE INTO campaign_group_members (group_id, user_id)
		 SELECT cg.id, cm.user_id
		 FROM campaign_groups cg
		 JOIN campaign_members cm ON cm.campaign_id = cg.campaign_id AND cm.user_id = ?
		 WHERE cg.id = ?`,
		userID, groupID,
	)
	if err != nil {
		return fmt.Errorf("adding group member: %w", err)
	}
	if n, _ := result.RowsAffected(); n > 0 {
		return nil
	}
	// Nothing written: either already in the group, or not a member.
	var inGroup bool
	if err := r.db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM campaign_group_members WHERE group_id = ? AND user_id = ?)`,
		groupID, userID,
	).Scan(&inGroup); err != nil {
		return fmt.Errorf("checking group member: %w", err)
	}
	if !inGroup {
		return apperror.NewBadRequest("only members of this campaign can be added to its groups")
	}
	return nil
}

// PruneNonMemberGroupRows deletes group rows whose user is no longer a member
// of the group's campaign, and returns how many it removed. Removal now takes
// these rows with it; this clears the ones left by removals before that.
func (r *groupRepository) PruneNonMemberGroupRows(ctx context.Context) (int64, error) {
	result, err := r.db.ExecContext(ctx,
		`DELETE cgm FROM campaign_group_members cgm
		 JOIN campaign_groups cg ON cg.id = cgm.group_id
		 LEFT JOIN campaign_members cm ON cm.campaign_id = cg.campaign_id AND cm.user_id = cgm.user_id
		 WHERE cm.user_id IS NULL`,
	)
	if err != nil {
		return 0, fmt.Errorf("pruning group rows of non-members: %w", err)
	}
	n, _ := result.RowsAffected()
	return n, nil
}

// RemoveGroupMember removes a user from a group.
func (r *groupRepository) RemoveGroupMember(ctx context.Context, groupID int, userID string) error {
	_, err := r.db.ExecContext(ctx,
		`DELETE FROM campaign_group_members WHERE group_id = ? AND user_id = ?`,
		groupID, userID,
	)
	if err != nil {
		return fmt.Errorf("removing group member: %w", err)
	}
	return nil
}

// ListGroupMembers returns all members of a group with display info from users table.
func (r *groupRepository) ListGroupMembers(ctx context.Context, groupID int) ([]GroupMemberInfo, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT cgm.user_id, u.display_name, IF(u.guest_campaign_id IS NULL, u.email, ''), cm.role, u.avatar_path
		 FROM campaign_group_members cgm
		 JOIN users u ON u.id = cgm.user_id
		 JOIN campaign_groups cg ON cg.id = cgm.group_id
		 JOIN campaign_members cm ON cm.campaign_id = cg.campaign_id AND cm.user_id = cgm.user_id
		 WHERE cgm.group_id = ?
		 ORDER BY u.display_name`,
		groupID,
	)
	if err != nil {
		return nil, fmt.Errorf("listing group members: %w", err)
	}
	defer rows.Close()

	var members []GroupMemberInfo
	for rows.Next() {
		var m GroupMemberInfo
		var roleStr string
		if err := rows.Scan(&m.UserID, &m.DisplayName, &m.Email, &roleStr, &m.AvatarPath); err != nil {
			return nil, fmt.Errorf("scanning group member: %w", err)
		}
		m.Role = RoleFromString(roleStr)
		members = append(members, m)
	}
	return members, rows.Err()
}

// DeleteTransfersInvolving cancels every pending hand-over to or from the user.
func (r *campaignRepository) DeleteTransfersInvolving(ctx context.Context, userID string) error {
	if _, err := r.db.ExecContext(ctx,
		`DELETE FROM ownership_transfers WHERE from_user_id = ? OR to_user_id = ?`, userID, userID); err != nil {
		return fmt.Errorf("deleting transfers: %w", err)
	}
	return nil
}

// DeleteTransfersInvolvingInCampaign cancels the campaign's pending hand-over
// when the user is its sender or recipient. Scoped to one campaign so leaving
// one table does not cancel hand-overs elsewhere.
func (r *campaignRepository) DeleteTransfersInvolvingInCampaign(ctx context.Context, campaignID, userID string) error {
	if _, err := r.db.ExecContext(ctx,
		`DELETE FROM ownership_transfers WHERE campaign_id = ? AND (from_user_id = ? OR to_user_id = ?)`,
		campaignID, userID, userID); err != nil {
		return fmt.Errorf("deleting campaign transfers: %w", err)
	}
	return nil
}

// DeletePendingInvites implements CampaignRepository.
func (r *campaignRepository) DeletePendingInvites(ctx context.Context, campaignID, userID string) error {
	if _, err := r.db.ExecContext(ctx,
		`DELETE i FROM campaign_invites i JOIN users u ON u.email = i.email
		  WHERE i.campaign_id = ? AND u.id = ? AND i.accepted_at IS NULL`,
		campaignID, userID); err != nil {
		return fmt.Errorf("deleting pending invites: %w", err)
	}
	return nil
}

// ListOwnedByUser lists campaigns the user created or holds the owner role
// in, archived ones included, with each one's member count.
func (r *campaignRepository) ListOwnedByUser(ctx context.Context, userID string) ([]OwnedCampaign, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT c.id, c.name, (SELECT COUNT(*) FROM campaign_members m WHERE m.campaign_id = c.id)
		   FROM campaigns c
		  WHERE c.created_by = ?
		     OR EXISTS (SELECT 1 FROM campaign_members cm
		                 WHERE cm.campaign_id = c.id AND cm.user_id = ? AND cm.role = 'owner')
		  ORDER BY c.name`, userID, userID)
	if err != nil {
		return nil, fmt.Errorf("listing owned campaigns: %w", err)
	}
	defer rows.Close()
	var out []OwnedCampaign
	for rows.Next() {
		var o OwnedCampaign
		if err := rows.Scan(&o.ID, &o.Name, &o.MemberCount); err != nil {
			return nil, fmt.Errorf("scanning owned campaign: %w", err)
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// ListMemberCampaignIDs lists every campaign the user is a member of.
func (r *campaignRepository) ListMemberCampaignIDs(ctx context.Context, userID string) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT campaign_id FROM campaign_members WHERE user_id = ?`, userID)
	if err != nil {
		return nil, fmt.Errorf("listing memberships: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scanning membership: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// OwnerPresence reads each campaign owner's last-seen time. Someone not seen
// since last-seen tracking began falls back to their last sign-in, then to
// when their account was made, so an old absence still counts.
func (r *campaignRepository) OwnerPresence(ctx context.Context, campaignIDs []string) (map[string]OwnerPresence, error) {
	out := make(map[string]OwnerPresence, len(campaignIDs))
	if len(campaignIDs) == 0 {
		return out, nil
	}
	args := make([]any, len(campaignIDs))
	for i, id := range campaignIDs {
		args[i] = id
	}
	rows, err := r.db.QueryContext(ctx,
		`SELECT c.id, u.id, u.display_name, COALESCE(u.last_seen_at, u.last_login_at, u.created_at)
		   FROM campaigns c
		   INNER JOIN users u ON u.id = c.created_by
		  WHERE c.id IN (?`+strings.Repeat(",?", len(campaignIDs)-1)+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("reading campaign owners: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id string
		var p OwnerPresence
		if err := rows.Scan(&id, &p.OwnerID, &p.OwnerName, &p.LastSeen); err != nil {
			return nil, fmt.Errorf("scanning campaign owner: %w", err)
		}
		out[id] = p
	}
	return out, rows.Err()
}

// ListOwnedMembershipIDs lists the campaigns where the user is the owner now.
func (r *campaignRepository) ListOwnedMembershipIDs(ctx context.Context, userID string) ([]string, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT campaign_id FROM campaign_members WHERE user_id = ? AND role = 'owner'`, userID)
	if err != nil {
		return nil, fmt.Errorf("listing owned memberships: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scanning owned membership: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
