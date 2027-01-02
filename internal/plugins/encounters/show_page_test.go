package encounters

import (
	"context"
	"testing"
	"time"
)

// Telling players about a page: only the DM team may, only for a page every
// player can open, and never with the page's name when it is refused.
func TestShowPage(t *testing.T) {
	cases := []struct {
		name string
		who  Viewer
		id   string
		ok   bool
	}{
		{"a page open to all", dm, "page2", true},
		{"a hidden page", dm, "gob", false},
		{"a page that isn't there", dm, "nope", false},
		{"no page at all", dm, "", false},
		{"a player asking", player, "page2", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rig := newSceneRig(t)
			err := rig.runs.ShowPage(context.Background(), "c1", tc.who, tc.id)
			if (err == nil) != tc.ok {
				t.Fatalf("err = %v, want ok %v", err, tc.ok)
			}
			want := 0
			if tc.ok {
				want = 1
			}
			if len(rig.pub.sent) != want {
				t.Fatalf("sent %d, want %d", len(rig.pub.sent), want)
			}
			if tc.ok && (rig.pub.sent[0].EntityID != tc.id || rig.pub.sent[0].Scene != "") {
				t.Errorf("sent %+v", rig.pub.sent[0])
			}
		})
	}
}

// A page hidden again after it was shown leaves a player's list, name and
// all, and stays on the Director's.
func TestShownDropsAPageHiddenSince(t *testing.T) {
	rig := newSceneRig(t)
	ctx := context.Background()
	for _, id := range []string{"page2", "hero1"} {
		if err := rig.runs.ShowPage(ctx, "c1", dm, id); err != nil {
			t.Fatal(err)
		}
	}
	rig.scenes.hidden["page2"] = true
	for _, tc := range []struct {
		who  Viewer
		want int
	}{{dm, 2}, {player, 1}} {
		got, err := rig.runs.Shown(ctx, "c1", tc.who, time.Time{})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != tc.want {
			t.Errorf("%s sees %d, want %d", tc.who.UserID, len(got), tc.want)
		}
	}
}

func TestPlayersHereIsForTheDMTeam(t *testing.T) {
	rig := newSceneRig(t)
	rig.scenes.here = 3
	if n, err := rig.runs.PlayersHere(context.Background(), "c1", dm); err != nil || n != 3 {
		t.Errorf("DM: %d, %v", n, err)
	}
	if _, err := rig.runs.PlayersHere(context.Background(), "c1", player); err == nil {
		t.Error("a player may not ask who is here")
	}
}
