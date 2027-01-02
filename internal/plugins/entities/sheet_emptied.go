package entities

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/changesource"
)

// sheet_emptied.go finds sheets a sync left blank where they held something,
// and puts exactly those values back.

const (
	// emptiedRows bounds how far back one look reads.
	emptiedRows = 1500
	// emptiedFew is how many ordinary fields must go blank in one change
	// before it reads as a loss rather than an edit. One vital field is enough.
	emptiedFew = 3
)

// EmptiedSheet is one sync change that blanked fields that are still blank.
type EmptiedSheet struct {
	Entity *Entity
	RowID  int64
	Lost   []SheetFieldChange
	At     time.Time
}

// SheetValueBlank reports whether a sheet value holds nothing: nil, an empty
// text, list or object, or one written as JSON text.
func SheetValueBlank(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		s := strings.TrimSpace(x)
		return s == "" || s == "[]" || s == "{}" || s == "null"
	case []any:
		return len(x) == 0
	case map[string]any:
		return len(x) == 0
	}
	return false
}

// SheetValueZero reports whether a number that must be above 0 isn't.
func SheetValueZero(v any) bool {
	switch x := v.(type) {
	case float64:
		return x <= 0
	case int:
		return x <= 0
	case json.Number:
		f, err := x.Float64()
		return err == nil && f <= 0
	case string:
		return strings.TrimSpace(x) == "0"
	}
	return false
}

// lostFields is what a sync's row blanked that is still as the row left it.
// vital are the fields no sheet plays without. Nil when it was an ordinary edit.
func lostFields(e *SheetHistoryEntry, current map[string]any, vital map[string]bool) []SheetFieldChange {
	if e.SourceKind != changesource.KindFoundry {
		return nil
	}
	var out []SheetFieldChange
	hit := false
	for _, c := range e.Changes {
		// A maximum of 0 is as good as blank; any other 0 can be play.
		gone := func(v any) bool {
			return SheetValueBlank(v) || (vital[c.Key] || strings.HasSuffix(c.Key, "_max")) && SheetValueZero(v)
		}
		if strings.HasPrefix(c.Key, "_") || gone(c.Old) || !gone(c.New) || isSheetValueTooLong(c.Old) ||
			!sameHistoryValue(current[c.Key], c.New) {
			continue
		}
		out = append(out, c)
		hit = hit || vital[c.Key]
	}
	if !hit && len(out) < emptiedFew {
		return nil
	}
	return out
}

// Emptied lists the campaign's sheets a sync emptied since a time, newest
// first. A field lost twice counts once, for the newest change.
func (s *SheetHistoryService) Emptied(ctx context.Context, campaignID string, since time.Time, vital map[string]bool, page func(context.Context, string) (*Entity, error)) ([]EmptiedSheet, error) {
	rows, err := s.store.ListSynced(ctx, campaignID, since, emptiedRows)
	if err != nil {
		return nil, err
	}
	var out []EmptiedSheet
	pages := map[string]*Entity{}
	seen := map[string]bool{}
	for i := range rows {
		r := &rows[i]
		// Read the page only when the row blanked something at all.
		if len(lostFields(r, newValues(r), vital)) == 0 {
			continue
		}
		e, ok := pages[r.EntityID]
		if !ok {
			if e, err = page(ctx, r.EntityID); err != nil || e == nil || e.CampaignID != campaignID {
				e = nil
			}
			pages[r.EntityID] = e
		}
		if e == nil {
			continue
		}
		var lost []SheetFieldChange
		for _, c := range lostFields(r, e.FieldsData, vital) {
			if k := r.EntityID + "\x00" + c.Key; !seen[k] {
				seen[k] = true
				lost = append(lost, c)
			}
		}
		if len(lost) > 0 {
			out = append(out, EmptiedSheet{Entity: e, RowID: r.ID, Lost: lost, At: r.UpdatedAt})
		}
	}
	return out, nil
}

func newValues(r *SheetHistoryEntry) map[string]any {
	out := make(map[string]any, len(r.Changes))
	for _, c := range r.Changes {
		out[c.Key] = c.New
	}
	return out
}

// LostIn is what one change blanked on e that is still blank, for the preview
// of a put-back.
func (s *SheetHistoryService) LostIn(ctx context.Context, e *Entity, rowID int64, vital map[string]bool) ([]SheetFieldChange, error) {
	row, err := s.store.Get(ctx, e.ID, rowID)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, apperror.NewNotFound("that change is no longer in the history")
	}
	lost := lostFields(row, e.FieldsData, vital)
	if len(lost) > 0 {
		if _, err := s.laterRows(ctx, e.ID, rowID); err != nil {
			return nil, err
		}
	}
	return lost, nil
}

// PutBackLost writes back the values one sync blanked, and only where the
// sheet still is as the sync left it: a number somebody filled in since stays.
func (s *SheetHistoryService) PutBackLost(ctx context.Context, e *Entity, rowID int64, vital map[string]bool, userID string) (SheetPutBack, error) {
	lost, err := s.LostIn(ctx, e, rowID, vital)
	if err != nil {
		return SheetPutBack{}, err
	}
	if len(lost) == 0 {
		return SheetPutBack{}, apperror.NewConflict("nothing is left to put back")
	}
	patch := make(map[string]any, len(lost))
	for _, c := range lost {
		patch[c.Key] = c.Old
	}
	return s.write(ctx, e, patch, nil, userID, SheetPutGate{})
}

// ListSynced returns the campaign's rows a Foundry sync wrote since a time.
func (r *sheetHistoryRepository) ListSynced(ctx context.Context, campaignID string, since time.Time, limit int) ([]SheetHistoryEntry, error) {
	rows, err := r.list(ctx, `SELECT `+sheetHistoryCols+sheetHistoryFrom+
		` WHERE h.campaign_id = ? AND h.source_kind = ? AND h.updated_at >= ? ORDER BY h.id DESC LIMIT ?`,
		campaignID, changesource.KindFoundry, since.UTC(), limit)
	if err != nil {
		return nil, fmt.Errorf("synced sheets: %w", err)
	}
	return rows, nil
}
