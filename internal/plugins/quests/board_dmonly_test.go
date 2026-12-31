package quests

import (
	"context"
	"testing"
)

// A DM-only category's boards read as missing to anyone below the owner or a Co-DM, a Scribe included, and
// its home is left out of the player's list of places with boards.
func TestDMOnlyCategoryBoardsHiddenFromPlayers(t *testing.T) {
	const advType = 77
	fakeDMOnlyTypes[advType] = true
	t.Cleanup(func() { delete(fakeDMOnlyTypes, advType) })

	tests := []struct {
		name string
		v    Viewer
		want int
	}{
		{"dm", dm, 0}, {"scribe", scribe, 404}, {"player", player, 404}, {"guest", guest, 404},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newBoardEnv()
			e.svc = NewBoardService(e.repo, e.quest, e.ents, fakeTypes{camp: {catType: true, advType: true}}, e.maps, fakeNames{}, nil)
			ctx := context.Background()
			home := TypeHome(advType)
			if _, err := e.svc.CreateBoard(ctx, camp, home, dm, "Prep", WhoAll); err != nil {
				t.Fatal(err)
			}
			if _, err := e.svc.View(ctx, camp, home, tt.v); code(err) != tt.want {
				t.Errorf("View: got %v want %d", err, tt.want)
			}
			homes, err := e.svc.Homes(ctx, camp, tt.v)
			if err != nil {
				t.Fatal(err)
			}
			listed := false
			for _, h := range homes {
				if h.Kind == "category" && h.ID == "77" {
					listed = true
				}
			}
			if listed != (tt.want == 0) {
				t.Errorf("Homes listed the DM-only category = %v, want %v", listed, tt.want == 0)
			}
		})
	}
}

// A pinned page keeps its name, and loses a picture its layout shows only to
// the Director's team.
func TestBoardPin_KeptPicture(t *testing.T) {
	for _, tt := range []struct {
		name string
		v    Viewer
		want bool
	}{{"dm", dm, true}, {"scribe", scribe, false}, {"player", player, false}, {"guest", guest, false}} {
		e := newBoardEnv()
		ctx := context.Background()
		e.ents.add(camp, "inn", "The Goat", false)
		e.ents.keptPictures = map[string]bool{"inn": true}
		b, err := e.svc.CreateBoard(ctx, camp, pageHome, dm, "All", WhoAll)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.svc.CreateItem(ctx, camp, pageHome, b.ID, dm, ItemInput{Kind: KindPage, RefID: "inn"}); err != nil {
			t.Fatal(err)
		}
		view, err := e.svc.View(ctx, camp, pageHome, tt.v)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, bd := range view.Boards {
			for _, it := range bd.Items {
				if it.Name == "The Goat" {
					found = true
					if got := it.ImagePath != ""; got != tt.want {
						t.Errorf("%s: picture = %v, want %v", tt.name, got, tt.want)
					}
				}
			}
		}
		if !found {
			t.Errorf("%s: the pin is gone", tt.name)
		}
	}
}
