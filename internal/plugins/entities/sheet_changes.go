package entities

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/changesource"
)

// sheet_changes.go is the review queue for a number a player changes on
// their own hero in Foundry that the game system keeps for the Director
// during play (its play block says edit "gm"). The web door never lets a
// player write such a number, so Foundry gets the same answer: the stored
// value stays, the change waits here, and a Director's yes stores it through
// the ordinary entity update (which publishes it to Foundry like any edit)
// while a no leaves the number as it is.
//
// Only numbers a system declares are held. A field with no play block, or one
// the owner may change in play, is written as before, so a table's hit points
// and counters keep flowing.

// Statuses of a sheet change request.
const (
	SheetChangeWaiting    = "waiting"
	SheetChangeApproved   = "approved"
	SheetChangeTurnedDown = "turned_down"
	// SheetChangeReplaced marks a waiting request a newer change to the same
	// field of the same hero took the place of.
	SheetChangeReplaced = "replaced"
)

// SheetReasonForReview is what Foundry is told for a held key.
const SheetReasonForReview = "sent to your GM for review"

// sheetChangeMaxWaiting bounds the Directors' list, so a flood of changes
// across many fields cannot make the page unbounded.
const sheetChangeMaxWaiting = 200

// SheetReviewKeys returns the keys of patch that are for a Director's review
// rather than stored when a claimed player writes them: a field of the
// category whose play block leaves it to the Director, or a money field
// (money, by key) the system does not let the owner change, with a value that
// is not what the hero already stores. Picks, GM-only fields and the numbers
// a system lets the owner change are never in it: each has its own rule.
func SheetReviewKeys(entity *Entity, patch map[string]any, typeFields []FieldDefinition, money map[string]bool) map[string]any {
	var out map[string]any
	add := func(k string, v any) {
		if out == nil {
			out = map[string]any{}
		}
		out[k] = v
	}
	declared := make(map[string]bool, len(typeFields))
	for i := range typeFields {
		f := &typeFields[i]
		declared[f.Key] = true
		v, sent := patch[f.Key]
		if !sent || !sheetReviewField(f, money) || sentBackUnchanged(entity, f.Key, v) {
			continue
		}
		add(f.Key, v)
	}
	// A money key the category does not declare is one the website refuses an
	// owner outright, and the sync may still accept it from the game system's
	// preset, so it waits for review too.
	for k, v := range patch {
		if money[k] && !declared[k] && !sentBackUnchanged(entity, k, v) {
			add(k, v)
		}
	}
	return out
}

// sheetReviewField reports whether a claimed owner's write to f waits for a
// Director. It is the part of "the web door refuses it" that a table expects
// the Director to hold: a field the system marks "gm", or a money field that
// is not an owner's play number. The door refuses every other number too, but
// Foundry writes those during play (hit points, level), so they flow as before.
func sheetReviewField(f *FieldDefinition, money map[string]bool) bool {
	if f == nil || f.GMOnly {
		return false
	}
	if f.Play != nil && f.Play.Edit == playEditGM {
		return true
	}
	ownerPlay := f.Play != nil && f.Play.Edit == playEditOwner
	return money[f.Key] && !ownerPlay
}

// SheetChange is one request waiting for, or answered by, a Director.
type SheetChange struct {
	ID         int64
	CampaignID string
	EntityID   string
	EntityName string
	FieldKey   string
	FieldLabel string
	UserID     string
	PlayerName string
	// Old is the value the hero stored when the change was asked for; New is
	// what the player set. Either may be nil (an empty field).
	Old, New  any
	Status    string
	CreatedAt time.Time
}

// FieldLabelOrKey is the field's label, its key when it has none.
func (c SheetChange) FieldLabelOrKey() string {
	if l := strings.TrimSpace(c.FieldLabel); l != "" {
		return l
	}
	return capitalFirst(c.FieldKey)
}

// Line is the request as a Director reads it.
func (c SheetChange) Line() string {
	who := strings.TrimSpace(c.PlayerName)
	if who == "" {
		who = "A player"
	}
	return fmt.Sprintf("%s changed %s on %s from %s to %s in Foundry", who, c.FieldLabelOrKey(), c.EntityName, sheetValueText(c.Old), sheetValueText(c.New))
}

// sheetValueText writes a stored value for a sentence.
func sheetValueText(v any) string {
	if v == nil {
		return "empty"
	}
	if n, ok := playNumber(v); ok {
		return playNumberText(n)
	}
	if s, ok := v.(string); ok {
		if strings.TrimSpace(s) == "" {
			return "empty"
		}
		return s
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// SheetChangeStore owns the sheet_change_requests table.
type SheetChangeStore interface {
	// File stores a waiting request, moving the waiting one for the same hero
	// and field to replaced in the same transaction.
	File(ctx context.Context, c *SheetChange) error
	// Get returns one request of the campaign; apperror not-found when absent.
	Get(ctx context.Context, campaignID string, id int64) (*SheetChange, error)
	// Waiting lists the campaign's waiting requests, oldest first.
	Waiting(ctx context.Context, campaignID string) ([]SheetChange, error)
	// CountWaiting counts every waiting request of the campaign, uncapped.
	CountWaiting(ctx context.Context, campaignID string) (int, error)
	// Decide moves a waiting request to status and reports whether it did
	// (false when it was no longer waiting).
	Decide(ctx context.Context, campaignID string, id int64, status, by string, at time.Time) (bool, error)
	// Reopen puts a request this call decided back to waiting, after its
	// write failed.
	Reopen(ctx context.Context, campaignID string, id int64) error
}

// SheetFieldWriter is the entity update an approved change goes through, so
// it is stored, observed and published exactly like any other field edit.
type SheetFieldWriter interface {
	GetByID(ctx context.Context, id string) (*Entity, error)
	MergeFields(ctx context.Context, entityID string, patch map[string]any) error
}

// SheetChangeService files, lists and answers sheet change requests.
type SheetChangeService struct {
	store  SheetChangeStore
	writer SheetFieldWriter
	now    func() time.Time
	money  map[string]bool
}

// SetMoneyKeys names the fields that hold a hero's money (the keys the shop
// spends from), so a player's change to one waits for review unless the game
// system lets the owner change it.
func (s *SheetChangeService) SetMoneyKeys(keys []string) {
	s.money = make(map[string]bool, len(keys))
	for _, k := range keys {
		s.money[k] = true
	}
}

// ReviewKeys is SheetReviewKeys with the service's money fields.
func (s *SheetChangeService) ReviewKeys(entity *Entity, patch map[string]any, typeFields []FieldDefinition) map[string]any {
	return SheetReviewKeys(entity, patch, typeFields, s.money)
}

// NewSheetChangeService wires the service.
func NewSheetChangeService(store SheetChangeStore, writer SheetFieldWriter) *SheetChangeService {
	return &SheetChangeService{store: store, writer: writer, now: time.Now}
}

// File records one waiting request for each held key of one write, keyed to
// the hero's stored value now. A newer request for the same field replaces
// the older one. It returns the keys filed; one that could not be stored is
// logged and left out, so the caller can say it was not filed.
func (s *SheetChangeService) File(ctx context.Context, entity *Entity, userID, playerName string, held map[string]any, typeFields []FieldDefinition) []string {
	if s == nil || entity == nil {
		return nil
	}
	label := map[string]string{}
	for _, f := range typeFields {
		label[f.Key] = fieldName(f)
	}
	keys := make([]string, 0, len(held))
	for k := range held {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var filed []string
	for _, k := range keys {
		c := &SheetChange{
			CampaignID: entity.CampaignID, EntityID: entity.ID, EntityName: entity.Name,
			FieldKey: k, FieldLabel: cmp.Or(label[k], k), UserID: userID, PlayerName: playerName,
			Old: entity.FieldsData[k], New: held[k],
		}
		if err := s.store.File(ctx, c); err != nil {
			slog.Warn("sheet change not filed", slog.String("entity_id", entity.ID), slog.String("field", k), slog.Any("error", err))
			continue
		}
		filed = append(filed, k)
	}
	return filed
}

// Waiting lists what waits for a Director.
func (s *SheetChangeService) Waiting(ctx context.Context, campaignID string) ([]SheetChange, error) {
	return s.store.Waiting(ctx, campaignID)
}

// CountWaiting is how many requests wait for a Director, for the owner's
// Needs you.
func (s *SheetChangeService) CountWaiting(ctx context.Context, campaignID string) (int, error) {
	return s.store.CountWaiting(ctx, campaignID)
}

// Approve stores the player's number on the hero through the ordinary entity
// update and marks the request approved. The request is taken first, so two
// presses write once; a failed write puts it back to waiting.
func (s *SheetChangeService) Approve(ctx context.Context, campaignID string, id int64, by string) (*SheetChange, error) {
	c, err := s.store.Get(ctx, campaignID, id)
	if err != nil {
		return nil, err
	}
	// The request sets an absolute number, so it is only right while the hero
	// still holds the number it was asked from (a shop purchase in between
	// would otherwise be undone).
	hero, err := s.writer.GetByID(ctx, c.EntityID)
	if err != nil {
		return nil, err
	}
	if hero == nil || hero.CampaignID != campaignID {
		return nil, apperror.NewNotFound("character not found")
	}
	if !sameSheetValue(hero.FieldsData[c.FieldKey], c.Old) {
		return nil, apperror.NewConflict(fmt.Sprintf("%s changed since this was asked (it is now %s); turn this down and set the number on the sheet", c.FieldLabel, sheetValueText(hero.FieldsData[c.FieldKey])))
	}
	took, err := s.store.Decide(ctx, campaignID, id, SheetChangeApproved, by, s.now())
	if err != nil {
		return nil, err
	}
	if !took {
		return nil, apperror.NewConflict("that change was already answered")
	}
	wctx := changesource.With(ctx, changesource.Source{Kind: changesource.KindWeb, UserID: by})
	if err := s.writer.MergeFields(wctx, c.EntityID, map[string]any{c.FieldKey: c.New}); err != nil {
		if rerr := s.store.Reopen(ctx, campaignID, id); rerr != nil {
			slog.Warn("sheet change not reopened", slog.Int64("id", id), slog.Any("error", rerr))
		}
		return nil, err
	}
	return c, nil
}

// TurnDown answers a request no; the hero keeps its number.
func (s *SheetChangeService) TurnDown(ctx context.Context, campaignID string, id int64, by string) (*SheetChange, error) {
	c, err := s.store.Get(ctx, campaignID, id)
	if err != nil {
		return nil, err
	}
	took, err := s.store.Decide(ctx, campaignID, id, SheetChangeTurnedDown, by, s.now())
	if err != nil {
		return nil, err
	}
	if !took {
		return nil, apperror.NewConflict("that change was already answered")
	}
	return c, nil
}

type sheetChangeRepository struct{ db *sql.DB }

// NewSheetChangeRepository creates the MariaDB store for sheet changes.
func NewSheetChangeRepository(db *sql.DB) SheetChangeStore { return &sheetChangeRepository{db: db} }

func marshalSheetValue(v any) (sql.NullString, error) {
	if v == nil {
		return sql.NullString{}, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return sql.NullString{}, err
	}
	return sql.NullString{String: string(b), Valid: true}, nil
}

func unmarshalSheetValue(s sql.NullString) any {
	if !s.Valid {
		return nil
	}
	var v any
	if err := json.Unmarshal([]byte(s.String), &v); err != nil {
		return s.String
	}
	return v
}

func (r *sheetChangeRepository) File(ctx context.Context, c *SheetChange) error {
	oldV, err := marshalSheetValue(c.Old)
	if err != nil {
		return fmt.Errorf("encoding sheet change: %w", err)
	}
	newV, err := marshalSheetValue(c.New)
	if err != nil {
		return fmt.Errorf("encoding sheet change: %w", err)
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("filing sheet change: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx,
		`UPDATE sheet_change_requests SET status = 'replaced', decided_at = ? WHERE entity_id = ? AND field_key = ? AND status = 'waiting'`,
		time.Now().UTC(), c.EntityID, c.FieldKey); err != nil {
		return fmt.Errorf("replacing sheet change: %w", err)
	}
	res, err := tx.ExecContext(ctx,
		`INSERT INTO sheet_change_requests (campaign_id, entity_id, entity_name, field_key, field_label, user_id, player_name, old_value, new_value)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.CampaignID, c.EntityID, c.EntityName, c.FieldKey, c.FieldLabel, c.UserID, c.PlayerName, oldV, newV)
	if err != nil {
		return fmt.Errorf("storing sheet change: %w", err)
	}
	c.ID, _ = res.LastInsertId()
	c.Status = SheetChangeWaiting
	return tx.Commit()
}

const sheetChangeColumns = `id, campaign_id, entity_id, entity_name, field_key, field_label, user_id, player_name, old_value, new_value, status, created_at`

func scanSheetChange(s interface{ Scan(...any) error }) (SheetChange, error) {
	var c SheetChange
	var oldV, newV sql.NullString
	err := s.Scan(&c.ID, &c.CampaignID, &c.EntityID, &c.EntityName, &c.FieldKey, &c.FieldLabel, &c.UserID, &c.PlayerName, &oldV, &newV, &c.Status, &c.CreatedAt)
	c.Old, c.New = unmarshalSheetValue(oldV), unmarshalSheetValue(newV)
	return c, err
}

func (r *sheetChangeRepository) Get(ctx context.Context, campaignID string, id int64) (*SheetChange, error) {
	c, err := scanSheetChange(r.db.QueryRowContext(ctx,
		`SELECT `+sheetChangeColumns+` FROM sheet_change_requests WHERE campaign_id = ? AND id = ?`, campaignID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperror.NewNotFound("change not found")
	}
	if err != nil {
		return nil, fmt.Errorf("reading sheet change: %w", err)
	}
	return &c, nil
}

func (r *sheetChangeRepository) CountWaiting(ctx context.Context, campaignID string) (int, error) {
	var n int
	if err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sheet_change_requests WHERE campaign_id = ? AND status = 'waiting'`, campaignID).Scan(&n); err != nil {
		return 0, fmt.Errorf("counting sheet changes: %w", err)
	}
	return n, nil
}

func (r *sheetChangeRepository) Waiting(ctx context.Context, campaignID string) ([]SheetChange, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+sheetChangeColumns+` FROM sheet_change_requests WHERE campaign_id = ? AND status = 'waiting' ORDER BY created_at, id LIMIT ?`,
		campaignID, sheetChangeMaxWaiting)
	if err != nil {
		return nil, fmt.Errorf("listing sheet changes: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []SheetChange
	for rows.Next() {
		c, err := scanSheetChange(rows)
		if err != nil {
			return nil, fmt.Errorf("reading sheet change: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *sheetChangeRepository) Decide(ctx context.Context, campaignID string, id int64, status, by string, at time.Time) (bool, error) {
	res, err := r.db.ExecContext(ctx,
		`UPDATE sheet_change_requests SET status = ?, decided_by = ?, decided_at = ? WHERE campaign_id = ? AND id = ? AND status = 'waiting'`,
		status, by, at.UTC(), campaignID, id)
	if err != nil {
		return false, fmt.Errorf("answering sheet change: %w", err)
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

func (r *sheetChangeRepository) Reopen(ctx context.Context, campaignID string, id int64) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE sheet_change_requests SET status = 'waiting', decided_by = '', decided_at = NULL WHERE campaign_id = ? AND id = ? AND status = 'approved'`,
		campaignID, id)
	if err != nil {
		return fmt.Errorf("reopening sheet change: %w", err)
	}
	return nil
}

// sameSheetValue compares a stored value with one read back from JSON, where
// every number is a float64.
func sameSheetValue(a, b any) bool {
	if fa, ok := sheetNumber(a); ok {
		fb, ok := sheetNumber(b)
		return ok && fa == fb
	}
	if a == nil || b == nil {
		return isBlankSheetValue(a) && isBlankSheetValue(b)
	}
	return fmt.Sprint(a) == fmt.Sprint(b)
}

func isBlankSheetValue(v any) bool {
	s, isText := v.(string)
	return v == nil || (isText && strings.TrimSpace(s) == "")
}

// sheetNumber reads a number in any of the forms a sheet holds one.
func sheetNumber(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	}
	return 0, false
}

// SheetReviewValueOK reports whether v is a value a review may hold for the
// field key: a number field, or an undeclared money key, takes a number or
// nothing, so an approval can
// never store text where the shop reads a number.
func SheetReviewValueOK(typeFields []FieldDefinition, key string, v any) bool {
	if v == nil {
		return true
	}
	for i := range typeFields {
		if typeFields[i].Key != key {
			continue
		}
		if typeFields[i].Type != "number" {
			return true
		}
		_, ok := sheetNumber(v)
		return ok
	}
	// An undeclared key is only reviewed as money, which is a number.
	_, ok := sheetNumber(v)
	return ok
}
