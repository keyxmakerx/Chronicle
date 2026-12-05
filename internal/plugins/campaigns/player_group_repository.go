package campaigns

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/go-sql-driver/mysql"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

type playerGroupRepository struct{ db *sql.DB }

// NewPlayerGroupRepository returns the MariaDB player group store.
func NewPlayerGroupRepository(db *sql.DB) PlayerGroupRepository {
	return &playerGroupRepository{db: db}
}

const playerGroupCols = `id, campaign_id, name, user_ids, created_at, updated_at`

func scanPlayerGroup(sc interface{ Scan(...any) error }) (*PlayerGroup, error) {
	var g PlayerGroup
	var ids []byte
	if err := sc.Scan(&g.ID, &g.CampaignID, &g.Name, &ids, &g.CreatedAt, &g.UpdatedAt); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(ids, &g.UserIDs); err != nil {
		return nil, fmt.Errorf("decoding player group members: %w", err)
	}
	if g.UserIDs == nil {
		g.UserIDs = []string{}
	}
	return &g, nil
}

func isDuplicateName(err error) bool {
	var me *mysql.MySQLError
	return errors.As(err, &me) && me.Number == 1062
}

// List returns the campaign's groups by name.
func (r *playerGroupRepository) List(ctx context.Context, campaignID string) ([]PlayerGroup, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+playerGroupCols+` FROM campaign_player_groups WHERE campaign_id = ? ORDER BY name, id`, campaignID)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("listing player groups: %w", err))
	}
	defer rows.Close()
	out := []PlayerGroup{}
	for rows.Next() {
		g, err := scanPlayerGroup(rows)
		if err != nil {
			return nil, apperror.NewInternal(fmt.Errorf("reading player groups: %w", err))
		}
		out = append(out, *g)
	}
	if err := rows.Err(); err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("reading player groups: %w", err))
	}
	return out, nil
}

// Get reads one group of the campaign.
func (r *playerGroupRepository) Get(ctx context.Context, campaignID, id string) (*PlayerGroup, error) {
	g, err := scanPlayerGroup(r.db.QueryRowContext(ctx,
		`SELECT `+playerGroupCols+` FROM campaign_player_groups WHERE campaign_id = ? AND id = ?`, campaignID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperror.NewNotFound("that group does not exist")
	}
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("reading a player group: %w", err))
	}
	return g, nil
}

// Create counts and inserts in one statement; zero rows written means the
// campaign is at the limit.
func (r *playerGroupRepository) Create(ctx context.Context, g *PlayerGroup, limit int) error {
	ids, err := json.Marshal(nonNilStrings(g.UserIDs))
	if err != nil {
		return apperror.NewInternal(err)
	}
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO campaign_player_groups (id, campaign_id, name, user_ids)
		 SELECT ?, ?, ?, ? FROM DUAL
		 WHERE (SELECT COUNT(*) FROM campaign_player_groups WHERE campaign_id = ?) < ?`,
		g.ID, g.CampaignID, g.Name, string(ids), g.CampaignID, limit)
	if isDuplicateName(err) {
		return apperror.NewConflict("a group with that name already exists")
	}
	if err != nil {
		return apperror.NewInternal(fmt.Errorf("creating a player group: %w", err))
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return apperror.NewBadRequest(fmt.Sprintf("a campaign can have at most %d groups", limit))
	}
	return nil
}

// Update writes the changed parts in one statement. A group that is not the
// campaign's matches no row, which is told apart from "nothing changed" by
// reading it first.
func (r *playerGroupRepository) Update(ctx context.Context, campaignID, id string, name *string, userIDs *[]string) error {
	if _, err := r.Get(ctx, campaignID, id); err != nil {
		return err
	}
	set, args := "", []any{}
	if name != nil {
		set += "name = ?"
		args = append(args, *name)
	}
	if userIDs != nil {
		ids, err := json.Marshal(nonNilStrings(*userIDs))
		if err != nil {
			return apperror.NewInternal(err)
		}
		if set != "" {
			set += ", "
		}
		set += "user_ids = ?"
		args = append(args, string(ids))
	}
	if set == "" {
		return nil
	}
	args = append(args, campaignID, id)
	_, err := r.db.ExecContext(ctx,
		`UPDATE campaign_player_groups SET `+set+` WHERE campaign_id = ? AND id = ?`, args...)
	if isDuplicateName(err) {
		return apperror.NewConflict("a group with that name already exists")
	}
	if err != nil {
		return apperror.NewInternal(fmt.Errorf("updating a player group: %w", err))
	}
	return nil
}

// Delete removes one group of the campaign.
func (r *playerGroupRepository) Delete(ctx context.Context, campaignID, id string) error {
	res, err := r.db.ExecContext(ctx,
		`DELETE FROM campaign_player_groups WHERE campaign_id = ? AND id = ?`, campaignID, id)
	if err != nil {
		return apperror.NewInternal(fmt.Errorf("deleting a player group: %w", err))
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return apperror.NewNotFound("that group does not exist")
	}
	return nil
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
