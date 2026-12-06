package entities

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// purgeRepo records what the purger asked to remove and lists the Trash.
type purgeRepo struct {
	PageSafetyRepository
	items  []TrashItem
	calls  int
	keep   []string
	cutoff time.Time
	due    []string // ids PurgeableIDs reports
	dueErr error
}

func (r *purgeRepo) PurgeableIDs(context.Context, time.Time, []string) ([]string, error) {
	return r.due, r.dueErr
}

func (r *purgeRepo) PurgeTrashedBefore(_ context.Context, cutoff time.Time, keep []string) (int, error) {
	r.calls++
	r.cutoff, r.keep = cutoff, keep
	return 0, nil
}

func (r *purgeRepo) ListTrash(context.Context, string) ([]TrashItem, error) {
	return append([]TrashItem(nil), r.items...), nil
}

type fakeKeeper struct {
	ids []string
	err error
}

func (k fakeKeeper) KeptPages(context.Context) ([]string, error)  { return k.ids, k.err }
func (k fakeKeeper) PageRestored(context.Context, string, string) {}

// openRemovals keeps a page while a player's removal of it is open, and lets
// it go when told the page was restored, like the player changes keeper.
type openRemovals struct{ open map[string]bool }

func (k *openRemovals) KeptPages(context.Context) ([]string, error) {
	var out []string
	for id := range k.open {
		out = append(out, id)
	}
	return out, nil
}

func (k *openRemovals) PageRestored(_ context.Context, _, id string) { delete(k.open, id) }

func (r *purgeRepo) FindTrashItem(_ context.Context, _, id string) (*TrashItem, error) {
	return &TrashItem{ID: id}, nil
}

func (r *purgeRepo) RestoreTrashItem(context.Context, string, string) (int, error) { return 1, nil }

// A player removes a page, the owner restores it from the ordinary Trash and
// deletes it again: the page must wait out its Trash days like any other
// instead of being kept for good by the player's old removal.
func TestRestoreFromTrash_ReleasesKeptPage(t *testing.T) {
	ctx := context.Background()
	for _, tt := range []struct {
		name     string
		restore  bool
		wantKeep []string
	}{
		{"never restored: still kept", false, []string{"tyne"}},
		{"restored then deleted again: purged", true, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := &purgeRepo{}
			p := &pageSafetyService{repo: repo}
			p.SetLongTermTrash(&openRemovals{open: map[string]bool{"tyne": true}})
			if tt.restore {
				if _, err := p.RestoreFromTrash(ctx, "c1", "tyne"); err != nil {
					t.Fatal(err)
				}
			}
			p.purgeOnce(ctx)
			if len(repo.keep) != len(tt.wantKeep) {
				t.Errorf("keep = %v, want %v", repo.keep, tt.wantKeep)
			}
		})
	}
}

func TestLongTermTrash_Purge(t *testing.T) {
	tests := []struct {
		name      string
		keeper    LongTermTrash
		wantCalls int
		wantKeep  []string
	}{
		{"no keeper removes everything due", nil, 1, nil},
		{"kept pages are left alone", fakeKeeper{ids: []string{"tyne"}}, 1, []string{"tyne"}},
		{"a keeper that cannot answer removes nothing", fakeKeeper{err: errors.New("db down")}, 0, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &purgeRepo{}
			p := &pageSafetyService{repo: repo}
			if tt.keeper != nil {
				p.SetLongTermTrash(tt.keeper)
			}
			p.purgeOnce(context.Background())
			if repo.calls != tt.wantCalls {
				t.Fatalf("purge calls = %d, want %d", repo.calls, tt.wantCalls)
			}
			if len(repo.keep) != len(tt.wantKeep) || (len(tt.wantKeep) > 0 && repo.keep[0] != tt.wantKeep[0]) {
				t.Errorf("keep = %v, want %v", repo.keep, tt.wantKeep)
			}
		})
	}
}

func TestLongTermTrash_ListHidesKeptPages(t *testing.T) {
	now := time.Now().UTC()
	repo := &purgeRepo{items: []TrashItem{
		{ID: "recent", DeletedAt: now.AddDate(0, 0, -2)},
		{ID: "kept", DeletedAt: now.AddDate(0, 0, -(DefaultTrashRetentionDays + 10))},
	}}
	p := &pageSafetyService{repo: repo}
	p.SetLongTermTrash(fakeKeeper{ids: []string{"kept"}})
	items, err := p.ListTrash(context.Background(), "c1")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ID != "recent" {
		t.Fatalf("Trash lists %+v; a page past its Trash days is brought back elsewhere", items)
	}
}

// The purge releases the companions of the heroes it is about to delete, and
// deletes nothing in a round where it could not.
func TestPurgeReleasesCompanions(t *testing.T) {
	dana := "u-dana"
	for _, tt := range []struct {
		name      string
		store     *fakeCompanionStore
		dueErr    error
		wantClear []string
		wantCalls int
	}{
		{"companions of a purged hero are cleared first", newFakeCompanions(map[string]string{"ash": "h"}), nil, []string{"ash"}, 1},
		{"a companion of a page not purged is left", newFakeCompanions(map[string]string{"ash": "other"}), nil, nil, 1},
		{"no store purges as before", nil, nil, nil, 1},
		{"an unreadable purge list deletes nothing", newFakeCompanions(map[string]string{"ash": "h"}), errors.New("down"), nil, 0},
		{"an unreadable tie list deletes nothing", &fakeCompanionStore{links: map[string]string{"ash": "h"}, heroesErr: errors.New("down")}, nil, nil, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			entities := &mockEntityRepo{findByIDFn: func(_ context.Context, id string) (*Entity, error) {
				return &Entity{ID: id, CampaignID: "c1", OwnerUserID: &dana}, nil
			}}
			svc := newTestService(entities, &mockEntityTypeRepo{}).(*entityService)
			if tt.store != nil {
				svc.SetCompanionStore(tt.store)
			}
			repo := &purgeRepo{due: []string{"h"}, dueErr: tt.dueErr}
			p := &pageSafetyService{repo: repo, svc: svc}
			p.purgeOnce(context.Background())
			if repo.calls != tt.wantCalls {
				t.Errorf("purge calls = %d, want %d", repo.calls, tt.wantCalls)
			}
			if tt.store != nil && strings.Join(tt.store.clearedFor, ",") != strings.Join(tt.wantClear, ",") {
				t.Errorf("cleared %v, want %v", tt.store.clearedFor, tt.wantClear)
			}
		})
	}
}
