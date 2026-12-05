package trackers

import (
	"context"
	"reflect"
	"testing"
)

// The board is built page by page through Page, so a player's board omits a
// Director-only tracker and a page they cannot open, and no log line leaves.
func TestBoard(t *testing.T) {
	ctx := context.Background()
	r := newRig(t)
	k := r.addKind(t, Kind{ID: "k1", Name: "Gold", Shape: ShapeCount})
	hidden := r.addKind(t, Kind{ID: "k2", Name: "Doom", Shape: ShapeCount, Visibility: SeeDirectors})
	r.addTracker(t, Tracker{ID: "t1", KindID: k.ID, Name: "Gold"})
	r.addTracker(t, Tracker{ID: "t2", KindID: hidden.ID, Name: "Doom", Visibility: SeeDirectors})
	// The rig's second page can be opened by nobody, so it stands for a page
	// the viewer may not read.
	r.addTracker(t, Tracker{ID: "t3", KindID: k.ID, Name: "Gold", EntityID: pageHid})
	r.repo.entries = append(r.repo.entries, Entry{ID: 1, TrackerID: "t1", Op: OpAdd, Amount: 1, Note: "secret"})

	tests := []struct {
		name   string
		viewer Viewer
		want   []string
	}{
		{name: "a Director sees every tracker on the pages they can open", viewer: Viewer{UserID: "dm-1", MemberRole: 3, VisibilityRole: 3, Director: true}, want: []string{"Gold", "Doom"}},
		{name: "a player misses the Director-only tracker", viewer: Viewer{UserID: "jo-1", MemberRole: 1, VisibilityRole: 1}, want: []string{"Gold"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := r.svc.Board(ctx, cmp, tt.viewer)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 || got[0].Page.ID != pageA {
				t.Fatalf("pages = %+v, want only %s", got, pageA)
			}
			var names []string
			for _, tr := range got[0].Trackers {
				names = append(names, tr.Name)
				if tr.Log == nil || len(tr.Log) != 0 {
					t.Errorf("%s: log = %#v, want an empty slice", tr.Name, tr.Log)
				}
				if tr.ID == "t1" && tr.LogCount != 1 {
					t.Errorf("logCount = %d, want 1", tr.LogCount)
				}
			}
			if !reflect.DeepEqual(names, tt.want) {
				t.Errorf("trackers = %v, want %v", names, tt.want)
			}
		})
	}
}
