package app

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/widgets/notes"
)

// ownNotes records the bounded Journal read the adapter makes.
type ownNotes struct {
	notes.NoteService
	list           []notes.Note
	campaign, user string
	from, to       time.Time
	limit          int
}

func (o *ownNotes) OwnJournalBetween(_ context.Context, campaignID, userID string, from, to time.Time, limit int) ([]notes.Note, error) {
	o.campaign, o.user, o.from, o.to, o.limit = campaignID, userID, from, to, limit
	return o.list, nil
}

func TestNightJournalAdapter_OwnNotesBetween(t *testing.T) {
	at := func(h int) time.Time { return time.Date(2026, 10, 10, h, 0, 0, 0, time.UTC) }
	svc := &ownNotes{list: []notes.Note{
		{ID: "edited", UserID: "ana", Title: "Edited", Visibility: notes.VisibilityParty, CreatedAt: at(1), UpdatedAt: at(22)},
		{ID: "made", UserID: "ana", Title: "Made", Visibility: notes.VisibilityPrivate, CreatedAt: at(21), UpdatedAt: at(21)},
	}}
	a := &nightJournalAdapter{svc: svc}
	got, err := a.OwnNotesBetween(context.Background(), "c1", permissions.RequestViewer(permissions.RolePlayer, "ana"), at(17), at(23))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != "edited" || got[0].Audience != "party" || got[1].AuthorID != "ana" {
		t.Errorf("offered %+v", got)
	}
	if svc.campaign != "c1" || svc.user != "ana" || !svc.from.Equal(at(17)) || !svc.to.Equal(at(23)) {
		t.Errorf("asked %q/%q %v-%v", svc.campaign, svc.user, svc.from, svc.to)
	}
	if svc.limit < 1 || svc.limit > 20 {
		t.Errorf("limit = %d, want a small bound", svc.limit)
	}
}

func TestNightNoteExcerpt(t *testing.T) {
	long := "<p>" + strings.Repeat("word ", 200) + "</p>"
	if got := nightNoteExcerpt(long); len([]rune(got)) != 400 {
		t.Errorf("excerpt has %d characters, want 400", len([]rune(got)))
	}
	if got := nightNoteExcerpt("<p>Docked at <b>the Bell</b></p>"); got != "Docked at the Bell" {
		t.Errorf("excerpt = %q", got)
	}
}

// searchOnly answers a page search, and says who may see which page.
type searchOnly struct {
	entities.EntityService
	found []entities.Entity
	hide  map[string]bool
	query string
}

func (s *searchOnly) Search(_ context.Context, _ string, q string, _ int, _ int, _ string, _ entities.ListOptions) ([]entities.Entity, int, error) {
	s.query = q
	return s.found, len(s.found), nil
}

func (s *searchOnly) GetByID(_ context.Context, id string) (*entities.Entity, error) {
	for _, e := range s.found {
		if e.ID == id {
			e := e
			return &e, nil
		}
	}
	return nil, apperror.NewNotFound("entity not found")
}

func (s *searchOnly) CheckEntityAccess(_ context.Context, id string, _ int, _ string) (*entities.EffectivePermission, error) {
	return &entities.EffectivePermission{CanView: !s.hide[id]}, nil
}

func (s *searchOnly) FilterViewableEntityIDs(_ context.Context, campaignID string, ids []string, _ int, _ string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, id := range ids {
		for _, e := range s.found {
			if e.ID == id && e.CampaignID == campaignID && !s.hide[id] {
				out[id] = true
			}
		}
	}
	return out, nil
}

func TestNightPageResolver(t *testing.T) {
	page := func(id, name, camp string) entities.Entity {
		return entities.Entity{ID: id, Name: name, CampaignID: camp}
	}
	v := permissions.RequestViewer(permissions.RolePlayer, "ana")
	tests := []struct {
		name   string
		found  []entities.Entity
		hide   map[string]bool
		ask    string
		wantID string
	}{
		{"the exact name, any case", []entities.Entity{page("p1", "Captain Sorrel", "c1")}, nil, "captain sorrel", "p1"},
		{"a longer name that contains it is not a match", []entities.Entity{page("p1", "Captain Sorrel's Ship", "c1")}, nil, "Captain Sorrel", ""},
		{"a page the writer may not see", []entities.Entity{page("p1", "Captain Sorrel", "c1")}, map[string]bool{"p1": true}, "Captain Sorrel", ""},
		{"a page of another campaign", []entities.Entity{page("p1", "Captain Sorrel", "c2")}, nil, "Captain Sorrel", ""},
		{"two pages of one name make no mention", []entities.Entity{page("p1", "Sorrel", "c1"), page("p2", "Sorrel", "c1")}, nil, "Sorrel", ""},
		{"one visible of two", []entities.Entity{page("p1", "Sorrel", "c1"), page("p2", "Sorrel", "c1")}, map[string]bool{"p1": true}, "Sorrel", "p2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &nightPageResolver{svc: &searchOnly{found: tt.found, hide: tt.hide}}
			ref, ok, err := r.ResolvePage(context.Background(), "c1", v, tt.ask)
			if err != nil {
				t.Fatal(err)
			}
			if ok != (tt.wantID != "") || ref.ID != tt.wantID {
				t.Errorf("ref = %+v, ok = %v, want %q", ref, ok, tt.wantID)
			}
		})
	}
}

func TestNightPageResolver_VisiblePages(t *testing.T) {
	found := []entities.Entity{
		{ID: "p1", CampaignID: "c1", Name: "Open"},
		{ID: "p2", CampaignID: "c1", Name: "Secret"},
		{ID: "p3", CampaignID: "c2", Name: "Elsewhere"},
	}
	r := &nightPageResolver{svc: &searchOnly{found: found, hide: map[string]bool{"p2": true}}}
	got, err := r.VisiblePages(context.Background(), "c1", permissions.RequestViewer(permissions.RolePlayer, "ana"),
		[]string{"p1", "p2", "p3", "gone", "p1"})
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]bool{"p1": true, "p2": false, "p3": false, "gone": false} {
		if got[id] != want {
			t.Errorf("%s visible = %v, want %v", id, got[id], want)
		}
	}
}

// The logbook asks about every page its margin names at once, far more than
// one batch; none past the first may read as hidden.
func TestNightPageResolver_VisiblePagesBeyondOneBatch(t *testing.T) {
	var found []entities.Entity
	var ids []string
	for i := range 3*maxVisiblePageChecks + 1 {
		id := fmt.Sprintf("p%d", i)
		ids = append(ids, id)
		found = append(found, entities.Entity{ID: id, CampaignID: "c1", Name: id})
	}
	r := &nightPageResolver{svc: &searchOnly{found: found}}
	got, err := r.VisiblePages(context.Background(), "c1", permissions.RequestViewer(permissions.RolePlayer, "ana"), ids)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(ids) || !got[ids[len(ids)-1]] {
		t.Errorf("answered %d of %d", len(got), len(ids))
	}
}
