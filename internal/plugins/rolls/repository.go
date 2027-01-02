package rolls

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// Repository owns the campaign_rolls, campaign_roll_settings and
// campaign_roll_member_dice tables. Which rolls a viewer may read is decided
// in the SQL of List, so a read for a player never selects another person's
// hidden roll.
type Repository interface {
	// DicePick returns a member's stored dice pick in a campaign, or the zero
	// pick when they have none.
	DicePick(ctx context.Context, campaignID, userID string) (DicePick, error)
	// SaveDicePick stores a member's pick; the zero pick removes the row. The
	// key is campaign and user together, so the write is only ever the
	// caller's own.
	SaveDicePick(ctx context.Context, campaignID, userID string, p DicePick) error
	// DicePicks is every current member's stored pick in a campaign, by user ID.
	DicePicks(ctx context.Context, campaignID string) (map[string]DicePick, error)
	// Insert adds a roll. A roll whose origin id is already recorded is not
	// added again: it returns that roll's id and duplicate=true.
	Insert(ctx context.Context, r Roll) (id string, duplicate bool, err error)
	// Get reads one roll with the hero it was made for and its bend mark,
	// which List never selects. found is false for another campaign's roll.
	Get(ctx context.Context, campaignID, id string) (r Roll, found bool, err error)
	// Bend writes a bend to a roll only if no card has bent it yet, and says
	// whether it did: false is a lost race, and nothing was written.
	Bend(ctx context.Context, campaignID, id string, a amendment) (bool, error)
	// List returns up to limit rolls the viewer may see, newest first, made
	// before the roll before (all when empty).
	List(ctx context.Context, campaignID string, v Viewer, before string, limit int) ([]Roll, error)
	// Search is List for a reader looking for something: rolls the viewer
	// may see, newest first, kept to the filter's day and roller name.
	Search(ctx context.Context, campaignID string, v Viewer, f Filter, limit int) ([]Roll, error)
	// Settings returns the campaign's dice settings: the stored row, or the
	// defaults (empty names, players may pick) when none was saved. Look is ""
	// until a Director sets it.
	Settings(ctx context.Context, campaignID string) (Settings, error)
	// SaveSettings writes s, but on an existing row only the named settings
	// (keys of the Settings JSON, e.g. "diceSet"), so concurrent changes to
	// different settings both land.
	SaveSettings(ctx context.Context, campaignID string, s Settings, changed []string) error
}

type repository struct {
	db *sql.DB
}

// NewRepository creates the MariaDB repository for rolls.
func NewRepository(db *sql.DB) Repository {
	return &repository{db: db}
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (r *repository) Insert(ctx context.Context, x Roll) (string, bool, error) {
	dice, err := json.Marshal(x.Dice)
	if err != nil {
		return "", false, apperror.NewInternal(fmt.Errorf("encode dice: %w", err))
	}
	look := ""
	if x.RollerDice != nil {
		b, err := json.Marshal(x.RollerDice)
		if err != nil {
			return "", false, apperror.NewInternal(fmt.Errorf("encode roller dice: %w", err))
		}
		look = string(b)
	}
	_, err = r.db.ExecContext(ctx, `INSERT INTO campaign_rolls
		(id, campaign_id, origin, origin_id, source, roller_id, roller_name, label, formula, dice, modifier, total, outcome, why, from_where, mode, roller_dice, character_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		x.ID, x.CampaignID, x.Origin, nullable(x.OriginID), x.Source, nullable(x.RollerID), x.RollerName, x.Label, x.Formula,
		string(dice), x.Modifier, x.Total, x.Outcome, x.Why, x.From, x.Mode, look, nullable(x.CharacterID), x.CreatedAt)
	var me *mysql.MySQLError
	if errors.As(err, &me) && me.Number == 1062 && x.OriginID != "" {
		var id string
		if err := r.db.QueryRowContext(ctx, `SELECT id FROM campaign_rolls WHERE campaign_id = ? AND origin = ? AND origin_id = ?`,
			x.CampaignID, x.Origin, x.OriginID).Scan(&id); err != nil {
			return "", false, apperror.NewInternal(fmt.Errorf("find recorded roll: %w", err))
		}
		return id, true, nil
	}
	if err != nil {
		return "", false, apperror.NewInternal(fmt.Errorf("insert roll: %w", err))
	}
	return x.ID, false, nil
}

// visibleTo is the audience rule as SQL, mirroring Service's audience: public
// rolls are everyone's; a Director also sees Director-only and blind rolls;
// the roller sees their own rolls of any mode (a blind one as a stub, which
// the service makes). Nobody else ever sees someone's self roll.
const visibleTo = `(mode = 'public' OR roller_id = ? OR (? AND mode IN ('gm', 'blind')))`

func (r *repository) List(ctx context.Context, campaignID string, v Viewer, before string, limit int) ([]Roll, error) {
	args := []any{campaignID, v.UserID, v.Director}
	q := rollSelect + visibleTo
	if before != "" {
		q += ` AND (created_at, id) < (SELECT created_at, id FROM campaign_rolls WHERE campaign_id = ? AND id = ?)`
		args = append(args, campaignID, before)
	}
	q += ` ORDER BY created_at DESC, id DESC LIMIT ?`
	args = append(args, limit)
	return r.queryRolls(ctx, campaignID, q, args)
}

// likeEscaper keeps a name search from reading % and _ as wildcards; ! is the
// escape character because a backslash is itself escaped inside a SQL string.
var likeEscaper = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")

func (r *repository) Search(ctx context.Context, campaignID string, v Viewer, f Filter, limit int) ([]Roll, error) {
	args := []any{campaignID, v.UserID, v.Director}
	q := rollSelect + visibleTo
	if !f.Day.IsZero() {
		day := time.Date(f.Day.Year(), f.Day.Month(), f.Day.Day(), 0, 0, 0, 0, time.UTC)
		q += ` AND created_at >= ? AND created_at < ?`
		args = append(args, day, day.AddDate(0, 0, 1))
	}
	if !f.From.IsZero() && !f.To.IsZero() {
		q += ` AND created_at >= ? AND created_at < ?`
		args = append(args, f.From.UTC(), f.To.UTC())
	}
	if f.Who != "" {
		q += ` AND roller_name LIKE ? ESCAPE '!'`
		args = append(args, "%"+likeEscaper.Replace(f.Who)+"%")
	}
	q += ` ORDER BY created_at DESC, id DESC LIMIT ?`
	args = append(args, limit)
	return r.queryRolls(ctx, campaignID, q, args)
}

// rollSelect is the columns a log read takes, up to the audience rule.
const rollSelect = `SELECT id, origin, COALESCE(origin_id, ''), source, COALESCE(roller_id, ''), roller_name, label, formula, dice,
		modifier, total, outcome, why, from_where, mode, roller_dice, bent_note, created_at
		FROM campaign_rolls WHERE campaign_id = ? AND `

func (r *repository) queryRolls(ctx context.Context, campaignID, q string, args []any) ([]Roll, error) {
	rows, err := r.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("list rolls: %w", err))
	}
	defer func() { _ = rows.Close() }()
	var out []Roll
	for rows.Next() {
		x := Roll{CampaignID: campaignID}
		var dice, look string
		if err := rows.Scan(&x.ID, &x.Origin, &x.OriginID, &x.Source, &x.RollerID, &x.RollerName, &x.Label, &x.Formula, &dice,
			&x.Modifier, &x.Total, &x.Outcome, &x.Why, &x.From, &x.Mode, &look, &x.Bent, &x.CreatedAt); err != nil {
			return nil, apperror.NewInternal(fmt.Errorf("scan roll: %w", err))
		}
		// A row whose dice can't be read still shows its total.
		_ = json.Unmarshal([]byte(dice), &x.Dice)
		// An unreadable look is thrown in the campaign's dice, like an old row.
		if look != "" {
			var l DiceLook
			if json.Unmarshal([]byte(look), &l) == nil {
				x.RollerDice = &l
			}
		}
		x.CreatedAt = x.CreatedAt.UTC()
		out = append(out, x)
	}
	if err := rows.Err(); err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("list rolls: %w", err))
	}
	return out, nil
}

func (r *repository) Get(ctx context.Context, campaignID, id string) (Roll, bool, error) {
	x := Roll{CampaignID: campaignID}
	var dice, look, before string
	var bentAt sql.NullTime
	err := r.db.QueryRowContext(ctx, `SELECT id, origin, COALESCE(origin_id, ''), source, COALESCE(roller_id, ''), roller_name, label, formula, dice,
		modifier, total, outcome, why, from_where, mode, roller_dice, COALESCE(character_id, ''), bent_note, bent_at, COALESCE(bent_by_copy, ''), COALESCE(bent_before, ''), created_at
		FROM campaign_rolls WHERE campaign_id = ? AND id = ?`, campaignID, id).
		Scan(&x.ID, &x.Origin, &x.OriginID, &x.Source, &x.RollerID, &x.RollerName, &x.Label, &x.Formula, &dice,
			&x.Modifier, &x.Total, &x.Outcome, &x.Why, &x.From, &x.Mode, &look, &x.CharacterID, &x.Bent, &bentAt, &x.BentByCopy, &before, &x.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Roll{}, false, nil
	}
	if err != nil {
		return Roll{}, false, apperror.NewInternal(fmt.Errorf("read roll: %w", err))
	}
	// Dice that cannot be read leave a roll a bend refuses, never one it guesses at.
	_ = json.Unmarshal([]byte(dice), &x.Dice)
	if look != "" {
		var l DiceLook
		if json.Unmarshal([]byte(look), &l) == nil {
			x.RollerDice = &l
		}
	}
	if before != "" {
		var b bentBefore
		if json.Unmarshal([]byte(before), &b) == nil {
			x.BentBefore = &b
		}
	}
	if bentAt.Valid {
		t := bentAt.Time.UTC()
		x.BentAt = &t
	}
	x.CreatedAt = x.CreatedAt.UTC()
	return x, true, nil
}

func (r *repository) Bend(ctx context.Context, campaignID, id string, a amendment) (bool, error) {
	dice, err := json.Marshal(a.Dice)
	if err != nil {
		return false, apperror.NewInternal(fmt.Errorf("encode dice: %w", err))
	}
	before, err := json.Marshal(a.Before)
	if err != nil {
		return false, apperror.NewInternal(fmt.Errorf("encode roll before bend: %w", err))
	}
	// bent_at IS NULL is the claim: of two bends at once the database lets
	// one update the row, and the other sees no row changed.
	res, err := r.db.ExecContext(ctx, `UPDATE campaign_rolls
		SET dice = ?, modifier = ?, total = ?, formula = ?, label = ?, bent_note = ?, bent_before = ?, bent_at = ?, bent_by_copy = ?
		WHERE campaign_id = ? AND id = ? AND bent_at IS NULL`,
		string(dice), a.Modifier, a.Total, a.Formula, a.Label, a.Note, string(before), a.At, a.ByCopy, campaignID, id)
	if err != nil {
		return false, apperror.NewInternal(fmt.Errorf("bend roll: %w", err))
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, apperror.NewInternal(fmt.Errorf("bend roll: %w", err))
	}
	return n == 1, nil
}

// settingsColumns maps each changeable setting to its column. SaveSettings
// builds its SQL only from this table, never from a caller's string.
var settingsColumns = map[string]string{
	"look": "look", "diceSet": "dice_set", "diceColour": "dice_colour",
	"critSucc": "crit_succ", "critFail": "crit_fail", "quality": "quality", "playersPick": "players_pick",
	"diceOffered": "dice_offered",
}

func (r *repository) Settings(ctx context.Context, campaignID string) (Settings, error) {
	s := Settings{PlayersPick: true, DiceOffered: []string{}}
	var offered string
	err := r.db.QueryRowContext(ctx, `SELECT look, dice_set, dice_colour, crit_succ, crit_fail, quality, players_pick, dice_offered
		FROM campaign_roll_settings WHERE campaign_id = ?`, campaignID).
		Scan(&s.Look, &s.DiceSet, &s.DiceColour, &s.CritSucc, &s.CritFail, &s.Quality, &s.PlayersPick, &offered)
	if errors.Is(err, sql.ErrNoRows) {
		return Settings{PlayersPick: true, DiceOffered: []string{}}, nil
	}
	if err != nil {
		return Settings{}, apperror.NewInternal(fmt.Errorf("read roll settings: %w", err))
	}
	if offered != "" {
		s.DiceOffered = strings.Split(offered, ",")
	}
	s.CritSucc, s.CritFail = currentCrits(s.CritSucc), currentCrits(s.CritFail)
	return s, nil
}

func (r *repository) SaveSettings(ctx context.Context, campaignID string, s Settings, changed []string) error {
	// The row is created from the whole merged value, but a conflict updates
	// only the columns this call changed, so two Directors changing different
	// settings at once don't undo each other.
	var updates []string
	for _, k := range changed {
		col, ok := settingsColumns[k]
		if !ok {
			return apperror.NewInternal(fmt.Errorf("save roll settings: unknown setting %q", k))
		}
		updates = append(updates, col+" = VALUES("+col+")")
	}
	if len(updates) == 0 {
		return nil
	}
	_, err := r.db.ExecContext(ctx, `INSERT INTO campaign_roll_settings
		(campaign_id, look, dice_set, dice_colour, crit_succ, crit_fail, quality, players_pick, dice_offered, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE `+strings.Join(updates, ", ")+`, updated_at = VALUES(updated_at)`,
		campaignID, s.Look, s.DiceSet, s.DiceColour, s.CritSucc, s.CritFail, s.Quality, s.PlayersPick, strings.Join(s.DiceOffered, ","), time.Now().UTC())
	if err != nil {
		return apperror.NewInternal(fmt.Errorf("save roll settings: %w", err))
	}
	return nil
}

func (r *repository) DicePick(ctx context.Context, campaignID, userID string) (DicePick, error) {
	var p DicePick
	err := r.db.QueryRowContext(ctx, `SELECT dice_set, dice_colour, crit_succ, crit_fail
		FROM campaign_roll_member_dice WHERE campaign_id = ? AND user_id = ?`, campaignID, userID).
		Scan(&p.Set, &p.Colour, &p.CritSucc, &p.CritFail)
	if errors.Is(err, sql.ErrNoRows) {
		return DicePick{}, nil
	}
	if err != nil {
		return DicePick{}, apperror.NewInternal(fmt.Errorf("read dice pick: %w", err))
	}
	p.CritSucc, p.CritFail = currentCrits(p.CritSucc), currentCrits(p.CritFail)
	return p, nil
}

func (r *repository) DicePicks(ctx context.Context, campaignID string) (map[string]DicePick, error) {
	// Only current members: leaving a campaign doesn't remove the pick's row,
	// and a connected app must not learn who used to play.
	rows, err := r.db.QueryContext(ctx, `SELECT d.user_id, d.dice_set, d.dice_colour, d.crit_succ, d.crit_fail
		FROM campaign_roll_member_dice d
		JOIN campaign_members m ON m.campaign_id = d.campaign_id AND m.user_id = d.user_id
		WHERE d.campaign_id = ?`, campaignID)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("list dice picks: %w", err))
	}
	defer rows.Close()
	out := map[string]DicePick{}
	for rows.Next() {
		var id string
		var p DicePick
		if err := rows.Scan(&id, &p.Set, &p.Colour, &p.CritSucc, &p.CritFail); err != nil {
			return nil, apperror.NewInternal(fmt.Errorf("scan dice pick: %w", err))
		}
		p.CritSucc, p.CritFail = currentCrits(p.CritSucc), currentCrits(p.CritFail)
		out[id] = p
	}
	if err := rows.Err(); err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("list dice picks: %w", err))
	}
	return out, nil
}

func (r *repository) SaveDicePick(ctx context.Context, campaignID, userID string, p DicePick) error {
	if p.IsZero() {
		if _, err := r.db.ExecContext(ctx, `DELETE FROM campaign_roll_member_dice WHERE campaign_id = ? AND user_id = ?`,
			campaignID, userID); err != nil {
			return apperror.NewInternal(fmt.Errorf("clear dice pick: %w", err))
		}
		return nil
	}
	if _, err := r.db.ExecContext(ctx, `INSERT INTO campaign_roll_member_dice
		(campaign_id, user_id, dice_set, dice_colour, crit_succ, crit_fail) VALUES (?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE dice_set = VALUES(dice_set), dice_colour = VALUES(dice_colour),
		crit_succ = VALUES(crit_succ), crit_fail = VALUES(crit_fail)`,
		campaignID, userID, p.Set, p.Colour, p.CritSucc, p.CritFail); err != nil {
		return apperror.NewInternal(fmt.Errorf("save dice pick: %w", err))
	}
	return nil
}
