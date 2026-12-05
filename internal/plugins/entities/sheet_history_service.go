package entities

import (
	"context"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/changesource"
)

// sheetFieldWriter is the one write sheet history makes: a partial field
// update, through the same door every other field write uses, so the put-back
// is observed, published to Foundry and recorded in the history like any edit.
type sheetFieldWriter interface {
	MergeFields(ctx context.Context, entityID string, patch map[string]any) error
}

// SheetHistoryService records every field write and puts values back. It is a
// FieldChangeObserver; a failed record is logged by the caller and never
// fails the write.
type SheetHistoryService struct {
	store  SheetHistoryStore
	writer sheetFieldWriter
	now    func() time.Time
}

// NewSheetHistoryService wires the store and the field writer used to put
// values back.
func NewSheetHistoryService(store SheetHistoryStore, writer sheetFieldWriter) *SheetHistoryService {
	return &SheetHistoryService{store: store, writer: writer, now: func() time.Time { return time.Now().UTC() }}
}

// SheetPutBack is what an undo did: the fields it put back, those it left
// because they had changed again since, and those this person may not put
// back. Refused is kept apart so the drawer's note never counts a field the
// person can't see.
type SheetPutBack struct {
	Put     []string
	Skipped []string
	Refused []string
}

// FieldsChanged records one field write as a row, or folds it into the last
// row when it is part of a sync burst.
func (s *SheetHistoryService) FieldsChanged(ctx context.Context, e *Entity, oldFields, newFields map[string]any) error {
	if e == nil {
		return nil
	}
	changes := diffSheetFields(oldFields, newFields)
	if len(changes) == 0 {
		return nil
	}
	src, ok := changesource.From(ctx)
	kind, label, userID := sheetHistorySource(src, ok)
	if userID == "" {
		userID = actorFrom(ctx)
	}
	now := s.now().Truncate(time.Millisecond)

	last, err := s.store.Last(ctx, e.ID)
	if err != nil {
		return err
	}
	if sheetFoldsInto(last, kind, label, userID, changes, now) {
		folded := foldSheetChanges(last.Changes, changes)
		if len(folded) == 0 {
			// The burst ended where it began: nothing left to undo.
			return s.store.Delete(ctx, last.ID)
		}
		done, err := s.store.Fold(ctx, last.ID, last.UpdatedAt, folded, now)
		if err != nil || done {
			return err
		}
	}
	row := &SheetHistoryEntry{
		CampaignID: e.CampaignID, EntityID: e.ID, UserID: userID,
		SourceKind: kind, SourceLabel: label, Changes: changes,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := s.store.Add(ctx, row); err != nil {
		return err
	}
	return s.store.Prune(ctx, e.ID, now.AddDate(0, 0, -sheetHistoryKeepDays), sheetHistoryKeepMin, sheetHistoryCeiling)
}

// sheetHistoryShown is how many rows the drawer lists; older rows are kept
// and still count for Go back to here.
const sheetHistoryShown = 200

// List returns the page's history, newest first, as many as the drawer shows.
func (s *SheetHistoryService) List(ctx context.Context, entityID string) ([]SheetHistoryEntry, error) {
	return s.store.List(ctx, entityID, sheetHistoryShown)
}

// putBackContext marks the write as a person's put-back from the history.
func putBackContext(ctx context.Context, userID string) context.Context {
	ctx = WithActor(ctx, userID)
	return changesource.With(ctx, changesource.Source{Kind: changesource.KindWeb, Label: SheetHistoryLabel, UserID: userID})
}

// RecentInCampaign returns the newest changes across every sheet in a
// campaign, for the campaign's history page.
func (s *SheetHistoryService) RecentInCampaign(ctx context.Context, campaignID string, limit int) ([]SheetHistoryEntry, error) {
	return s.store.ListCampaign(ctx, campaignID, limit)
}

// Undo puts back what one row changed (only keys, when given). allowed says
// which fields this person may put back; nil allows all.
func (s *SheetHistoryService) Undo(ctx context.Context, e *Entity, rowID int64, keys []string, userID string, allowed func(string) bool) (SheetPutBack, error) {
	row, err := s.store.Get(ctx, e.ID, rowID)
	if err != nil {
		return SheetPutBack{}, err
	}
	if row == nil {
		return SheetPutBack{}, apperror.NewNotFound("that change is no longer in the history")
	}
	patch, skipped := sheetUndoPatch(row, keys, e.FieldsData)
	return s.write(ctx, e, patch, skipped, userID, allowed)
}

// BackTo returns the sheet to how it was right after one row.
func (s *SheetHistoryService) BackTo(ctx context.Context, e *Entity, rowID int64, userID string, allowed func(string) bool) (SheetPutBack, error) {
	row, err := s.store.Get(ctx, e.ID, rowID)
	if err != nil {
		return SheetPutBack{}, err
	}
	if row == nil {
		return SheetPutBack{}, apperror.NewNotFound("that change is no longer in the history")
	}
	later, err := s.store.Since(ctx, e.ID, rowID)
	if err != nil {
		return SheetPutBack{}, err
	}
	return s.write(ctx, e, sheetBackToPatch(later, e.FieldsData), nil, userID, allowed)
}

func (s *SheetHistoryService) write(ctx context.Context, e *Entity, patch map[string]any, skipped []string, userID string, allowed func(string) bool) (SheetPutBack, error) {
	var out SheetPutBack
	out.Skipped = skipped
	for k := range patch {
		if allowed != nil && !allowed(k) {
			delete(patch, k)
			out.Refused = append(out.Refused, k)
			continue
		}
		out.Put = append(out.Put, k)
	}
	if len(patch) == 0 {
		return out, nil
	}
	if err := s.writer.MergeFields(putBackContext(ctx, userID), e.ID, patch); err != nil {
		return SheetPutBack{}, err
	}
	return out, nil
}

// Access lists the campaign's grants that still hold.
func (s *SheetHistoryService) Access(ctx context.Context, campaignID string) (map[string]SheetHistoryAccess, error) {
	all, err := s.store.Access(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	now := s.now()
	out := map[string]SheetHistoryAccess{}
	for _, a := range all {
		if a.Open(now) {
			out[a.Audience] = a
		}
	}
	return out, nil
}

// SheetAccessChoices are the lengths a Director can give access for; 0 days
// is until taken back.
var SheetAccessChoices = map[string]int{"day": 1, "week": 7, "always": 0}

// SetAccess grants an audience for a choice in SheetAccessChoices, or takes
// it back with "off".
func (s *SheetHistoryService) SetAccess(ctx context.Context, campaignID, audience, choice, by string) error {
	if audience != SheetAudienceScribes && audience != SheetAudiencePlayers {
		return apperror.NewBadRequest("unknown audience")
	}
	if choice == "off" {
		return s.store.RemoveAccess(ctx, campaignID, audience)
	}
	days, ok := SheetAccessChoices[choice]
	if !ok {
		return apperror.NewBadRequest("unknown length")
	}
	var until *time.Time
	if days > 0 {
		t := s.now().AddDate(0, 0, days)
		until = &t
	}
	return s.store.SetAccess(ctx, campaignID, audience, until, by)
}
