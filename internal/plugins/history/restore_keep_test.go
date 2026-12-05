package history

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

func c(s string) cell { return cell{V: []byte(s)} }

// Each row that exists now comes back under the stricter of its two
// audiences, keyed by its primary key even when it has no id column; owners,
// link tokens and players' notes stay as they are now; rows that differed
// are listed.
func TestMergeAudience(t *testing.T) {
	// A table keyed by two columns, like a shared design's settings.
	shares := &snapTable{
		Name:    "design_shares",
		Columns: []string{"campaign_id", "design_id", "link_on", "link_token", "title"},
		Rows: [][]cell{
			{c("c1"), c("d1"), c("1"), c("oldtoken"), c("Map of Saltreach")},
			{c("c1"), c("d2"), c("1"), c("tok2"), c("Same")},
		},
	}
	sharesNow := &audienceNow{
		Columns: []string{"link_on", "link_token"}, PK: []string{"campaign_id", "design_id"},
		Rows: map[string][]cell{
			pkKey([]cell{c("c1"), c("d1")}): {c("0"), c("newtoken")},
			pkKey([]cell{c("c1"), c("d2")}): {c("1"), c("tok2")},
		},
	}
	review := mergeAudience(shares, sharesNow, nil)
	if got := string(shares.Rows[0][2].V); got != "0" {
		t.Errorf("a share link stopped since must stay stopped, link_on = %s", got)
	}
	if got := string(shares.Rows[0][3].V); got != "newtoken" {
		t.Errorf("the link token stays as it is now, got %s", got)
	}
	if len(review) != 1 || review[0].Name != "Map of Saltreach" {
		t.Errorf("only the row that differed is listed, got %+v", review)
	}

	pages := &snapTable{
		Name:    "entities",
		Columns: []string{"id", "name", "is_private", "visibility", "owner_user_id", "player_notes"},
		Rows: [][]cell{
			{c("p1"), c("Secret name"), c("1"), c("default"), c("u1"), c(`"old"`)}, // hidden then, shown now
			{c("p2"), c("Old words"), c("0"), c("default"), c("u1"), c(`"old"`)},   // shown then, hidden now
			{c("p3"), c("Old words"), c("0"), c("custom"), c("u1"), c(`"old"`)},    // custom then, default now
			{c("p4"), c("Deleted since"), c("1"), c("default"), c("u1"), c(`"x"`)}, // gone now: as saved
		},
	}
	pagesNow := &audienceNow{
		Columns: []string{"is_private", "visibility", "owner_user_id", "player_notes"}, PK: []string{"id"},
		Rows: map[string][]cell{
			"p1": {c("0"), c("default"), c("u2"), c(`"new"`)},
			"p2": {c("1"), c("default"), c("u1"), c(`"old"`)},
			"p3": {c("0"), c("default"), c("u1"), c(`"old"`)},
		},
	}
	review = mergeAudience(pages, pagesNow, nil)
	want := [][2]string{{"1", "default"}, {"1", "default"}, {"0", "custom"}, {"1", "default"}}
	for i, w := range want {
		if got := [2]string{string(pages.Rows[i][2].V), string(pages.Rows[i][3].V)}; got != w {
			t.Errorf("row %d audience = %v, want %v", i, got, w)
		}
	}
	if string(pages.Rows[0][4].V) != "u2" || string(pages.Rows[0][5].V) != `"new"` {
		t.Error("the owner and players' notes stay as they are now")
	}
	if len(review) != 3 {
		t.Errorf("three rows differed, listed %d: %+v", len(review), review)
	}

	// Two visibility values neither of which is known to be more open: the
	// row is hidden rather than guessed.
	events := &snapTable{Name: "calendar_events", Columns: []string{"id", "visibility", "dm_only"},
		Rows: [][]cell{{c("e1"), c("weird_a"), c("0")}}}
	eventsNow := &audienceNow{Columns: []string{"visibility", "dm_only"}, PK: []string{"id"},
		Rows: map[string][]cell{"e1": {c("weird_b"), c("0")}}}
	mergeAudience(events, eventsNow, nil)
	if string(events.Rows[0][2].V) != "1" {
		t.Error("when neither audience is known to be stricter the row should be hidden")
	}
}

type deleteRepo struct {
	Repository
	sp      *SavePoint
	deleted bool
}

func (d *deleteRepo) SavePoint(context.Context, string, string) (*SavePoint, error) { return d.sp, nil }
func (d *deleteRepo) DeleteSavePoint(context.Context, string, string) error {
	d.deleted = true
	return nil
}

// The copy made before going back cannot be deleted by hand: it is how going
// back is undone.
func TestDeleteRefusesBeforeCopy(t *testing.T) {
	repo := &deleteRepo{sp: &SavePoint{ID: "b", Kind: KindBeforeGoingBack}}
	h := NewHandler(&Service{repo: repo}, nil, nil)
	e := echo.New()
	ctx := e.NewContext(httptest.NewRequest("POST", "/", nil), httptest.NewRecorder())
	ctx.Set("campaign_context", &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "c1"}, MemberRole: campaigns.RoleOwner})
	ctx.SetPathValues(echo.PathValues{{Name: "sid", Value: "b"}})
	if err := h.Delete(ctx); err == nil || repo.deleted {
		t.Fatalf("deleting the before-going-back copy should be refused, err=%v deleted=%v", err, repo.deleted)
	}
}
