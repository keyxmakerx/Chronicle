package tags

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

// fakeMedia answers MediaExistsInCampaign from a fixed set of (id, campaign).
type fakeMedia struct {
	ok  map[string]string // media id -> campaign
	err error
}

func (f fakeMedia) MediaExistsInCampaign(_ context.Context, mediaID, campaignID string) (bool, error) {
	if f.err != nil {
		return false, f.err
	}
	return f.ok[mediaID] == campaignID, nil
}

func TestUpdate_Picture(t *testing.T) {
	const id = "0b0c5a4e-1111-4222-8333-444455556666"
	str := func(s string) *string { return &s }
	tests := []struct {
		name    string
		stored  string
		send    *string
		media   MediaChecker
		want    string
		wantErr bool
	}{
		{"absent keeps the stored picture", id, nil, nil, id, false},
		{"a picture in the campaign is kept", "", str(id), fakeMedia{ok: map[string]string{id: "camp-1"}}, id, false},
		{"blank takes the picture off", id, str(""), nil, "", false},
		{"another campaign's picture is refused", "", str(id), fakeMedia{ok: map[string]string{id: "camp-2"}}, "", true},
		{"a path is refused", "", str("../" + id), fakeMedia{ok: map[string]string{"../" + id: "camp-1"}}, "", true},
		{"no checker refuses any picture", "", str(id), nil, "", true},
		{"a failed check is an error", "", str(id), fakeMedia{err: errors.New("down")}, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var saved *Tag
			repo := &mockTagRepo{
				findByIDFn: func(_ context.Context, tid int) (*Tag, error) {
					return &Tag{ID: tid, CampaignID: "camp-1", Name: "Townsfolk", Slug: "townsfolk", ImagePath: tt.stored}, nil
				},
				updateFn: func(_ context.Context, tag *Tag) error { saved = tag; return nil },
			}
			svc := newTestService(repo)
			if tt.media != nil {
				svc.SetMediaChecker(tt.media)
			}
			got, err := svc.Update(context.Background(), 1, UpdateTagInput{Name: "Townsfolk", ImagePath: tt.send})
			if tt.wantErr {
				if err == nil {
					t.Fatalf("want an error, got picture %q", got.ImagePath)
				}
				if saved != nil {
					t.Fatal("a refused picture must not be saved")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.ImagePath != tt.want || saved.ImagePath != tt.want {
				t.Errorf("picture = %q (saved %q), want %q", got.ImagePath, saved.ImagePath, tt.want)
			}
		})
	}
}

func TestSetEntityTagsOrdered_KeepsTheOrder(t *testing.T) {
	repo := &mockTagRepo{
		listByCampaignFn: func(_ context.Context, _ string, _ bool) ([]Tag, error) {
			return []Tag{{ID: 1}, {ID: 2}, {ID: 3}}, nil
		},
		getEntityTagsFn: func(_ context.Context, _ string, _ bool) ([]Tag, error) {
			return []Tag{{ID: 1}, {ID: 2}, {ID: 3}}, nil
		},
	}
	svc := newTestService(repo)
	if err := svc.SetEntityTagsOrdered(context.Background(), "e1", "camp-1", []int{3, 1, 2}, true); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := [][]int{{3, 1, 2}}; !reflect.DeepEqual(repo.orderCalls, want) {
		t.Errorf("order calls = %v, want %v", repo.orderCalls, want)
	}
	// The plain setter never reorders: the sync API and imports send sets.
	repo.orderCalls = nil
	if err := svc.SetEntityTags(context.Background(), "e1", "camp-1", []int{2, 1, 3}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(repo.orderCalls) != 0 {
		t.Errorf("SetEntityTags reordered: %v", repo.orderCalls)
	}
}

func TestMergeTagOrder_HiddenTagsKeepTheirPlace(t *testing.T) {
	tests := []struct {
		name             string
		current, ordered []int
		want             []int
	}{
		{"all visible", []int{1, 2, 3}, []int{3, 1, 2}, []int{3, 1, 2}},
		{"a hidden tag stays second", []int{1, 9, 2, 3}, []int{3, 2, 1}, []int{3, 9, 2, 1}},
		{"hidden first", []int{9, 1, 2}, []int{2, 1}, []int{9, 2, 1}},
		{"a tag the page lacks goes last", []int{1, 2}, []int{2, 1, 7}, []int{2, 1, 7}},
		{"nothing sent", []int{1, 2}, nil, []int{1, 2}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := mergeTagOrder(tt.current, tt.ordered)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}
