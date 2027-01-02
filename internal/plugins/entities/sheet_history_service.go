package entities

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/changesource"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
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
// because they had changed again since, those this person may not put back,
// and those it held because the old value can't be set now (too long to
// keep, or past what this person's own edit may set). Refused is kept apart
// so the drawer's notes never count a field the person can't see.
type SheetPutBack struct {
	Put     []string
	Skipped []string
	Refused []string
	Held    []string
	// Patch is what was written, for the caller's bell.
	Patch map[string]any
}

// SheetPutGate is what one person may put back. Allowed decides by key (nil
// allows all); Judge, when set, refuses keys by the value they would get, the
// same verdicts that person's own edit of the sheet would meet.
type SheetPutGate struct {
	Allowed func(key string) bool
	Judge   func(patch map[string]any) map[string]error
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

// FieldsSwitched records the values a category field switch moved, one row per
// page, as the person who switched.
func (s *SheetHistoryService) FieldsSwitched(ctx context.Context, pages []SwitchedPage, userID string) error {
	now := s.now().Truncate(time.Millisecond)
	for _, p := range pages {
		changes := diffSheetFields(p.Old, p.New)
		if len(changes) == 0 {
			continue
		}
		row := &SheetHistoryEntry{
			CampaignID: p.CampaignID, EntityID: p.ID, UserID: userID,
			SourceKind: changesource.KindWeb, SourceLabel: SheetSwitchLabel, Changes: changes,
			CreatedAt: now, UpdatedAt: now,
		}
		if err := s.store.Add(ctx, row); err != nil {
			return err
		}
	}
	return nil
}

// errSheetSwitched refuses a put-back across a category field switch.
func errSheetSwitched() error {
	return apperror.NewBadRequest("the category's fields were changed since, so this can't be put back here")
}

// laterRows are the page's rows newer than rowID, refusing when the history
// can't reach that far or a field switch lies between.
func (s *SheetHistoryService) laterRows(ctx context.Context, entityID string, rowID int64) ([]SheetHistoryEntry, error) {
	// Pruning keeps at most the ceiling of rows, so a full page means the
	// row is older than the history can still reach.
	later, err := s.store.Since(ctx, entityID, rowID, sheetHistoryCeiling+1)
	if err != nil {
		return nil, err
	}
	if len(later) > sheetHistoryCeiling {
		return nil, apperror.NewBadRequest("that change is too far back to go back to")
	}
	for _, e := range later {
		if isSheetSwitch(e) {
			return nil, errSheetSwitched()
		}
	}
	return later, nil
}

// sheetHistoryShown is how many rows the drawer lists; older rows are kept
// and still count for Go back to here.
const sheetHistoryShown = 200

// List returns the page's history, newest first, as many as the drawer shows.
func (s *SheetHistoryService) List(ctx context.Context, entityID string) ([]SheetHistoryEntry, error) {
	return s.store.List(ctx, entityID, sheetHistoryShown)
}

// ListBefore is List for the rows before one row's id; 0 starts at the newest.
func (s *SheetHistoryService) ListBefore(ctx context.Context, entityID string, id int64) ([]SheetHistoryEntry, error) {
	if id <= 0 {
		return s.List(ctx, entityID)
	}
	return s.store.Before(ctx, entityID, id, sheetHistoryShown)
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

// Undo puts back what one row changed (only keys, when given), within what
// gate lets this person put back.
func (s *SheetHistoryService) Undo(ctx context.Context, e *Entity, rowID int64, keys []string, userID string, gate SheetPutGate) (SheetPutBack, error) {
	row, err := s.store.Get(ctx, e.ID, rowID)
	if err != nil {
		return SheetPutBack{}, err
	}
	if row == nil {
		return SheetPutBack{}, apperror.NewNotFound("that change is no longer in the history")
	}
	if isSheetSwitch(*row) {
		return SheetPutBack{}, apperror.NewBadRequest("a change of the category's fields is switched back from the category, not undone here")
	}
	if _, err := s.laterRows(ctx, e.ID, rowID); err != nil {
		return SheetPutBack{}, err
	}
	patch, skipped := sheetUndoPatch(row, keys, e.FieldsData)
	return s.write(ctx, e, patch, skipped, userID, gate)
}

// BackTo returns the sheet to how it was right after one row.
func (s *SheetHistoryService) BackTo(ctx context.Context, e *Entity, rowID int64, userID string, gate SheetPutGate) (SheetPutBack, error) {
	row, err := s.store.Get(ctx, e.ID, rowID)
	if err != nil {
		return SheetPutBack{}, err
	}
	if row == nil {
		return SheetPutBack{}, apperror.NewNotFound("that change is no longer in the history")
	}
	later, err := s.laterRows(ctx, e.ID, rowID)
	if err != nil {
		return SheetPutBack{}, err
	}
	return s.write(ctx, e, sheetBackToPatch(later, e.FieldsData), nil, userID, gate)
}

// write puts back what the gate allows. A field the gate refuses is left out
// of Skipped too, so the drawer's "changed again since" note never counts a
// field this person can't see. A value too long to keep is never written.
func (s *SheetHistoryService) write(ctx context.Context, e *Entity, patch map[string]any, skipped []string, userID string, gate SheetPutGate) (SheetPutBack, error) {
	var out SheetPutBack
	for _, k := range skipped {
		if gate.Allowed == nil || gate.Allowed(k) {
			out.Skipped = append(out.Skipped, k)
		}
	}
	for k, v := range patch {
		switch {
		case gate.Allowed != nil && !gate.Allowed(k):
			delete(patch, k)
			out.Refused = append(out.Refused, k)
		case isSheetValueTooLong(v):
			delete(patch, k)
			out.Held = append(out.Held, k)
		}
	}
	if gate.Judge != nil && len(patch) > 0 {
		for k := range gate.Judge(patch) {
			delete(patch, k)
			out.Held = append(out.Held, k)
		}
	}
	for k := range patch {
		out.Put = append(out.Put, k)
	}
	sort.Strings(out.Put)
	sort.Strings(out.Refused)
	sort.Strings(out.Held)
	if len(patch) == 0 {
		return out, nil
	}
	if err := s.writer.MergeFields(putBackContext(ctx, userID), e.ID, patch); err != nil {
		return SheetPutBack{}, err
	}
	out.Patch = patch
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

// SheetHistoryReader is what one person may see of a page's sheet history:
// why they may open it, the page's fields and their names, and which changed
// keys they may see.
type SheetHistoryReader struct {
	Director, Scribe, Player bool
	Fields                   []FieldDefinition
	Labels                   map[string]string
	// Shown reports whether a changed key may be shown to this person.
	Shown func(key string) bool
}

// ReaderFor decides whether this person may open the page's sheet history
// and what they may see in it, for the page and for an AI reading on their
// behalf alike. The Director team always may; a Scribe or a hero's player
// only while the Director has given their audience access, and a player only
// while they hold the page (PlayerHolds, read from pages). nil is "may not";
// the caller has already checked that the person can see the page.
func (s *SheetHistoryService) ReaderFor(ctx context.Context, campaignID string, pages any, entity *Entity, et *EntityType, director bool, memberRole campaigns.Role, userID string) (*SheetHistoryReader, error) {
	if entity == nil || et == nil || entity.CampaignID != campaignID {
		return nil, nil
	}
	r := &SheetHistoryReader{Director: director, Labels: map[string]string{}}
	if !director {
		access, err := s.Access(ctx, campaignID)
		if err != nil {
			return nil, err
		}
		_, scribesOpen := access[SheetAudienceScribes]
		_, playersOpen := access[SheetAudiencePlayers]
		r.Scribe = scribesOpen && memberRole >= campaigns.RoleScribe
		r.Player = playersOpen && IsClaimedOwnerPlayer(memberRole, entity, userID) && PlayerHolds(ctx, pages, entity, userID)
		if !r.Scribe && !r.Player {
			return nil, nil
		}
	}
	r.Fields = append([]FieldDefinition{}, et.Fields...)
	if entity.FieldOverrides != nil {
		r.Fields = append(r.Fields, entity.FieldOverrides.Added...)
	}
	defs := map[string]bool{}
	for i := range r.Fields {
		defs[r.Fields[i].Key] = true
		r.Labels[r.Fields[i].Key] = fieldName(r.Fields[i])
	}
	if director {
		r.Shown = func(string) bool { return true }
		return r, nil
	}
	hidden := restrictedFieldKeys(entity, et, false, entity.IsOwnedBy(userID))
	if svc, ok := pages.(LayoutAudience); ok {
		hidden = RestrictedFieldKeys(ctx, svc, entity, et, userID)
	}
	r.Shown = func(k string) bool {
		base, isOptions := strings.CutSuffix(k, heroOptionsSuffix)
		if !isOptions {
			base = k
		}
		_, hid := hidden[base]
		_, hidKey := hidden[k]
		return defs[base] && !hid && !hidKey
	}
	return r, nil
}
