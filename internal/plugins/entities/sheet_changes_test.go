package entities

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/changesource"
)

var sheetFields = []FieldDefinition{
	{Key: "stamina", Type: "number", Play: &FieldPlay{Edit: "owner", Kind: "counter"}},
	{Key: "gp", Type: "number", Label: "Coins", Play: &FieldPlay{Edit: "gm", Kind: "counter"}},
	{Key: "hp", Type: "number"},
	{Key: "doom", Type: "number", GMOnly: true, Play: &FieldPlay{Edit: "gm", Kind: "counter"}},
	{Key: "sp", Type: "number", Label: "Silver"},
	{Key: "wealth", Type: "number", Play: &FieldPlay{Edit: "owner", Kind: "counter"}},
}

var sheetMoney = map[string]bool{"sp": true, "wealth": true, "gp": true, "coins": true}

func TestSheetReviewKeys(t *testing.T) {
	hero := &Entity{FieldsData: map[string]any{"gp": float64(120), "stamina": float64(20)}}
	tests := []struct {
		name  string
		patch map[string]any
		want  map[string]any
	}{
		{"director-held number changed", map[string]any{"gp": float64(500)}, map[string]any{"gp": float64(500)}},
		{"same value resent", map[string]any{"gp": float64(120)}, nil},
		{"owner's play number", map[string]any{"stamina": float64(5)}, nil},
		{"number with no play block", map[string]any{"hp": float64(3)}, nil},
		{"GM-only field has its own rule", map[string]any{"doom": float64(1)}, nil},
		{"key not on the category", map[string]any{"mystery": float64(1)}, nil},
		{"cleared", map[string]any{"gp": nil}, map[string]any{"gp": nil}},
		{"money with no play block", map[string]any{"sp": float64(9)}, map[string]any{"sp": float64(9)}},
		{"money the owner may change", map[string]any{"wealth": float64(3)}, nil},
		{"money the category does not declare", map[string]any{"coins": float64(4)}, map[string]any{"coins": float64(4)}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := SheetReviewKeys(hero, tc.patch, sheetFields, sheetMoney); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

// What waits for review is exactly what the website refuses an owner, so the
// two doors cannot drift: the door says "your GM's to change" for every key
// SheetReviewKeys returns.
func TestSheetReviewKeysAreWhatTheWebDoorRefuses(t *testing.T) {
	hero := &Entity{FieldsData: map[string]any{"gp": float64(120)}}
	patch := map[string]any{"gp": float64(500)}
	if len(SheetReviewKeys(hero, patch, sheetFields, sheetMoney)) != 1 {
		t.Fatal("gp should wait for review")
	}
	held := ownerFieldVerdicts(hero, patch, sheetFields, nil, false)
	if err := held["gp"]; err == nil || !strings.Contains(err.Error(), "GM's to change") {
		t.Errorf("web door verdict %v", err)
	}
	sp := map[string]any{"sp": float64(9)}
	if len(SheetReviewKeys(hero, sp, sheetFields, sheetMoney)) != 1 {
		t.Fatal("sp should wait for review")
	}
	if err := ownerFieldVerdicts(hero, sp, sheetFields, nil, false)["sp"]; err == nil {
		t.Error("the web door should refuse sp to an owner")
	}
}

type fakeSheetStore struct {
	rows   map[int64]*SheetChange
	nextID int64
}

func (f *fakeSheetStore) File(_ context.Context, c *SheetChange) error {
	if f.rows == nil {
		f.rows = map[int64]*SheetChange{}
	}
	for _, r := range f.rows {
		if r.EntityID == c.EntityID && r.FieldKey == c.FieldKey && r.Status == SheetChangeWaiting {
			r.Status = SheetChangeReplaced
		}
	}
	f.nextID++
	cp := *c
	cp.ID, cp.Status = f.nextID, SheetChangeWaiting
	f.rows[cp.ID] = &cp
	c.ID = cp.ID
	return nil
}

func (f *fakeSheetStore) Get(_ context.Context, campaignID string, id int64) (*SheetChange, error) {
	if r, ok := f.rows[id]; ok && r.CampaignID == campaignID {
		cp := *r
		return &cp, nil
	}
	return nil, apperror.NewNotFound("change not found")
}

func (f *fakeSheetStore) CountWaiting(ctx context.Context, campaignID string) (int, error) {
	w, err := f.Waiting(ctx, campaignID)
	return len(w), err
}

func (f *fakeSheetStore) Waiting(_ context.Context, campaignID string) ([]SheetChange, error) {
	var out []SheetChange
	for id := int64(1); id <= f.nextID; id++ {
		if r := f.rows[id]; r.CampaignID == campaignID && r.Status == SheetChangeWaiting {
			out = append(out, *r)
		}
	}
	return out, nil
}

func (f *fakeSheetStore) Decide(_ context.Context, campaignID string, id int64, status, _ string, _ time.Time) (bool, error) {
	r := f.rows[id]
	if r == nil || r.CampaignID != campaignID || r.Status != SheetChangeWaiting {
		return false, nil
	}
	r.Status = status
	return true, nil
}

func (f *fakeSheetStore) Reopen(_ context.Context, _ string, id int64) error {
	f.rows[id].Status = SheetChangeWaiting
	return nil
}

type fakeSheetWriter struct {
	current map[string]any
	patches []map[string]any
	source  changesource.Source
	err     error
}

func (w *fakeSheetWriter) GetByID(_ context.Context, id string) (*Entity, error) {
	if w.current != nil {
		return &Entity{ID: id, CampaignID: "c1", FieldsData: w.current}, nil
	}
	return &Entity{ID: id, CampaignID: "c1", FieldsData: map[string]any{"gp": float64(120)}}, nil
}

func (w *fakeSheetWriter) MergeFields(ctx context.Context, _ string, p map[string]any) error {
	if w.err != nil {
		return w.err
	}
	w.patches = append(w.patches, p)
	w.source, _ = changesource.From(ctx)
	return nil
}

func TestSheetChangeService(t *testing.T) {
	ctx := context.Background()
	hero := &Entity{ID: "h1", CampaignID: "c1", Name: "Ilsa", FieldsData: map[string]any{"gp": float64(120)}}
	file := func(s *SheetChangeService, v float64) {
		s.File(ctx, hero, "pat", "Pat", map[string]any{"gp": v}, sheetFields)
	}

	t.Run("filing names the player, field and both values", func(t *testing.T) {
		s := NewSheetChangeService(&fakeSheetStore{}, &fakeSheetWriter{})
		file(s, 500)
		list, _ := s.Waiting(ctx, "c1")
		if len(list) != 1 || list[0].Line() != "Pat changed Coins on Ilsa from 120 to 500 in Foundry" {
			t.Fatalf("waiting %+v", list)
		}
	})
	t.Run("a newer change to the same field replaces the older", func(t *testing.T) {
		s := NewSheetChangeService(&fakeSheetStore{}, &fakeSheetWriter{})
		file(s, 500)
		file(s, 700)
		list, _ := s.Waiting(ctx, "c1")
		if len(list) != 1 || list[0].New != float64(700) {
			t.Fatalf("waiting %+v", list)
		}
	})
	t.Run("approve stores the value through the entity update as the Director", func(t *testing.T) {
		w := &fakeSheetWriter{}
		s := NewSheetChangeService(&fakeSheetStore{}, w)
		file(s, 500)
		if _, err := s.Approve(ctx, "c1", 1, "dir"); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(w.patches, []map[string]any{{"gp": float64(500)}}) {
			t.Errorf("patches %v", w.patches)
		}
		if w.source.Kind != changesource.KindWeb || w.source.UserID != "dir" {
			t.Errorf("source %+v", w.source)
		}
		if list, _ := s.Waiting(ctx, "c1"); len(list) != 0 {
			t.Errorf("still waiting: %+v", list)
		}
		if _, err := s.Approve(ctx, "c1", 1, "dir"); err == nil {
			t.Error("a second approve should be refused")
		}
		if len(w.patches) != 1 {
			t.Errorf("written %d times", len(w.patches))
		}
	})
	t.Run("a failed write puts the request back", func(t *testing.T) {
		w := &fakeSheetWriter{err: errors.New("db down")}
		s := NewSheetChangeService(&fakeSheetStore{}, w)
		file(s, 500)
		if _, err := s.Approve(ctx, "c1", 1, "dir"); err == nil {
			t.Fatal("expected the write error")
		}
		if list, _ := s.Waiting(ctx, "c1"); len(list) != 1 {
			t.Errorf("waiting %+v", list)
		}
	})
	t.Run("approve is refused once the number moved since the request", func(t *testing.T) {
		w := &fakeSheetWriter{current: map[string]any{"gp": float64(70)}}
		s := NewSheetChangeService(&fakeSheetStore{}, w)
		file(s, 500)
		_, err := s.Approve(ctx, "c1", 1, "dir")
		var ae *apperror.AppError
		if !errors.As(err, &ae) || ae.Code != 409 || !strings.Contains(ae.Message, "now 70") {
			t.Fatalf("err = %v, want a conflict naming the current number", err)
		}
		if len(w.patches) != 0 {
			t.Errorf("written %v", w.patches)
		}
		if list, _ := s.Waiting(ctx, "c1"); len(list) != 1 {
			t.Errorf("the request should still wait: %+v", list)
		}
	})
	t.Run("turn down writes nothing", func(t *testing.T) {
		w := &fakeSheetWriter{}
		s := NewSheetChangeService(&fakeSheetStore{}, w)
		file(s, 500)
		if _, err := s.TurnDown(ctx, "c1", 1, "dir"); err != nil {
			t.Fatal(err)
		}
		if len(w.patches) != 0 {
			t.Errorf("written %v", w.patches)
		}
		if list, _ := s.Waiting(ctx, "c1"); len(list) != 0 {
			t.Errorf("still waiting %+v", list)
		}
	})
	t.Run("another campaign's request is not found", func(t *testing.T) {
		s := NewSheetChangeService(&fakeSheetStore{}, &fakeSheetWriter{})
		file(s, 500)
		if _, err := s.Approve(ctx, "other", 1, "dir"); err == nil {
			t.Error("expected not found")
		}
	})
}

// An approved change goes through the real entity service, so it is stored
// and broadcast as an "updated" event carrying the new number, which is what
// the Foundry sync and the web surface read: it reaches them like any edit.
func TestSheetChangeApproveIsPublishedLikeAnyEdit(t *testing.T) {
	var stored map[string]any
	repo := &mockEntityRepo{
		findByIDFn: func(_ context.Context, _ string) (*Entity, error) {
			return &Entity{ID: "h1", CampaignID: "c1", Name: "Ilsa", FieldsData: map[string]any{"gp": float64(120)}}, nil
		},
		updateFieldsFn: func(_ context.Context, _ string, f map[string]any, _ string) error {
			stored = f
			return nil
		},
	}
	pub := &capturingEntityEventPublisher{}
	svc := NewEntityService(repo, &mockEntityTypeRepo{}, &mockPermissionRepo{})
	svc.SetEventPublisher(pub)

	queue := NewSheetChangeService(&fakeSheetStore{}, svc)
	queue.File(context.Background(), &Entity{ID: "h1", CampaignID: "c1", Name: "Ilsa", FieldsData: map[string]any{"gp": float64(120)}},
		"pat", "Pat", map[string]any{"gp": float64(500)}, sheetFields)
	if _, err := queue.Approve(context.Background(), "c1", 1, "dir"); err != nil {
		t.Fatal(err)
	}
	if stored["gp"] != float64(500) {
		t.Errorf("stored %v", stored)
	}
	if len(pub.events) != 1 || pub.events[0].eventType != "updated" || pub.events[0].entityID != "h1" {
		t.Fatalf("events %+v", pub.events)
	}
}
