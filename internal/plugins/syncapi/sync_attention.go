package syncapi

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// The sync problems that need the DM. A problem is open until a later
// success on the same thing closes it, or the DM settles it from Sync
// history. A clash keeps both versions of the page, what Foundry sent and
// what Chronicle held, so either can be brought back whichever side the
// module's rule kept.

// Kinds of open problem.
const (
	AttentionFailed = "failed" // a write Foundry made that Chronicle refused
	AttentionClash  = "clash"  // the same page changed in both places
)

// How a problem was settled.
const (
	ResolvedBySync    = "fixed_by_sync"  // a later call on the same thing worked
	ResolvedLeave     = "left"           // the DM said leave it
	ResolvedKeep      = "kept"           // the DM kept the version in place
	ResolvedChronicle = "used_chronicle" // the DM put Chronicle's version back
	ResolvedFoundry   = "used_foundry"   // the DM put Foundry's version back
)

// attentionRetention is how long a problem and its copies are kept.
const attentionRetention = 30 * 24 * time.Hour

// attentionListMax bounds one read of the open problems; the page says when
// there are more.
const attentionListMax = 50

// ClashCopy is one side's version of a page at the clash. A nil field was
// not part of the clash.
type ClashCopy struct {
	Name  *string `json:"name,omitempty"`
	Entry *string `json:"entry,omitempty"`
}

// AttentionItem is one open (or settled) sync problem.
type AttentionItem struct {
	ID           int64      `json:"id"`
	Kind         string     `json:"kind"`
	ResourceKind string     `json:"resourceKind,omitempty"`
	ResourceID   string     `json:"resourceId,omitempty"`
	ResourceName string     `json:"name"`
	Call         string     `json:"call,omitempty"`
	Status       string     `json:"status,omitempty"`
	Message      string     `json:"message,omitempty"`
	EventID      *int64     `json:"eventId,omitempty"`
	OpenedAt     time.Time  `json:"openedAt"`
	SeenAt       time.Time  `json:"seenAt"`
	Repeats      int        `json:"repeats"`
	Foundry      *ClashCopy `json:"foundry,omitempty"`
	Chronicle    *ClashCopy `json:"chronicle,omitempty"`
	ResolvedAt   *time.Time `json:"resolvedAt,omitempty"`
	Resolution   string     `json:"resolution,omitempty"`
}

// failedStatuses are the refusals that a retry will not fix. A 429 or a
// server error is tried again on its own and only clutters the list.
var failedStatuses = map[int]bool{400: true, 403: true, 404: true, 409: true, 422: true}

// attentionClashCall is the page save whose 409 the handler records as a
// clash, with both versions, instead of from the row.
const attentionClashCall = "PUT /entities/:entityID"

// opensAttention reports whether a history row opens a failed problem.
func opensAttention(ev SyncEvent) bool {
	if ev.OK || ev.ResourceID == "" {
		return false
	}
	if ev.ReportedBy == reportedByClient {
		// The module's own report of a clash it settled is not a failure.
		return ev.Status != "conflict" && ev.Direction != DirLink
	}
	code, err := strconv.Atoi(ev.Status)
	if err != nil || !failedStatuses[code] || !isWriteCall(ev.Call) {
		return false
	}
	// A level-up hold held by someone else is the hold working.
	if strings.Contains(ev.Call, "/levelup-hold") {
		return false
	}
	return !(code == 409 && ev.Call == attentionClashCall)
}

// closesAttention reports whether a history row shows the same call on the
// same thing working, which settles a failed problem by itself.
func closesAttention(ev SyncEvent) bool {
	return ev.OK && ev.ResourceID != "" && ev.Direction != DirLink
}

func isWriteCall(call string) bool {
	for _, m := range []string{"POST ", "PUT ", "PATCH ", "DELETE "} {
		if strings.HasPrefix(call, m) {
			return true
		}
	}
	return false
}

// Sides of a clash, and the state where both have moved on since.
const (
	SideChronicle = "chronicle"
	SideFoundry   = "foundry"
	SideNeither   = "neither"
)

// ClashKept says whose version the page holds now: Foundry's, Chronicle's,
// or neither when it has changed again since the clash. Only the fields the
// clash covered are compared.
func ClashKept(it *AttentionItem, curName, curEntry string) string {
	if it == nil || it.Foundry == nil || it.Chronicle == nil {
		return SideNeither
	}
	matches := func(c *ClashCopy) bool {
		if c.Name == nil && c.Entry == nil {
			return false
		}
		return (c.Name == nil || *c.Name == curName) && (c.Entry == nil || *c.Entry == curEntry)
	}
	switch {
	case matches(it.Foundry):
		return SideFoundry
	case matches(it.Chronicle):
		return SideChronicle
	}
	return SideNeither
}

// SyncAttentionRepository owns the sync_attention table.
type SyncAttentionRepository interface {
	// Open stores a problem, or counts it again on the open problem of the
	// same kind for the same call on the same thing. A clash replaces the
	// copies with the latest ones.
	Open(ctx context.Context, campaignID string, it *AttentionItem) (int64, error)
	// CloseFixed settles the open failed problems for this call on this
	// thing, returning how many.
	CloseFixed(ctx context.Context, campaignID, resourceID, call string, at time.Time) (int64, error)
	// ListOpen returns open problems newest first, without the copies.
	ListOpen(ctx context.Context, campaignID string, limit int) ([]AttentionItem, error)
	// CountOpen counts the open problems.
	CountOpen(ctx context.Context, campaignID string) (int, error)
	// Get returns one problem of this campaign with its copies.
	Get(ctx context.Context, campaignID string, id int64) (*AttentionItem, error)
	// Resolve settles an open problem. A problem already settled is a
	// conflict, so two DMs pressing at once settle it once.
	Resolve(ctx context.Context, campaignID string, id int64, userID, resolution string, at time.Time) error
	// Reopen undoes a settle whose write then failed, only while the
	// problem still carries that resolution.
	Reopen(ctx context.Context, campaignID string, id int64, resolution string) error
	// PruneOlderThan deletes problems settled, or last seen, before cutoff.
	PruneOlderThan(ctx context.Context, cutoff time.Time) (int64, error)
}

type syncAttentionRepo struct {
	db *sql.DB
}

// NewSyncAttentionRepository creates the MariaDB-backed repository.
func NewSyncAttentionRepository(db *sql.DB) SyncAttentionRepository {
	return &syncAttentionRepo{db: db}
}

const attentionCols = `id, kind, resource_kind, resource_id, resource_name, call_desc, status, message,
	event_id, opened_at, seen_at, repeats, resolved_at, resolution`

// Open counts a problem again when one of the same kind, call and thing is
// open, under a row lock so two reports at once make one problem.
func (r *syncAttentionRepo) Open(ctx context.Context, campaignID string, it *AttentionItem) (int64, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var id int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM sync_attention
		WHERE campaign_id = ? AND resolved_at IS NULL AND kind = ? AND resource_id = ? AND call_desc = ?
		ORDER BY id DESC LIMIT 1 FOR UPDATE`, campaignID, it.Kind, it.ResourceID, it.Call).Scan(&id)
	fName, fEntry, cName, cEntry := copyCols(it.Foundry), copyEntry(it.Foundry), copyCols(it.Chronicle), copyEntry(it.Chronicle)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		res, err := tx.ExecContext(ctx, `INSERT INTO sync_attention
			(campaign_id, kind, resource_kind, resource_id, resource_name, call_desc, status, message, event_id,
			 opened_at, seen_at, repeats, foundry_name, foundry_entry, chronicle_name, chronicle_entry)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,1,?,?,?,?)`,
			campaignID, truncate(it.Kind, 16), truncate(it.ResourceKind, 20), truncate(it.ResourceID, 64), truncate(it.ResourceName, 200), truncate(it.Call, 200),
			truncate(it.Status, 16), truncate(it.Message, 500), it.EventID, it.OpenedAt.UTC(), it.OpenedAt.UTC(),
			fName, fEntry, cName, cEntry)
		if err != nil {
			return 0, fmt.Errorf("insert sync problem: %w", err)
		}
		if id, err = res.LastInsertId(); err != nil {
			return 0, fmt.Errorf("sync problem id: %w", err)
		}
	case err != nil:
		return 0, fmt.Errorf("find open sync problem: %w", err)
	default:
		// The newest words and copies win; the problem keeps when it began.
		q := `UPDATE sync_attention SET repeats = repeats + 1, seen_at = ?, status = ?, message = ?,
			resource_name = IF(? = '', resource_name, ?), event_id = COALESCE(?, event_id)`
		args := []any{it.OpenedAt.UTC(), truncate(it.Status, 16), truncate(it.Message, 500),
			it.ResourceName, truncate(it.ResourceName, 200), it.EventID}
		if it.Kind == AttentionClash {
			q += `, foundry_name = ?, foundry_entry = ?, chronicle_name = ?, chronicle_entry = ?`
			args = append(args, fName, fEntry, cName, cEntry)
		}
		if _, err := tx.ExecContext(ctx, q+` WHERE id = ?`, append(args, id)...); err != nil {
			return 0, fmt.Errorf("count sync problem again: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit sync problem: %w", err)
	}
	return id, nil
}

func copyCols(c *ClashCopy) *string {
	if c == nil || c.Name == nil {
		return nil
	}
	v := truncate(*c.Name, 200)
	return &v
}

func copyEntry(c *ClashCopy) *string {
	if c == nil {
		return nil
	}
	return c.Entry
}

// CloseFixed settles only failed problems: a clash waits for the DM.
func (r *syncAttentionRepo) CloseFixed(ctx context.Context, campaignID, resourceID, call string, at time.Time) (int64, error) {
	res, err := r.db.ExecContext(ctx, `UPDATE sync_attention SET resolved_at = ?, resolution = ?
		WHERE campaign_id = ? AND resolved_at IS NULL AND kind = ? AND resource_id = ? AND call_desc = ?`,
		at.UTC(), ResolvedBySync, campaignID, AttentionFailed, resourceID, call)
	if err != nil {
		return 0, fmt.Errorf("close fixed sync problems: %w", err)
	}
	return res.RowsAffected()
}

// ListOpen returns open problems newest first, without the copies.
func (r *syncAttentionRepo) ListOpen(ctx context.Context, campaignID string, limit int) ([]AttentionItem, error) {
	if limit <= 0 || limit > attentionListMax {
		limit = attentionListMax
	}
	rows, err := r.db.QueryContext(ctx, `SELECT `+attentionCols+` FROM sync_attention
		WHERE campaign_id = ? AND resolved_at IS NULL ORDER BY seen_at DESC, id DESC LIMIT ?`, campaignID, limit)
	if err != nil {
		return nil, fmt.Errorf("list sync problems: %w", err)
	}
	defer rows.Close()
	var out []AttentionItem
	for rows.Next() {
		it, err := scanAttention(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, *it)
	}
	return out, rows.Err()
}

func scanAttention(scan func(...any) error, extra ...any) (*AttentionItem, error) {
	var it AttentionItem
	var eventID sql.NullInt64
	var resolvedAt sql.NullTime
	dst := append([]any{&it.ID, &it.Kind, &it.ResourceKind, &it.ResourceID, &it.ResourceName, &it.Call, &it.Status,
		&it.Message, &eventID, &it.OpenedAt, &it.SeenAt, &it.Repeats, &resolvedAt, &it.Resolution}, extra...)
	if err := scan(dst...); err != nil {
		return nil, fmt.Errorf("scan sync problem: %w", err)
	}
	if eventID.Valid {
		it.EventID = &eventID.Int64
	}
	if resolvedAt.Valid {
		t := resolvedAt.Time
		it.ResolvedAt = &t
	}
	return &it, nil
}

// CountOpen counts the open problems.
func (r *syncAttentionRepo) CountOpen(ctx context.Context, campaignID string) (int, error) {
	var n int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sync_attention WHERE campaign_id = ? AND resolved_at IS NULL`,
		campaignID).Scan(&n); err != nil {
		return 0, fmt.Errorf("count sync problems: %w", err)
	}
	return n, nil
}

// Get returns one problem of this campaign with its copies.
func (r *syncAttentionRepo) Get(ctx context.Context, campaignID string, id int64) (*AttentionItem, error) {
	var fName, fEntry, cName, cEntry sql.NullString
	row := r.db.QueryRowContext(ctx, `SELECT `+attentionCols+`, foundry_name, foundry_entry, chronicle_name, chronicle_entry
		FROM sync_attention WHERE campaign_id = ? AND id = ?`, campaignID, id)
	it, err := scanAttention(row.Scan, &fName, &fEntry, &cName, &cEntry)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperror.NewNotFound("sync problem not found")
		}
		return nil, err
	}
	it.Foundry, it.Chronicle = toCopy(fName, fEntry), toCopy(cName, cEntry)
	return it, nil
}

func toCopy(name, entry sql.NullString) *ClashCopy {
	if !name.Valid && !entry.Valid {
		return nil
	}
	c := &ClashCopy{}
	if name.Valid {
		c.Name = &name.String
	}
	if entry.Valid {
		c.Entry = &entry.String
	}
	return c
}

// Resolve settles an open problem once.
func (r *syncAttentionRepo) Resolve(ctx context.Context, campaignID string, id int64, userID, resolution string, at time.Time) error {
	res, err := r.db.ExecContext(ctx, `UPDATE sync_attention SET resolved_at = ?, resolved_by = ?, resolution = ?
		WHERE campaign_id = ? AND id = ? AND resolved_at IS NULL`, at.UTC(), userID, resolution, campaignID, id)
	if err != nil {
		return fmt.Errorf("settle sync problem: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 1 {
		return nil
	}
	if _, err := r.Get(ctx, campaignID, id); err != nil {
		return err
	}
	return apperror.NewConflict("this sync problem was already settled")
}

// Reopen puts a problem back on the list after its settle failed.
func (r *syncAttentionRepo) Reopen(ctx context.Context, campaignID string, id int64, resolution string) error {
	if _, err := r.db.ExecContext(ctx, `UPDATE sync_attention SET resolved_at = NULL, resolved_by = NULL, resolution = ''
		WHERE campaign_id = ? AND id = ? AND resolution = ?`, campaignID, id, resolution); err != nil {
		return fmt.Errorf("reopen sync problem: %w", err)
	}
	return nil
}

// PruneOlderThan deletes problems settled before cutoff, and open ones last
// seen before it. A problem still recurring stays; a quiet one and its
// copies go.
func (r *syncAttentionRepo) PruneOlderThan(ctx context.Context, cutoff time.Time) (int64, error) {
	c := cutoff.UTC()
	res, err := r.db.ExecContext(ctx, `DELETE FROM sync_attention
		WHERE resolved_at < ? OR (resolved_at IS NULL AND seen_at < ?)`, c, c)
	if err != nil {
		return 0, fmt.Errorf("prune sync problems: %w", err)
	}
	return res.RowsAffected()
}
